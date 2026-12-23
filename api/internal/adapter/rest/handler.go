package rest

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/electronicpartnerio/infonet-cms-audit/api/internal/audit"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

//go:embed openapi.yaml
var spec []byte

type Reader interface {
	List(audit.Filter, string) (audit.Page, error)
	Detail(string) (audit.Detail, error)
}

func New(current func() Reader) (http.Handler, error) {
	doc, err := openapi3.NewLoader().LoadFromData(spec)
	if err != nil {
		return nil, err
	}
	if err = doc.Validate(context.Background()); err != nil {
		return nil, err
	}
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		route, params, err := router.FindRoute(r)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			w.WriteHeader(422)
			return
		}
		for _, values := range q {
			if len(values) != 1 {
				w.WriteHeader(422)
				return
			}
		}
		input := &openapi3filter.RequestValidationInput{Request: r, PathParams: params, Route: route}
		if err = openapi3filter.ValidateRequest(r.Context(), input); err != nil {
			w.WriteHeader(422)
			return
		}
		var data any
		reader := current()
		if route.Operation.OperationID == "changeDetails" {
			data, err = reader.Detail(params["id"])
		} else {
			f := audit.Filter{Application: q.Get("application"), Locale: q.Get("locale"), Model: q.Get("model"), DocumentID: q.Get("documentId"), Query: q.Get("q")}
			for k, target := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
				if q.Has(k) {
					v, e := time.Parse(time.RFC3339, q.Get(k))
					if e != nil {
						w.WriteHeader(422)
						return
					}
					v = v.UTC()
					*target = &v
				}
			}
			data, err = reader.List(f, q.Get("cursor"))
		}
		switch {
		case errors.Is(err, audit.ErrExpired):
			w.WriteHeader(410)
		case errors.Is(err, audit.ErrMissing):
			w.WriteHeader(404)
		case errors.Is(err, audit.ErrInvalid):
			w.WriteHeader(422)
		case err != nil:
			w.WriteHeader(500)
		default:
			json.NewEncoder(w).Encode(data)
		}
	}), nil
}
