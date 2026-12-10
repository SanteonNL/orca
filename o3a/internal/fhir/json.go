package fhir

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// dig walks nested JSON objects by key; arrays along the way are entered through their first element.
func Dig(v any, path ...string) any {
	for _, k := range path {
		if arr, ok := v.([]any); ok {
			if len(arr) == 0 {
				return nil
			}
			v = arr[0]
		}
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func DigStr(v any, path ...string) string {
	s, _ := Dig(v, path...).(string)
	return s
}

// decodeExact parses a resource for modification. Numbers are kept as their original literals
// so that re-encoding does not change e.g. a decimal's precision.
func DecodeExact(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid resource: %w", err)
	}
	return doc, nil
}

func EncodeExact(doc map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}
