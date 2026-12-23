package contracts

import _ "embed"

// OpenAPI is the service booking HTTP contract served at /openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte
