// Package analise calcula as métricas a partir dos eventos.
//
// Regra de ouro: nada aqui olha para a demo. Só usamos o que está no JSON, então
// qualquer número pode ser recalculado depois a partir do próprio arquivo.
package analise

import (
	"math"
	"sort"

	"csdemo/src/modelo"
)

// Padrao são os limites definidos no guia.
var Padrao = modelo.Parametros{
	TradeMaxS:           5,
	MortePrecoceS:       30,
	PrimeiroTiroPausaS:  0.4,
	TiroParadoFracao:    0.34,
	CompraEcoAbaixoDe:   5000,
	CompraFullAPartirDe: 20000,
}

// velocidadeMaxima dos rifles, com a arma na mão e sem scope.
var velocidadeMaxima = map[string]float64{
	"AK-47": 215, "M4A4": 225, "M4A1-S": 225, "Galil AR": 215, "FAMAS": 220, "SG 553": 210, "AUG": 220,
}

// Calcular preenche openings, trades, compra, summary e focus.
func Calcular(p *modelo.Partida) {
	classificarCompras(p)
	marcarOpenings(p)
	marcarTrades(p)

	c := novoContexto(p)
	p.Summary = []modelo.Resumo{}
	for _, j := range p.Players {
		if !j.Bot {
			p.Summary = append(p.Summary, c.resumo(j))
		}
	}
	p.Focus = c.foco(p.Metadata.JogadorAnalisado)
}

// classificarCompras separa eco, force e full pelo valor do equipamento do time.
func classificarCompras(p *modelo.Partida) {
	type chave struct {
		round int
		lado  string
	}
	total := map[chave]int{}
	maiorPatrimonio := map[int]int{}
	for _, e := range p.Economy {
		total[chave{e.Round, e.Lado}] += e.ValorEquipamento
		maiorPatrimonio[e.Round] = max(maiorPatrimonio[e.Round], e.Dinheiro+e.ValorEquipamento)
	}
	compra := func(round int, lado string) modelo.Texto {
		v, ok := total[chave{round, lado}]
		switch {
		case !ok:
			return ""
		case maiorPatrimonio[round] <= 1500: // $800 + pistola inicial: ninguém tem mais que isso
			return "pistol"
		case v < p.Metadata.Parametros.CompraEcoAbaixoDe:
			return "eco"
		case v < p.Metadata.Parametros.CompraFullAPartirDe:
			return "force"
		}
		return "full"
	}
	for i := range p.Rounds {
		r := &p.Rounds[i]
		r.CompraCT, r.CompraTR = compra(r.Numero, modelo.CT), compra(r.Numero, modelo.TR)
	}
}

func marcarOpenings(p *modelo.Partida) {
	visto := map[int]bool{}
	for i := range p.Kills {
		k := &p.Kills[i]
		k.Opening = k.Tipo == modelo.TipoKill && !k.PosRound && !visto[k.Round]
		if k.Opening {
			visto[k.Round] = true
		}
	}
}

// marcarTrades: a morte foi trocada se um teammate da vítima matou o killer em até 5 s.
func marcarTrades(p *modelo.Partida) {
	limite := p.Metadata.Parametros.TradeMaxS
	for i := range p.Kills {
		k := &p.Kills[i]
		k.Trocada, k.TrocadaPor, k.TempoTrocaS, k.Trade = false, "", nil, false
	}
	for i := range p.Kills {
		k := &p.Kills[i]
		if k.Tipo != modelo.TipoKill {
			continue
		}
		for n := i + 1; n < len(p.Kills); n++ {
			v := &p.Kills[n]
			tempo := float64(v.Tick-k.Tick) / p.Metadata.Tickrate
			if v.Round != k.Round || tempo > limite {
				break
			}
			if v.Tipo == modelo.TipoKill && v.Vitima == string(k.Killer) && string(v.KillerLado) == k.VitimaLado {
				t := arredondar(tempo, 3)
				k.Trocada, k.TrocadaPor, k.TempoTrocaS = true, v.Killer, &t
				v.Trade = true
				break
			}
		}
	}
}

