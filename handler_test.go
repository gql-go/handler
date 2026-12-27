package handler_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"context"

	"github.com/gql-go/graphql"
	"github.com/gql-go/graphql/gqlerrors"
	"github.com/gql-go/graphql/language/location"
	"github.com/gql-go/graphql/testutil"
	"github.com/gql-go/handler"
)

func decodeResponse(t *testing.T, recorder *httptest.ResponseRecorder) *graphql.Result {
	// clone request body reader so that we can have a nicer error message
	bodyString := ""
	var target graphql.Result
	if b, err := io.ReadAll(recorder.Body); err == nil {
		bodyString = string(b)
	}
	readerClone := strings.NewReader(bodyString)

	decoder := json.NewDecoder(readerClone)
	err := decoder.Decode(&target)
	if err != nil {
		t.Fatalf("DecodeResponseToType(): %v \n%v", err.Error(), bodyString)
	}
	return &target
}
func executeTest(t *testing.T, h *handler.Handler, req *http.Request) (*graphql.Result, *httptest.ResponseRecorder) {
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	result := decodeResponse(t, resp)
	return result, resp
}

func TestContextPropagated(t *testing.T) {
	myNameQuery := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"name": &graphql.Field{
				Name: "name",
				Type: graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return p.Context.Value("name"), nil
				},
			},
		},
	})
	myNameSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: myNameQuery,
	})
	if err != nil {
		t.Fatal(err)
	}

	expected := &graphql.Result{
		Data: map[string]interface{}{
			"name": "context-data",
		},
	}
	queryString := `query={name}`
	req, _ := http.NewRequest("GET", fmt.Sprintf("/graphql?%v", queryString), nil)

	h := handler.New(&handler.Config{
		Schema: &myNameSchema,
		Pretty: true,
	})

	ctx := context.WithValue(context.Background(), "name", "context-data")
	resp := httptest.NewRecorder()
	h.ContextHandler(ctx, resp, req)
	result := decodeResponse(t, resp)
	if resp.Code != http.StatusOK {
		t.Fatalf("unexpected server response %v", resp.Code)
	}
	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("wrong result, graphql result diff: %v", testutil.Diff(expected, result))
	}
}

func TestHandler_BasicQuery_Pretty(t *testing.T) {
	expected := &graphql.Result{
		Data: map[string]interface{}{
			"hero": map[string]interface{}{
				"name": "R2-D2",
			},
		},
	}
	queryString := `query=query HeroNameQuery { hero { name } }&operationName=HeroNameQuery`
	req, _ := http.NewRequest("GET", fmt.Sprintf("/graphql?%v", queryString), nil)

	callbackCalled := false
	h := handler.New(&handler.Config{
		Schema: &testutil.StarWarsSchema,
		Pretty: true,
		ResultCallbackFn: func(ctx context.Context, params *graphql.Params, result *graphql.Result, responseBody []byte) {
			callbackCalled = true
			if params.OperationName != "HeroNameQuery" {
				t.Fatalf("OperationName passed to callback was not HeroNameQuery: %v", params.OperationName)
			}

			if result.HasErrors() {
				t.Fatalf("unexpected graphql result errors")
			}
		},
	})
	result, resp := executeTest(t, h, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("unexpected server response %v", resp.Code)
	}
	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("wrong result, graphql result diff: %v", testutil.Diff(expected, result))
	}
	if !callbackCalled {
		t.Fatalf("ResultCallbackFn was not called when it should have been")
	}
}

func TestHandler_BasicQuery_Ugly(t *testing.T) {
	expected := &graphql.Result{
		Data: map[string]interface{}{
			"hero": map[string]interface{}{
				"name": "R2-D2",
			},
		},
	}
	queryString := `query=query HeroNameQuery { hero { name } }`
	req, _ := http.NewRequest("GET", fmt.Sprintf("/graphql?%v", queryString), nil)

	h := handler.New(&handler.Config{
		Schema: &testutil.StarWarsSchema,
		Pretty: false,
	})
	result, resp := executeTest(t, h, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("unexpected server response %v", resp.Code)
	}
	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("wrong result, graphql result diff: %v", testutil.Diff(expected, result))
	}
}

