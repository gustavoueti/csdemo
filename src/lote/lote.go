// Package lote decide quais demos processar e cuida dos arquivos em disco.
package lote

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"csdemo/src/modelo"
)

type Config struct {
	PastaDemos    string
	PastaAnalises string // onde os JSONs são gravados
	ArquivoEstado string
	Forcar        string // nome ou caminho de uma demo
	ForcarTodas   bool
	SteamID       string
	MortePrecoce  float64
}

// Processador transforma uma demo em Partida. É um parâmetro para que os testes
// possam usar um processador falso, sem precisar de demos de verdade.
type Processador func(caminho string) (*modelo.Partida, error)

type demo struct {
	nome, caminho string
	mod           time.Time
}

// Rodar executa um ciclo completo. Só devolve erro quando nem deu para começar;
// a falha de uma demo isolada vai para o resumo e para a lista de falhas.
func Rodar(c Config, processar Processador, tela io.Writer) error {
	todas, err := listarDemos(c.PastaDemos)
	if err != nil {
		return err
	}
	if err := criarPasta(c.PastaAnalises); err != nil {
		return err
	}
	limparParciais(filepath.Dir(c.ArquivoEstado), c.PastaAnalises)
	estado, err := lerEstado(c.ArquivoEstado)
	if err != nil {
		return err
	}
	prontas, err := demosComJSON(c.PastaAnalises)
	if err != nil {
		return err
	}

	// A lista é fechada aqui e não muda mais até o fim da execução.
	fila, esquecidas, err := escolher(c, todas, estado, prontas)
	if err != nil {
		return err
	}

	fmt.Fprintf(tela, "Pasta de demos: %s (%d demos)\n", c.PastaDemos, len(todas))
	if len(fila) == 0 {
		fmt.Fprintln(tela, "Nenhuma demo nova.")
	}

	falhas := map[string]string{}
	for _, f := range estado.Falhas {
		falhas[f.Arquivo] = f.Motivo
	}
	analisadas, comFalha := 0, 0
	for i, d := range fila {
		fmt.Fprintf(tela, "[%d/%d] %s\n", i+1, len(fila), d.nome)
		inicio := time.Now()
		p, destino, err := processarUma(c, d, processar)
		if err != nil {
			comFalha++
			falhas[d.nome] = err.Error()
			fmt.Fprintf(tela, "      FALHOU: %v\n", err)
			continue
		}
		analisadas++
		delete(falhas, d.nome)
		mostrar(tela, p, destino, time.Since(inicio))
	}

	// O estado só é gravado depois da lista inteira. Se o programa for interrompido
	// no meio, ele continua como estava e a lista é refeita na próxima vez.
	if len(fila) > 0 {
		estado.Falhas = []Falha{}
		for nome, motivo := range falhas {
			if slices.ContainsFunc(todas, func(d demo) bool { return d.nome == nome }) { // some se a demo foi apagada
				estado.Falhas = append(estado.Falhas, Falha{nome, motivo})
			}
		}
		sort.Slice(estado.Falhas, func(i, j int) bool { return estado.Falhas[i].Arquivo < estado.Falhas[j].Arquivo })

		// Forçar uma demo só não avança o valor salvo: isso deixaria para trás as
		// outras demos novas que ainda não foram analisadas.
		if c.Forcar == "" {
			for _, d := range fila {
				if d.mod.After(estado.UltimoLastModified) {
					estado.UltimoLastModified = d.mod
				}
			}
		}
		if err := estado.salvar(c.ArquivoEstado); err != nil {
			return fmt.Errorf("não consegui salvar o estado: %w", err)
		}
	}

	fmt.Fprintf(tela, "\nResumo: %d analisada(s), %d com falha, %d ignorada(s) por já estarem em dia.\n",
		analisadas, comFalha, len(todas)-len(fila))
	if len(esquecidas) > 0 {
		fmt.Fprintf(tela, "\nAVISO: %d demo(s) sem JSON e com data igual ou anterior à última analisada:\n", len(esquecidas))
		for _, d := range esquecidas {
			fmt.Fprintf(tela, "  - %s\n", d.nome)
		}
		fmt.Fprintln(tela, "Para analisar uma delas: go run main.go --forcar \"NOME.dem\"")
	}
	return nil
}

func listarDemos(pasta string) ([]demo, error) {
	itens, err := os.ReadDir(pasta)
	if err != nil {
		return nil, fmt.Errorf("não consegui abrir a pasta de demos %s: %w\nConfira se o disco está montado no WSL ou informe outra pasta com --demos", pasta, err)
	}
	var r []demo
	for _, it := range itens {
		if it.IsDir() || !strings.EqualFold(filepath.Ext(it.Name()), ".dem") {
			continue
		}
		info, err := it.Info()
		if err != nil {
			return nil, fmt.Errorf("não consegui ler %s: %w", it.Name(), err)
		}
		r = append(r, demo{it.Name(), filepath.Join(pasta, it.Name()), info.ModTime()})
	}
	// Da mais antiga para a mais nova. No empate, por nome, para a ordem ser sempre a mesma.
	sort.Slice(r, func(i, j int) bool {
		if !r[i].mod.Equal(r[j].mod) {
			return r[i].mod.Before(r[j].mod)
		}
		return r[i].nome < r[j].nome
	})
	return r, nil
}