// ---------------------------------------------------------------- contexto

type clutch struct {
	round   int
	jogador string
	x       int
	venceu  bool
}

// contexto organiza os eventos para não percorrer tudo de novo a cada jogador.
type contexto struct {
	p        *modelo.Partida
	rounds   map[int]modelo.Round
	lado     map[int]map[string]string // round -> jogador -> lado
	clutches []clutch
	primeiro map[int]bool // índice em p.Shots -> é "primeiro tiro"
}

func novoContexto(p *modelo.Partida) *contexto {
	c := &contexto{p: p, rounds: map[int]modelo.Round{}, lado: map[int]map[string]string{}, primeiro: map[int]bool{}}
	for _, r := range p.Rounds {
		c.rounds[r.Numero] = r
		c.lado[r.Numero] = map[string]string{}
	}
	for _, e := range p.Economy {
		c.lado[e.Round][e.Jogador] = e.Lado
	}
	c.acharClutches()
	c.acharPrimeirosTiros()
	return c
}

// acharClutches: o jogador é o último vivo do time contra 1 ou mais inimigos.
func (c *contexto) acharClutches() {
	for _, r := range c.p.Rounds {
		vivos := map[string]map[string]bool{modelo.CT: {}, modelo.TR: {}}
		for jog, lado := range c.lado[r.Numero] {
			vivos[lado][jog] = true
		}
		feito := map[string]bool{}
		for _, k := range c.p.Kills {
			// A explosão da bomba pode matar vários de uma vez, mas com o round já
			// decidido: quem sobra dela não estava em clutch.
			if k.Round != r.Numero || k.PosRound || k.Tipo == modelo.TipoBomba {
				continue
			}
			delete(vivos[k.VitimaLado], k.Vitima)
			for _, lado := range []string{modelo.CT, modelo.TR} {
				x := len(vivos[outro(lado)])
				if feito[lado] || len(vivos[lado]) != 1 || x == 0 {
					continue
				}
				feito[lado] = true
				for jog := range vivos[lado] { // só tem um
					c.clutches = append(c.clutches, clutch{r.Numero, jog, x, string(r.VencedorLado) == lado})
				}
			}
		}
	}
}

// acharPrimeirosTiros: disparo depois de 0,4 s ou mais sem atirar.
func (c *contexto) acharPrimeirosTiros() {
	type ultimo struct{ round, tick int }
	ant := map[string]ultimo{}
	for i, t := range c.p.Shots {
		if t.Arma == "Zeus x27" {
			continue
		}
		u, ok := ant[t.Jogador]
		pausa := float64(t.Tick-u.tick) / c.p.Metadata.Tickrate
		c.primeiro[i] = !ok || u.round != t.Round || pausa >= c.p.Metadata.Parametros.PrimeiroTiroPausaS
		ant[t.Jogador] = ultimo{t.Round, t.Tick}
	}
}

// ---------------------------------------------------------------- summary

func (c *contexto) resumo(j modelo.Jogador) modelo.Resumo {
	r := modelo.Resumo{Jogador: j.SteamID, Nickname: j.Nickname, Time: j.Time}
	r.Total = c.metricas(j.SteamID, "")
	r.CT = c.metricas(j.SteamID, modelo.CT)
	r.TR = c.metricas(j.SteamID, modelo.TR)
	r.PorArma = c.porArma(j.SteamID)
	return r
}

