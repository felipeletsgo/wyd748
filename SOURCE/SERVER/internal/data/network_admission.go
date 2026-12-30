package data

import (
	"fmt"

	"wydgo/internal/model"
)

// LoadNetworkAdmission le a politica local de reputacao de rede. Ela nunca e
// consultada por HTTP durante o login: indisponibilidade de terceiros nao pode
// bloquear nem atrasar o ator World.
func LoadNetworkAdmission(path string) (model.NetworkAdmissionFile, error) {
	var file model.NetworkAdmissionFile
	if err := readStrict(path, &file); err != nil {
		return model.NetworkAdmissionFile{}, err
	}
	if err := file.Validate(); err != nil {
		return file, fmt.Errorf("data: %s: %w", path, err)
	}
	return file, nil
}
