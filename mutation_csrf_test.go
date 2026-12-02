package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gql-go/graphql"
	"github.com/gql-go/graphql/gqlerrors"
	"github.com/gql-go/handler"
)

func counterSchema(t *testing.T, count *int) *graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{
			Name: "Query",
			Fields: graphql.Fields{
				"count": &graphql.Field{
					Type: graphql.Int,
					Resolve: func(p graphql.ResolveParams) (interface{}, error) {
						return *count, nil
					},
				},
			},
		}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{
			Name: "Mutation",
			Fields: graphql.Fields{
				"inc": &graphql.Field{
					Type: graphql.Int,
					Resolve: func(p graphql.ResolveParams) (interface{}, error) {
						*count++
						return *count, nil
					},
				},
			},
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &schema
}

func TestHandler_MutationsNeedPreflightedRequests(t *testing.T) {
	form := func(query string) string {
		return url.Values{"query": {query}}.Encode()
	}
	get := func(query string) string {
		return "/graphql?" + url.Values{"query": {query}}.Encode()
	}
	cases := []struct {
		name        string
		method      string
		target      string
		contentType string
		body        string
		accept      string
		wantStatus  int
		wantRun     bool
		wantAllow   string
	}{
		{name: "GET mutation", method: "GET", target: get("mutation { inc }"), wantStatus: 405, wantAllow: "POST"},
		{name: "GET mutation for GraphiQL", method: "GET", target: get("mutation { inc }"), accept: "text/html", wantStatus: 405, wantAllow: "POST"},
		{name: "GET named mutation", method: "GET", target: "/graphql?" + url.Values{"query": {"query Q { count } mutation M { inc }"}, "operationName": {"M"}}.Encode(), wantStatus: 405, wantAllow: "POST"},
		{name: "GET named query next to a mutation", method: "GET", target: "/graphql?" + url.Values{"query": {"query Q { count } mutation M { inc }"}, "operationName": {"Q"}}.Encode(), wantStatus: 200},
		{name: "GET query", method: "GET", target: get("{ count }"), wantStatus: 200},
		{name: "GET mutation with a fragment", method: "GET", target: get("fragment F on Mutation { inc } mutation { ...F }"), wantStatus: 405, wantAllow: "POST"},
		{name: "form mutation", method: "POST", target: "/graphql", contentType: "application/x-www-form-urlencoded", body: form("mutation { inc }"), wantStatus: 415},
		{name: "form query", method: "POST", target: "/graphql", contentType: "application/x-www-form-urlencoded", body: form("{ count }"), wantStatus: 200},
		{name: "text/plain mutation", method: "POST", target: "/graphql", contentType: "text/plain", body: `{"query":"mutation { inc }"}`, wantStatus: 415},
		{name: "no content type mutation", method: "POST", target: "/graphql", body: `{"query":"mutation { inc }"}`, wantStatus: 415},
		{name: "multipart mutation", method: "POST", target: "/graphql?" + url.Values{"query": {"mutation { inc }"}}.Encode(), contentType: "multipart/form-data; boundary=x", body: "--x--", wantStatus: 415},
		{name: "JSON mutation", method: "POST", target: "/graphql", contentType: "application/json", body: `{"query":"mutation { inc }"}`, wantStatus: 200, wantRun: true},
		{name: "JSON mutation with charset", method: "POST", target: "/graphql", contentType: "application/json; charset=utf-8", body: `{"query":"mutation { inc }"}`, wantStatus: 200, wantRun: true},
		{name: "application/graphql mutation", method: "POST", target: "/graphql", contentType: "application/graphql", body: `mutation { inc }`, wantStatus: 200, wantRun: true},
		{name: "GET invalid document", method: "GET", target: get("mutation {"), wantStatus: 200},
		{name: "GET two anonymous operations", method: "GET", target: get("{ count } mutation { inc }"), wantStatus: 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			count := 0
			h := handler.New(&handler.Config{Schema: counterSchema(t, &count), GraphiQL: true})
			req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			resp := httptest.NewRecorder()
			h.ServeHTTP(resp, req)
			if resp.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", resp.Code, tc.wantStatus, resp.Body.String())
			}
			if ran := count == 1; ran != tc.wantRun {
				t.Fatalf("mutation ran = %v, want %v", ran, tc.wantRun)
			}
			if got := resp.Header().Get("Allow"); got != tc.wantAllow {
				t.Fatalf("Allow = %q, want %q", got, tc.wantAllow)
			}
			if tc.wantStatus != http.StatusOK {
				result := decodeResponse(t, resp)
				if len(result.Errors) != 1 || result.Data != nil {
					t.Fatalf("result = %+v, want one error and no data", result)
				}
			}
		})
	}
}

func TestHandler_RejectedMutationIsPretty(t *testing.T) {
	count := 0
	h := handler.New(&handler.Config{Schema: counterSchema(t, &count), Pretty: true})
	req := httptest.NewRequest("GET", "/graphql?"+url.Values{"query": {"mutation { inc }"}}.Encode(), nil)
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	if resp.Code != http.StatusMethodNotAllowed || count != 0 {
		t.Fatalf("status = %d, mutation ran = %v", resp.Code, count != 0)
	}
	if body := resp.Body.String(); !strings.Contains(body, "\n\t") {
		t.Fatalf("body is not indented: %q", body)
	}
	if result := decodeResponse(t, resp); len(result.Errors) != 1 {
		t.Fatalf("errors = %v, want one", result.Errors)
	}
}

func TestHandler_RejectedMutationUsesFormatErrorAndResultCallback(t *testing.T) {
	count := 0
	var callbackBody []byte
	var callbackParams *graphql.Params
	h := handler.New(&handler.Config{
		Schema: counterSchema(t, &count),
		FormatErrorFn: func(err error) gqlerrors.FormattedError {
			// Formatters often assume the type graphql.Do reports.
			return gqlerrors.NewFormattedError("formatted: " + err.(*gqlerrors.Error).Message)
		},
		ResultCallbackFn: func(ctx context.Context, params *graphql.Params, result *graphql.Result, responseBody []byte) {
			callbackParams = params
			callbackBody = responseBody
		},
	})
	req := httptest.NewRequest("GET", "/graphql?"+url.Values{"query": {"mutation { inc }"}}.Encode(), nil)
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	if resp.Code != http.StatusMethodNotAllowed || count != 0 {
		t.Fatalf("status = %d, mutation ran = %v", resp.Code, count != 0)
	}
	body := resp.Body.String()
	if string(callbackBody) != body {
		t.Fatalf("callback body = %q, response = %q", callbackBody, body)
	}
	if callbackParams == nil || callbackParams.RequestString != "mutation { inc }" {
		t.Fatalf("callback params = %+v", callbackParams)
	}
	result := decodeResponse(t, resp)
	if len(result.Errors) != 1 || result.Errors[0].Message != "formatted: Mutations must be sent with POST." {
		t.Fatalf("errors = %v", result.Errors)
	}
}

func TestHandler_RejectedMutationSkipsRootObjectFn(t *testing.T) {
	count := 0
	called := false
	h := handler.New(&handler.Config{
		Schema: counterSchema(t, &count),
		RootObjectFn: func(ctx context.Context, r *http.Request) map[string]interface{} {
			called = true
			return nil
		},
	})
	req := httptest.NewRequest("GET", "/graphql?"+url.Values{"query": {"mutation { inc }"}}.Encode(), nil)
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	if resp.Code != http.StatusMethodNotAllowed || called {
		t.Fatalf("status = %d, RootObjectFn called = %v", resp.Code, called)
	}
}
