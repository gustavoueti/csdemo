package analise

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"csdemo/src/leitor"
	"csdemo/src/modelo"
)

// Avaliar roda as conferências automáticas (critérios 1 a 5 do guia), decide se a
// partida entra na análise de evolução e declara a natureza de cada métrica.
func Avaliar(p *modelo.Partida, conf *leitor.Conferencia) {
	q := &p.Quality
	q.Avisos = append([]string{}, conf.Avisos...)
	q.Validacoes = []modelo.Validacao{
		validarPlacar(p, conf),
		validarTotais(p, "kills_mortes_assists_headshots", func(m modelo.Metricas, t modelo.Totais) []par {
			return []par{{"kills", m.Kills, t.Kills}, {"mortes", m.Deaths, t.Deaths}, {"assists", m.Assists, t.Assists}, {"headshots", m.Headshots, t.Headshots}}
		}),
		validarTotais(p, "dano_e_utility", func(m modelo.Metricas, t modelo.Totais) []par {
			return []par{{"dano", *m.Dano, t.Dano}, {"utility damage", *m.UtilityDamage, t.UtilityDamage}}
		}),
		validacao("lado_em_todos_os_rounds", conf.Lados),
		validarVitorias(p, conf),
	}
	if conf.Plataforma != nil {
		q.Validacoes = append(q.Validacoes, validarPlataforma(p, conf.Plataforma))
	}
	q.Confiavel = true
	for _, v := range q.Validacoes {
		q.Confiavel = q.Confiavel && v.OK
	}

	if conf.Incompleta {
		q.Avisos = append(q.Avisos, "demo incompleta: a gravação termina antes do fim da partida")
	}
	if !p.Focus.Encontrado {
		q.Avisos = append(q.Avisos, fmt.Sprintf("o jogador analisado (%s) não está nesta partida", p.Focus.Jogador))
	}
	if p.Metadata.Plataforma == "desconhecida" {
		q.Avisos = append(q.Avisos, "plataforma não identificada; informe em um arquivo .meta.json ao lado da demo")
	}

	q.Metricas = declararMetricas()
	anularSemEvento(p, conf)
	decidirElegibilidade(p, conf)
}

type par struct {
	nome           string
	nosso, oficial int
}

func validacao(nome string, diferencas []string) modelo.Validacao {
	if diferencas == nil {
		diferencas = []string{}
	}
	return modelo.Validacao{Nome: nome, OK: len(diferencas) == 0, Diferencas: diferencas}
}

func validarPlacar(p *modelo.Partida, conf *leitor.Conferencia) modelo.Validacao {
	var dif []string
	if p.Metadata.Placar != conf.PlacarFinal {
		dif = append(dif, fmt.Sprintf("placar: JSON %v, jogo %v", p.Metadata.Placar, conf.PlacarFinal))
	}
	completos := 0
	for _, r := range p.Rounds {
		completos += um(r.TickFim != nil)
		if r.TickFim != nil && !r.Jogado && !strings.HasPrefix(r.CondicaoVitoria, "rendicao") {
			dif = append(dif, fmt.Sprintf("round %d terminou, mas não foi contado como jogado", r.Numero))
		}
	}
	if completos != conf.RoundsJogo {
		dif = append(dif, fmt.Sprintf("rounds: JSON %d, jogo %d", completos, conf.RoundsJogo))
	}
	return validacao("placar_e_rounds", dif)
}

func validarTotais(p *modelo.Partida, nome string, pares func(modelo.Metricas, modelo.Totais) []par) modelo.Validacao {
	var dif []string
	totais := map[string]*modelo.Totais{}
	for _, j := range p.Players {
		totais[j.SteamID] = j.TotaisDoJogo
	}
	for _, r := range p.Summary {
		t := totais[r.Jogador]
		if t == nil {
			dif = append(dif, fmt.Sprintf("%s: o jogo não informou os totais", r.Nickname))
			continue
		}
		for _, x := range pares(r.Total, *t) {
			if x.nosso != x.oficial {
				dif = append(dif, fmt.Sprintf("%s: %s pelos eventos %d, no jogo %d", r.Nickname, x.nome, x.nosso, x.oficial))
			}
		}
	}
	return validacao(nome, dif)
}

func validarVitorias(p *modelo.Partida, conf *leitor.Conferencia) modelo.Validacao {
	var v modelo.Placar
	for _, r := range p.Rounds {
		v.A += um(r.Vencedor == "A")
		v.B += um(r.Vencedor == "B")
	}
	var dif []string
	if v != conf.PlacarFinal {
		dif = append(dif, fmt.Sprintf("vitórias somadas %v, placar final %v", v, conf.PlacarFinal))
	}
	return validacao("vitorias_somam_o_placar", dif)
}

