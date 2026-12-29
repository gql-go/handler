package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/gql-go/graphql"

	"context"

	"github.com/gql-go/graphql/gqlerrors"
	"github.com/gql-go/graphql/language/ast"
	"github.com/gql-go/graphql/language/parser"
)

const (
	ContentTypeJSON           = "application/json"
	ContentTypeGraphQL        = "application/graphql"
	ContentTypeFormURLEncoded = "application/x-www-form-urlencoded"
)

// ResultCallbackFn is called after a JSON response is written, with the
// request's params, the result and the encoded body passed to Write. It is
// not called when GraphiQL or Playground is served instead. For a mutation
// rejected because of the request's method or content type, nothing is
// executed and params.RootObject is nil, since RootObjectFn does not run.
type ResultCallbackFn func(ctx context.Context, params *graphql.Params, result *graphql.Result, responseBody []byte)

type Handler struct {
	Schema           *graphql.Schema
	pretty           bool
	graphiql         bool
	graphiqlConfig   *GraphiQLConfig
	graphiqlTemplate *template.Template
	playground       bool
	playgroundConfig *PlaygroundConfig
	rootObjectFn     RootObjectFn
	resultCallbackFn ResultCallbackFn
	formatErrorFn    func(err error) gqlerrors.FormattedError

	restoreRequestBody bool
	planCache          *graphql.PlanCache
	responseCache      *graphql.ResponseCache
	omitEmptyLocations bool
}

type RequestOptions struct {
	Query         string                 `json:"query" url:"query" schema:"query"`
	Variables     map[string]interface{} `json:"variables" url:"variables" schema:"variables"`
	OperationName string                 `json:"operationName" url:"operationName" schema:"operationName"`
}

// a workaround for getting`variables` as a JSON string
type requestOptionsCompatibility struct {
	Query         string `json:"query" url:"query" schema:"query"`
	Variables     string `json:"variables" url:"variables" schema:"variables"`
	OperationName string `json:"operationName" url:"operationName" schema:"operationName"`
}

func getFromForm(values url.Values) *RequestOptions {
	query := values.Get("query")
	if query != "" {
		// get variables map
		variables := make(map[string]interface{}, len(values))
		variablesStr := values.Get("variables")
		json.Unmarshal([]byte(variablesStr), &variables)

		return &RequestOptions{
			Query:         query,
			Variables:     variables,
			OperationName: values.Get("operationName"),
		}
	}

	return nil
}

// RequestOptions Parses a http.Request into GraphQL request options struct
func NewRequestOptions(r *http.Request) *RequestOptions {
	return newRequestOptions(r, false)
}

// newRequestOptions parses r. With restoreBody set, r.Body is replaced by a
// reader over the bytes that were consumed, so later readers see the full body.
// This covers JSON and application/graphql bodies only: a form-urlencoded body
// is consumed by ParseForm as before.
func newRequestOptions(r *http.Request, restoreBody bool) *RequestOptions {
	if reqOpt := getFromForm(r.URL.Query()); reqOpt != nil {
		return reqOpt
	}

	if r.Method != http.MethodPost {
		return &RequestOptions{}
	}

	if r.Body == nil {
		return &RequestOptions{}
	}

	// TODO: improve Content-Type handling
	contentTypeStr := r.Header.Get("Content-Type")
	contentTypeTokens := strings.Split(contentTypeStr, ";")
	contentType := contentTypeTokens[0]

	switch contentType {
	case ContentTypeGraphQL:
		body, err := io.ReadAll(r.Body)
		if restoreBody {
			r.Body = replayBody(body, err, r.Body)
		}
		if err != nil {
			return &RequestOptions{}
		}
		return &RequestOptions{
			Query: string(body),
		}
	case ContentTypeFormURLEncoded:
		if err := r.ParseForm(); err != nil {
			return &RequestOptions{}
		}

		if reqOpt := getFromForm(r.PostForm); reqOpt != nil {
			return reqOpt
		}

		return &RequestOptions{}

	case ContentTypeJSON:
		fallthrough
	default:
		var opts RequestOptions
		body, err := io.ReadAll(r.Body)
		if restoreBody {
			r.Body = replayBody(body, err, r.Body)
		}
		if err != nil {
			return &opts
		}
		err = json.Unmarshal(body, &opts)
		if err != nil {
			// Probably `variables` was sent as a string instead of an object.
			// So, we try to be polite and try to parse that as a JSON string
			var optsCompatible requestOptionsCompatibility
			json.Unmarshal(body, &optsCompatible)
			json.Unmarshal([]byte(optsCompatible.Variables), &opts.Variables)
		}
		return &opts
	}
}

// replayBody returns a body that yields the bytes read so far, then the error
// that stopped the read (for example *http.MaxBytesError), or io.EOF if there
// was none. Closing it closes the original body.
func replayBody(body []byte, readErr error, orig io.Closer) io.ReadCloser {
	var rest io.Reader = bytes.NewReader(nil)
	if readErr != nil {
		rest = errReader{readErr}
	}
	return readCloser{io.MultiReader(bytes.NewReader(body), rest), orig}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

type readCloser struct {
	io.Reader
	io.Closer
}

// ContextHandler provides an entrypoint into executing graphQL queries with a
// user-provided context.
func (h *Handler) ContextHandler(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	// get query
	opts := newRequestOptions(r, h.restoreRequestBody)

	// execute graphql query
	params := graphql.Params{
		Schema:         *h.Schema,
		RequestString:  opts.Query,
		VariableValues: opts.Variables,
		OperationName:  opts.OperationName,
		Context:        ctx,
		PlanCache:      h.planCache,
		ResponseCache:  h.responseCache,
	}
	if !acceptsMutations(r) && selectsMutation(opts) {
		h.rejectMutation(ctx, w, r, &params)
		return
	}
	if h.rootObjectFn != nil {
		params.RootObject = h.rootObjectFn(ctx, r)
	}

	result := graphql.Do(params)

	if formatErrorFn := h.formatErrorFn; formatErrorFn != nil && len(result.Errors) > 0 {
		formatted := make([]gqlerrors.FormattedError, len(result.Errors))
		for i, formattedError := range result.Errors {
			formatted[i] = formatErrorFn(formattedError.OriginalError())
		}
		result.Errors = formatted
	}

	if h.graphiql {
		acceptHeader := r.Header.Get("Accept")
		_, raw := r.URL.Query()["raw"]
		if !raw && !strings.Contains(acceptHeader, "application/json") && strings.Contains(acceptHeader, "text/html") {
			endpoint := ""
			if h.graphiqlConfig != nil {
				endpoint = h.graphiqlConfig.Endpoint
			}
			page := r
			if ctx != nil {
				page = r.WithContext(ctx)
			}
			renderGraphiQL(w, page, h.graphiqlTemplate, params, h.encodable(result), endpoint)
			return
		}
	}

	if h.playground {
		acceptHeader := r.Header.Get("Accept")
		_, raw := r.URL.Query()["raw"]
		if !raw && !strings.Contains(acceptHeader, "application/json") && strings.Contains(acceptHeader, "text/html") {

			endpoint := r.URL.Path
			subscriptionEndpoint := fmt.Sprintf("ws://%v/subscriptions", r.Host)
			if h.playgroundConfig != nil {
				endpoint = h.playgroundConfig.Endpoint
				subscriptionEndpoint = h.playgroundConfig.SubscriptionEndpoint
			}

			renderPlayground(w, r, endpoint, subscriptionEndpoint)
			return
		}
	}

	// use proper JSON Header
	w.Header().Add("Content-Type", "application/json; charset=utf-8")

	var buff []byte
	if h.pretty {
		w.WriteHeader(http.StatusOK)
		buff, _ = json.MarshalIndent(h.encodable(result), "", "\t")

		w.Write(buff)
	} else {
		w.WriteHeader(http.StatusOK)
		buff, _ = json.Marshal(h.encodable(result))

		w.Write(buff)
	}

	if h.resultCallbackFn != nil {
		h.resultCallbackFn(ctx, &params, result, buff)
	}
}

// encodable returns the value to encode as JSON for result.
func (h *Handler) encodable(result *graphql.Result) interface{} {
	if h.omitEmptyLocations {
		return graphql.ResultJSON(result)
	}
	return result
}

// acceptsMutations reports whether r may run a mutation: a POST whose
// content type a browser only sends to another site after a CORS preflight.
// GET requests and form or plain text bodies can come from any site, so a
// mutation in them could run with a signed-in user's cookies.
func acceptsMutations(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return false
	}
	return mediaType == ContentTypeJSON || mediaType == ContentTypeGraphQL
}

