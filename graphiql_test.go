package handler_test

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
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
		oldPage     = "graphiql@0.11.11/graphiql.min.js"
		defaultPage = `"graphiql": "https://esm.sh/graphiql@`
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
			contains: []string{defaultPage},
			excludes: []string{oldPage},
		},
		"with a config that names no version": {
			config: &handler.GraphiQLConfig{},
			contains: []string{
				defaultPage,
				`var fetchURL = "";`,
				`initialQuery: "" || undefined`,
				`: "" || undefined;`,
				`response: "",`,
				`return window.location.origin + window.location.pathname +`,
				`const shareable = runsWithGET(tab);`,
				`pageURL(shareable ? tab : {}) + window.location.hash`,
			},
			excludes: []string{oldPage},
		},
		"version 6.1.1": {
			config: &handler.GraphiQLConfig{Version: "6.1.1"},
			contains: []string{
				defaultPage + "6.1.1?",
				`&deps=monaco-editor@0.57.0,graphql@17.1.0,prettier@3.10.3&target=es2022"`,
			},
			excludes: []string{oldPage},
		},
		"version 0.11.11": {
			config:   &handler.GraphiQLConfig{Version: "0.11.11", Endpoint: "/api"},
			contains: []string{oldPage, `var fetchURL = "/api";`},
			excludes: []string{defaultPage},
		},
		"default version with an endpoint": {
			config:   &handler.GraphiQLConfig{Endpoint: `/api"</script>`},
			contains: []string{defaultPage, `var fetchURL = "/api\"\u003c/script\u003e";`},
		},
		"default version with an operation": {
			config: &handler.GraphiQLConfig{},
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

type nonceKey struct{}

func TestRenderGraphiQLTemplate(t *testing.T) {
	page := template.Must(template.New("page").Funcs(template.FuncMap{
		"nonce": func(r *http.Request) string {
			nonce, _ := r.Context().Value(nonceKey{}).(string)
			return nonce
		},
	}).Parse(`<script nonce="{{ nonce .Request }}">start({{ .Endpoint }}, {{ .Query }}, {{ .Variables }}, {{ .OperationName }}, {{ .Result }})</script>`))
	failing := template.Must(template.New("page").Parse(`partial page {{ .Missing }}`))

	cases := map[string]struct {
		config          handler.GraphiQLConfig
		query           url.Values
		wantStatus      int
		wantContentType string
		wantBody        string
	}{
		"without an operation": {
			config:          handler.GraphiQLConfig{Template: page},
			wantStatus:      http.StatusOK,
			wantContentType: "text/html; charset=utf-8",
			wantBody:        `<script nonce="n1">start("", "", "", "", "")</script>`,
		},
		"with an operation and an endpoint, over Version": {
			config: handler.GraphiQLConfig{Template: page, Version: "0.11.11", Endpoint: "/api</script>"},
			query: url.Values{
				"query":         {"query Q($id: String!) { human(id: $id) { name } }"},
				"variables":     {`{"id":"1000"}`},
				"operationName": {"Q"},
			},
			wantStatus:      http.StatusOK,
			wantContentType: "text/html; charset=utf-8",
			wantBody: `<script nonce="n1">start("/api\u003c/script\u003e", "query Q($id: String!) { human(id: $id) { name } }", ` +
				`"{\n  \"id\": \"1000\"\n}", "Q", "{\n  \"data\": {\n    \"human\": {\n      \"name\": \"Luke Skywalker\"\n    }\n  }\n}")</script>`,
		},
		"a template that fails": {
			config:          handler.GraphiQLConfig{Template: failing},
			wantStatus:      http.StatusInternalServerError,
			wantContentType: "text/plain; charset=utf-8",
			wantBody:        "Internal Server Error\n",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/graphql?"+tc.query.Encode(), nil)
			req = req.WithContext(context.WithValue(req.Context(), nonceKey{}, "n1"))
			req.Header.Set("Accept", "text/html")
			rr := httptest.NewRecorder()
			handler.New(&handler.Config{
				Schema:         &testutil.StarWarsSchema,
				GraphiQL:       true,
				GraphiQLConfig: &tc.config,
			}).ServeHTTP(rr, req)

			if rr.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rr.Code, tc.wantStatus)
			}
			if got := rr.Header().Get("Content-Type"); got != tc.wantContentType {
				t.Errorf("content type = %q, want %q", got, tc.wantContentType)
			}
			if got := rr.Body.String(); got != tc.wantBody {
				t.Errorf("body = %s, want %s", got, tc.wantBody)
			}
		})
	}
}

