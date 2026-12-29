# handler

[![CI](https://github.com/gql-go/handler/actions/workflows/ci.yml/badge.svg)](https://github.com/gql-go/handler/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/gql-go/handler?sort=semver)](https://github.com/gql-go/handler/releases/latest)
[![Coverage](https://codecov.io/gh/gql-go/handler/graph/badge.svg)](https://codecov.io/gh/gql-go/handler)
[![Go Reference](https://pkg.go.dev/badge/github.com/gql-go/handler.svg)](https://pkg.go.dev/github.com/gql-go/handler)

A Go `http.Handler` for [`gql-go/graphql`](https://github.com/gql-go/graphql).

This is a community-maintained continuation of
[`graphql-go/handler`](https://github.com/graphql-go/handler), created by
[Hafiz Ismail](https://github.com/sogko) and maintained by
[Chris Ramón](https://github.com/chris-ramon). It moves together with
`gql-go/graphql`; see that repository for the motivation, the commitments and the
roadmap. Its transport items (GraphQL over HTTP, WebSocket and server-sent
events, persisted queries) will land here.

## Getting started

```bash
go get github.com/gql-go/handler
```

```go
package main

import (
	"net/http"

	"github.com/gql-go/graphql"
	"github.com/gql-go/handler"
)

func main() {
	schema, _ := graphql.NewSchema(graphql.SchemaConfig{ /* ... */ })

	h := handler.New(&handler.Config{
		Schema:   &schema,
		Pretty:   true,
		GraphiQL: true,
	})

	http.Handle("/graphql", h)
	http.ListenAndServe(":8080", nil)
}
```

This serves the newest GraphiQL in [`graphiql`](graphiql). `GraphiQLConfig` changes
the page: `Version` chooses another one there, such as `"0.11.11"`, the legacy one
of the releases before `v0.6.0`, and `Template` serves a page of your own.

To serve GraphQL Playground instead of GraphiQL, set `GraphiQL: false` and
`Playground: true`.

### Migrating from `graphql-go/handler`

The API is unchanged. Replace both import prefixes:

```
github.com/graphql-go/handler  ->  github.com/gql-go/handler
github.com/graphql-go/graphql  ->  github.com/gql-go/graphql
```

### Go version

The handler requires Go 1.27 or newer, like
[`gql-go/graphql`](https://github.com/gql-go/graphql#go-version), which explains
the decision. If you cannot upgrade Go yet, stay on `v0.3.x`: it builds with Go
1.21 and receives security fixes until Go 1.27 reaches end of support, expected
in August 2027.

## Request parameters

The handler accepts:

- **`query`**: the GraphQL document to execute.
- **`variables`**: the values for the operation's variables, as a JSON object.
- **`operationName`**: which operation to run when `query` contains several
  named operations.

It looks for them first in the URL query string:

```
/graphql?query=query+getUser($id:ID){user(id:$id){name}}&variables={"id":"4"}
```

Otherwise it reads the POST body according to its `Content-Type`:

- **`application/json`**: a JSON object with the parameters above.
- **`application/x-www-form-urlencoded`**: url-encoded key-value pairs.
- **`application/graphql`**: the body is the `query` itself.

Mutations run only from a `POST` with an `application/json` or
`application/graphql` body. A browser sends those to another site only after a
CORS preflight, so other sites cannot make a signed-in user's browser run a
mutation. A mutation in a `GET` request gets `405 Method Not Allowed`, and one
in a `POST` of another content type gets `415 Unsupported Media Type`. Queries
are accepted in every form. Before `v0.4.1` and `v0.3.2`, mutations ran from any
of these forms
([GHSA-4gfj-j6mf-x2mh](https://github.com/gql-go/handler/security/advisories/GHSA-4gfj-j6mf-x2mh)).

`NewRequestOptions` exposes this parsing on its own, for servers that execute the
operation themselves. Those servers need the same check before running a
mutation.

## Contributing

Issues and pull requests are welcome, including ones still open on the original
repository. See [CONTRIBUTING.md](CONTRIBUTING.md) for the process and the
[`gql-go/graphql`](https://github.com/gql-go/graphql) README for how the project
is run.

## License

[MIT](LICENSE), the same as the original project.