// selectsMutation reports whether opts selects a mutation operation. A
// document that does not parse, or does not select one operation, is left to
// graphql.Do, which reports the error without executing anything.
func selectsMutation(opts *RequestOptions) bool {
	// A mutation needs the keyword, so most queries skip the parse.
	if !strings.Contains(opts.Query, "mutation") {
		return false
	}
	doc, err := parser.Parse(parser.ParseParams{Source: opts.Query})
	if err != nil {
		return false
	}
	var selected *ast.OperationDefinition
	for _, def := range doc.Definitions {
		op, ok := def.(*ast.OperationDefinition)
		if !ok {
			continue
		}
		if opts.OperationName == "" {
			if selected != nil {
				return false
			}
			selected = op
		} else if op.Name != nil && op.Name.Value == opts.OperationName {
			selected = op
		}
	}
	return selected != nil && selected.Operation == ast.OperationTypeMutation
}

// rejectMutation answers a mutation that r may not run, without executing
// it: 405 for methods other than POST, as the GraphQL over HTTP
// specification requires, and 415 for POST bodies of another content type.
// The error goes through FormatErrorFn and the response through
// ResultCallbackFn, as for executed requests.
func (h *Handler) rejectMutation(ctx context.Context, w http.ResponseWriter, r *http.Request, params *graphql.Params) {
	status := http.StatusUnsupportedMediaType
	message := "Mutations must be sent as " + ContentTypeJSON + " or " + ContentTypeGraphQL + "."
	if r.Method != http.MethodPost {
		status = http.StatusMethodNotAllowed
		message = "Mutations must be sent with POST."
		w.Header().Set("Allow", http.MethodPost)
	}
	// A *gqlerrors.Error, like the request errors graphql.Do reports, so
	// that FormatErrorFn receives the same type.
	err := gqlerrors.NewError(message, nil, "", nil, nil, nil)
	formatted := gqlerrors.FormatError(err)
	if h.formatErrorFn != nil {
		formatted = h.formatErrorFn(err)
	}
	result := &graphql.Result{Errors: []gqlerrors.FormattedError{formatted}}
	var buff []byte
	if h.pretty {
		buff, _ = json.MarshalIndent(h.encodable(result), "", "\t")
	} else {
		buff, _ = json.Marshal(h.encodable(result))
	}
	w.Header().Add("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buff)
	if h.resultCallbackFn != nil {
		h.resultCallbackFn(ctx, params, result, buff)
	}
}

// ServeHTTP provides an entrypoint into executing graphQL queries.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.ContextHandler(r.Context(), w, r)
}

// RootObjectFn allows a user to generate a RootObject per request
type RootObjectFn func(ctx context.Context, r *http.Request) map[string]interface{}

type PlaygroundConfig struct {
	Endpoint             string
	SubscriptionEndpoint string
}

// GraphiQLConfig configures the rendered GraphiQL page.
type GraphiQLConfig struct {
	// Endpoint is the URL GraphiQL posts operations to. Empty uses the page URL.
	Endpoint string

	// Version is the version of GraphiQL to serve, such as "6.1.1": one that has
	// a file in the graphiql directory of this module. "0.11.11" is a legacy page
	// for applications that cannot move from the only one before v0.6.0. Empty,
	// the default, is the newest of them, so it may change in a later release.
	// New panics on any other.
	//
	// The pages load their scripts from a CDN, cdn.jsdelivr.net for 0.11.11 and
	// esm.sh for the others, and trust it. For those of esm.sh, the integrity
	// hashes cover only the modules that the page itself names.
	Version string

	// Template replaces the page, whatever Version says, so that an application
	// can serve a page of its own. It is executed with a GraphiQLPage for each
	// request, and an error in it is answered with a 500 that does not show
	// it. Nil, the default, serves the page of Version.
	Template *template.Template
}