func decidirElegibilidade(p *modelo.Partida, conf *leitor.Conferencia) {
	motivos := []string{}
	switch p.Metadata.Plataforma {
	case "premier", "gc", "faceit":
	case "desconhecida":
		motivos = append(motivos, "plataforma desconhecida")
	default:
		motivos = append(motivos, "partida "+p.Metadata.Plataforma+" fica fora da análise de evolução")
	}
	if p.Metadata.Mapa == "de_cbble" || p.Metadata.Mapa == "de_cobblestone" {
		motivos = append(motivos, "o mapa Cobblestone fica fora da análise de evolução")
	}
	if conf.Incompleta {
		motivos = append(motivos, "demo incompleta")
	}
	if !p.Focus.Encontrado {
		motivos = append(motivos, "o jogador analisado não está na partida")
	}
	for _, v := range p.Quality.Validacoes {
		if !v.OK {
			motivos = append(motivos, "validação falhou: "+v.Nome)
		}
	}
	p.Metadata.MotivosInelegivel = motivos
	p.Metadata.ElegivelEvolucao = len(motivos) == 0
}

// anularSemEvento troca zero por null quando a plataforma não grava o evento do
// qual a métrica depende. Zero diria "não cegou ninguém"; null diz "não sabemos".
func anularSemEvento(p *modelo.Partida, conf *leitor.Conferencia) {
	regras := []struct {
		evento   string
		metricas []string
		anular   func(*modelo.Metricas)
	}{
		{"player_hurt", []string{"dano", "adr", "utility_damage", "rating_2_0"}, func(m *modelo.Metricas) {
			m.Dano, m.ADR, m.UtilityDamage, m.Rating20 = nil, nil, nil, nil
		}},
		{"player_blind", []string{"inimigos_cegados", "cegueira_inimigos_s", "teammates_cegados"}, func(m *modelo.Metricas) {
			m.InimigosCegados, m.CegueiraInimigosS, m.TeammatesCegados = nil, nil, nil
		}},
		{"weapon_fire", []string{"tiros", "primeiro_tiro_acerto_pct", "tiro_parado_pct"}, func(m *modelo.Metricas) {
			m.Tiros, m.TirosAcertados, m.PrimeirosTiros, m.PrimeirosTirosPct = nil, nil, nil, nil
			m.TirosRifle, m.TirosRifleParadoPct = nil, nil
		}},
	}
	for _, r := range regras {
		if conf.Eventos[r.evento] > 0 {
			continue
		}
		motivo := "a demo não traz o evento " + r.evento
		p.Quality.Avisos = append(p.Quality.Avisos, motivo)
		for i := range p.Summary {
			r.anular(&p.Summary[i].Total)
			r.anular(&p.Summary[i].CT)
			r.anular(&p.Summary[i].TR)
		}
		for i := range p.Quality.Metricas {
			m := &p.Quality.Metricas[i]
			for _, nome := range r.metricas {
				if m.Nome == nome {
					m.Natureza, m.Motivo = "indisponivel", motivo
				}
			}
		}
	}
}

