package codec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// MarshalIndent serializes v as deterministic, human-readable JSON with a
// trailing newline. encoding/json sorts string map keys, making the output
// suitable for committed lock files and golden tests.
func MarshalIndent(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal JSON: %w", err)
	}
	return append(data, '\n'), nil
}

// DecodeStrict decodes a single JSON value and rejects unknown fields and
// trailing data. It is intended for versioned SkillWire contracts.
func DecodeStrict(r io.Reader, dst any) error {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}

	if decoder.More() {
		return fmt.Errorf("decode JSON: unexpected trailing data")
	}

	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("decode JSON: unexpected trailing value")
		}
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

func EqualJSON(a, b []byte) (bool, error) {
	var left any
	if err := json.Unmarshal(a, &left); err != nil {
		return false, fmt.Errorf("decode left JSON: %w", err)
	}
	var right any
	if err := json.Unmarshal(b, &right); err != nil {
		return false, fmt.Errorf("decode right JSON: %w", err)
	}

	leftData, err := json.Marshal(left)
	if err != nil {
		return false, fmt.Errorf("normalize left JSON: %w", err)
	}
	rightData, err := json.Marshal(right)
	if err != nil {
		return false, fmt.Errorf("normalize right JSON: %w", err)
	}
	return bytes.Equal(leftData, rightData), nil
}
