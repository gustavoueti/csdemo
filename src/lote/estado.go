package lote

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"csdemo/src/modelo"
)

// Estado é o que o programa lembra entre uma execução e outra (src/estado.json).
type Estado struct {
	UltimoLastModified time.Time `json:"ultimo_lastmodified"`
	Falhas             []Falha   `json:"falhas"`
}

type Falha struct {
	Arquivo string `json:"arquivo"`
	Motivo  string `json:"motivo"`
}

func lerEstado(caminho string) (Estado, error) {
	e := Estado{Falhas: []Falha{}}
	b, err := os.ReadFile(caminho)
	if errors.Is(err, fs.ErrNotExist) {
		return e, nil // primeira execução
	}
	if err != nil {
		return e, err
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return e, fmt.Errorf("%s está ilegível (%w); corrija ou apague o arquivo para reprocessar tudo", caminho, err)
	}
	return e, nil
}

func (e Estado) salvar(caminho string) error {
	if e.Falhas == nil {
		e.Falhas = []Falha{}
	}
	// time.Time vira texto com a precisão total do sistema de arquivos (nanossegundos).
	e.UltimoLastModified = e.UltimoLastModified.UTC()
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	return modelo.GravarAtomico(caminho, append(b, '\n'))
}
