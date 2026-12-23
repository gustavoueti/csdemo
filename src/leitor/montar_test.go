package leitor

import (
	"os"
	"path/filepath"
	"testing"

	"csdemo/src/modelo"
)

func novoDano(tick, vida int, armaBruta string) *dano {
	d := &dano{armaBruta: armaBruta}
	d.Dano = modelo.Dano{Tick: tick, Autor: "a", Vitima: "v", Relacao: modelo.Inimigo, Arma: buscarArma(armaBruta).Nome, VidaTirada: vida}
	return d
}

// Caso real: a HE bateu no corpo 1 tick antes de explodir, e só a explosão conta.
func TestHEQueBateNoCorpoNaoEUtility(t *testing.T) {
	detonou := 101
	g := &granada{Granada: modelo.Granada{Tipo: "he", Autor: "a", Detonou: true, TickDetonacao: &detonou}}
	batida, explosao := novoDano(100, 1, "hegrenade"), novoDano(101, 56, "hegrenade")
	r := &rodada{granadas: []*granada{g}, danos: []*dano{batida, explosao}}
	r.ligarGranadasEDanos()
	if batida.Utility || !explosao.Utility || g.DanoInimigos != 56 {
		t.Errorf("batida=%v explosão=%v dano=%d, queria false, true e 56", batida.Utility, explosao.Utility, g.DanoInimigos)
	}
}

func TestDanoRecuperaAArmaVerdadeiraPeloTiro(t *testing.T) {
	casos := []struct {
		nome, doDano, doTiro string
		atraso               int
		arma                 string
		acertou              bool
	}{
		{"USP-S aparece como P2000", "hkp2000", "usp_silencer", 0, "USP-S", true},
		{"M4A1-S aparece como M4A4", "m4a1", "m4a1_silencer", 0, "M4A1-S", true},
		{"CZ75 aparece como P250", "p250", "cz75a", 0, "CZ75-Auto", true},
		{"rajada de Glock acerta 6 ticks depois", "glock", "glock", 6, "Glock-18", true},
		{"tiro antigo de AK não vale", "ak47", "ak47", 6, "AK-47", false},
		{"arma diferente não vale", "ak47", "deagle", 0, "AK-47", false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			x := &tiro{Tiro: modelo.Tiro{Tick: 100, Jogador: "a", Arma: buscarArma(c.doTiro).Nome}}
			d := novoDano(100+c.atraso, 20, c.doDano)
			r := &rodada{tiros: []*tiro{x}, danos: []*dano{d}}
			r.ligarTirosEDanos()
			if d.Arma != c.arma || x.Acertou != c.acertou {
				t.Errorf("arma = %s e acertou = %v, queria %s e %v", d.Arma, x.Acertou, c.arma, c.acertou)
			}
		})
	}
}

func TestLerInfo(t *testing.T) {
	pasta := t.TempDir()
	demo := filepath.Join(pasta, "partida.dem")
	if info, err := LerInfo(demo); info != nil || err != nil {
		t.Errorf("sem .dem.info: info = %v, erro = %v; queria nada", info, err)
	}
	if err := os.WriteFile(demo+".info", []byte("isto não é um .dem.info"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LerInfo(demo); err == nil {
		t.Error("um .dem.info estragado devia dar erro")
	}
}

func TestPartidaDecididaPeloPlacar(t *testing.T) {
	premier := regras{maxRounds: 24, roundsOvertime: 6, limiteOvertimes: 1, overtime: true, conhecidas: true}
	semLimite := premier
	semLimite.limiteOvertimes = 0
	competitive := regras{maxRounds: 24, roundsOvertime: 6, overtime: false, conhecidas: true}
	wingman := regras{maxRounds: 16, roundsOvertime: 6, overtime: false, conhecidas: true}
	casos := []struct {
		nome string
		r    regras
		a, b int
		fim  bool
	}{
		{"13-7 (a Ancient das 22:45)", premier, 13, 7, true},
		{"12-7 ainda em jogo", premier, 12, 7, false},
		{"12-12 vai para o overtime", premier, 12, 12, false},
		{"16-14 vence no overtime", premier, 16, 14, true},
		{"15-14 ainda no overtime", premier, 15, 14, false},
		{"15-15 empata com limite de 1 overtime", premier, 15, 15, true},
		{"15-15 sem limite vai para outro overtime", semLimite, 15, 15, false},
		{"19-17 vence no segundo overtime", semLimite, 19, 17, true},
		{"12-12 empata sem overtime", competitive, 12, 12, true},
		{"13-11 sem overtime", competitive, 13, 11, true},
		{"9-5 no wingman", wingman, 9, 5, true},
		{"regras desconhecidas: só a fase do jogo decide", regras{}, 13, 0, false},
	}
	for _, c := range casos {
		if got := c.r.decidida(c.a, c.b); got != c.fim {
			t.Errorf("%s: decidida = %v, queria %v", c.nome, got, c.fim)
		}
	}
}

func TestRegrasLidasDaDemo(t *testing.T) {
	r := regrasDaPartida(map[string]string{"mp_maxrounds": "24", "mp_overtime_enable": "true", "mp_overtime_limit": "1"})
	if want := (regras{maxRounds: 24, roundsOvertime: 6, limiteOvertimes: 1, overtime: true, conhecidas: true}); r != want {
		t.Errorf("regras = %+v, queria %+v", r, want)
	}
	if regrasDaPartida(map[string]string{"mp_maxrounds": "24"}).conhecidas {
		t.Error("sem mp_overtime_enable as regras não podem ser dadas como conhecidas")
	}
}
