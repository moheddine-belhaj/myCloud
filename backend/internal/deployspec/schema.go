package deployspec

import (
	_ "embed"
)

//go:embed spec.schema.json
var schema []byte

// Schema returns the JSON Schema of spec v1, for editors, the canvas and LLM structured output.
// It can't express the rules between fields (wires, ids, env vs secrets): Validate is the authority.
func Schema() []byte {
	out := make([]byte, len(schema))
	copy(out, schema)
	return out
}
