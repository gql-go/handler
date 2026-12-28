package handler_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gql-go/graphql"
	"github.com/gql-go/graphql/gqlerrors"
	"github.com/gql-go/graphql/testutil"
	"github.com/gql-go/handler"
)

func TestRenderGraphiQL(t *testing.T) {
	cases := map[string]struct {
		graphiqlEnabled      bool
		graphiqlEndpoint     string
		accept               string
		url                  string
		expectedStatusCode   int
		expectedContentType  string
		expectedBodyContains string
	}{
		"renders GraphiQL": {
			graphiqlEnabled:      true,
			accept:               "text/html",
			expectedStatusCode:   http.StatusOK,
			expectedContentType:  "text/html; charset=utf-8",
			expectedBodyContains: "<!DOCTYPE html>",
		},
		"renders GraphiQL with a custom endpoint": {
			graphiqlEnabled:      true,
			graphiqlEndpoint:     "/custom-graphql",
			accept:               "text/html",
			expectedStatusCode:   http.StatusOK,
			expectedContentType:  "text/html; charset=utf-8",
			expectedBodyContains: `var fetchURL = "/custom-graphql";`,
		},
		"renders GraphiQL without a custom endpoint": {
			graphiqlEnabled:      true,
			accept:               "text/html",
			expectedStatusCode:   http.StatusOK,
			expectedContentType:  "text/html; charset=utf-8",
			expectedBodyContains: `var fetchURL = "";`,
		},
		"escapes a custom endpoint": {
			graphiqlEnabled:      true,
			graphiqlEndpoint:     `/graphql"</script><script>alert(1)</script>`,
			accept:               "text/html",
			expectedStatusCode:   http.StatusOK,
			expectedContentType:  "text/html; charset=utf-8",
			expectedBodyContains: `var fetchURL = "/graphql\"\u003c/script\u003e\u003cscript\u003ealert(1)\u003c/script\u003e";`,
		},
		"doesn't render graphiQL if turned off": {
			graphiqlEnabled:     false,
			accept:              "text/html",
			expectedStatusCode:  http.StatusOK,
			expectedContentType: "application/json; charset=utf-8",
		},
		"doesn't render GraphiQL if Content-Type application/json is present": {
			graphiqlEnabled:     true,
			accept:              "application/json,text/html",
			expectedStatusCode:  http.StatusOK,
			expectedContentType: "application/json; charset=utf-8",
		},
		"doesn't render GraphiQL if Content-Type text/html is not present": {
			graphiqlEnabled:     true,
			expectedStatusCode:  http.StatusOK,
			expectedContentType: "application/json; charset=utf-8",
		},
		"doesn't render GraphiQL if 'raw' query is present": {
			graphiqlEnabled:     true,
			accept:              "text/html",
			url:                 "?raw",
			expectedStatusCode:  http.StatusOK,
			expectedContentType: "application/json; charset=utf-8",
		},
	}

	for tcID, tc := range cases {
		t.Run(tcID, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, tc.url, nil)
			if err != nil {
				t.Error(err)
			}

			req.Header.Set("Accept", tc.accept)

			h := handler.New(&handler.Config{
				Schema:   &testutil.StarWarsSchema,
				GraphiQL: tc.graphiqlEnabled,
				GraphiQLConfig: func() *handler.GraphiQLConfig {
					if tc.graphiqlEndpoint == "" {
						return nil
					}
					return &handler.GraphiQLConfig{Endpoint: tc.graphiqlEndpoint}
				}(),
			})

			rr := httptest.NewRecorder()

			h.ServeHTTP(rr, req)
			resp := rr.Result()

			statusCode := resp.StatusCode
			if statusCode != tc.expectedStatusCode {
				t.Fatalf("%s: wrong status code, expected %v, got %v", tcID, tc.expectedStatusCode, statusCode)
			}

			contentType := resp.Header.Get("Content-Type")
			if contentType != tc.expectedContentType {
				t.Fatalf("%s: wrong content type, expected %s, got %s", tcID, tc.expectedContentType, contentType)
			}

			body := rr.Body.String()
			if !strings.Contains(body, tc.expectedBodyContains) {
				t.Fatalf("%s: wrong body, expected %s to contain %s", tcID, body, tc.expectedBodyContains)
			}
		})
	}
}

