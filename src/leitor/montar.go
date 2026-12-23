package leitor

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/golang/geo/r3"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/events"

	"csdemo/src/modelo"
)

// montar roda depois que a demo acabou. Aqui resolvemos tudo o que depende de ver
// a partida inteira: quem é o time A, qual tiro causou qual dano, e assim por diante.
func (l *leitor) montar() (*modelo.Partida, *Conferencia, error) {
	completos := 0
	for _, r := range l.rodadas {
		if r.fimReal {
			completos++
		} else {
			// A demo acabou no meio deste round: os eventos ficam, mas ele não é divisor.
			r.Jogado = false
			r.CondicaoVitoria = "incompleto"
		}
	}
	if completos == 0 {
		return nil, nil, errors.New("a demo não tem nenhum round completo")
	}

	l.definirTimes()

	p := &modelo.Partida{
		Players: []modelo.Jogador{}, Rounds: []modelo.Round{}, Economy: []modelo.Economia{},
		Kills: []modelo.Kill{}, Grenades: []modelo.Granada{}, Damage: []modelo.Dano{}, Shots: []modelo.Tiro{},
	}
	semTiro := 0
	for _, r := range l.rodadas {
		semTiro += r.ligarTirosEDanos()
		r.ligarGranadasEDanos()
		for _, g := range r.granadas {
			if g.Detonou {
				g.PosDetonacao.Local = modelo.Texto(l.localMaisProximo(g.detonada))
			}
			p.Grenades = append(p.Grenades, g.Granada)
		}
		for _, d := range r.danos {
			p.Damage = append(p.Damage, d.Dano)
		}
		for _, t := range r.tiros {
			p.Shots = append(p.Shots, t.Tiro)
		}
		for _, e := range r.economia {
			e.Time = l.jogs[e.Jogador].Time
			p.Economy = append(p.Economy, e)
		}
		p.Kills = append(p.Kills, r.kills...)
		p.Rounds = append(p.Rounds, r.Round)
		if r.Jogado {
			l.meta.RoundsJogados++
		}
		l.meta.Overtime = l.meta.Overtime || r.Overtime > 0
	}
	if semTiro > 0 {
		l.avisar("%d dano(s) de arma sem o disparo correspondente: a arma pode estar com o nome do modelo padrão", semTiro)
	}
	if l.mortesFalsas > 0 {
		l.avisar("%d morte(s) descartada(s) por acontecerem depois do fim da partida", l.mortesFalsas)
	}
	for _, j := range l.jogs {
		if j.Time == "" {
			continue // conectou, mas não jogou nenhum round válido
		}
		if j.Desconexoes == nil {
			j.Desconexoes = []modelo.Desconexao{}
		}
		p.Players = append(p.Players, j.Jogador)
	}
	sort.Slice(p.Players, func(i, k int) bool {
		a, b := p.Players[i], p.Players[k]
		if a.Time != b.Time {
			return a.Time < b.Time
		}
		return a.SteamID < b.SteamID
	})

	l.meta.SchemaVersao, l.meta.ProgramaVersao = modelo.SchemaVersao, modelo.ProgramaVersao
	l.meta.Tickrate = arredondar(l.p.TickRate(), 2)
	l.meta.Plataforma = plataforma(l.meta.Servidor, l.conf.TiposRank)
	l.meta.PlataformaOrigem = "detectada na demo"
	l.meta.Placar = l.rodadas[len(l.rodadas)-1].PlacarDepois
	l.meta.TipoTermino = l.tipoTermino()
	l.meta.Unidades = modelo.Unidades{
		Posicao:    "unidades do mapa (1 = 0,0254 m)",
		Distancia:  "metros",
		Velocidade: "unidades do mapa por segundo, só no plano horizontal",
		Segundos:   "desde o fim do freeze do round; negativo durante o freeze",
	}
	p.Metadata = l.meta
	return p, &l.conf, nil
}

// definirTimes descobre, round a round, em que lado cada time está. O time A é
// quem começou de CT. O lado é sempre lido da demo, nunca deduzido do número do round.
func (l *leitor) definirTimes() {
	chaves := make([]string, 0, len(l.jogs))
	for k := range l.jogs {
		chaves = append(chaves, k)
	}
	sort.Strings(chaves)

	var anterior modelo.Placar
	for i, r := range l.rodadas {
		// Cada jogador já conhecido "vota" no lado em que o time A está.
		aCT, aTR := 0, 0
		for _, k := range chaves {
			j := l.jogs[k]
			switch {
			case j.Time == "" || j.lados[r.Numero] == "":
			case (j.Time == "A") == (j.lados[r.Numero] == modelo.CT):
				aCT++
			default:
				aTR++
			}
		}
		r.LadoA, r.LadoB = modelo.CT, modelo.TR
		if aTR > aCT {
			r.LadoA, r.LadoB = modelo.TR, modelo.CT
		}
		if aCT > 0 && aTR > 0 {
			l.conf.Lados = append(l.conf.Lados, fmt.Sprintf("round %d: jogadores do mesmo time em lados diferentes", r.Numero))
		}

		for _, k := range chaves {
			j := l.jogs[k]
			if ladoAgora := j.lados[r.Numero]; j.Time == "" && ladoAgora != "" {
				j.Time, j.LadoInicial = "B", modelo.TR
				if ladoAgora == r.LadoA {
					j.Time, j.LadoInicial = "A", modelo.CT
				}
			}
		}

		// Segunda checagem, independente: o placar que o jogo mostra em cada lado no
		// começo do round tem que ser o placar acumulado do time que está nele.
		if r.TickFimFreeze != nil && i > 0 && r.porTime(r.placarFreeze) != anterior {
			l.conf.Lados = append(l.conf.Lados, fmt.Sprintf("round %d: placar por lado não corresponde ao acumulado dos times", r.Numero))
		}

		r.PlacarAntes, r.PlacarDepois = anterior, anterior
		if r.fimReal {
			r.PlacarDepois = r.porTime(r.placarFim)
			if r.VencedorLado != "" {
				r.Vencedor = "B"
				if string(r.VencedorLado) == r.LadoA {
					r.Vencedor = "A"
				}
			}
			if r.TickFimFreeze != nil {
				s := arredondar(float64(*r.TickFim-*r.TickFimFreeze)/l.p.TickRate(), 3)
				r.DuracaoS = &s
			}
		}
		anterior = r.PlacarDepois
		l.conf.PlacarFinal = r.porTime(l.placarFinal)
	}
	l.meta.Times = modelo.Times{A: modelo.Time{LadoInicial: modelo.CT}, B: modelo.Time{LadoInicial: modelo.TR}}

	// O nome do time (só existe em algumas plataformas) é lido no fim, quando os lados já viraram.
	nomeCT := modelo.Texto(l.gs.TeamCounterTerrorists().ClanName())
	nomeTR := modelo.Texto(l.gs.TeamTerrorists().ClanName())
	if l.rodadas[len(l.rodadas)-1].LadoA == modelo.CT {
		l.meta.Times.A.Nome, l.meta.Times.B.Nome = nomeCT, nomeTR
	} else {
		l.meta.Times.A.Nome, l.meta.Times.B.Nome = nomeTR, nomeCT
	}
}

func (r *rodada) porTime(p placarLado) modelo.Placar {
	if r.LadoA == modelo.CT {
		return modelo.Placar{A: p.ct, B: p.tr}
	}
	return modelo.Placar{A: p.tr, B: p.ct}
}