// GraphiQLPage is the data that GraphiQLConfig.Template is executed with.
type GraphiQLPage struct {
	// Endpoint is GraphiQLConfig.Endpoint. Empty means the page URL.
	Endpoint string

	// Query, Variables and OperationName are the operation in the request.
	// Variables is a JSON object, or empty when the request has no parameters.
	Query         string
	Variables     string
	OperationName string

	// Result is the response to the operation as JSON, or empty when the
	// request has no query.
	Result string

	// Request is the request for the page, with the context given to
	// ContextHandler, for example to read the nonce of a content security
	// policy that a middleware put there.
	Request *http.Request
}

type Config struct {
	Schema           *graphql.Schema
	Pretty           bool
	GraphiQL         bool
	GraphiQLConfig   *GraphiQLConfig
	Playground       bool
	PlaygroundConfig *PlaygroundConfig
	RootObjectFn     RootObjectFn
	ResultCallbackFn ResultCallbackFn
	FormatErrorFn    func(err error) gqlerrors.FormattedError

	// RestoreRequestBody leaves r.Body readable from the start after the
	// handler has parsed a JSON or application/graphql request, so RootObjectFn
	// and the code around the handler can read the body. A form-urlencoded body
	// is still consumed by ParseForm; read its fields with r.FormValue or
	// r.PostForm. The default keeps the body consumed.
	RestoreRequestBody bool

	// PlanCache is the graphql.Params.PlanCache of each request, so that a
	// repeated query skips validation and planning. Nil, the default, plans
	// every request. The cache may be shared with other handlers and with
	// code that calls graphql.Do.
	PlanCache *graphql.PlanCache

	// ResponseCache is the graphql.Params.ResponseCache of each request. Nil,
	// the default, executes every request. A result served from the cache runs
	// no resolver, nor the authorization inside it, so the cache's scopes must
	// tell apart the callers that may see different data. While RootObjectFn
	// returns a non-empty root, nothing is cached unless
	// ResponseCacheConfig.AllowRoot is set. ResultCallbackFn gets the Data of a
	// cached result as a json.RawMessage unless ResponseCacheConfig.DecodeHits
	// is set.
	ResponseCache *graphql.ResponseCache

	// OmitEmptyLocations leaves the "locations" key out of the errors that
	// have no location, as in the GraphQL specification, in every response
	// and in the GraphiQL page. The default writes an empty list or null.
	OmitEmptyLocations bool
}

func NewConfig() *Config {
	return &Config{
		Schema:           nil,
		Pretty:           true,
		GraphiQL:         true,
		GraphiQLConfig:   nil,
		Playground:       false,
		PlaygroundConfig: nil,
	}
}

func New(p *Config) *Handler {
	if p == nil {
		p = NewConfig()
	}

	if p.Schema == nil {
		panic("undefined GraphQL schema")
	}

	var page *template.Template
	if p.GraphiQL {
		page = graphiqlTemplate(p.GraphiQLConfig)
	}

	return &Handler{
		Schema:           p.Schema,
		pretty:           p.Pretty,
		graphiql:         p.GraphiQL,
		graphiqlConfig:   p.GraphiQLConfig,
		graphiqlTemplate: page,
		playground:       p.Playground,
		playgroundConfig: p.PlaygroundConfig,
		rootObjectFn:     p.RootObjectFn,
		resultCallbackFn: p.ResultCallbackFn,
		formatErrorFn:    p.FormatErrorFn,

		restoreRequestBody: p.RestoreRequestBody,
		planCache:          p.PlanCache,
		responseCache:      p.ResponseCache,
		omitEmptyLocations: p.OmitEmptyLocations,
	}
}