func declararMetricas() []modelo.Metrica {
	const semVisao = "exige saber quando o inimigo ficou visível, o que a v1 não calcula"
	return []modelo.Metrica{
		{Nome: "kills", Natureza: "observada", Definicao: "eliminações de inimigos; team kill, suicídio e morte pela bomba não contam"},
		{Nome: "deaths", Natureza: "observada", Definicao: "todas as mortes até o fim da partida, de qualquer causa"},
		{Nome: "assists", Natureza: "observada", Definicao: "só quando assister e vítima são de times diferentes; inclui flash assist"},
		{Nome: "dano", Natureza: "calculada", Definicao: "vida efetivamente tirada de inimigos, limitada à vida que a vítima tinha; inclui dano após o fim do round"},
		{Nome: "adr", Natureza: "calculada", Definicao: "dano dividido pelos rounds jogados"},
		{Nome: "utility_damage", Natureza: "calculada", Definicao: "vida tirada por explosão de HE e por fogo; a granada que só bate no corpo não conta"},
		{Nome: "opening_kills", Natureza: "calculada", Definicao: "primeira eliminação entre inimigos no round; opening_deaths é o lado de quem morreu"},
		{Nome: "trade", Natureza: "calculada", Definicao: "um teammate da vítima elimina o killer em até trade_max_s segundos"},
		{Nome: "kast_pct", Natureza: "calculada", Definicao: "% de rounds com kill (K), assist (A), sobrevivência (S) ou morte trocada (T); morrer depois do fim do round não é sobreviver"},
		{Nome: "multikills", Natureza: "calculada", Definicao: "rounds com exatamente 2, 3, 4 ou 5 kills"},
		{Nome: "clutches", Natureza: "calculada", Definicao: "último vivo do time contra x inimigos, contados no momento em que ele ficou sozinho"},
		{Nome: "mortes_precoces", Natureza: "calculada", Definicao: "mortes até morte_precoce_s segundos após o freeze"},
		{Nome: "distancia_suporte_media_m", Natureza: "calculada", Definicao: "distância média até o teammate vivo mais próximo no momento da morte; mortes sem teammate vivo ficam fora"},
		{Nome: "inimigos_cegados", Natureza: "observada", Definicao: "cegueiras de qualquer duração em inimigos vivos; o contador do jogo ignora as curtas, por isso é menor"},
		{Nome: "cegueira_inimigos_s", Natureza: "calculada", Definicao: "soma das durações das cegueiras em inimigos"},
		{Nome: "teammates_cegados", Natureza: "observada", Definicao: "cegueiras em teammates, sem contar o próprio jogador"},
		{Nome: "tiros", Natureza: "observada", Definicao: "disparos de arma de fogo e zeus"},
		{Nome: "primeiro_tiro_acerto_pct", Natureza: "estimada", Definicao: "% de acerto do primeiro disparo após primeiro_tiro_pausa_s sem atirar; inclui spam e prefire, não equivale à do Leetify"},
		{Nome: "tiro_parado_pct", Natureza: "estimada", Definicao: "% de disparos de rifle com velocidade de até tiro_parado_fracao_vel_max da máxima da arma; aproxima o counter-strafe"},
		{Nome: "shots.velocidade", Natureza: "calculada", Definicao: "velocidade no plano horizontal, pela distância andada no último tick; a demo não grava velocidade"},
		{Nome: "shots.vel_x, vel_y, vel_z", Natureza: "calculada", Definicao: "velocidade em cada eixo, pela distância andada no último tick; vel_z é positiva subindo e, no chão, mostra rampa ou escada (o pulo está em no_ar)"},
		{Nome: "grenades.pos_detonacao.local", Natureza: "estimada", Definicao: "nome do ponto conhecido mais próximo da detonação"},
		{Nome: "compra", Natureza: "calculada", Definicao: "pelo valor do equipamento do time no fim do freeze: pistol (ninguém passa de $1500 somando dinheiro e equipamento), eco, force ou full"},
		{Nome: "crosshair_placement", Natureza: "indisponivel", Motivo: semVisao},
		{Nome: "tempo_reacao", Natureza: "indisponivel", Motivo: semVisao},
		{Nome: "ttd", Natureza: "indisponivel", Motivo: semVisao},
		{Nome: "rating_2_0", Natureza: "estimada", Definicao: "aproximação do Rating 2.0 da HLTV pela regressão da comunidade (flashed.gg), a mesma do CS Demo Manager; a HLTV nunca publicou a fórmula, e o 2.0 foi trocado pelo 2.1 (2024) e pelo 3.0 (2025)"},
		{Nome: "rating_3_0", Natureza: "indisponivel", Motivo: "a HLTV não publica a fórmula, e nenhum método da comunidade foi validado em partidas de matchmaking"},
	}
}

// validarPlataforma compara com o placar que a Valve grava no .dem.info: é a
// conferência com a plataforma (critérios 1 e 2 do guia), sem passar pela demo.
func validarPlataforma(p *modelo.Partida, info *leitor.Info) modelo.Validacao {
	var dif []string
	nosso := []int{p.Metadata.Placar.A, p.Metadata.Placar.B}
	deles := []int{info.Placar[0], info.Placar[1]}
	sort.Ints(nosso)
	sort.Ints(deles)
	if !slices.Equal(nosso, deles) {
		dif = append(dif, fmt.Sprintf("placar: JSON %d-%d, Valve %d-%d", p.Metadata.Placar.A, p.Metadata.Placar.B, info.Placar[0], info.Placar[1]))
	}
	resumo := map[string]modelo.Metricas{}
	for _, r := range p.Summary {
		resumo[r.Jogador] = r.Total
	}
	ids := make([]string, 0, len(info.Jogadores))
	for id := range info.Jogadores {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		t := info.Jogadores[id]
		m, jogou := resumo[id]
		if !jogou {
			if t != (modelo.Totais{}) { // quem nunca entrou aparece com tudo zerado
				dif = append(dif, fmt.Sprintf("%s está no placar da Valve, mas não na demo", id))
			}
			continue
		}
		for _, x := range []par{{"kills", m.Kills, t.Kills}, {"mortes", m.Deaths, t.Deaths}, {"assists", m.Assists, t.Assists}, {"headshots", m.Headshots, t.Headshots}} {
			if x.nosso != x.oficial {
				dif = append(dif, fmt.Sprintf("%s: %s no JSON %d, na Valve %d", id, x.nome, x.nosso, x.oficial))
			}
		}
	}
	return validacao("placar_da_plataforma", dif)
}
