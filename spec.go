// Package spec contains the public API contract shipped with this binary.
package spec

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed openapi.json
var contract []byte

// Instance leaves path, security and schema definitions unchanged.
func Instance(version, endpoint string) ([]byte, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(contract, &doc); err != nil {
		return nil, err
	}
	var info map[string]json.RawMessage
	if err := json.Unmarshal(doc["info"], &info); err != nil {
		return nil, err
	}
	info["version"], _ = json.Marshal(version)
	doc["info"], _ = json.Marshal(info)
	base := strings.TrimRight(endpoint, "/")
	if base == "" {
		base = "/"
	}
	doc["servers"], _ = json.Marshal([]map[string]string{{"url": base}})
	return json.Marshal(doc)
}