func TestHandler_Params_NilParams(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			if str, ok := r.(string); ok {
				if str != "undefined GraphQL schema" {
					t.Fatalf("unexpected error, got %v", r)
				}
				// test passed
				return
			}
			t.Fatalf("unexpected error, got %v", r)

		}
		t.Fatalf("expected to panic, did not panic")
	}()
	_ = handler.New(nil)

}

func TestHandler_BasicQuery_WithRootObjFn(t *testing.T) {
	myNameQuery := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"name": &graphql.Field{
				Name: "name",
				Type: graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					rv := p.Info.RootValue.(map[string]interface{})
					return rv["rootValue"], nil
				},
			},
		},
	})
	myNameSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: myNameQuery,
	})
	if err != nil {
		t.Fatal(err)
	}

	expected := &graphql.Result{
		Data: map[string]interface{}{
			"name": "foo",
		},
	}
	queryString := `query={name}`
	req, _ := http.NewRequest("GET", fmt.Sprintf("/graphql?%v", queryString), nil)

	h := handler.New(&handler.Config{
		Schema: &myNameSchema,
		Pretty: true,
		RootObjectFn: func(ctx context.Context, r *http.Request) map[string]interface{} {
			return map[string]interface{}{"rootValue": "foo"}
		},
	})
	result, resp := executeTest(t, h, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("unexpected server response %v", resp.Code)
	}
	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("wrong result, graphql result diff: %v", testutil.Diff(expected, result))
	}
}

func TestHandler_RootObjectFn_CanReadBody(t *testing.T) {
	echoQuery := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"body": &graphql.Field{
				Name: "body",
				Type: graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					rv := p.Info.RootValue.(map[string]interface{})
					return rv["body"], nil
				},
			},
		},
	})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: echoQuery,
	})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name        string
		contentType string
		body        string
	}{
		{
			name:        "application/json",
			contentType: handler.ContentTypeJSON,
			body:        `{"query":"{ body }"}`,
		},
		{
			name:        "application/graphql",
			contentType: handler.ContentTypeGraphQL,
			body:        `{ body }`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest("POST", "/graphql", strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", tc.contentType)

			h := handler.New(&handler.Config{
				Schema:             &schema,
				Pretty:             true,
				RestoreRequestBody: true,
				RootObjectFn: func(ctx context.Context, r *http.Request) map[string]interface{} {
					b, err := io.ReadAll(r.Body)
					if err != nil {
						t.Errorf("RootObjectFn ReadAll: %v", err)
						return nil
					}
					if got := string(b); got != tc.body {
						t.Errorf("RootObjectFn body = %q, want %q", got, tc.body)
					}
					return map[string]interface{}{"body": string(b)}
				},
			})

			expected := &graphql.Result{
				Data: map[string]interface{}{
					"body": tc.body,
				},
			}
			result, resp := executeTest(t, h, req)
			if resp.Code != http.StatusOK {
				t.Fatalf("unexpected server response %v", resp.Code)
			}
			if !reflect.DeepEqual(result, expected) {
				t.Fatalf("wrong result, graphql result diff: %v", testutil.Diff(expected, result))
			}
		})
	}
}

type customError struct {
	message string
}

func (e customError) Error() string {
	return fmt.Sprintf("%s", e.message)
}

