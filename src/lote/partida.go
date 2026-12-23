package lote

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"csdemo/src/analise"
	"csdemo/src/leitor"
	"csdemo/src/modelo"
)

// complemento é o arquivo opcional <demo>.meta.json, escrito à mão.
type complemento struct {
	Plataforma string         `json:"plataforma"`
	Data       string         `json:"data"`
	Anotacoes  map[string]any `json:"anotacoes"`
}

var plataformas = []string{"premier", "gc", "faceit", "competitive", "wingman", "desconhecida"}

// ProcessarDemo junta as etapas: ler a demo, aplicar o complemento, calcular e validar.
func ProcessarDemo(c Config) Processador {
	return func(caminho string) (*modelo.Partida, error) {
		extra, err := lerComplemento(caminho) // antes da demo: um erro aqui aparece na hora
		if err != nil {
			return nil, err
		}
		p, conf, err := leitor.Ler(caminho)
		if err != nil {
			return nil, err
		}
		conf.Plataforma, err = leitor.LerInfo(caminho)
		if err != nil {
			conf.Plataforma = nil
			conf.Avisos = append(conf.Avisos, err.Error()+"; a data fica estimada")
		}

		m := &p.Metadata
		m.JogadorAnalisado = c.SteamID
		m.Parametros = analise.Padrao
		m.Parametros.MortePrecoceS = c.MortePrecoce

		mod, err := time.Parse(time.RFC3339Nano, m.Demo.LastModified)
		if err != nil {
			return nil, err
		}
		if extra.Plataforma != "" {
			m.Plataforma, m.PlataformaOrigem = extra.Plataforma, "informada no .meta.json"
		}

		// Data, da fonte mais fraca para a mais forte.
		quando := func(t time.Time, origem string) {
			m.Data, m.DataOrigem = t.Local().Format(time.DateOnly), origem
			m.DataHora = modelo.Texto(t.Local().Format(time.RFC3339))
		}
		m.Data, m.DataOrigem = mod.Local().Format(time.DateOnly), "estimada pelo lastmodified do arquivo"
		if t, ok := dataNoNomeGC(caminho); ok && m.Plataforma == "gc" {
			if t.After(mod) {
				conf.Avisos = append(conf.Avisos, fmt.Sprintf("o nome da demo diz %s UTC, depois de o arquivo existir; a data fica estimada", t.Format("02/01/2006 15:04")))
			} else {
				quando(t, "do nome do arquivo da GC (horário em UTC)")
			}
		}
		if info := conf.Plataforma; info != nil {
			quando(info.Inicio, "real, do .dem.info da Valve")
		}
		if extra.Data != "" {
			m.Data, m.DataOrigem, m.DataHora = extra.Data, "informada no .meta.json", ""
		}
		m.Anotacoes = extra.Anotacoes

		analise.Calcular(p)
		analise.Avaliar(p, conf)
		return p, nil
	}
}

func lerComplemento(caminhoDemo string) (complemento, error) {
	var x complemento
	caminho := strings.TrimSuffix(caminhoDemo, filepath.Ext(caminhoDemo)) + ".meta.json"
	f, err := os.Open(caminho)
	if errors.Is(err, fs.ErrNotExist) {
		return x, nil
	}
	if err != nil {
		return x, err
	}
	defer f.Close()

	nome := filepath.Base(caminho)
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields() // um campo digitado errado vira erro, em vez de ser ignorado
	if err := dec.Decode(&x); err != nil {
		return x, fmt.Errorf("%s inválido: %w", nome, err)
	}
	if x.Plataforma != "" && !slices.Contains(plataformas, x.Plataforma) {
		return x, fmt.Errorf("%s: plataforma %q não existe; use uma destas: %s", nome, x.Plataforma, strings.Join(plataformas, ", "))
	}
	if x.Data != "" {
		if _, err := time.Parse(time.DateOnly, x.Data); err != nil {
			return x, fmt.Errorf("%s: data %q inválida; use o formato 2026-12-18", nome, x.Data)
		}
	}
	return x, nil
}

// dataNoNomeGC lê a data e a hora que a GC põe no nome da demo, como em
// "2026-12-18__1359__1__28501556__de_mirage__...dem". A GC não fornece o
// .dem.info. O horário do nome é UTC: a demo de 18/12 "13:59" já estava
// baixada às 11:47 de Brasília (14:47 UTC).
func dataNoNomeGC(caminho string) (time.Time, bool) {
	nome := filepath.Base(caminho)
	if len(nome) < 18 || nome[16:18] != "__" {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02__1504", nome[:16]) // sem fuso no texto: UTC
	return t, err == nil
}
