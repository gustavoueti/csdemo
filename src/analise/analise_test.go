package analise

import (
	"slices"
	"testing"

	"csdemo/src/modelo"
)

// Os testes usam 64 ticks por segundo e dois times de cinco: c1..c5 (CT) e t1..t5 (TR).

func partida(rounds int, kills ...modelo.Kill) *modelo.Partida {
	p := &modelo.Partida{Kills: kills}
	p.Metadata.Tickrate, p.Metadata.Parametros, p.Metadata.JogadorAnalisado = 64, Padrao, "c1"
	for n := 1; n <= rounds; n++ {
		p.Rounds = append(p.Rounds, modelo.Round{Numero: n, Jogado: true, LadoA: modelo.CT, LadoB: modelo.TR, VencedorLado: modelo.CT, Vencedor: "A"})
	}
	for _, x := range []struct{ prefixo, lado, time string }{{"c", modelo.CT, "A"}, {"t", modelo.TR, "B"}} {
		for i := 1; i <= 5; i++ {
			id := x.prefixo + string(rune('0'+i))
			p.Players = append(p.Players, modelo.Jogador{SteamID: id, Nickname: id, Time: x.time})
			for n := 1; n <= rounds; n++ {
				p.Economy = append(p.Economy, modelo.Economia{Round: n, Jogador: id, Time: x.time, Lado: x.lado})
			}
		}
	}
	return p
}

func kill(round int, seg float64, killer, vitima string) modelo.Kill {
	lado := func(id string) string {
		if id[0] == 'c' {
			return modelo.CT
		}
		return modelo.TR
	}
	return modelo.Kill{
		Round: round, Tick: round*100000 + int(seg*64), Segundos: seg, Tipo: modelo.TipoKill,
		Killer: modelo.Texto(killer), KillerLado: modelo.Texto(lado(killer)), Vitima: vitima, VitimaLado: lado(vitima),
	}
}

func resumoDe(p *modelo.Partida, id string) modelo.Metricas {
	for _, r := range p.Summary {
		if r.Jogador == id {
			return r.Total
		}
	}
	return modelo.Metricas{}
}

func TestTradeRespeitaOLimiteDe5Segundos(t *testing.T) {
	casos := []struct {
		nome    string
		demora  float64
		trocada bool
	}{{"1 segundo", 1, true}, {"exatamente 5", 5, true}, {"passou de 5", 5.1, false}}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := partida(1, kill(1, 10, "t1", "c1"), kill(1, 10+c.demora, "c2", "t1"))
			Calcular(p)
			if p.Kills[0].Trocada != c.trocada || p.Kills[1].Trade != c.trocada {
				t.Errorf("trocada = %v, queria %v", p.Kills[0].Trocada, c.trocada)
			}
		})
	}
}

func TestTradeNaoAtravessaRounds(t *testing.T) {
	a, b := kill(1, 10, "t1", "c1"), kill(2, 0, "c2", "t1")
	b.Tick = a.Tick + 64
	p := partida(2, a, b)
	Calcular(p)
	if p.Kills[0].Trocada {
		t.Error("uma kill de outro round não pode ser trade")
	}
}

func TestKAST(t *testing.T) {
	assist := kill(1, 22, "c3", "t2")
	assist.Assister = "c4"
	p := partida(1,
		kill(1, 10, "t1", "c1"), // c1 morre e é trocado por c2
		kill(1, 12, "c2", "t1"),
		kill(1, 20, "t2", "c5"), // c5 morre e também é trocado, por c3 com assist de c4
		assist,
		kill(1, 40, "t3", "c4"),
	)
	Calcular(p)
	c := novoContexto(p)
	for id, quer := range map[string][]string{
		"c1": {"T"}, "c2": {"K", "S"}, "c3": {"K", "S"}, "c4": {"A"}, "c5": {"T"}, "t1": {"K"}, "t4": {"S"},
	} {
		if tem := c.kast(id, 1); !slices.Equal(tem, quer) {
			t.Errorf("KAST de %s = %v, queria %v", id, tem, quer)
		}
	}
}

func TestClutch1v2Vencido(t *testing.T) {
	p := partida(1,
		kill(1, 5, "c5", "t5"), kill(1, 6, "c5", "t4"), kill(1, 7, "c5", "t3"),
		kill(1, 10, "t1", "c2"), kill(1, 11, "t1", "c3"), kill(1, 12, "t1", "c4"), kill(1, 13, "t1", "c5"),
		kill(1, 20, "c1", "t1"), kill(1, 21, "c1", "t2"),
	)
	Calcular(p)
	if cl := resumoDe(p, "c1").Clutches; len(cl) != 1 || cl[0] != (modelo.Clutches{X: 2, Tentativas: 1, Vitorias: 1}) {
		t.Errorf("clutches de c1 = %+v, queria um 1v2 vencido", cl)
	}
	// t2 também ficou sozinho, num 1v1 perdido.
	if cl := resumoDe(p, "t2").Clutches; len(cl) != 1 || cl[0] != (modelo.Clutches{X: 1, Tentativas: 1}) {
		t.Errorf("clutches de t2 = %+v, queria um 1v1 perdido", cl)
	}
}