func TestRenderGraphiQLExecutesOnce(t *testing.T) {
	calls := 0
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{
			Name: "Query",
			Fields: graphql.Fields{
				"fail": &graphql.Field{
					Type: graphql.String,
					Resolve: func(p graphql.ResolveParams) (interface{}, error) {
						return nil, errors.New("internal detail")
					},
				},
			},
		}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{
			Name: "Mutation",
			Fields: graphql.Fields{
				"increment": &graphql.Field{
					Type: graphql.Int,
					Resolve: func(p graphql.ResolveParams) (interface{}, error) {
						calls++
						return calls, nil
					},
				},
			},
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	h := handler.New(&handler.Config{
		Schema:   &schema,
		GraphiQL: true,
		FormatErrorFn: func(err error) gqlerrors.FormattedError {
			return gqlerrors.FormattedError{Message: "masked"}
		},
	})

	serve := func(query string) string {
		req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"`+query+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/html")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Fatalf("content type = %q, want the GraphiQL page", got)
		}
		return rr.Body.String()
	}

	serve("mutation { increment }")
	if calls != 1 {
		t.Errorf("the mutation ran %d times, want 1", calls)
	}

	body := serve("{ fail }")
	if strings.Contains(body, "internal detail") {
		t.Error("the page shows an error that FormatErrorFn did not format")
	}
	if !strings.Contains(body, "masked") {
		t.Error("the page does not show the error formatted by FormatErrorFn")
	}
}

func TestRenderGraphiQLVersion(t *testing.T) {
	const (
		legacyPage  = "graphiql@0.11.11/graphiql.min.js"
		currentPage = `"graphiql": "https://esm.sh/graphiql@6.`
	)
	query := url.Values{
		"query":         {`query Q($id: String!) { human(id: $id) { name } } query R { hero { name } } # </script>`},
		"operationName": {"Q"},
		"variables":     {`{"id":"1000"}`},
	}.Encode()

	cases := map[string]struct {
		config   *handler.GraphiQLConfig
		query    string
		contains []string
		excludes []string
	}{
		"without a config": {
			contains: []string{legacyPage},
			excludes: []string{currentPage},
		},
		"with a config that does not ask for the current version": {
			config:   &handler.GraphiQLConfig{Endpoint: "/api"},
			contains: []string{legacyPage},
			excludes: []string{currentPage},
		},
		"current version": {
			config: &handler.GraphiQLConfig{Current: true},
			contains: []string{
				currentPage,
				`url: "" || pageURL({})`,
				`initialQuery: "" || undefined`,
				`: "" || undefined;`,
				`response: "",`,
				`return window.location.origin + window.location.pathname +`,
				`const shareable = tab.query?.trim() && !/\bmutation\b/.test(tab.query);`,
				`pageURL(shareable ? tab : {}) + window.location.hash`,
				`&deps=monaco-editor@0.57.0,graphql@17.1.0,prettier@3.10.3&target=es2022"`,
			},
			excludes: []string{legacyPage},
		},
		"current version with an endpoint": {
			config:   &handler.GraphiQLConfig{Current: true, Endpoint: `/api"</script>`},
			contains: []string{currentPage, `url: "/api\"\u003c/script\u003e" || pageURL({})`},
		},
		"current version with an operation": {
			config: &handler.GraphiQLConfig{Current: true},
			query:  query,
			contains: []string{
				`initialQuery: "query Q($id: String!) { human(id: $id) { name } } query R { hero { name } } # \u003c/script\u003e" || undefined`,
				`: "{\n  \"id\": \"1000\"\n}" || undefined;`,
				`operationName: "Q",`,
				`Luke Skywalker`,
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/graphql?"+tc.query, nil)
			req.Header.Set("Accept", "text/html")
			rr := httptest.NewRecorder()
			handler.New(&handler.Config{
				Schema:         &testutil.StarWarsSchema,
				GraphiQL:       true,
				GraphiQLConfig: tc.config,
			}).ServeHTTP(rr, req)

			if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("content type = %q, want the GraphiQL page", got)
			}
			body := rr.Body.String()
			for _, want := range tc.contains {
				if !strings.Contains(body, want) {
					t.Errorf("the page does not contain %s", want)
				}
			}
			for _, not := range tc.excludes {
				if strings.Contains(body, not) {
					t.Errorf("the page contains %s", not)
				}
			}
		})
	}
}
