// Package handler serves a schema built with github.com/gql-go/graphql over
// HTTP. It is the community-maintained continuation of
// github.com/graphql-go/handler.
//
// [New] returns an [http.Handler] that reads the query, variables and operation
// name from GET and POST requests, executes the operation and writes the result
// as JSON. It can also serve the GraphiQL and Playground interfaces to browsers.
//
// The guide is at https://gql-go.github.io/graphql/docs/http/serving-over-http/.
package handler