func TestHandler_BasicQuery_WithFormatErrorFn(t *testing.T) {
	resolverError := customError{message: "resolver error"}
	myNameQuery := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"name": &graphql.Field{
				Name: "name",
				Type: graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return nil, resolverError
				},
			},
		},
	})
	myNameSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: myNameQuery,
	})
	if err != nil {
		t.Fatal(err)
	}

	customFormattedError := gqlerrors.FormattedError{
		Message: resolverError.Error(),
		Locations: []location.SourceLocation{
			location.SourceLocation{
				Line:   1,
				Column: 2,
			},
		},
		Path: []interface{}{"name"},
	}

	expected := &graphql.Result{
		Data: map[string]interface{}{
			"name": nil,
		},
		Errors: []gqlerrors.FormattedError{customFormattedError},
	}

	queryString := `query={name}`
	req, _ := http.NewRequest("GET", fmt.Sprintf("/graphql?%v", queryString), nil)

	formatErrorFnCalled := false
	h := handler.New(&handler.Config{
		Schema: &myNameSchema,
		Pretty: true,
		FormatErrorFn: func(err error) gqlerrors.FormattedError {
			formatErrorFnCalled = true
			var formatted gqlerrors.FormattedError
			switch err := err.(type) {
			case *gqlerrors.Error:
				formatted = gqlerrors.FormatError(err)
			default:
				t.Fatalf("unexpected error type: %v", reflect.TypeOf(err))
			}
			return formatted
		},
	})
	result, resp := executeTest(t, h, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("unexpected server response %v", resp.Code)
	}
	if !formatErrorFnCalled {
		t.Fatalf("FormatErrorFn was not called when it should have been")
	}
	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("wrong result, graphql result diff: %v", testutil.Diff(expected, result))
	}
}

func TestPlaygroundWithDefaultConfig(t *testing.T) {
	query := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"ping": &graphql.Field{
				Name: "ping",
				Type: graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return "OK", nil
				},
			},
		},
	})

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: query,
	})
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest("GET", "/graphql", nil)
	req.Header.Set("Accept", "text/html")
	if err != nil {
		t.Fatal(err)
	}

	h := handler.New(&handler.Config{
		Schema:     &schema,
		Playground: true,
	})

	resp := httptest.NewRecorder()
	h.ContextHandler(context.Background(), resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("unexpected server response %v", resp.Code)
	}

	expectedBodyContains := []string{
		"GraphQL Playground",
		`endpoint: "/graphql"`,
		`subscriptionEndpoint: "ws:///subscriptions"`,
	}
	respBody := resp.Body.String()

	for _, e := range expectedBodyContains {
		if !strings.Contains(respBody, e) {
			t.Fatalf("wrong body, expected %s to contain %s", respBody, e)
		}
	}
}

func TestPlaygroundWithCustomConfig(t *testing.T) {
	query := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"ping": &graphql.Field{
				Name: "ping",
				Type: graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return "OK", nil
				},
			},
		},
	})

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: query,
	})
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest("GET", "/custom-path/graphql", nil)
	req.Header.Set("Accept", "text/html")
	if err != nil {
		t.Fatal(err)
	}

	h := handler.New(&handler.Config{
		Schema:     &schema,
		Playground: true,
		PlaygroundConfig: &handler.PlaygroundConfig{
			Endpoint:             "/custom-path/graphql",
			SubscriptionEndpoint: "/custom-path/ws",
		},
	})

	resp := httptest.NewRecorder()
	h.ContextHandler(context.Background(), resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("unexpected server response %v", resp.Code)
	}

	expectedBodyContains := []string{
		"GraphQL Playground",
		`endpoint: "/custom-path/graphql"`,
		`subscriptionEndpoint: "/custom-path/ws"`,
	}
	respBody := resp.Body.String()

	for _, e := range expectedBodyContains {
		if !strings.Contains(respBody, e) {
			t.Fatalf("wrong body, expected %s to contain %s", respBody, e)
		}
	}
}

