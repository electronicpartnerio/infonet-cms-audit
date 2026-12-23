package rest

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/electronicpartnerio/infonet-cms-audit/api/internal/audit"
)

func TestContract(t *testing.T) {
	start := time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	var records []audit.Record
	for i := 0; i < 32; i++ {
		key := fmt.Sprintf("Doc-%02d", i)
		v := audit.Summary{Application: "CH", Locale: "fr-CH", Model: "page", DocumentID: key, Timestamp: &start, Title: "Käse", Action: "update"}
		switch i {
		case 28:
			v.Timestamp = nil
		case 29:
			v.Timestamp = &end
		case 30:
			v.Application = "DE"
		case 31:
			v.Model = "article"
		}
		records = append(records, audit.Record{Key: key, Summary: v, Detail: audit.Detail{Changes: []audit.Change{{Path: "/a", New: json.RawMessage("null")}}}})
	}
	current, err := audit.NewSnapshot("v1", records)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(func() Reader { return current })
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/changes"+path, nil))
		if w.Code != status {
			t.Fatalf("%s got %d expected %d", path, w.Code, status)
		}
		return w.Body.String()
	}
	page := func(path string) audit.Page {
		t.Helper()
		var p audit.Page
		raw := get(path, 200)
		if strings.Contains(raw, `"changes"`) {
			t.Fatal("details leaked into list")
		}
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	filter := "?application=CH&locale=fr-CH&model=page&q=" + url.QueryEscape(" KÄS ") + "&from=2026-01-01T14:00:00Z&to=2026-01-01T15:00:00Z"
	first := page(filter)
	if first.Total != 28 || len(first.Items) != 25 || first.Next == "" {
		t.Fatal("unexpected page", first.Total)
	}
	next := page(filter + "&cursor=" + first.Next)
	if len(next.Items) != 3 || next.Next != "" {
		t.Fatal("unexpected last page")
	}
	all := append(first.Items, next.Items...)
	for i := 1; i < len(all); i++ {
		if all[i].ID <= all[i-1].ID {
			t.Fatal("unstable tie break")
		}
	}
	last := all[len(all)-1]
	if p := page("?q=" + strings.ToLower(last.DocumentID)); p.Total != 1 || p.Items[0].ID != last.ID {
		t.Fatal("search after first page")
	}
	if page("?model=article").Total != 1 || page("?application=CH").Total != 31 || page("?q=").Total != 32 {
		t.Fatal("independent filters")
	}
	if page("?application=CH&model=page&locale=fr-CH&documentId=Doc-00").Total != 1 {
		t.Fatal("exact content")
	}
	if p := page("?cursor=" + page("").Next); p.Items[len(p.Items)-1].Timestamp != nil {
		t.Fatal("missing timestamp not last")
	}
	if strings.TrimSpace(get("/"+last.ID, 200)) != `{"changes":[{"path":"/a","new":null}]}` {
		t.Fatal("detail response")
	}
	for _, invalid := range []string{"?from=bad", "?documentId=x", "?cursor=abc", "?model=a&model=b", "/bad", "?cursor=" + first.Next, filter + "&to=invalid", "?from=2026-01-01T15:00:00Z&to=2026-01-01T14:00:00Z"} {
		get(invalid, 422)
	}
	get("/"+last.ID[:33]+strings.Repeat("0", 32), 404)
	current, err = audit.NewSnapshot("v2", records)
	if err != nil {
		t.Fatal(err)
	}
	get("/"+last.ID, 410)
	get(filter+"&cursor="+first.Next, 410)
}
