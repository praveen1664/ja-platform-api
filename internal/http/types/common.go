// Package types holds the request and response payloads of the HTTP API.
package types

// ErrorResponse is the API error response.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
}

// APIResponse wraps all successful responses in a data field.
type APIResponse struct {
	Data interface{} `json:"data"`
}
