package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// readStrict decodes one JSON file. It refuses unknown fields and extra content.
func readStrict(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := decodeStrict(raw, target); err != nil {
		return fmt.Errorf("data: parse %s: %w", path, err)
	}
	return nil
}

// decodeStrict reads exactly one JSON value. An unknown field or more content is
// an error, so that a misspelled setting stops the server at startup.
func decodeStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("additional JSON content")
		}
		return err
	}
	return nil
}
