package handler

// graphiqlCurrentTemplate is the page of GraphiQLConfig.Current. Its versions
// are those of the CDN example of the GraphiQL repository, which lists the ones
// that work together: update them as a set, with the hashes. In the URLs, "deps"
// pins what that example leaves to version ranges, and "target" makes the
// response, and so its hash, the same for every browser.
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
        "react": "https://esm.sh/react@19.3.1?target=es2022",
        "react/jsx-runtime": "https://esm.sh/react@19.3.1/jsx-runtime?target=es2022",
        "react-dom": "https://esm.sh/react-dom@19.3.1?deps=scheduler@0.28.0&target=es2022",
        "react-dom/client": "https://esm.sh/react-dom@19.3.1/client?deps=scheduler@0.28.0&target=es2022",
        "graphiql": "https://esm.sh/graphiql@6.1.1?standalone&external=react,react-dom,@graphiql/react,graphql&target=es2022",
        "@graphiql/react": "https://esm.sh/@graphiql/react@1.2.0?standalone&external=react,react-dom,graphql,@graphiql/toolkit,@emotion/is-prop-valid&target=es2022",
        "@graphiql/toolkit": "https://esm.sh/@graphiql/toolkit@1.1.0?standalone&external=graphql&target=es2022",
        "graphql": "https://esm.sh/graphql@17.1.0?target=es2022",
        "editor-worker": "https://esm.sh/monaco-editor@0.57.0/editor/editor.worker.js?worker&target=es2022",
        "json-worker": "https://esm.sh/monaco-editor@0.57.0/languages/features/json/json.worker.js?worker&target=es2022",
        "graphql-worker": "https://esm.sh/monaco-graphql@2.0.1/esm/graphql.worker.js?worker&standalone&deps=monaco-editor@0.57.0,graphql@17.1.0,prettier@3.10.3&target=es2022",
        "@emotion/is-prop-valid": "data:text/javascript,"
      },
      "integrity": {
        "https://esm.sh/react@19.3.1?target=es2022": "sha384-ut1U+oIs0ClaOE7uF1+DZAaHVvYvEJZME3mUuqn95yVqQ70a+8u2LN2LD37JgJkO",
        "https://esm.sh/react@19.3.1/jsx-runtime?target=es2022": "sha384-WuUlFXf93SyYfvc/sync3BdSKZvd7a21DD7d8nz9SZcsw9d8SgBxha4mBOzb/ITP",
        "https://esm.sh/react-dom@19.3.1?deps=scheduler@0.28.0&target=es2022": "sha384-u8IX8FzQhuws3XVVCVhV6jZaAOUaa3D4TawC43QyH/rCIaQDchPjgqQTq7YXBpc4",
        "https://esm.sh/react-dom@19.3.1/client?deps=scheduler@0.28.0&target=es2022": "sha384-InQZRvfHuLCAv6KyKqSNHEWXzWm3S9hEfQLc2HsPLetnCqY2db1EwNr47vXyMXuZ",
        "https://esm.sh/graphiql@6.1.1?standalone&external=react,react-dom,@graphiql/react,graphql&target=es2022": "sha384-OS+OmqlGoUMyKn0qzN64tmFbX6ALv7melbK79cLHk3KOvY3p+uXLztEkr4GfwB5W",
        "https://esm.sh/@graphiql/react@1.2.0?standalone&external=react,react-dom,graphql,@graphiql/toolkit,@emotion/is-prop-valid&target=es2022": "sha384-mjfCvhesZzz5gzjXdl1z1+9exqoNJfOMjZfbGgc/ZH9oUk8ay611bp9a8ZM7t+PW",
        "https://esm.sh/@graphiql/toolkit@1.1.0?standalone&external=graphql&target=es2022": "sha384-VQouv7Jbhr/7v7hfQat/YlQ7CpyT9La1S8lVwaAdeNIqXIxikDNmScAaPyFBlodE",
        "https://esm.sh/graphql@17.1.0?target=es2022": "sha384-hdUYl3n29QjYvHsW+Ytx5SmSpSVSoLFp2IN/zVmKJCSWHtHWJuoxez3Az1mFbBTC",
        "https://esm.sh/monaco-editor@0.57.0/editor/editor.worker.js?worker&target=es2022": "sha384-PSmdylAjyrXqJY2q5Mdh9QcEm94VzIW7XgaAsqNxp+mEN6Nm0dMi4R9MuBC8x2sJ",
        "https://esm.sh/monaco-editor@0.57.0/languages/features/json/json.worker.js?worker&target=es2022": "sha384-3pTesWet6orIznqNDFS+KlrWMj4IlSl7LXvfqyPsI9b7tNw22bZ1NvdgRzKH3eDn",
        "https://esm.sh/monaco-graphql@2.0.1/esm/graphql.worker.js?worker&standalone&deps=monaco-editor@0.57.0,graphql@17.1.0,prettier@3.10.3&target=es2022": "sha384-FOe3i+QJheo8z25XMsvcZWYYdBLGN/cexQGbbemsUXADD0JuD7kc9vZWnS7+e8ou"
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
    import { useGraphiQL, useGraphiQLActions } from '@graphiql/react';
    import { createTransport } from '@graphiql/toolkit';
    import EditorWorker from 'editor-worker';
    import JSONWorker from 'json-worker';
    import GraphQLWorker from 'graphql-worker';

    globalThis.MonacoEnvironment = {
      getWorker(_, label) {
        switch (label) {
          case 'json':
            return new JSONWorker();
          case 'graphql':
            return new GraphQLWorker();
          default:
            return new EditorWorker();
        }
      },
    };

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
      // With the origin, since a path that starts with // names another host.
      return window.location.origin + window.location.pathname +
        (query ? '?' + query : '');
    }

    const transport = createTransport({
      url: {{ .Endpoint }} || pageURL({}),
      // Skips the OPTIONS request that looks for the methods of the endpoint.
      supportedMethods: ['POST'],
      fetch: (url, init) => fetch(url, { ...init, credentials: 'include' }),
    });

    // Update the URL bar so that the operation can be easily shared. Headers
    // stay out of it, since they may hold credentials, and so do mutations,
    // which the handler rejects in a GET request.
    function onTabChange({ tabs, activeTabIndex }) {
      const tab = tabs[activeTabIndex];
      const shareable = tab.query?.trim() && !/\bmutation\b/.test(tab.query);
      history.replaceState(null, '',
        pageURL(shareable ? tab : {}) + window.location.hash);
    }

    // Shows the result of the operation the page was requested with, and
    // selects that operation in a document with several.
    function InitialOperation({ operationName, response }) {
      const editor = useGraphiQL(state => state.responseEditor);
      const operations = useGraphiQL(state => state.operations);
      const { setOperationName } = useGraphiQLActions();
      const selected = React.useRef(false);
      React.useEffect(() => {
        if (editor && response) {
          editor.setValue(response);
        }
      }, [editor, response]);
      React.useEffect(() => {
        if (selected.current || !operations?.length) {
          return;
        }
        selected.current = true;
        if (operations.some(({ name }) => name?.value === operationName)) {
          setOperationName(operationName);
        }
      }, [operations, operationName, setOperationName]);
      return null;
    }

    // The variables as written in the URL, so that a reload finds the tab
    // that has them; those the server read when the URL has no operation.
    const search = new URLSearchParams(window.location.search);
    const variables = search.get('query')
      ? search.get('variables') || ''
      : {{ .VariablesString }} || undefined;

    createRoot(document.getElementById('graphiql')).render(
      React.createElement(
        GraphiQL,
        {
          transport,
          onTabChange,
          initialQuery: {{ .QueryString }} || undefined,
          initialVariables: variables,
          defaultEditorToolsVisibility: true,
        },
        React.createElement(InitialOperation, {
          operationName: {{ .OperationName }},
          response: {{ .ResultString }},
        }),
      ),
    );
  </script>
</body>
</html>
{{ end }}
`
