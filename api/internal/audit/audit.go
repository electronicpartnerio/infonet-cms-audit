// Package audit serves one immutable view of the current content table.
package audit

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

var (
	ErrExpired = errors.New("snapshot unavailable")
	ErrInvalid = errors.New("invalid request")
	ErrMissing = errors.New("change not found")
)

const pageSize = 25

type Actor struct {
	Name string          `json:"name"`
	ID   json.RawMessage `json:"id,omitempty"`
}

type Summary struct {
	ID          string     `json:"id"`
	Action      string     `json:"action"`
	Timestamp   *time.Time `json:"timestamp"`
	Actor       Actor      `json:"actor"`
	Application string     `json:"application"`
	Model       string     `json:"model"`
	DocumentID  string     `json:"documentId"`
	Locale      string     `json:"locale"`
	Status      string     `json:"status"`
	Title       string     `json:"title,omitempty"`
	ChangeCount int        `json:"changeCount"`
}

type Change struct {
	Path string          `json:"path"`
	Old  json.RawMessage `json:"old,omitempty"`
	New  json.RawMessage `json:"new,omitempty"`
}

type Detail struct {
	Changes []Change `json:"changes"`
}

type Market struct {
	Application string `json:"application"`
	Locale      string `json:"locale"`
}

type Page struct {
	Items   []Summary `json:"items"`
	Next    string    `json:"nextCursor,omitempty"`
	Total   int       `json:"total"`
	Options []Market  `json:"options"`
	Models  []string  `json:"models"`
}

type Filter struct {
	Application, Model, DocumentID, Locale, Query string
	From, To                                      *time.Time
}

func (f Filter) matches(s Summary) bool {
	if f.Application != "" && s.Application != f.Application || f.Model != "" && s.Model != f.Model || f.DocumentID != "" && s.DocumentID != f.DocumentID || f.Locale != "" && s.Locale != f.Locale {
		return false
	}
	if f.From != nil && (s.Timestamp == nil || s.Timestamp.Before(*f.From)) || f.To != nil && (s.Timestamp == nil || !s.Timestamp.Before(*f.To)) {
		return false
	}
	return f.Query == "" || strings.Contains(strings.ToLower(s.Title), f.Query) || strings.Contains(strings.ToLower(s.DocumentID), f.Query)
}

type Snapshot struct {
	revision string
	rows     []Summary
	details  map[string]Detail
	markets  []Market
	models   []string
}

type Record struct {
	Key     string
	Summary Summary
	Detail  Detail
}

func ref(value string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(value)))[:32] }

func NewSnapshot(version string, records []Record) (*Snapshot, error) {
	s := &Snapshot{revision: ref(version), details: map[string]Detail{}, markets: []Market{}, models: []string{}}
	for _, r := range records {
		entry := r.Summary
		entry.ID = s.revision + "." + ref(r.Key)
		if _, ok := s.details[entry.ID]; ok || r.Key == "" {
			return nil, errors.New("missing or duplicate content key")
		}
		entry.ChangeCount = len(r.Detail.Changes)
		s.rows = append(s.rows, entry)
		s.details[entry.ID] = r.Detail
	}
	dims := make([]Dimension, 0, len(records))
	for _, r := range records {
		dims = append(dims, Dimension{r.Summary.Application, r.Summary.Locale, r.Summary.Model})
	}
	s.SetDimensions(dims)
	sort.Slice(s.rows, func(i, j int) bool {
		a, b := s.rows[i], s.rows[j]
		if a.Timestamp == nil && b.Timestamp != nil {
			return false
		}
		if a.Timestamp != nil && (b.Timestamp == nil || a.Timestamp.After(*b.Timestamp)) {
			return true
		}
		if a.Timestamp != nil && !a.Timestamp.Equal(*b.Timestamp) {
			return false
		}
		return a.ID < b.ID
	})
	return s, nil
}

func (s *Snapshot) Detail(id string) (Detail, error) {
	if !strings.HasPrefix(id, s.revision+".") {
		return Detail{}, ErrExpired
	}
	d, ok := s.details[id]
	if !ok {
		return Detail{}, ErrMissing
	}
	return d, nil
}

func (s *Snapshot) List(f Filter, cursor string) (Page, error) {
	if f.DocumentID != "" && (f.Application == "" || f.Locale == "" || f.Model == "") || f.From != nil && f.To != nil && !f.From.Before(*f.To) {
		return Page{}, ErrInvalid
	}
	f.Query = strings.ToLower(strings.TrimSpace(f.Query))
	encoded, _ := json.Marshal(f)
	prefix := s.revision + "." + ref(string(encoded)) + "."
	if cursor != "" {
		if !strings.HasPrefix(cursor, s.revision+".") {
			return Page{}, ErrExpired
		}
		if !strings.HasPrefix(cursor, prefix) {
			return Page{}, ErrInvalid
		}
	}
	page := Page{Items: []Summary{}, Models: s.models, Options: s.markets}
	ready := cursor == ""
	for _, entry := range s.rows {
		if !f.matches(entry) {
			continue
		}
		page.Total++
		if !ready {
			ready = cursor == prefix+strings.TrimPrefix(entry.ID, s.revision+".")
			continue
		}
		if len(page.Items) < pageSize {
			page.Items = append(page.Items, entry)
		} else if page.Next == "" {
			page.Next = prefix + strings.TrimPrefix(page.Items[pageSize-1].ID, s.revision+".")
		}
	}
	if !ready {
		return Page{}, ErrInvalid
	}
	return page, nil
}

type Dimension struct{ Application, Locale, Model string }

// SetDimensions is called before publishing a new snapshot.
func (s *Snapshot) SetDimensions(options []Dimension) {
	s.markets = []Market{}
	s.models = []string{}
	for _, d := range options {
		market := Market{d.Application, d.Locale}
		if !slices.Contains(s.markets, market) {
			s.markets = append(s.markets, market)
		}
		if d.Model != "" && !slices.Contains(s.models, d.Model) {
			s.models = append(s.models, d.Model)
		}
	}
	slices.Sort(s.models)
	sort.Slice(s.markets, func(i, j int) bool {
		a, b := s.markets[i], s.markets[j]
		if a.Application == b.Application {
			return a.Locale < b.Locale
		}
		return a.Application < b.Application
	})
}