// ligarTirosEDanos casa cada dano com o disparo do mesmo jogador no mesmo tick.
// Isso marca o tiro como certeiro e recupera o nome verdadeiro da arma.
func (r *rodada) ligarTirosEDanos() (semTiro int) {
	type chave struct {
		jogador string
		tick    int
	}
	porTick := map[chave][]*tiro{}
	for _, t := range r.tiros {
		k := chave{t.Jogador, t.Tick}
		porTick[k] = append(porTick[k], t)
	}
	for _, d := range r.danos {
		if d.Autor == "" || !buscarArma(d.armaBruta).atira() {
			continue
		}
		achou := false
		// O normal é tiro e dano no mesmo tick. Na rajada de Glock e FAMAS, o jogo
		// registra um disparo só, e as outras balas saem 3 e 6 ticks depois.
		atrasos := []int{0, 1, -1, 2}
		if d.armaBruta == "glock" || d.armaBruta == "famas" {
			atrasos = append(atrasos, 3, 4, 5, 6, 7)
		}
		for _, atraso := range atrasos {
			for _, t := range porTick[chave{string(d.Autor), d.Tick - atraso}] {
				if mesmaArma(d.Arma, t.Arma) {
					d.Arma, t.Acertou, achou = t.Arma, true, true
				}
			}
			if achou {
				break
			}
		}
		if !achou {
			semTiro++
		}
	}
	return semTiro
}

const ticksDeFogo = 64 * 10 // folga sobre os ~7 s que o fogo dura

// ligarGranadasEDanos decide o que é utility damage e de qual granada ele veio.
func (r *rodada) ligarGranadasEDanos() {
	for _, d := range r.danos {
		var origem *granada
		switch d.armaBruta {
		case "hegrenade":
			// A HE que só bate no corpo tira 1 ou 2 de vida sem explodir, e o jogo não
			// conta isso como utility. Só vale se ela detonou exatamente neste tick:
			// há casos reais de batida 1 tick antes da explosão.
			for _, g := range r.granadas {
				if g.Tipo == "he" && g.Autor == d.Autor && g.Detonou && *g.TickDetonacao == d.Tick {
					origem = g
				}
			}
			d.Utility = origem != nil
		case "inferno":
			d.Utility = true
			for _, g := range r.granadas {
				if g.Autor != d.Autor || !g.Detonou || (g.Tipo != "molotov" && g.Tipo != "incendiaria") {
					continue
				}
				if idade := d.Tick - *g.TickDetonacao; idade < 0 || idade > ticksDeFogo {
					continue
				}
				if origem == nil || g.detonada.Sub(d.pos).Norm() < origem.detonada.Sub(d.pos).Norm() {
					origem = g
				}
			}
			if origem != nil {
				d.Arma = armas[map[string]string{"molotov": "molotov", "incendiaria": "incgrenade"}[origem.Tipo]].Nome
			}
		}
		if d.Autor == "" && (strings.Contains(d.armaBruta, "c4") || (r.Explosao != nil && abs(d.Tick-r.Explosao.Tick) <= 1)) {
			d.Relacao, d.Arma = modelo.Bomba, "C4"
		}
		if origem != nil {
			origem.somar(d.Dano)
		}
	}
}

func (g *granada) somar(d modelo.Dano) {
	switch d.Relacao {
	case modelo.Inimigo:
		g.DanoInimigos += d.VidaTirada
	case modelo.Teammate:
		g.DanoTeammates += d.VidaTirada
	}
	for i := range g.Atingidos {
		if g.Atingidos[i].Jogador == d.Vitima {
			g.Atingidos[i].VidaTirada += d.VidaTirada
			return
		}
	}
	g.Atingidos = append(g.Atingidos, modelo.Atingido{Jogador: d.Vitima, Relacao: d.Relacao, VidaTirada: d.VidaTirada})
}

// ---------------------------------------------------------------- nome dos locais

const tamanhoCelula = 64

func celula(v r3.Vector) [3]int {
	f := func(x float64) int { return int(math.Floor(x / tamanhoCelula)) }
	return [3]int{f(v.X), f(v.Y), f(v.Z)}
}

