package pack

import (
	"encoding/json"

	"github.com/itsnotyoutoday/cmcp/sdks/go/schema"
)

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

func schemaValidate(name string, raw []byte) []schema.Error {
	return schema.Default().ValidateJSON(name, raw)
}
