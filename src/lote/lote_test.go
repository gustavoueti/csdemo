package lote

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"csdemo/src/modelo"
)

var data = time.Date(2026, 12, 1, 10, 0, 0, 123456789, time.UTC)

type cenario struct {
	t           *testing.T
	c           Config
	processadas []string
	tela        bytes.Buffer
}

func novo(t *testing.T) *cenario {
	saida := t.TempDir()
	return &cenario{t: t, c: Config{PastaDemos: t.TempDir(), PastaAnalises: filepath.Join(saida, "analises"), ArquivoEstado: filepath.Join(saida, "estado.json")}}
}

func (s *cenario) demo(nome, conteudo string, mod time.Time) {
	s.t.Helper()
	caminho := filepath.Join(s.c.PastaDemos, nome)
	if err := os.WriteFile(caminho, []byte(conteudo), 0o644); err != nil {
		s.t.Fatal(err)
	}
	if err := os.Chtimes(caminho, mod, mod); err != nil {
		s.t.Fatal(err)
	}
}

// rodar usa um processador falso: demo com o texto "corrompida" falha, o resto passa.
func (s *cenario) rodar() error {
	s.processadas = nil
	s.tela.Reset()
	return Rodar(s.c, func(caminho string) (*modelo.Partida, error) {
		b, err := os.ReadFile(caminho)
		if err != nil {
			return nil, err
		}
		s.processadas = append(s.processadas, filepath.Base(caminho))
		if string(b) == "corrompida" {
			return nil, errors.New("demo corrompida")
		}
		h := sha256.Sum256(b)
		p := &modelo.Partida{}
		p.Metadata.Plataforma, p.Metadata.Mapa, p.Metadata.Data = "gc", "de_mirage", "2026-12-01"
		p.Metadata.Demo = modelo.Demo{Arquivo: filepath.Base(caminho), SHA256: hex.EncodeToString(h[:])}
		return p, nil
	}, &s.tela)
}

func (s *cenario) espera(processadas ...string) {
	s.t.Helper()
	if err := s.rodar(); err != nil {
		s.t.Fatal(err)
	}
	if strings.Join(s.processadas, ",") != strings.Join(processadas, ",") {
		s.t.Fatalf("processou %v, queria %v", s.processadas, processadas)
	}
}

func (s *cenario) jsons() int {
	a, _ := filepath.Glob(filepath.Join(s.c.PastaAnalises, "*.json"))
	return len(a)
}

func (s *cenario) estado() Estado {
	e, err := lerEstado(s.c.ArquivoEstado)
	if err != nil {
		s.t.Fatal(err)
	}
	return e
}

// Critério 10.
func TestSegundaExecucaoNaoProcessaNada(t *testing.T) {
	s := novo(t)
	s.demo("b.dem", "b", data.Add(time.Hour))
	s.demo("a.dem", "a", data)
	s.demo("leia-me.txt", "x", data)
	s.espera("a.dem", "b.dem") // da mais antiga para a mais nova
	antes, _ := os.ReadFile(s.c.ArquivoEstado)
	s.espera()
	depois, _ := os.ReadFile(s.c.ArquivoEstado)
	if !bytes.Equal(antes, depois) {
		t.Error("o estado mudou sem demo nova")
	}
}

// Critério 11.
func TestQuatroDemosComMesmoLastModifiedEUmaQuintaDepois(t *testing.T) {
	s := novo(t)
	for _, n := range []string{"1", "2", "3", "4"} {
		s.demo(n+".dem", n, data)
	}
	s.espera("1.dem", "2.dem", "3.dem", "4.dem")
	if s.jsons() != 4 {
		t.Fatalf("%d JSONs, queria 4", s.jsons())
	}

	s.demo("5.dem", "5", data)
	s.espera()
	if !strings.Contains(s.tela.String(), "AVISO") || !strings.Contains(s.tela.String(), "5.dem") {
		t.Errorf("faltou avisar sobre a quinta demo:\n%s", s.tela.String())
	}

	s.c.Forcar = "5.dem"
	s.espera("5.dem")
	s.c.Forcar = ""
	s.espera()
	if strings.Contains(s.tela.String(), "AVISO") || s.jsons() != 5 {
		t.Errorf("depois de forçar, não deveria sobrar aviso (%d JSONs):\n%s", s.jsons(), s.tela.String())
	}
}

// Critério 12.
func TestDemoCorrompidaNaoParaOLote(t *testing.T) {
	s := novo(t)
	s.demo("1.dem", "1", data)
	s.demo("2.dem", "corrompida", data.Add(time.Minute))
	s.demo("3.dem", "3", data.Add(2*time.Minute))
	s.espera("1.dem", "2.dem", "3.dem")
	if e := s.estado(); s.jsons() != 2 || len(e.Falhas) != 1 || e.Falhas[0] != (Falha{"2.dem", "demo corrompida"}) {
		t.Fatalf("%d JSONs, falhas %+v", s.jsons(), e.Falhas)
	}
	s.espera("2.dem") // tenta de novo

	s.demo("2.dem", "consertada", data.Add(time.Minute))
	s.espera("2.dem")
	if len(s.estado().Falhas) != 0 {
		t.Error("a demo deu certo e deveria ter saído da lista de falhas")
	}
	s.espera()
}