// metricas calcula tudo de um jogador. Com lado vazio, considera a partida inteira.
//
// Ações feitas controlando um bot (ViaBot) ficam fora: não são do jogador.
func (c *contexto) metricas(jog, lado string) modelo.Metricas {
	var m modelo.Metricas
	vale := func(ladoDoEvento string) bool { return lado == "" || ladoDoEvento == lado }

	killsNoRound := map[int]int{}
	var somaSuporte float64
	for _, k := range c.p.Kills {
		if string(k.Killer) == jog && vale(string(k.KillerLado)) && !k.ViaBot {
			switch k.Tipo {
			case modelo.TipoKill:
				m.Kills++
				killsNoRound[k.Round]++
				m.Headshots += um(k.Headshot)
				m.OpeningKills += um(k.Opening)
				m.TradeKills += um(k.Trade)
			case modelo.TipoTeamKill:
				m.TeamKills++
			}
		}
		if string(k.Assister) == jog && vale(outro(k.VitimaLado)) {
			m.Assists++
			m.FlashAssists += um(k.FlashAssist)
		}
		if k.Vitima == jog && vale(k.VitimaLado) {
			m.Deaths++
			m.OpeningDeaths += um(k.Opening)
			m.MortesTroca += um(k.Trocada)
			m.MortesPrecoces += um(c.precoce(k))
			if k.Suporte != nil {
				m.MortesComSuporte++
				somaSuporte += k.Suporte.DistanciaM
			}
		}
	}
	for _, n := range killsNoRound {
		switch n {
		case 2:
			m.Multikills.K2++
		case 3:
			m.Multikills.K3++
		case 4:
			m.Multikills.K4++
		case 5:
			m.Multikills.K5++
		}
	}

	for _, r := range c.p.Rounds {
		l, participou := c.lado[r.Numero][jog]
		if !r.Jogado || !participou || !vale(l) {
			continue
		}
		m.Rounds++
		if len(c.kast(jog, r.Numero)) > 0 {
			m.KASTRounds++
		}
	}

	dano, utility := 0, 0
	for _, d := range c.p.Damage {
		if string(d.Autor) == jog && d.Relacao == modelo.Inimigo && vale(string(d.AutorLado)) && !d.ViaBot {
			dano += d.VidaTirada
			if d.Utility {
				utility += d.VidaTirada
			}
		}
	}
	m.Dano, m.UtilityDamage = &dano, &utility
	m.ADR = razao(float64(dano), m.Rounds, 1)
	m.KASTPct = razao(100*float64(m.KASTRounds), m.Rounds, 1)
	m.Rating20 = rating20(m.Kills, m.Deaths, m.Assists, dano, m.KASTRounds, m.Rounds)
	m.HeadshotPct = razao(100*float64(m.Headshots), m.Kills, 1)
	m.KD = razao(float64(m.Kills), m.Deaths, 2)
	m.SuporteMedioM = razao(somaSuporte, m.MortesComSuporte, 2)

	m.Clutches = []modelo.Clutches{}
	porX := map[int]*modelo.Clutches{}
	for _, cl := range c.clutches {
		if cl.jogador != jog || !vale(c.lado[cl.round][jog]) {
			continue
		}
		if porX[cl.x] == nil {
			porX[cl.x] = &modelo.Clutches{X: cl.x}
		}
		porX[cl.x].Tentativas++
		porX[cl.x].Vitorias += um(cl.venceu)
	}
	for x := 1; x <= 10; x++ {
		if porX[x] != nil {
			m.Clutches = append(m.Clutches, *porX[x])
		}
	}

	inimigos, teammates, tempo := 0, 0, 0.0
	for _, g := range c.p.Grenades {
		if string(g.Autor) != jog || !vale(string(g.AutorLado)) || g.ViaBot {
			continue
		}
		switch g.Tipo {
		case "he":
			m.GranadasLancadas.HE++
		case "flash":
			m.GranadasLancadas.Flash++
		case "smoke":
			m.GranadasLancadas.Smoke++
		case "decoy":
			m.GranadasLancadas.Decoy++
		default:
			m.GranadasLancadas.Fogo++
		}
		for _, v := range g.Cegados {
			switch v.Relacao {
			case modelo.Inimigo:
				inimigos++
				tempo += v.DuracaoS
			case modelo.Teammate:
				teammates++
			}
		}
	}
	tempo = arredondar(tempo, 2)
	m.InimigosCegados, m.TeammatesCegados, m.CegueiraInimigosS = &inimigos, &teammates, &tempo

	tiros, certos, primeiros, primeirosCertos, rifle, parado := 0, 0, 0, 0, 0, 0
	for i, t := range c.p.Shots {
		if t.Jogador != jog || !vale(t.Lado) || t.ViaBot {
			continue
		}
		tiros++
		certos += um(t.Acertou)
		if c.primeiro[i] {
			primeiros++
			primeirosCertos += um(t.Acertou)
		}
		if vmax, ok := velocidadeMaxima[t.Arma]; ok && t.Velocidade != nil {
			rifle++
			parado += um(*t.Velocidade <= vmax*c.p.Metadata.Parametros.TiroParadoFracao)
		}
	}
	m.Tiros, m.TirosAcertados, m.PrimeirosTiros, m.TirosRifle = &tiros, &certos, &primeiros, &rifle
	m.PrimeirosTirosPct = razao(100*float64(primeirosCertos), primeiros, 1)
	m.TirosRifleParadoPct = razao(100*float64(parado), rifle, 1)
	return m
}