func TestExplosaoDaBombaNaoCriaClutch(t *testing.T) {
	var ks []modelo.Kill
	for _, v := range []string{"c1", "c2", "c3", "c4"} {
		k := kill(1, 80, "t1", v)
		k.Tipo, k.Killer, k.KillerLado = modelo.TipoBomba, "", ""
		ks = append(ks, k)
	}
	p := partida(1, ks...)
	Calcular(p)
	if cl := resumoDe(p, "c5").Clutches; len(cl) != 0 {
		t.Errorf("c5 = %+v, não deveria ter clutch", cl)
	}
}

func TestOpeningIgnoraTeamKillEMorteSemAutor(t *testing.T) {
	tk := kill(1, 1, "c2", "c3")
	tk.Tipo = modelo.TipoTeamKill
	p := partida(1, tk, kill(1, 9, "t1", "c1"))
	Calcular(p)
	if p.Kills[0].Opening || !p.Kills[1].Opening {
		t.Error("a opening deveria ser a primeira kill entre inimigos")
	}
	if m := resumoDe(p, "c2"); m.Kills != 0 || m.TeamKills != 1 {
		t.Errorf("team kill contou como kill: %+v", m)
	}
}

func TestRoundDaRendicaoNaoEntraNoDivisor(t *testing.T) {
	p := partida(3)
	p.Rounds[2].Jogado = false
	p.Damage = []modelo.Dano{{Round: 1, Autor: "c1", AutorLado: modelo.CT, Vitima: "t1", Relacao: modelo.Inimigo, VidaTirada: 100}}
	Calcular(p)
	if m := resumoDe(p, "c1"); m.Rounds != 2 || *m.ADR != 50 {
		t.Errorf("rounds = %d e ADR = %v, queria 2 e 50", m.Rounds, *m.ADR)
	}
}

func TestDanoEmTeammateNaoEntraNoADR(t *testing.T) {
	p := partida(1)
	p.Damage = []modelo.Dano{{Round: 1, Autor: "c1", AutorLado: modelo.CT, Vitima: "c2", Relacao: modelo.Teammate, VidaTirada: 80}}
	Calcular(p)
	if m := resumoDe(p, "c1"); *m.Dano != 0 {
		t.Errorf("dano = %d, queria 0", *m.Dano)
	}
}

func TestPrimeiroTiroPedePausaDe400ms(t *testing.T) {
	p := partida(1)
	for _, tick := range []int{0, 6, 12, 12 + 25, 12 + 25 + 26} { // 25 ticks = 0,39 s; 26 = 0,41 s
		p.Shots = append(p.Shots, modelo.Tiro{Round: 1, Tick: tick, Jogador: "c1", Lado: modelo.CT, Arma: "AK-47"})
	}
	Calcular(p)
	if n := *resumoDe(p, "c1").PrimeirosTiros; n != 2 {
		t.Errorf("primeiros tiros = %d, queria 2", n)
	}
}

func TestAcaoControlandoBotNaoConta(t *testing.T) {
	k := kill(1, 10, "c1", "t1")
	k.ViaBot = true
	p := partida(1, k)
	Calcular(p)
	if m := resumoDe(p, "c1"); m.Kills != 0 {
		t.Errorf("kills = %d, a kill feita com o bot não é do jogador", m.Kills)
	}
}

// Os números são os de um jogador real (Daigor, 10/16/3 em 20 rounds, ADR 56,5,
// KAST 60%) e o resultado é o que o CS Demo Manager mostrou para ele: 0,70104.
func TestRating20(t *testing.T) {
	if r := rating20(10, 16, 3, 1130, 12, 20); r == nil || *r != 0.70 {
		t.Errorf("rating = %v, queria 0.70", r)
	}
	if r := rating20(0, 9, 0, 0, 0, 9); r == nil || *r != 0 {
		t.Errorf("uma partida sem nada fica em %v; o rating não pode ser negativo", r)
	}
	if r := rating20(0, 0, 0, 0, 0, 0); r != nil {
		t.Errorf("sem rounds o rating devia ser null, veio %v", *r)
	}
}
