package data

import (
	"fmt"

	"wydgo/internal/model"
)

// LoadQuests le data/content/quests.json com o mesmo contrato estrito dos demais
// arquivos: versao exata, sem campo desconhecido e sem conteudo extra.
//
// An empty path disables the quests. A missing or invalid file is an error,
// because the server must not start without its quests in silence.
func LoadQuests(path string) (model.QuestFile, error) {
	file := model.QuestFile{Version: model.QuestFileVersion}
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
