package iceberg

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/electronicpartnerio/infonet-cms-audit/api/internal/audit"
	"os"
	"testing"
)

func TestRead(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE events AS SELECT * FROM (VALUES
 ('a','test','page','d',NULL,'PUBLISHED','{"audit":{"action":"delete","changedAt":"2026-01-01T10:00:00+01:00","actor":{"firstname":"Test","lastname":"User"},"changes":{"/title":{"before":"Alt","after":"bad"},"/z":{"before":null}}}}'),
 ('b','test','alias','e','it-CH','DRAFT','{"audit":{"action":"SNAPSHOT"}}'),
 ('c','test','page','d','de-CH','DRAFT','{"data":{"name":"Neu"},"audit":{"action":"create","changes":{"/a":{"before":"bad","after":""},"/b":{"after":[2,1]}}}}'),
 ('d','test','page','f','de-CH','DRAFT','{"audit":{"action":"publish","changes":{}}}')
 ) v(content_key,app,model,document_id,locale,state,payload)`)
	if err != nil {
		t.Fatal(err)
	}
	s, err := read(context.Background(), db, "events", "one")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.List(audit.Filter{}, "")
	if p.Total != 3 || len(p.Models) != 2 || p.Items[0].Actor.Name != "Test User" || p.Items[0].Timestamp.Hour() != 9 {
		t.Fatal(p)
	}
	expected := map[string]string{"delete": `{"changes":[{"path":"/title","old":"Alt"},{"path":"/z","old":null}]}`, "create": `{"changes":[{"path":"/a","new":""},{"path":"/b","new":[2,1]}]}`, "publish": `{"changes":[]}`}
	for _, e := range p.Items {
		d, err := s.Detail(e.ID)
		b, _ := json.Marshal(d)
		if err != nil || string(b) != expected[e.Action] {
			t.Errorf("%s %s", e.Action, b)
		}
	}
}

func TestLive(t *testing.T) {
	root := os.Getenv("AUDIT_TEST_TABLE")
	if root == "" {
		t.Skip("no live table configured")
	}
	ctx := context.Background()
	src, err := Open(ctx, root, os.Getenv("AWS_REGION"), os.Getenv("AWS_PROFILE"))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	s, v, err := src.Refresh(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.List(audit.Filter{}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("events=%d dimensions=%d models=%d", p.Total, len(p.Options), len(p.Models))
	for _, e := range p.Items {
		d, err := s.Detail(e.ID)
		if err != nil || len(d.Changes) != e.ChangeCount {
			t.Fatal("detail mismatch")
		}
	}
	if next, _, err := src.Refresh(ctx, v); err != nil || next != nil {
		t.Fatal("version changed", err)
	}
}
