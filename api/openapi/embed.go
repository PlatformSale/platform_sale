package openapi

import _ "embed"

//go:embed v1/openapi.yaml
var v1SpecYAML []byte

// V1SpecYAML returns the canonical bundled OpenAPI 3.0.3 contract for the
// external API v1.
func V1SpecYAML() []byte {
	return v1SpecYAML
}