func TestEstadoGuardaPrecisaoTotalENaoVoltaNoTempo(t *testing.T) {
	s := novo(t)
	s.demo("antiga.dem", "a", data.Add(-time.Hour))
	s.demo("nova.dem", "n", data)
	s.espera("antiga.dem", "nova.dem")
	if !s.estado().UltimoLastModified.Equal(data) {
		t.Errorf("salvou %v, queria %v", s.estado().UltimoLastModified, data)
	}
	s.c.Forcar = "antiga.dem"
	s.espera("antiga.dem")
	if !s.estado().UltimoLastModified.Equal(data) {
		t.Error("forçar uma demo antiga fez o valor salvo voltar no tempo")
	}
}

func TestForcarUmaNaoDeixaAsOutrasNovasParaTras(t *testing.T) {
	s := novo(t)
	s.demo("1.dem", "1", data)
	s.demo("2.dem", "2", data.Add(time.Hour))
	s.c.Forcar = "2.dem"
	s.espera("2.dem")
	s.c.Forcar = ""
	s.espera("1.dem", "2.dem")
}

func TestPastaInacessivelEErroENaoNenhumaDemoNova(t *testing.T) {
	s := novo(t)
	s.c.PastaDemos = filepath.Join(s.c.PastaDemos, "nao-existe")
	if err := s.rodar(); err == nil || !strings.Contains(err.Error(), "não consegui abrir a pasta de demos") {
		t.Errorf("erro = %v", err)
	}
	if strings.Contains(s.tela.String(), "Nenhuma demo nova") {
		t.Error("confundiu pasta inacessível com pasta sem novidade")
	}
}

func TestMudarAPlataformaTrocaOArquivoEmVezDeDuplicar(t *testing.T) {
	s := novo(t)
	s.demo("1.dem", "1", data)
	s.espera("1.dem")
	p := &modelo.Partida{}
	p.Metadata.Plataforma, p.Metadata.Mapa, p.Metadata.Data = "faceit", "de_mirage", "2026-12-01"
	h := sha256.Sum256([]byte("1"))
	p.Metadata.Demo = modelo.Demo{Arquivo: "1.dem", SHA256: hex.EncodeToString(h[:])}
	if _, _, err := processarUma(s.c, demo{nome: "1.dem"}, func(string) (*modelo.Partida, error) { return p, nil }); err != nil {
		t.Fatal(err)
	}
	if s.jsons() != 1 {
		t.Errorf("%d JSONs para a mesma demo, queria 1", s.jsons())
	}
}

func TestComplementoComErroDeDigitacaoFalha(t *testing.T) {
	pasta := t.TempDir()
	for conteudo, ok := range map[string]bool{
		`{"plataforma":"gc","data":"2026-12-18","anotacoes":{"com_quem":"duo"}}`: true,
		`{"plataforma":"gamersclub"}`:                                            false,
		`{"platforma":"gc"}`:                                                     false,
		`{"data":"18/12/2026"}`:                                                  false,
	} {
		os.WriteFile(filepath.Join(pasta, "x.meta.json"), []byte(conteudo), 0o644)
		if _, err := lerComplemento(filepath.Join(pasta, "x.dem")); (err == nil) != ok {
			t.Errorf("%s: erro = %v", conteudo, err)
		}
	}
}

func TestPastaDeAnalisesSemODiscoMontadoEErro(t *testing.T) {
	s := novo(t)
	s.demo("1.dem", "1", data)
	s.c.PastaAnalises = filepath.Join(t.TempDir(), "d-nao-montado", "cs2demos_analises")
	if err := s.rodar(); err == nil || !strings.Contains(err.Error(), "pasta de análises") {
		t.Errorf("erro = %v", err)
	}
}

func TestDataNoNomeDaDemoDaGC(t *testing.T) {
	casos := []struct {
		nome string
		ok   bool
		utc  string
	}{
		{"2026-10-02__0237__1__27991445__de_overpass__team-pht__vs__team-vgfps.dem", true, "2026-10-02T02:37:00Z"},
		{"/mnt/d/cs2demos/2026-12-18__1359__1__28501556__de_mirage__a__vs__b.dem", true, "2026-12-18T13:59:00Z"},
		{"match730_003858161406088053030_2123881646_202.dem", false, ""},
		{"2026-13-40__9999__x.dem", false, ""},
	}
	for _, c := range casos {
		got, ok := dataNoNomeGC(c.nome)
		if ok != c.ok || (ok && got.UTC().Format(time.RFC3339) != c.utc) {
			t.Errorf("%s: %v %v, queria %v %s", c.nome, got, ok, c.ok, c.utc)
		}
	}
}