func TestNewRequestOptions_BodyIsConsumedByDefault(t *testing.T) {
	for _, tc := range []struct{ contentType, body string }{
		{handler.ContentTypeJSON, `{"query":"{ a }"}`},
		{handler.ContentTypeGraphQL, `{ a }`},
	} {
		req := httptest.NewRequest("POST", "/graphql", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.contentType)
		if got := handler.NewRequestOptions(req).Query; got == "" {
			t.Fatalf("%s: query not parsed", tc.contentType)
		}
		rest, _ := io.ReadAll(req.Body)
		if len(rest) != 0 {
			t.Fatalf("%s: body left %q, want it consumed as before", tc.contentType, rest)
		}
		if again := handler.NewRequestOptions(req).Query; again != "" {
			t.Fatalf("%s: second call returned %q, want empty options", tc.contentType, again)
		}
	}
}

type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error {
	c.closed = true
	return nil
}

func restoreSchema(t *testing.T) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{
			Name: "Query",
			Fields: graphql.Fields{"a": &graphql.Field{
				Type:    graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) { return "x", nil },
			}},
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// A repeated query served through the handler is validated and planned
// once, with the result an uncached request gives.
func TestHandler_PlanCache(t *testing.T) {
	cache := graphql.NewPlanCache(graphql.PlanCacheOptions{})
	cached := handler.New(&handler.Config{Schema: &testutil.StarWarsSchema, PlanCache: cache})
	uncached := handler.New(&handler.Config{Schema: &testutil.StarWarsSchema})
	request := func() *http.Request {
		req, _ := http.NewRequest("GET", "/graphql?query={hero{name}}", nil)
		return req
	}
	want, _ := executeTest(t, uncached, request())
	if len(want.Errors) != 0 {
		t.Fatalf("the query failed: %v", want.Errors)
	}
	for i := range 3 {
		if got, _ := executeTest(t, cached, request()); !reflect.DeepEqual(got, want) {
			t.Fatalf("request %d: %v", i, testutil.Diff(want, got))
		}
	}
	if hits, misses := cache.HitsMisses(); hits != 2 || misses != 1 {
		t.Errorf("hits = %d, misses = %d, want 2 and 1", hits, misses)
	}

	// A mutation the handler rejects never reaches the cache.
	req, _ := http.NewRequest("GET", "/graphql?query=mutation{x}", nil)
	resp := httptest.NewRecorder()
	cached.ServeHTTP(resp, req)
	if resp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", resp.Code)
	}
	if hits, misses := cache.HitsMisses(); hits != 2 || misses != 1 {
		t.Errorf("after the rejected mutation: hits = %d, misses = %d", hits, misses)
	}
}

// memoryStore is a graphql.ResponseStore that never expires its entries.
type memoryStore struct{ entries sync.Map }

func (s *memoryStore) Get(_ context.Context, key string) ([]byte, bool, error) {
	value, found := s.entries.Load(key)
	if !found {
		return nil, false, nil
	}
	return bytes.Clone(value.([]byte)), true, nil
}

func (s *memoryStore) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	s.entries.Store(key, value)
	return nil
}

