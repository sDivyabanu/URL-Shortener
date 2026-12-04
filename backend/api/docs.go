// Package api embeds the OpenAPI specification and serves Swagger UI.
package api

import (
	_ "embed"
	"net/http"
)

// OpenAPISpec is the OpenAPI 3 document describing the REST API.
//
//go:embed openapi.yaml
var OpenAPISpec []byte

// Spec serves the raw OpenAPI document at /api/openapi.yaml.
func Spec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	_, _ = w.Write(OpenAPISpec)
}

const swaggerHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Snip API · Swagger UI</title>
<meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head><body><div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js" crossorigin></script>
<script>window.ui = SwaggerUIBundle({ url: "/api/openapi.yaml", dom_id: "#swagger-ui", withCredentials: true });</script>
</body></html>`

// SwaggerUI serves an interactive API explorer at /api/docs.
func SwaggerUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(swaggerHTML))
}