// escolher separa o que entra na fila e o que "ficou para trás": demos sem JSON
// que a regra do lastmodified nunca pegaria sozinha.
func escolher(c Config, todas []demo, e Estado, prontas map[string]bool) (fila, esquecidas []demo, err error) {
	if c.ForcarTodas {
		return todas, nil, nil
	}
	if c.Forcar != "" {
		alvo := filepath.Base(c.Forcar)
		for _, d := range todas {
			if d.nome == alvo {
				return []demo{d}, nil, nil
			}
		}
		return nil, nil, fmt.Errorf("a demo %q não está em %s", alvo, c.PastaDemos)
	}
	for _, d := range todas {
		falhou := slices.ContainsFunc(e.Falhas, func(f Falha) bool { return f.Arquivo == d.nome })
		switch {
		case d.mod.After(e.UltimoLastModified) || falhou:
			fila = append(fila, d)
		case !prontas[d.nome]:
			esquecidas = append(esquecidas, d)
		}
	}
	return fila, esquecidas, nil
}

func processarUma(c Config, d demo, processar Processador) (*modelo.Partida, string, error) {
	p, err := processar(d.caminho)
	if err != nil {
		return nil, "", err
	}
	b, err := modelo.Codificar(p)
	if err != nil {
		return nil, "", err
	}
	nome := nomeArquivo(p)
	destino := filepath.Join(c.PastaAnalises, nome)
	if err := modelo.GravarAtomico(destino, b); err != nil {
		return nil, "", err
	}
	// Se a plataforma ou a data mudou (por um .meta.json), o nome também muda.
	// O JSON antigo da mesma demo sai, para cada demo continuar com um só.
	iguais, _ := filepath.Glob(filepath.Join(c.PastaAnalises, "match_*_"+hashCurto(p)+".json"))
	for _, antigo := range iguais {
		if filepath.Base(antigo) != nome {
			os.Remove(antigo)
		}
	}
	return p, destino, nil
}

func hashCurto(p *modelo.Partida) string { return p.Metadata.Demo.SHA256[:6] }

func nomeArquivo(p *modelo.Partida) string {
	mapa := p.Metadata.Mapa
	mapa = mapa[strings.LastIndex(mapa, "/")+1:] // mapas da oficina vêm como "workshop/123/de_x"
	mapa = strings.TrimPrefix(strings.TrimPrefix(mapa, "de_"), "cs_")
	return fmt.Sprintf("match_%s_%s_%s_%s.json", p.Metadata.Plataforma, mapa, p.Metadata.Data, hashCurto(p))
}

// demosComJSON lê só o começo de cada JSON para saber de qual demo ele veio.
func demosComJSON(pasta string) (map[string]bool, error) {
	arquivos, err := filepath.Glob(filepath.Join(pasta, "*.json"))
	if err != nil {
		return nil, err
	}
	r := map[string]bool{}
	for _, a := range arquivos {
		if m, err := lerMetadata(a); err == nil {
			r[m.Demo.Arquivo] = true
		}
	}
	return r, nil
}

func lerMetadata(caminho string) (modelo.Metadata, error) {
	var m modelo.Metadata
	f, err := os.Open(caminho)
	if err != nil {
		return m, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	if _, err := dec.Token(); err != nil { // {
		return m, err
	}
	if chave, err := dec.Token(); err != nil || chave != "metadata" {
		return m, errors.New("não é um JSON deste programa")
	}
	return m, dec.Decode(&m)
}

// limparParciais apaga sobras de uma execução interrompida.
func limparParciais(pastas ...string) {
	for _, p := range pastas {
		restos, _ := filepath.Glob(filepath.Join(p, modelo.PrefixoParcial+"*"))
		for _, r := range restos {
			os.Remove(r)
		}
	}
}

func mostrar(tela io.Writer, p *modelo.Partida, destino string, levou time.Duration) {
	m := p.Metadata
	situacao := "elegível"
	if !m.ElegivelEvolucao {
		situacao = "fora da evolução: " + strings.Join(m.MotivosInelegivel, "; ")
	}
	fmt.Fprintf(tela, "      %s %s %d-%d (%.1fs) | %s\n", m.Plataforma, m.Mapa, m.Placar.A, m.Placar.B, levou.Seconds(), situacao)
	for _, r := range p.Summary {
		if r.Jogador == m.JogadorAnalisado && r.Total.ADR != nil && r.Total.KASTPct != nil && r.Total.Rating20 != nil {
			fmt.Fprintf(tela, "      %s: %d/%d/%d, ADR %.1f, KAST %.0f%%, rating 2.0 ≈ %.2f\n", r.Nickname, r.Total.Kills, r.Total.Deaths, r.Total.Assists, *r.Total.ADR, *r.Total.KASTPct, *r.Total.Rating20)
		}
	}
	for _, v := range p.Quality.Validacoes {
		for _, d := range v.Diferencas {
			fmt.Fprintf(tela, "      validação %s: %s\n", v.Nome, d)
		}
	}
	fmt.Fprintf(tela, "      -> %s\n", destino)
}

// criarPasta cria só a última pasta do caminho. Se o disco D: não estiver montado,
// /mnt/d não existe, e isso tem que ser um erro: criar /mnt/d por conta própria
// faria os JSONs irem parar dentro do WSL sem ninguém perceber.
func criarPasta(pasta string) error {
	err := os.Mkdir(pasta, 0o755)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return nil
	}
	return fmt.Errorf("não consegui criar a pasta de análises %s: %w\nConfira se o disco está montado no WSL ou informe outra pasta com --analises", pasta, err)
}