// A repeated query is served from the response cache with the body of an
// executed one, and is executed each time by default or with a root object.
func TestHandler_ResponseCache(t *testing.T) {
	root := func(context.Context, *http.Request) map[string]interface{} {
		return map[string]interface{}{"user": "ged"}
	}
	for _, tc := range []struct {
		name      string
		cached    bool
		allowRoot bool
		rootFn    handler.RootObjectFn
		pretty    bool
		wantCalls int
	}{
		{name: "no cache", wantCalls: 3},
		{name: "cache", cached: true, wantCalls: 1},
		{name: "cache, pretty", cached: true, pretty: true, wantCalls: 1},
		{name: "cache, root object", cached: true, rootFn: root, wantCalls: 3},
		{name: "cache, root object allowed", cached: true, rootFn: root, allowRoot: true, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{
					"countries": &graphql.Field{
						Type:      graphql.NewList(graphql.String),
						CacheHint: &graphql.CacheHint{MaxAge: time.Hour, Scope: graphql.CacheShared},
						Resolve: func(graphql.ResolveParams) (interface{}, error) {
							calls++
							return []string{"BR", "PT"}, nil
						},
					},
				}}),
			})
			if err != nil {
				t.Fatal(err)
			}
			config := &handler.Config{Schema: &schema, Pretty: tc.pretty, GraphiQL: true, RootObjectFn: tc.rootFn}
			if tc.cached {
				config.ResponseCache, err = graphql.NewResponseCache(graphql.ResponseCacheConfig{Store: &memoryStore{}, AllowRoot: tc.allowRoot})
				if err != nil {
					t.Fatal(err)
				}
			}
			var results []*graphql.Result
			config.ResultCallbackFn = func(_ context.Context, _ *graphql.Params, result *graphql.Result, _ []byte) {
				results = append(results, result)
			}
			h := handler.New(config)
			serve := func(accept string) string {
				req := httptest.NewRequest(http.MethodGet, "/graphql?query={countries}", nil)
				req.Header.Set("Accept", accept)
				resp := httptest.NewRecorder()
				h.ServeHTTP(resp, req)
				return resp.Body.String()
			}

			executed := serve("application/json")
			if repeated := serve("application/json"); repeated != executed || !strings.Contains(repeated, "BR") {
				t.Errorf("repeated request: body %s, want %s", repeated, executed)
			}
			if page := serve("text/html"); !strings.Contains(page, "BR") {
				t.Error("the GraphiQL page does not show the result")
			}
			if calls != tc.wantCalls {
				t.Errorf("the resolver ran %d times, want %d", calls, tc.wantCalls)
			}
			if len(results) != 2 || results[0].FromCache() || results[1].FromCache() != (tc.wantCalls == 1) {
				t.Errorf("results passed to ResultCallbackFn: %v", results)
			}
		})
	}
}

// OmitEmptyLocations applies to every response the handler writes, and an
// error with a location keeps it.
func TestHandler_OmitEmptyLocations(t *testing.T) {
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{
			"fail": &graphql.Field{Type: graphql.String, Resolve: func(graphql.ResolveParams) (interface{}, error) {
				return nil, errors.New("failed")
			}},
		}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	message := func(err error) gqlerrors.FormattedError {
		return gqlerrors.FormattedError{Message: err.Error()}
	}
	for _, tc := range []struct {
		name, query, accept string
		formatErrorFn       func(error) gqlerrors.FormattedError
		wantStatus          int
		wantMessage         string
		wantDefault         string
		wantOmitted         bool
	}{
		{name: "no query", wantStatus: http.StatusOK, wantMessage: "Must provide an operation.", wantDefault: `"locations":[]`, wantOmitted: true},
		{name: "rejected mutation", query: "mutation{x}", wantStatus: http.StatusMethodNotAllowed, wantMessage: "Mutations must be sent with POST.", wantDefault: `"locations":[]`, wantOmitted: true},
		{name: "formatted error", query: "{fail}", formatErrorFn: message, wantStatus: http.StatusOK, wantMessage: "failed", wantDefault: `"locations":null`, wantOmitted: true},
		{name: "GraphiQL page", query: "{fail}", accept: "text/html", formatErrorFn: message, wantStatus: http.StatusOK, wantMessage: "failed", wantDefault: `locations`, wantOmitted: true},
		{name: "error with a location", query: "{fail}", wantStatus: http.StatusOK, wantMessage: "failed", wantDefault: `"locations":[{"line":1,"column":2}]`},
	} {
		for _, pretty := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/pretty=%t", tc.name, pretty), func(t *testing.T) {
				serve := func(omit bool) string {
					h := handler.New(&handler.Config{Schema: &schema, Pretty: pretty, GraphiQL: true, FormatErrorFn: tc.formatErrorFn, OmitEmptyLocations: omit})
					req := httptest.NewRequest(http.MethodGet, "/graphql?query="+tc.query, nil)
					req.Header.Set("Accept", tc.accept)
					resp := httptest.NewRecorder()
					h.ServeHTTP(resp, req)
					if resp.Code != tc.wantStatus {
						t.Fatalf("status = %d, want %d", resp.Code, tc.wantStatus)
					}
					if tc.accept != "" {
						return resp.Body.String()
					}
					var compact bytes.Buffer
					if err := json.Compact(&compact, resp.Body.Bytes()); err != nil {
						t.Fatal(err)
					}
					return compact.String()
				}
				if body := serve(false); !strings.Contains(body, tc.wantDefault) {
					t.Errorf("default: %s, want it to contain %s", body, tc.wantDefault)
				}
				body := serve(true)
				if !strings.Contains(body, tc.wantMessage) {
					t.Errorf("OmitEmptyLocations: %s, want the error %q", body, tc.wantMessage)
				}
				if tc.wantOmitted && strings.Contains(body, "locations") {
					t.Errorf("OmitEmptyLocations: %s, want no locations", body)
				}
				if !tc.wantOmitted && !strings.Contains(body, tc.wantDefault) {
					t.Errorf("OmitEmptyLocations: %s, want it to contain %s", body, tc.wantDefault)
				}
			})
		}
	}
}

