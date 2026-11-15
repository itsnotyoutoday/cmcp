package pack

import "encoding/json"

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