// Each file in graphiql is the page of the version in its name, and the default
// one is that of the newest.
func TestGraphiQLVersions(t *testing.T) {
	files, err := os.ReadDir("graphiql")
	if err != nil {
		t.Fatal(err)
	}
	page := func(version string) string {
		req := httptest.NewRequest(http.MethodGet, "/graphql", nil)
		req.Header.Set("Accept", "text/html")
		rr := httptest.NewRecorder()
		handler.New(&handler.Config{
			Schema:         &testutil.StarWarsSchema,
			GraphiQL:       true,
			GraphiQLConfig: &handler.GraphiQLConfig{Version: version},
		}).ServeHTTP(rr, req)
		return rr.Body.String()
	}
	number := func(version string) (n [3]int) {
		if _, err := fmt.Sscanf(version, "%d.%d.%d", &n[0], &n[1], &n[2]); err != nil {
			t.Fatalf("%q is not a version: %v", version, err)
		}
		return n
	}
	newest := "0.0.0"
	for _, file := range files {
		version := strings.TrimSuffix(file.Name(), ".html")
		script := `"graphiql": "https://esm.sh/graphiql@` + version + "?"
		if version == "0.11.11" {
			script = "/graphiql.min.js"
		}
		if body := page(version); !strings.Contains(body, script) || !strings.Contains(body, "/graphiql@"+version+"/") {
			t.Errorf("the page of %s does not load that version", version)
		}
		if a, b := number(version), number(newest); slices.Compare(a[:], b[:]) > 0 {
			newest = version
		}
	}
	if page("") != page(newest) {
		t.Errorf("the default page is not that of %s", newest)
	}
}

func TestGraphiQLUnknownVersion(t *testing.T) {
	for _, version := range []string{"6", "../graphiql/6.1.1"} {
		config := &handler.Config{
			Schema:         &testutil.StarWarsSchema,
			GraphiQLConfig: &handler.GraphiQLConfig{Version: version},
		}
		handler.New(config) // Without GraphiQL, the version is not used.

		config.GraphiQL = true
		func() {
			defer func() {
				if got, want := recover(), "unknown GraphiQL version: "+version; got != want {
					t.Errorf("panic = %v, want %q", got, want)
				}
			}()
			handler.New(config)
		}()
	}
}

func TestGraphiQLTemplateContext(t *testing.T) {
	page := template.Must(template.New("page").Funcs(template.FuncMap{
		"nonce": func(r *http.Request) string {
			nonce, _ := r.Context().Value(nonceKey{}).(string)
			return nonce
		},
	}).Parse(`nonce: {{ nonce .Request }}`))
	h := handler.New(&handler.Config{
		Schema:         &testutil.StarWarsSchema,
		GraphiQL:       true,
		GraphiQLConfig: &handler.GraphiQLConfig{Template: page},
	})
	request := httptest.NewRequest(http.MethodGet, "/graphql", nil)
	request.Header.Set("Accept", "text/html")
	request = request.WithContext(context.WithValue(request.Context(), nonceKey{}, "request"))

	for want, ctx := range map[string]context.Context{
		"nonce: argument": context.WithValue(context.Background(), nonceKey{}, "argument"),
		"nonce: request":  nil,
	} {
		rr := httptest.NewRecorder()
		h.ContextHandler(ctx, rr, request)
		if got := rr.Body.String(); got != want {
			t.Errorf("body = %q, want %q", got, want)
		}
	}
}
