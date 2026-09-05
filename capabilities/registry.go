package capabilities

import _ "embed"

// registry is the single source of truth for the capabilities shipped by jops.
//
//go:embed registry.json
var registry []byte

// Registry returns a defensive copy of the embedded capability registry.
func Registry() []byte {
	return append([]byte(nil), registry...)
}
