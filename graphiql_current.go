package handler

// graphiqlCurrentTemplate is the page of GraphiQLConfig.Current. The versions
// and hashes are those of the CDN example of the GraphiQL repository, which
// lists the ones that work together: update them as a set.
const graphiqlCurrentTemplate = `
{{ define "index" }}
<!--
The request to this GraphQL server provided the header "Accept: text/html"
and as a result has been presented GraphiQL - an in-browser IDE for
exploring GraphQL.

If you wish to receive JSON, provide the header "Accept: application/json" or
add "&raw" to the end of the URL within a browser.
-->
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>GraphiQL</title>
  <meta name="robots" content="noindex" />
  <meta name="referrer" content="origin">
  <style>
    body {
      margin: 0;
    }
    #graphiql {
      height: 100vh;
    }
  </style>
  <link
    rel="stylesheet"
    href="https://esm.sh/graphiql@6.1.1/dist/style.css"
    integrity="sha384-KeDMfSVZVFRaeCTJ2NGVrOSVIgBXIUJWe9z7Q4A5/OmFnxL+vBmc9TVpxuGxw1YC"
    crossorigin="anonymous"
  />
  <script type="importmap">
    {
      "imports": {
        "react": "https://esm.sh/react@19.3.1",
        "react/": "https://esm.sh/react@19.3.1/",
        "react-dom": "https://esm.sh/react-dom@19.3.1",
        "react-dom/": "https://esm.sh/react-dom@19.3.1/",
        "graphiql": "https://esm.sh/graphiql@6.1.1?standalone&external=react,react-dom,@graphiql/react,graphql",
        "graphiql/": "https://esm.sh/graphiql@6.1.1/",
        "graphiql/setup-workers/esm.sh": "https://esm.sh/graphiql@6.1.1/setup-workers/esm.sh?deps=@graphiql/react@1.2.0",
        "@graphiql/react": "https://esm.sh/@graphiql/react@1.2.0?standalone&external=react,react-dom,graphql,@graphiql/toolkit,@emotion/is-prop-valid",
        "@graphiql/toolkit": "https://esm.sh/@graphiql/toolkit@1.1.0?standalone&external=graphql",
        "graphql": "https://esm.sh/graphql@17.1.0",
        "@emotion/is-prop-valid": "data:text/javascript,"
      },
      "integrity": {
        "https://esm.sh/react@19.3.1": "sha384-ut1U+oIs0ClaOE7uF1+DZAaHVvYvEJZME3mUuqn95yVqQ70a+8u2LN2LD37JgJkO",
        "https://esm.sh/react-dom@19.3.1": "sha384-FKbbSw/nINZRM0ej/iwjfXbJeAZMJdBKqKmn/I+aIM4Io5qupmM8sZJxaJZDO0sv",
        "https://esm.sh/graphiql@6.1.1/setup-workers/esm.sh?deps=@graphiql/react@1.2.0": "sha384-Vxg1hc23NywQRYe75CodXIj6iQUgB3UNNbHovpMO/uzw7MTl7ojpXobF6vbpOgx1",
        "https://esm.sh/graphiql@6.1.1?standalone&external=react,react-dom,@graphiql/react,graphql": "sha384-OS+OmqlGoUMyKn0qzN64tmFbX6ALv7melbK79cLHk3KOvY3p+uXLztEkr4GfwB5W",
        "https://esm.sh/@graphiql/react@1.2.0?standalone&external=react,react-dom,graphql,@graphiql/toolkit,@emotion/is-prop-valid": "sha384-mjfCvhesZzz5gzjXdl1z1+9exqoNJfOMjZfbGgc/ZH9oUk8ay611bp9a8ZM7t+PW",
        "https://esm.sh/@graphiql/toolkit@1.1.0?standalone&external=graphql": "sha384-VQouv7Jbhr/7v7hfQat/YlQ7CpyT9La1S8lVwaAdeNIqXIxikDNmScAaPyFBlodE",
        "https://esm.sh/graphql@17.1.0": "sha384-hdUYl3n29QjYvHsW+Ytx5SmSpSVSoLFp2IN/zVmKJCSWHtHWJuoxez3Az1mFbBTC"
      }
    }
  </script>
</head>
<body>
  <div id="graphiql">Loading...</div>
  <script type="module">
    import React from 'react';
    import { createRoot } from 'react-dom/client';
    import { GraphiQL } from 'graphiql';
    import { useGraphiQL } from '@graphiql/react';
    import { createTransport } from '@graphiql/toolkit';
    import 'graphiql/setup-workers/esm.sh';

    // The page URL with its GraphQL parameters replaced by those of params.
    function pageURL(params) {
      const search = new URLSearchParams(window.location.search);
      for (const name of ['query', 'variables', 'operationName']) {
        search.delete(name);
        if (params[name]) {
          search.set(name, params[name]);
        }
      }
      const query = search.toString();
      return window.location.pathname + (query ? '?' + query : '');
    }

    const transport = createTransport({
      url: {{ .Endpoint }} || pageURL({}),
      // Skips the OPTIONS request that looks for the methods of the endpoint.
      supportedMethods: ['POST'],
      fetch: (url, init) => fetch(url, { ...init, credentials: 'include' }),
    });

    // Update the URL bar so that the operation can be easily shared. Headers
    // stay out of it, since they may hold credentials.
    function onTabChange({ tabs, activeTabIndex }) {
      history.replaceState(null, '', pageURL(tabs[activeTabIndex]));
    }

    // Shows the result of the operation the page was requested with.
    function InitialResponse({ response }) {
      const editor = useGraphiQL(state => state.responseEditor);
      React.useEffect(() => {
        if (editor && response) {
          editor.setValue(response);
        }
      }, [editor, response]);
      return null;
    }

    createRoot(document.getElementById('graphiql')).render(
      React.createElement(
        GraphiQL,
        {
          transport,
          onTabChange,
          initialQuery: {{ .QueryString }} || undefined,
          initialVariables: {{ .VariablesString }} || undefined,
          defaultEditorToolsVisibility: true,
        },
        React.createElement(InitialResponse, { response: {{ .ResultString }} }),
      ),
    );
  </script>
</body>
</html>
{{ end }}
`
