// Package iceberg reads a pinned Paimon Iceberg export through DuckDB.
package iceberg

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"
	"github.com/electronicpartnerio/infonet-cms-audit/api/internal/audit"
)

type Source struct {
	db   *sql.DB
	root string
}

func Open(ctx context.Context, root, region, profile string) (*Source, error) {
	if root == "" {
		return nil, fmt.Errorf("missing AUDIT_TABLE")
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	setup := "SET threads=4; LOAD iceberg;"
	if strings.HasPrefix(root, "s3://") {
		setup += "LOAD httpfs; LOAD aws; CREATE SECRET (TYPE s3, PROVIDER credential_chain"
		if profile != "" {
			setup += ", PROFILE " + literal(profile)
		}
		if region != "" {
			setup += ", REGION " + literal(region)
		}
		setup += ");"
	}
	if _, err = db.ExecContext(ctx, setup); err != nil {
		db.Close()
		return nil, err
	}
	return &Source{db, strings.TrimSuffix(root, "/")}, nil
}

func (s *Source) Close() error { return s.db.Close() }

func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// Refresh returns nil when the table version has not changed. The writer
// publishes a version hint, so never guess from uncommitted metadata files.
func (s *Source) Refresh(ctx context.Context, previous string) (*audit.Snapshot, string, error) {
	var hint string
	err := s.db.QueryRowContext(ctx, "SELECT trim(content) FROM read_text("+literal(s.root+"/metadata/version-hint.text")+")").Scan(&hint)
	if err != nil {
		return nil, previous, err
	}
	n, err := strconv.ParseUint(hint, 10, 64)
	if err != nil {
		return nil, previous, err
	}
	path := fmt.Sprintf("%s/metadata/v%d.metadata.json", s.root, n)
	if path == previous {
		return nil, previous, nil
	}
	table := "iceberg_scan(" + literal(path) + ")"
	snap, err := read(ctx, s.db, table, path)
	if err != nil {
		return nil, previous, err
	}
	return snap, path, nil
}

func read(ctx context.Context, db *sql.DB, table, version string) (*audit.Snapshot, error) {
	// Only extract the audit section and the display title, never the full CMS document.
	rows, err := db.QueryContext(ctx, `SELECT content_key, coalesce(app,''),coalesce(model,''),coalesce(document_id,''),coalesce(locale,''),coalesce(state,''),
 coalesce(nullif(payload->>'$.data.title',''),nullif(payload->>'$.data.name',''),payload->>'$.data.url_path',''),
 payload->>'$.audit'
 FROM `+table+` WHERE upper(payload->>'$.audit.action') <> 'SNAPSHOT' OR (payload->>'$.audit.action') IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []audit.Record
	for rows.Next() {
		var r audit.Record
		var raw sql.NullString
		v := &r.Summary
		if err := rows.Scan(&r.Key, &v.Application, &v.Model, &v.DocumentID, &v.Locale, &v.Status, &v.Title, &raw); err != nil {
			return nil, err
		}
		if !raw.Valid {
			continue
		}
		if err := decode(raw.String, &r); err != nil {
			return nil, fmt.Errorf("invalid audit object: %w", err)
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	snap, err := audit.NewSnapshot(version, records)
	if err != nil {
		return nil, err
	}
	// Filter options also include languages and models with no current changes.
	dims, err := db.QueryContext(ctx, "SELECT DISTINCT coalesce(app,''),coalesce(locale,''),coalesce(model,'') FROM "+table)
	if err != nil {
		return nil, err
	}
	defer dims.Close()
	var options []audit.Dimension
	for dims.Next() {
		var d audit.Dimension
		if err := dims.Scan(&d.Application, &d.Locale, &d.Model); err != nil {
			return nil, err
		}
		options = append(options, d)
	}
	if err := dims.Err(); err != nil {
		return nil, err
	}
	snap.SetDimensions(options)
	return snap, nil
}

func decode(raw string, r *audit.Record) error {
	var event struct {
		Action, ChangedAt string
		Actor             struct {
			FirstName, LastName string
			ID                  json.RawMessage
		}
		Changes map[string]struct{ Before, After json.RawMessage }
	}
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		return err
	}
	v := &r.Summary
	v.Action = strings.ToLower(event.Action)
	v.Actor = audit.Actor{Name: strings.TrimSpace(event.Actor.FirstName + " " + event.Actor.LastName), ID: event.Actor.ID}
	if t, err := time.Parse(time.RFC3339, event.ChangedAt); err == nil {
		utc := t.UTC()
		v.Timestamp = &utc
	}
	paths := make([]string, 0, len(event.Changes))
	for p := range event.Changes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	r.Detail.Changes = make([]audit.Change, 0, len(paths))
	for _, p := range paths {
		delta := event.Changes[p]
		if v.Action == "create" {
			delta.Before = nil
		}
		if v.Action == "delete" {
			delta.After = nil
		}
		r.Detail.Changes = append(r.Detail.Changes, audit.Change{Path: p, Old: delta.Before, New: delta.After})
	}
	if v.Title == "" && v.Action == "delete" {
		for _, p := range []string{"/title", "/name", "/url_path"} {
			if json.Unmarshal(event.Changes[p].Before, &v.Title) == nil && v.Title != "" {
				break
			}
		}
	}
	return nil
}