// localMaisProximo estima o nome do lugar onde a granada detonou: é o nome que o
// jogo deu ao ponto mais próximo por onde algum jogador passou nesta partida.
func (l *leitor) localMaisProximo(v r3.Vector) string {
	const alcance = 6 // células, ou cerca de 10 metros
	c := celula(v)
	melhor, nome := math.MaxInt, ""
	for dx := -alcance; dx <= alcance; dx++ {
		for dy := -alcance; dy <= alcance; dy++ {
			for dz := -alcance; dz <= alcance; dz++ {
				d := dx*dx + dy*dy + dz*dz
				if d >= melhor {
					continue
				}
				if n := l.locais[[3]int{c[0] + dx, c[1] + dy, c[2] + dz}]; n != "" {
					melhor, nome = d, n
				}
			}
		}
	}
	if nome != "" {
		return nome
	}
	// Flash que estoura bem no alto: vale o lugar que está embaixo dela.
	melhorH, melhorV := alcance*alcance+1, math.MaxInt
	for k, n := range l.locais {
		h, alt := (k[0]-c[0])*(k[0]-c[0])+(k[1]-c[1])*(k[1]-c[1]), abs(k[2]-c[2])
		// O nome entra no desempate porque a ordem de um map em Go é aleatória.
		if h < melhorH || (h == melhorH && (alt < melhorV || (alt == melhorV && n < nome))) {
			melhorH, melhorV, nome = h, alt, n
		}
	}
	return nome
}

// ---------------------------------------------------------------- traduções

func plataforma(servidor string, tipos map[int]int) string {
	s := strings.ToLower(servidor)
	switch {
	case strings.Contains(s, "gamersclub"), strings.Contains(s, "gamers club"):
		return "gc"
	case strings.Contains(s, "faceit"):
		return "faceit"
	case strings.Contains(s, "valve") && tipos[11] > 0:
		return "premier"
	case strings.Contains(s, "valve") && tipos[12] > 0:
		return "competitive"
	case strings.Contains(s, "valve") && tipos[7] > 0:
		return "wingman"
	}
	return "desconhecida"
}

func nomeRank(tipo int) string {
	switch tipo {
	case 7:
		return "wingman"
	case 11:
		return "premier"
	case 12:
		return "competitive"
	}
	return "desconhecido"
}

func (l *leitor) tipoTermino() string {
	ultimo := l.rodadas[len(l.rodadas)-1]
	switch {
	case l.conf.Incompleta:
		return "incompleta"
	case strings.HasPrefix(ultimo.CondicaoVitoria, "rendicao"):
		return "rendicao"
	case ultimo.PlacarDepois.A == ultimo.PlacarDepois.B:
		return "empate"
	}
	return "normal"
}

func condicao(r events.RoundEndReason) string {
	switch r {
	case events.RoundEndReasonTargetBombed:
		return "bomba_explodiu"
	case events.RoundEndReasonBombDefused:
		return "bomba_desarmada"
	case events.RoundEndReasonCTWin:
		return "tr_eliminados"
	case events.RoundEndReasonTerroristsWin:
		return "ct_eliminados"
	case events.RoundEndReasonTargetSaved:
		return "tempo_esgotado"
	case events.RoundEndReasonTerroristsSurrender:
		return "rendicao_tr"
	case events.RoundEndReasonCTSurrender:
		return "rendicao_ct"
	case events.RoundEndReasonHostagesRescued:
		return "refens_resgatados"
	case events.RoundEndReasonHostagesNotRescued:
		return "refens_nao_resgatados"
	case events.RoundEndReasonDraw:
		return "empate"
	}
	return fmt.Sprintf("outra_%d", r)
}

func parteCorpo(grupo int32) string {
	nomes := map[events.HitGroup]string{
		events.HitGroupGeneric: "generico", events.HitGroupHead: "cabeca", events.HitGroupChest: "peito",
		events.HitGroupStomach: "estomago", events.HitGroupLeftArm: "braco_esquerdo",
		events.HitGroupRightArm: "braco_direito", events.HitGroupLeftLeg: "perna_esquerda",
		events.HitGroupRightLeg: "perna_direita", events.HitGroupNeck: "pescoco", events.HitGroupGear: "equipamento",
	}
	if n, ok := nomes[events.HitGroup(grupo)]; ok {
		return n
	}
	return "desconhecida"
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
