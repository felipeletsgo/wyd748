package data

import (
	"fmt"

	"wydgo/internal/model"
)

// LoadQuestZones le data/content/quest_zones.json com o contrato estrito dos demais
// arquivos: versao exata, sem campo desconhecido, sem conteudo extra.
// An empty path disables the zones; a missing file is an error.
func LoadQuestZones(path string) (model.QuestZoneFile, error) {
	file := model.QuestZoneFile{Version: model.QuestZoneFileVersion}
	if path == "" {
		return file, nil
	}
	if err := readStrict(path, &file); err != nil {
		return file, err
	}
	if err := file.Validate(); err != nil {
		return file, fmt.Errorf("data: %s: %w", path, err)
	}
	return file, nil
}
