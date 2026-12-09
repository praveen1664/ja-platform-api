package handler

import (
	"fmt"
	"net/http"
)

// DocsHandler handles documentation-related requests.
type DocsHandler struct {
	openAPISpec []byte
}

// NewDocsHandler creates a new docs handler.
func NewDocsHandler(openAPISpec []byte) *DocsHandler {
	return &DocsHandler{
		openAPISpec: openAPISpec,
	}
}

// ServeOpenAPISpec handles GET /openapi.yaml.
func (h *DocsHandler) ServeOpenAPISpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(h.openAPISpec)
}

// ServeSwaggerUI handles GET /docs.
func (h *DocsHandler) ServeSwaggerUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, `<!doctype html>
<html>
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Ja Platform API Docs</title>
    <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
  </head>
  <body>
    <div id="swagger-ui"></div>
    <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
    <script>
      window.onload = () => {
        SwaggerUIBundle({
          url: '/openapi.yaml',
          dom_id: '#swagger-ui',
          presets: [SwaggerUIBundle.presets.apis],
          layout: 'BaseLayout'
        });
      };
    </script>
  </body>
</html>`)
}

// ServeAPIInfo handles GET / (root).
func (h *DocsHandler) ServeAPIInfo(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintln(w, `{"name":"ja-platform-api","version":"1.0.0","docs":"/docs","openapi":"/openapi.yaml","schemas":"/api/v1/infra/schemas"}`)
}
