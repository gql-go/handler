package handler_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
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
