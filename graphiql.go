package handler

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"net/http"

	"github.com/gql-go/graphql"
)

// defaultGraphiQLVersion is the version served when GraphiQLConfig names none.
const defaultGraphiQLVersion = "6.1.1"

// graphiqlPages holds a page for each version of GraphiQL, a template that is
// executed with a GraphiQLPage.
//
//go:embed graphiql/*.html
var graphiqlPages embed.FS

// graphiqlTemplate returns the page that config, which may be nil, asks for.
// It panics when the module has no page for the version.
func graphiqlTemplate(config *GraphiQLConfig) *template.Template {
	version := defaultGraphiQLVersion
	if config != nil {
		if config.Template != nil {
			return config.Template
		}
		if config.Version != "" {
			version = config.Version
		}
	}
	page, err := graphiqlPages.ReadFile("graphiql/" + version + ".html")
	if err != nil {
		panic("unknown GraphiQL version: " + version)
	}
	return template.Must(template.New("GraphiQL").Parse(string(page)))
}

// renderGraphiQL renders the GraphiQL GUI.
func renderGraphiQL(w http.ResponseWriter, r *http.Request, t *template.Template, params graphql.Params, result interface{}, endpoint string) {
	// Create variables string
	vars, err := json.MarshalIndent(params.VariableValues, "", "  ")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	varsString := string(vars)
	if varsString == "null" {
		varsString = ""
	}

	// Create result string
	var resString string
	if params.RequestString == "" {
		resString = ""
	} else {
		result, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		resString = string(result)
	}

	// Buffered, so that a template that fails does not send half of the page.
	var page bytes.Buffer
	err = t.Execute(&page, GraphiQLPage{
		Endpoint:      endpoint,
		Query:         params.RequestString,
		Variables:     varsString,
		OperationName: params.OperationName,
		Result:        resString,
		Request:       r,
	})
	if err != nil {
		// Without the error, which may carry details of an application's template.
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	_, _ = w.Write(page.Bytes())
}