func (c *contexto) precoce(k modelo.Kill) bool {
	return !k.PosRound && k.Segundos <= c.p.Metadata.Parametros.MortePrecoceS
}

// kast devolve por que o round conta para o KAST: K, A, S ou T. Vazio = não conta.
func (c *contexto) kast(jog string, round int) []string {
	matou, assistiu, morreu, trocado := false, false, false, false
	for _, k := range c.p.Kills {
		if k.Round != round {
			continue
		}
		matou = matou || (string(k.Killer) == jog && k.Tipo == modelo.TipoKill && !k.ViaBot)
		assistiu = assistiu || string(k.Assister) == jog
		if k.Vitima == jog {
			morreu = true
			trocado = trocado || k.Trocada
		}
	}
	motivos := []string{}
	for _, m := range []struct {
		vale  bool
		letra string
	}{{matou, "K"}, {assistiu, "A"}, {!morreu, "S"}, {trocado, "T"}} {
		if m.vale {
			motivos = append(motivos, m.letra)
		}
	}
	return motivos
}

func (c *contexto) porArma(jog string) []modelo.MetricaArma {
	porNome := map[string]*modelo.MetricaArma{}
	pegar := func(nome string) *modelo.MetricaArma {
		if porNome[nome] == nil {
			porNome[nome] = &modelo.MetricaArma{Arma: nome}
		}
		return porNome[nome]
	}
	for _, k := range c.p.Kills {
		if string(k.Killer) == jog && k.Tipo == modelo.TipoKill && !k.ViaBot {
			a := pegar(k.Arma)
			a.Kills++
			a.Headshots += um(k.Headshot)
		}
	}
	for _, d := range c.p.Damage {
		if string(d.Autor) == jog && d.Relacao == modelo.Inimigo && !d.ViaBot {
			pegar(d.Arma).Dano += d.VidaTirada
		}
	}
	for _, t := range c.p.Shots {
		if t.Jogador == jog && !t.ViaBot {
			a := pegar(t.Arma)
			a.Tiros++
			a.Acertos += um(t.Acertou)
		}
	}
	r := []modelo.MetricaArma{}
	for _, a := range porNome {
		r = append(r, *a)
	}
	sort.Slice(r, func(i, j int) bool {
		if r[i].Dano != r[j].Dano {
			return r[i].Dano > r[j].Dano
		}
		return r[i].Arma < r[j].Arma
	})
	return r
}

// ---------------------------------------------------------------- focus

