// Package api holds the description of the REST API.
package api

import _ "embed" // puts the description into the binary

// OpenAPI is the content of openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte
