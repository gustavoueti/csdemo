package modelo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// PrefixoParcial marca arquivos que ainda estão sendo escritos.
const PrefixoParcial = ".parcial-"

// Codificar gera o JSON com um evento por linha: continua pequeno, mas dá para
// abrir no editor e ler, e o git mostra diferenças úteis.
func Codificar(p *Partida) ([]byte, error) {
	var b bytes.Buffer
	var erro error

	// objeto escreve um bloco numa linha só.
	objeto := func(nome string, valor any) {
		if erro != nil {
			return
		}
		var linha []byte
		if linha, erro = compacto(valor); erro == nil {
			fmt.Fprintf(&b, "%q: %s", nome, linha)
		}
	}
	// lista escreve um bloco com um item por linha.
	lista := func(nome string, itens []any) {
		fmt.Fprintf(&b, "%q: [", nome)
		for i, item := range itens {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
			linha, err := compacto(item)
			if err != nil && erro == nil {
				erro = err
			}
			b.Write(linha)
		}
		b.WriteString("\n]")
	}

	b.WriteString("{\n")
	objeto("metadata", p.Metadata)
	b.WriteString(",\n")
	objeto("quality", p.Quality)
	b.WriteString(",\n")
	lista("players", itens(p.Players))
	b.WriteString(",\n")
	objeto("focus", p.Focus)
	b.WriteString(",\n")
	lista("summary", itens(p.Summary))
	b.WriteString(",\n")
	lista("rounds", itens(p.Rounds))
	b.WriteString(",\n")
	lista("economy", itens(p.Economy))
	b.WriteString(",\n")
	lista("kills", itens(p.Kills))
	b.WriteString(",\n")
	lista("grenades", itens(p.Grenades))
	b.WriteString(",\n")
	lista("damage", itens(p.Damage))
	b.WriteString(",\n")
	lista("shots", itens(p.Shots))
	b.WriteString("\n}\n")

	return b.Bytes(), erro
}

// itens converte uma lista de qualquer tipo T em []any. O [T any] é um "generic":
// a mesma função serve para []Kill, []Dano, []Tiro...
func itens[T any](xs []T) []any {
	r := make([]any, len(xs))
	for i := range xs {
		r[i] = xs[i]
	}
	return r
}

func compacto(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // sem isso, um nick com "&" viraria "\u0026"
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// GravarAtomico escreve num arquivo temporário e só então troca o nome. Assim o
// arquivo final nunca aparece pela metade, mesmo se o programa for interrompido.
func GravarAtomico(destino string, dados []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(destino), PrefixoParcial+"*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // depois do Rename não existe mais; em caso de erro, limpa

	if _, err := tmp.Write(dados); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), destino)
}
