package analytics

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
)

// JSON object order represents sort priority in the API. Retain the map for
// native callers and remember the wire order separately for SQL and gap filling.
func (q *Query) UnmarshalJSON(data []byte) error {
	type plain Query
	var raw struct {
		plain
		Keys json.RawMessage `json:"order"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*q = Query(raw.plain)
	if len(raw.Keys) == 0 || string(raw.Keys) == "null" {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw.Keys))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return errors.New("order must be an object")
	}
	q.Order = make(map[string]string)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		name, ok := token.(string)
		if !ok {
			return errors.New("invalid order key")
		}
		if _, found := q.Order[name]; found {
			return errors.New("duplicate order key")
		}
		var direction string
		if err := d.Decode(&direction); err != nil {
			return err
		}
		q.Order[name] = direction
		q.orderKeys = append(q.orderKeys, name)
	}
	return nil
}

func (q Query) sortKeys() []string {
	keys := make([]string, 0, len(q.Order))
	for _, key := range q.orderKeys {
		if _, ok := q.Order[key]; ok {
			keys = append(keys, key)
		}
	}
	if len(keys) == len(q.Order) {
		return keys
	}
	keys = keys[:0]
	for key := range q.Order {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