func (c *contexto) foco(jog string) modelo.Foco {
	f := modelo.Foco{Jogador: jog, Rounds: []modelo.FocoRound{}}
	for _, j := range c.p.Players {
		if j.SteamID == jog {
			f.Encontrado, f.Nickname = true, modelo.Texto(j.Nickname)
		}
	}
	for _, e := range c.p.Economy {
		if e.Jogador != jog {
			continue
		}
		r := c.rounds[e.Round]
		x := modelo.FocoRound{
			Round: e.Round, Lado: e.Lado, CondicaoVitoria: r.CondicaoVitoria,
			Dinheiro: e.Dinheiro, ValorEquipamento: e.ValorEquipamento, Armas: e.Armas, Granadas: e.Granadas,
			CompraTime: r.CompraCT, KASTMotivos: c.kast(jog, e.Round),
		}
		if e.Lado == modelo.TR {
			x.CompraTime = r.CompraTR
		}
		x.KAST = len(x.KASTMotivos) > 0
		switch {
		case r.VencedorLado == "":
			x.Resultado = "indefinido"
		case string(r.VencedorLado) == e.Lado:
			x.Resultado = "vitoria"
		default:
			x.Resultado = "derrota"
		}

		for _, k := range c.p.Kills {
			if k.Round != e.Round {
				continue
			}
			if string(k.Killer) == jog && k.Tipo == modelo.TipoKill && !k.ViaBot {
				x.Kills++
				if k.Opening {
					x.Opening = "kill"
				}
			}
			x.Assists += um(string(k.Assister) == jog)
			if k.Vitima == jog {
				x.Morreu = true
				if k.Opening {
					x.Opening = "death"
				}
				x.Morte = &modelo.FocoMorte{
					Tick: k.Tick, Segundos: k.Segundos, Precoce: c.precoce(k), Killer: k.Killer, Arma: k.Arma,
					DistanciaM: k.DistanciaM, Suporte: k.Suporte, Trocada: k.Trocada, TempoTrocaS: k.TempoTrocaS, PosRound: k.PosRound,
				}
				if k.PosVitima != nil {
					x.Morte.Local = k.PosVitima.Local
				}
			}
		}
		for _, d := range c.p.Damage {
			if d.Round == e.Round && string(d.Autor) == jog && d.Relacao == modelo.Inimigo && !d.ViaBot {
				x.Dano += d.VidaTirada
				if d.Utility {
					x.UtilityDamage += d.VidaTirada
				}
			}
		}
		for _, g := range c.p.Grenades {
			if g.Round == e.Round && string(g.Autor) == jog && !g.ViaBot {
				for _, v := range g.Cegados {
					x.InimigosCegados += um(v.Relacao == modelo.Inimigo)
				}
			}
		}
		for _, cl := range c.clutches {
			if cl.round == e.Round && cl.jogador == jog {
				x.Clutch = &modelo.FocoClutch{X: cl.x, Venceu: cl.venceu}
			}
		}
		f.Rounds = append(f.Rounds, x)
	}
	return f
}

// ---------------------------------------------------------------- utilidades

func outro(lado string) string {
	if lado == modelo.CT {
		return modelo.TR
	}
	return modelo.CT
}

func um(b bool) int {
	if b {
		return 1
	}
	return 0
}

// razao divide e arredonda. Sem divisor não existe resultado: devolve nil (null).
// rating20 aproxima o Rating 2.0 da HLTV, cuja fórmula nunca foi publicada. É a
// regressão da comunidade (flashed.gg, "Reverse engineering HLTV rating"), a
// mesma que o CS Demo Manager usa:
//
//	impact = 2,13·KPR + 0,42·APR − 0,41
//	rating = 0,0073·KAST% + 0,3591·KPR − 0,5329·DPR + 0,2372·impact + 0,0032·ADR + 0,1587
//
// Como no CS Demo Manager, um resultado negativo vira 0.
func rating20(kills, deaths, assists, dano, kastRounds, rounds int) *float64 {
	if rounds == 0 {
		return nil
	}
	n := float64(rounds)
	kpr, dpr, apr := float64(kills)/n, float64(deaths)/n, float64(assists)/n
	adr, kast := float64(dano)/n, 100*float64(kastRounds)/n
	impact := 2.13*kpr + 0.42*apr - 0.41
	r := 0.0073*kast + 0.3591*kpr - 0.5329*dpr + 0.2372*impact + 0.0032*adr + 0.1587
	r = arredondar(max(r, 0), 2)
	return &r
}

func razao(valor float64, divisor, casas int) *float64 {
	if divisor == 0 {
		return nil
	}
	r := arredondar(valor/float64(divisor), casas)
	return &r
}

func arredondar(v float64, casas int) float64 {
	p := math.Pow(10, float64(casas))
	return math.Round(v*p) / p
}