func TestHandler_RestoreRequestBody_KeepsOriginalCloser(t *testing.T) {
	for _, tc := range []struct{ contentType, body string }{
		{handler.ContentTypeJSON, `{"query":"{ a }"}`},
		{handler.ContentTypeGraphQL, `{ a }`},
	} {
		t.Run(tc.contentType, func(t *testing.T) {
			schema := restoreSchema(t)
			orig := &closeTracker{Reader: strings.NewReader(tc.body)}
			req := httptest.NewRequest("POST", "/graphql", nil)
			req.Body = orig
			req.Header.Set("Content-Type", tc.contentType)

			h := handler.New(&handler.Config{
				Schema:             &schema,
				RestoreRequestBody: true,
				RootObjectFn: func(ctx context.Context, r *http.Request) map[string]interface{} {
					r.Body.Close()
					return nil
				},
			})
			executeTest(t, h, req)
			if !orig.closed {
				t.Fatal("closing the restored body did not close the original body")
			}
		})
	}
}

func TestHandler_RestoreRequestBody_ReplaysReadError(t *testing.T) {
	const limit = 16
	for _, tc := range []struct{ contentType, prefix string }{
		{handler.ContentTypeJSON, `{"query":"{ a }","pad":"`},
		{handler.ContentTypeGraphQL, `{ a } #`},
	} {
		for _, over := range []bool{false, true} {
			name := tc.contentType + "/within_limit"
			body := tc.prefix
			if over {
				name = tc.contentType + "/over_limit"
				body += strings.Repeat("x", 2*limit)
			}
			t.Run(name, func(t *testing.T) {
				schema := restoreSchema(t)
				max := limit
				if !over {
					max = len(body)
				}
				req := httptest.NewRequest("POST", "/graphql", strings.NewReader(body))
				req.Header.Set("Content-Type", tc.contentType)
				req.Body = http.MaxBytesReader(httptest.NewRecorder(), req.Body, int64(max))

				var got []byte
				var readErr error
				h := handler.New(&handler.Config{
					Schema:             &schema,
					RestoreRequestBody: true,
					RootObjectFn: func(ctx context.Context, r *http.Request) map[string]interface{} {
						got, readErr = io.ReadAll(r.Body)
						return nil
					},
				})
				executeTest(t, h, req)

				if !over {
					if readErr != nil || string(got) != body {
						t.Fatalf("complete upload: body %q, err %v; want %q, nil", got, readErr, body)
					}
					return
				}
				var maxErr *http.MaxBytesError
				if !errors.As(readErr, &maxErr) {
					t.Fatalf("read error = %v, want *http.MaxBytesError", readErr)
				}
				if !strings.HasPrefix(body, string(got)) {
					t.Fatalf("replayed bytes %q are not a prefix of the upload", got)
				}
			})
		}
	}
}
