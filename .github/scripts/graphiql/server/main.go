// Command server serves the GraphiQL page of the handler for page.test.mjs. It
// prints the address it listens on, and keeps the requests it answered, which
// /requests returns and forgets.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gql-go/graphql"
	"github.com/gql-go/handler"
)

// policy is the content security policy that the guide "Serving over HTTP" of
// gql-go/graphql documents for the page, with nothing else allowed.
const policy = "default-src 'none'; script-src 'unsafe-inline' https://esm.sh; " +
	"style-src 'unsafe-inline' https://esm.sh; font-src data:; img-src data:; " +
	"worker-src blob: https://esm.sh; connect-src 'self'"

type request struct {
	Path      string `json:"path"`
	Query     string `json:"query"`
	Operation string `json:"operation"`
}

func main() {
	var (
		mu       sync.Mutex
		requests []request
	)
	header := &graphql.Field{
		Type: graphql.String,
		Args: graphql.FieldConfigArgument{"name": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)}},
		Resolve: func(p graphql.ResolveParams) (interface{}, error) {
			headers := p.Info.RootValue.(map[string]interface{})["headers"].(http.Header)
			return "got:" + headers.Get(p.Args["name"].(string)), nil
		},
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{"header": header}}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: graphql.Fields{"header": header}}),
	})
	if err != nil {
		log.Fatal(err)
	}
	serve := func(config *handler.GraphiQLConfig) http.Handler {
		return handler.New(&handler.Config{
			Schema:         &schema,
			GraphiQL:       true,
			GraphiQLConfig: config,
			RootObjectFn: func(_ context.Context, r *http.Request) map[string]interface{} {
				return map[string]interface{}{"headers": r.Header}
			},
			ResultCallbackFn: func(_ context.Context, params *graphql.Params, _ *graphql.Result, _ []byte) {
				// Nil for a mutation that the handler rejected.
				r, _ := params.RootObject["headers"].(http.Header)
				mu.Lock()
				defer mu.Unlock()
				requests = append(requests, request{Path: r.Get("X-Path"), Query: params.RequestString, Operation: params.OperationName})
			},
		})
	}

	// Version chooses the page; empty is the default one.
	version := os.Getenv("GRAPHIQL_VERSION")
	page := serve(&handler.GraphiQLConfig{Version: version})
	separate := serve(&handler.GraphiQLConfig{Version: version, Endpoint: "/graphql"})

	// Not a ServeMux, which redirects a path that starts with //.
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Path", r.URL.Path)
		switch {
		case r.URL.Path == "/requests":
			mu.Lock()
			defer mu.Unlock()
			_ = json.NewEncoder(w).Encode(requests)
			requests = nil
		case r.URL.Path == "/blank":
			w.Header().Set("Content-Type", "text/html")
		case r.URL.Path == "/favicon.ico":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/ide":
			separate.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/csp"):
			w.Header().Set("Content-Security-Policy", policy)
			page.ServeHTTP(w, r)
		default:
			page.ServeHTTP(w, r)
		}
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("http://%s\n", listener.Addr())
	log.Fatal(http.Serve(listener, root))
}
