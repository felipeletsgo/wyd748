package data

import (
	"fmt"

	"wydgo/internal/model"
)

func LoadClientIntegrity(path string) (model.ClientIntegrityFile, error) {
	var file model.ClientIntegrityFile
	if err := readStrict(path, &file); err != nil {
		return model.ClientIntegrityFile{}, err
	}
	if err := file.Validate(); err != nil {
		return file, fmt.Errorf("data: %s: %w", path, err)
	}
	return file, nil
}
