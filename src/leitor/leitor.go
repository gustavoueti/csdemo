// Package leitor abre uma demo e devolve os fatos: quem matou quem, quando e onde.
// Ele não calcula métrica nenhuma. Isso fica no pacote analise.
//
// A biblioteca demoinfocs funciona por eventos: registramos funções ("quando
// acontecer X, me chame") e depois mandamos ler a demo até o fim.
package leitor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/golang/geo/r3"
	dem "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/events"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/msg"

	"csdemo/src/modelo"
)

const caminhoBiblioteca = "github.com/markus-wa/demoinfocs-golang/v5"

// metrosPorUnidade: no CS2, 1 unidade do mapa equivale a 1 polegada.
const metrosPorUnidade = 0.0254

// Conferencia guarda o que só serve para validar a leitura e montar o bloco quality.
type Conferencia struct {
	PlacarFinal modelo.Placar // lido do placar do jogo, não somado por nós
	RoundsJogo  int           // contador de rounds do próprio jogo
	Incompleta  bool
	Eventos     map[string]int // quantas vezes cada evento bruto apareceu
	Lados       []string       // inconsistências de lado encontradas
	Avisos      []string
	TiposRank   map[int]int // tipo de ranking visto: 11 = Premier, 12 = Competitive
	Plataforma  *Info       // placar da Valve, quando existe o .dem.info
}

// rodada junta um round com os eventos dele. Se o round for descartado (faca,
// restart, backup), os eventos vão embora junto.
type rodada struct {
	modelo.Round
	economia []modelo.Economia
	kills    []modelo.Kill
	danos    []*dano
	tiros    []*tiro
	granadas []*granada

	mortos  map[string]bool
	vida    map[string]int
	fimReal bool // o jogo anunciou o fim do round

	// O jogo guarda o placar por lado. Em montar() ele vira placar por time.
	placarFreeze, placarFim placarLado
}

type placarLado struct{ ct, tr int }

// Estes três embrulham o item do JSON com dados que só interessam durante a leitura.
type dano struct {
	modelo.Dano
	armaBruta string
	pos       r3.Vector
}

type tiro struct {
	modelo.Tiro
	classe classe
}

type granada struct {
	modelo.Granada
	entidade int
	ultimaP  r3.Vector // última posição do projétil no ar
	noAr     bool
	fimFogo  int
	detonada r3.Vector
}

type jogador struct {
	modelo.Jogador
	lados map[int]string // round -> lado
}

type leitor struct {
	p  dem.Parser
	gs dem.GameState

	meta     modelo.Metadata
	conf     Conferencia
	rodadas  []*rodada
	atual    *rodada
	jogs     map[string]*jogador
	projetil map[int]*granada // entidade do projétil -> granada

	placarFinal  placarLado
	encerrada    bool
	tickFim      int
	mortesFalsas int

	// Posição de cada jogador neste tick e no anterior, para calcular velocidade.
	movimento   map[string]*movimento
	tirosDoTick []*tiro
	quadros     int
	locais      map[[3]int]string // célula do mapa -> nome do local
}

type movimento struct {
	tick, tickAnt int
	pos, posAnt   r3.Vector
	local         string
}

// Ler processa a demo inteira. Erro significa que nenhum JSON deve ser gerado.
func Ler(caminho string) (partida *modelo.Partida, conf *Conferencia, erro error) {
	arq, err := os.Open(caminho)
	if err != nil {
		return nil, nil, err
	}
	defer arq.Close()

	info, err := arq.Stat()
	if err != nil {
		return nil, nil, err
	}

	// A biblioteca escreve "unknown grenade model" direto na tela. É inofensivo
	// (identificamos a granada de outro jeito), então silenciamos durante a leitura.
	defer silenciarStderr()()

	// Uma demo corrompida pode causar panic dentro da biblioteca. O recover
	// transforma isso em erro comum, para as outras demos do lote continuarem.
	defer func() {
		if r := recover(); r != nil {
			partida, conf, erro = nil, nil, fmt.Errorf("demo corrompida ou incompatível: %v", r)
		}
	}()

	// O TeeReader calcula o hash enquanto a demo é lida, sem ler o arquivo duas vezes.
	hash := sha256.New()
	fluxo := io.TeeReader(arq, hash)

	cfg := dem.DefaultParserConfig
	cfg.IgnoreErrBombsiteIndexNotFound = true

	l := &leitor{
		p:         dem.NewParserWithConfig(fluxo, cfg),
		jogs:      map[string]*jogador{},
		projetil:  map[int]*granada{},
		movimento: map[string]*movimento{},
		locais:    map[[3]int]string{},
		conf:      Conferencia{Eventos: map[string]int{}, TiposRank: map[int]int{}},
	}
	defer l.p.Close()
	l.gs = l.p.GameState()
	l.registrar()

	err = l.p.ParseToEnd()
	switch {
	case errors.Is(err, dem.ErrUnexpectedEndOfDemo) && l.encerrada:
		l.avisar("o arquivo termina de forma abrupta, mas depois do fim da partida")
	case errors.Is(err, dem.ErrUnexpectedEndOfDemo):
		l.conf.Incompleta = true
	case err != nil:
		return nil, nil, fmt.Errorf("falha ao ler a demo: %s", primeiraLinha(err))
	case !l.encerrada:
		l.conf.Incompleta = true
	}

	if _, err := io.Copy(io.Discard, fluxo); err != nil { // completa o hash
		return nil, nil, fmt.Errorf("falha ao ler o arquivo: %w", err)
	}

	l.meta.Demo = modelo.Demo{
		Arquivo:      info.Name(),
		LastModified: info.ModTime().UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		SHA256:       hex.EncodeToString(hash.Sum(nil)),
		TamanhoBytes: info.Size(),
	}
	l.meta.Biblioteca = modelo.Biblioteca{Nome: "demoinfocs-golang", Versao: versaoBiblioteca()}

	return l.montar()
}

func (l *leitor) registrar() {
	p := l.p

	p.RegisterNetMessageHandler(func(h *msg.CDemoFileHeader) {
		l.meta.Mapa = h.GetMapName()
		l.meta.Servidor = h.GetServerName()
		l.meta.VersaoJogo = int(h.GetPatchVersion())
	})

	// Ciclo do round.
	p.RegisterEventHandler(func(events.RoundStart) { l.inicioRound() })
	p.RegisterEventHandler(func(e events.RoundFreezetimeChanged) {
		if !e.NewIsFreezetime {
			l.fimFreeze()
		}
	})
	p.RegisterEventHandler(l.fimRound)

	// Bomba.
	p.RegisterEventHandler(func(e events.BombPlanted) { l.bomba(e.BombEvent, "plant") })
	p.RegisterEventHandler(func(e events.BombDefused) { l.bomba(e.BombEvent, "defuse") })
	p.RegisterEventHandler(func(e events.BombExplode) { l.bomba(e.BombEvent, "explosao") })

	// Granadas: nascem como projétil e depois detonam.
	p.RegisterEventHandler(func(e events.GrenadeProjectileThrow) { l.lancamento(e.Projectile) })
	p.RegisterEventHandler(func(e events.GrenadeProjectileDestroy) {
		if g := l.projetil[e.Projectile.Entity.ID()]; g != nil {
			g.ultimaP, g.noAr = e.Projectile.Position(), false
		}
	})
	p.RegisterEventHandler(func(e events.InfernoStart) { l.fogo(e.Inferno) })

	p.RegisterEventHandler(l.rank)
	p.RegisterEventHandler(func(e events.PlayerDisconnected) {
		if !l.valendo() || e.Player == nil || e.Player.IsBot {
			return
		}
		if j := l.jogador(e.Player); j != nil {
			j.Desconexoes = append(j.Desconexoes, modelo.Desconexao{Round: l.atual.Numero, Tick: l.gs.IngameTick()})
		}
	})

	// Kills, dano, tiros e flashes vêm dos eventos brutos do jogo, que trazem
	// campos que os eventos prontos da biblioteca não têm.
	p.RegisterEventHandler(func(e events.GenericGameEvent) {
		if e.Name == "player_death" {
			l.verificarFase()
			if l.encerrada && l.gs.IngameTick() > l.tickFim {
				l.mortesFalsas++
			}
		}
		if !l.valendo() {
			return
		}
		l.conf.Eventos[e.Name]++
		switch e.Name {
		case "player_death":
			l.morte(e.Data)
		case "player_hurt":
			l.ferimento(e.Data)
		case "weapon_fire":
			l.disparo(e.Data)
		case "player_blind":
			l.cegueira(e.Data)
		case "hegrenade_detonate", "flashbang_detonate", "smokegrenade_detonate", "decoy_started":
			l.detonacao(e.Data)
		}
	})

	p.RegisterEventHandler(func(events.FrameDone) { l.fimQuadro() })
}

// valendo diz se o que está acontecendo agora pertence à partida.
func (l *leitor) valendo() bool {
	if l.atual == nil || l.gs.IsWarmupPeriod() {
		return false
	}
	return !l.encerrada || l.gs.IngameTick() <= l.tickFim
}

// ---------------------------------------------------------------- rounds

func (l *leitor) inicioRound() {
	if l.gs.IsWarmupPeriod() {
		return
	}
	jogados := l.gs.TotalRoundsPlayed()
	if l.encerrada {
		if jogados == 0 || l.gs.GamePhase() == common.GamePhaseGameEnded {
			return // o servidor reiniciou depois do fim; a partida já acabou
		}
		l.encerrada = false
	}
	numero := jogados + 1

	// Se o jogo voltou para um número que já tínhamos, o que veio antes foi
	// anulado: round de faca, restart ou backup restaurado. Vale o mais novo.
	var manter []*rodada
	anulados := 0
	for _, r := range l.rodadas {
		if r.Numero < numero {
			manter = append(manter, r)
		} else if r.fimReal {
			anulados++
		}
	}
	if anulados > 0 {
		motivo := "restart ou round de faca antes da partida"
		if numero > 1 {
			motivo = fmt.Sprintf("backup restaurado no round %d", numero)
		}
		l.avisar("%d round(s) descartado(s): %s", anulados, motivo)
	}
	if numero == 1 {
		// Desconexões antes do primeiro round válido não interessam.
		for _, j := range l.jogs {
			j.Desconexoes = nil
		}
	}

	l.atual = &rodada{
		Round: modelo.Round{
			Numero:     numero,
			Overtime:   l.gs.OvertimeCount(),
			TickInicio: l.gs.IngameTick(),
		},
		mortos: map[string]bool{},
		vida:   map[string]int{},
	}
	l.rodadas = append(manter, l.atual)
}

func (l *leitor) fimFreeze() {
	r := l.atual
	if r == nil || l.encerrada || l.gs.IsWarmupPeriod() || r.fimReal {
		return
	}
	// Uma pausa pode repetir o freeze. Vale o último, desde que o jogo não tenha
	// começado. Atenção: quem desconecta no freeze "morre", então só kill conta aqui.
	if r.TickFimFreeze != nil && slices.ContainsFunc(r.kills, func(k modelo.Kill) bool { return k.Tipo == modelo.TipoKill }) {
		return
	}
	tick := l.gs.IngameTick()
	r.TickFimFreeze = &tick
	r.Jogado = true

	r.economia = nil
	for _, pl := range l.jogando() {
		if !pl.IsAlive() {
			continue
		}
		l.anotarLado(pl)
		l.conf.TiposRank[pl.RankType()]++
		r.economia = append(r.economia, l.fotoEconomia(pl))
	}
	r.placarFreeze = l.placarPorLado()
}

func (l *leitor) fotoEconomia(pl *common.Player) modelo.Economia {
	e := modelo.Economia{
		Round:            l.atual.Numero,
		Jogador:          id(pl),
		Lado:             lado(pl.Team),
		Dinheiro:         pl.Money(),
		ValorEquipamento: pl.EquipmentValueCurrent(),
		Armas:            []string{},
		Granadas:         []string{},
		Colete:           pl.Armor(),
		Capacete:         pl.HasHelmet(),
		Kit:              pl.HasDefuseKit(),
	}
	for _, w := range pl.Weapons() {
		switch w.Type.Class() {
		case common.EqClassPistols, common.EqClassSMG, common.EqClassHeavy, common.EqClassRifle:
			e.Armas = append(e.Armas, nomeEquipamento(w.Type))
		case common.EqClassGrenade:
			qtd := 1
			if w.Type == common.EqFlash {
				qtd = max(1, int(pl.FlashbangCount())) // duas flashes são um item só no jogo
			}
			for range qtd {
				e.Granadas = append(e.Granadas, nomeEquipamento(w.Type))
			}
		default:
			if w.Type == common.EqZeus {
				e.Armas = append(e.Armas, nomeEquipamento(w.Type))
			}
			e.C4 = e.C4 || w.Type == common.EqBomb
		}
	}
	// A ordem dos mapas em Go é aleatória. Ordenamos para o JSON sair sempre igual.
	sort.Strings(e.Armas)
	sort.Strings(e.Granadas)
	return e
}

func (l *leitor) fimRound(e events.RoundEnd) {
	r := l.atual
	if r == nil || l.encerrada || r.fimReal || l.gs.IsWarmupPeriod() {
		return
	}
	tick := l.gs.IngameTick()
	r.TickFim, r.fimReal = &tick, true
	r.CondicaoVitoria = condicao(e.Reason)
	r.VencedorLado = modelo.Texto(lado(e.Winner))

	if e.Reason == events.RoundEndReasonTerroristsSurrender || e.Reason == events.RoundEndReasonCTSurrender {
		if r.Jogado {
			l.avisar("rendição com o round %d em andamento: os eventos dele foram mantidos, mas ele não conta como jogado", r.Numero)
		}
		r.Jogado = false
	}
	for _, pl := range l.jogando() {
		if j := l.jogador(pl); j != nil && j.lados[r.Numero] == "" {
			j.lados[r.Numero] = lado(pl.Team)
		}
	}
	r.placarFim = l.placarPorLado()

	rendicao := e.Reason == events.RoundEndReasonTerroristsSurrender || e.Reason == events.RoundEndReasonCTSurrender
	if rendicao || regrasDaPartida(l.gs.Rules().ConVars()).decidida(r.placarFim.ct, r.placarFim.tr) {
		l.encerrar()
	}
	l.verificarFase()
}

// encerrar marca o fim da partida no tick em que terminou o último round. O que
// vem depois (inclusive quem sai do servidor e "morre" para o mundo) é descartado.
func (l *leitor) encerrar() {
	if l.encerrada || l.atual == nil || !l.atual.fimReal {
		return
	}
	l.encerrada, l.tickFim = true, *l.atual.TickFim
	l.mortesFalsas = 0
}

// verificarFase é a outra forma de saber que acabou: o jogo muda para a fase
// "partida encerrada". Essa mudança às vezes chega 1 tick depois do fim do
// round, então ela é conferida também a cada tick e antes de cada morte.
func (l *leitor) verificarFase() {
	if f := l.gs.GamePhase(); f == common.GamePhaseGameEnded || f == common.GamePhaseGameOver {
		l.encerrar()
	}
}

// regras são as do servidor (mp_maxrounds e as do overtime), lidas da demo.
type regras struct {
	maxRounds, roundsOvertime, limiteOvertimes int
	overtime, conhecidas                       bool
}

func regrasDaPartida(cv map[string]string) regras {
	numero := func(nome string, padrao int) int {
		if n, err := strconv.Atoi(cv[nome]); err == nil {
			return n
		}
		return padrao
	}
	r := regras{
		maxRounds:       numero("mp_maxrounds", 0),
		roundsOvertime:  numero("mp_overtime_maxrounds", 6), // 6 é o padrão do CS2
		limiteOvertimes: numero("mp_overtime_limit", 0),     // 0 = sem limite
	}
	ot, temOT := cv["mp_overtime_enable"]
	r.overtime = ot == "true" || ot == "1"
	r.conhecidas = r.maxRounds > 0 && temOT && r.roundsOvertime > 0
	return r
}

// decidida diz se este placar encerra a partida: um time passou da metade dos
// rounds do período atual (tempo normal ou overtime), ou deu empate no último
// round possível.
func (r regras) decidida(a, b int) bool {
	if !r.conhecidas {
		return false // sem as regras, vale só a fase do jogo
	}
	jogados := a + b
	limite, overtimes := r.maxRounds, 0
	if r.overtime {
		for jogados > limite {
			limite += r.roundsOvertime
			overtimes++
		}
	}
	if 2*max(a, b) > limite {
		return true
	}
	ultimoPossivel := !r.overtime || (r.limiteOvertimes > 0 && overtimes >= r.limiteOvertimes)
	return a == b && jogados == limite && ultimoPossivel
}

func (l *leitor) bomba(e events.BombEvent, tipo string) {
	if !l.valendo() {
		return
	}
	ev := &modelo.EventoBomba{Tick: l.gs.IngameTick(), Segundos: l.segundos(l.gs.IngameTick()), Jogador: modelo.Texto(id(e.Player))}
	if e.Site == events.BombsiteA || e.Site == events.BombsiteB {
		ev.Bombsite = modelo.Texto(string(rune(e.Site)))
	}
	switch tipo {
	case "plant":
		l.atual.Plant = ev
	case "defuse":
		l.atual.Defuse = ev
	case "explosao":
		ev.Jogador = "" // a bomba não é atribuída a ninguém
		l.atual.Explosao = ev
	}
}

// ---------------------------------------------------------------- eventos brutos

type dados = map[string]*msg.CMsgSource1LegacyGameEventKeyT

func (l *leitor) morte(d dados) {
	r, tick := l.atual, l.gs.IngameTick()
	vitima := l.porUserID(d["userid"].GetValShort())
	if vitima == nil || lado(vitima.Team) == "" {
		l.avisar("morte sem vítima identificada no tick %d", tick)
		return
	}
	killer := l.porUserID(d["attacker"].GetValShort())
	assister := l.porUserID(d["assister"].GetValShort())
	armaBruta := d["weapon"].GetValString()
	l.anotarLado(vitima)
	r.mortos[id(vitima)] = true

	k := modelo.Kill{
		Round:      r.Numero,
		Tick:       tick,
		Segundos:   l.segundos(tick),
		Vitima:     id(vitima),
		VitimaLado: lado(vitima.Team),
		Arma:       buscarArma(armaBruta).Nome,
		Headshot:   d["headshot"].GetValBool(),
		Wallbang:   d["penetrated"].GetValShort() > 0,
		Smoke:      d["thrusmoke"].GetValBool(),
		NoScope:    d["noscope"].GetValBool(),
		KillerCego: d["attackerblind"].GetValBool(),
		PosVitima:  l.posicao(vitima),
		PosRound:   r.fimReal,
	}

	switch {
	case killer == nil && strings.Contains(armaBruta, "c4"):
		k.Tipo = modelo.TipoBomba
	case killer == nil:
		k.Tipo = modelo.TipoMundo
	case id(killer) == id(vitima):
		k.Tipo = modelo.TipoSuicidio
	case killer.Team == vitima.Team:
		k.Tipo = modelo.TipoTeamKill
	default:
		k.Tipo = modelo.TipoKill
	}
	if killer != nil {
		k.Killer, k.KillerLado = modelo.Texto(id(killer)), modelo.Texto(lado(killer.Team))
		k.ViaBot = killer.IsControllingBot()
		if k.Tipo != modelo.TipoSuicidio {
			k.PosKiller = l.posicao(killer)
			k.DistanciaM = distancia(k.PosKiller, k.PosVitima)
		}
	}
	// Quem fere o próprio teammate pode aparecer como assister da morte dele.
	if assister != nil && assister.Team != vitima.Team {
		k.Assister = modelo.Texto(id(assister))
		k.FlashAssist = d["assistedflash"].GetValBool()
	}

	for _, pl := range l.jogando() {
		if !pl.IsAlive() || r.mortos[id(pl)] {
			continue
		}
		if pl.Team == common.TeamCounterTerrorists {
			k.VivosCT++
		} else {
			k.VivosTR++
		}
		if pl.Team == vitima.Team {
			if m := distancia(l.posicao(pl), k.PosVitima); m != nil && (k.Suporte == nil || *m < k.Suporte.DistanciaM) {
				k.Suporte = &modelo.Suporte{Jogador: id(pl), DistanciaM: *m}
			}
		}
	}
	r.kills = append(r.kills, k)
}

func (l *leitor) ferimento(d dados) {
	r, tick := l.atual, l.gs.IngameTick()
	vitima := l.porUserID(d["userid"].GetValShort())
	if vitima == nil || lado(vitima.Team) == "" {
		return
	}
	autor := l.porUserID(d["attacker"].GetValShort())

	// O dano bruto passa da vida da vítima (um HS de AWP dá 400+). O que vale é
	// quanta vida ela perdeu de fato: a vida antes menos a vida depois.
	antes, visto := r.vida[id(vitima)]
	if !visto {
		antes = 100
	}
	depois := int(d["health"].GetValByte())
	r.vida[id(vitima)] = depois

	nome := strings.TrimPrefix(d["weapon"].GetValString(), "weapon_")
	x := &dano{armaBruta: nome, pos: vitima.Position()}
	x.Dano = modelo.Dano{
		Round:        r.Numero,
		Tick:         tick,
		Segundos:     l.segundos(tick),
		Vitima:       id(vitima),
		Arma:         buscarArma(nome).Nome,
		DanoBruto:    int(d["dmg_health"].GetValShort()),
		VidaTirada:   max(0, antes-depois),
		VidaRestante: depois,
		DanoColete:   int(d["dmg_armor"].GetValByte()),
		Colete:       int(d["armor"].GetValByte()),
		ParteCorpo:   parteCorpo(d["hitgroup"].GetValByte()),
		PosVitima:    l.posicao(vitima),
		PosRound:     r.fimReal,
		Relacao:      modelo.Mundo,
	}
	if autor != nil {
		x.Autor, x.AutorLado = modelo.Texto(id(autor)), modelo.Texto(lado(autor.Team))
		x.Relacao = relacao(autor, vitima)
		x.PosAutor = l.posicao(autor)
		x.ViaBot = autor.IsControllingBot()
	}
	r.danos = append(r.danos, x)
}

func (l *leitor) disparo(d dados) {
	a := buscarArma(d["weapon"].GetValString())
	pl := l.porUserID(d["userid"].GetValShort())
	if pl == nil || !a.atira() || lado(pl.Team) == "" {
		return
	}
	tick := l.gs.IngameTick()
	t := &tiro{classe: a.Classe}
	t.Tiro = modelo.Tiro{
		Round:    l.atual.Numero,
		Tick:     tick,
		Segundos: l.segundos(tick),
		Jogador:  id(pl),
		Lado:     lado(pl.Team),
		Arma:     a.Nome,
		Pos:      l.posicao(pl),
		Agachado: pl.Flags().Ducking(),
		NoAr:     !pl.Flags().OnGround(),
		Scope:    pl.IsScoped(),
		ViaBot:   pl.IsControllingBot(),
	}
	l.atual.tiros = append(l.atual.tiros, t)
	l.tirosDoTick = append(l.tirosDoTick, t) // a velocidade é preenchida no fim do tick
}

func (l *leitor) cegueira(d dados) {
	vitima := l.porUserID(d["userid"].GetValShort())
	g := l.projetil[int(d["entityid"].GetValShort())]
	duracao := float64(d["blind_duration"].GetValFloat())
	if vitima == nil || g == nil || g.Tipo != "flash" || lado(vitima.Team) == "" || duracao <= 0 {
		return
	}
	if l.atual.mortos[id(vitima)] {
		return
	}
	g.Cegados = append(g.Cegados, modelo.Cegado{
		Jogador:  id(vitima),
		Relacao:  relacaoID(string(g.Autor), string(g.AutorLado), vitima),
		DuracaoS: arredondar(duracao, 2),
	})
}

// ---------------------------------------------------------------- granadas

var tipoGranada = map[string]string{
	"CHEGrenadeProjectile":    "he",
	"CFlashbangProjectile":    "flash",
	"CSmokeGrenadeProjectile": "smoke",
	"CMolotovProjectile":      "molotov",
	"CDecoyProjectile":        "decoy",
}

func (l *leitor) lancamento(proj *common.GrenadeProjectile) {
	if !l.valendo() {
		return
	}
	tipo := tipoGranada[proj.Entity.ServerClass().Name()]
	if tipo == "" {
		return
	}
	if v, ok := proj.Entity.PropertyValue("m_bIsIncGrenade"); ok && v.Any != nil && v.BoolVal() {
		tipo = "incendiaria"
	}
	tick := l.gs.IngameTick()
	g := &granada{entidade: proj.Entity.ID(), noAr: true}
	g.Granada = modelo.Granada{
		Round:     l.atual.Numero,
		Tipo:      tipo,
		Tick:      tick,
		Segundos:  l.segundos(tick),
		Atingidos: []modelo.Atingido{},
		Cegados:   []modelo.Cegado{},
	}
	if t := proj.Thrower; t != nil {
		g.Autor, g.AutorLado = modelo.Texto(id(t)), modelo.Texto(lado(t.Team))
		g.PosLancamento = l.posicao(t)
		g.ViaBot = t.IsControllingBot()
	}
	l.projetil[g.entidade] = g
	l.atual.granadas = append(l.atual.granadas, g)
}

func (l *leitor) detonacao(d dados) {
	g := l.projetil[int(d["entityid"].GetValShort())]
	if g == nil || g.Detonou {
		return
	}
	l.detonar(g, r3.Vector{X: float64(d["x"].GetValFloat()), Y: float64(d["y"].GetValFloat()), Z: float64(d["z"].GetValFloat())})
}

// fogo liga o incêndio ao molotov que o criou. O jogo não informa essa ligação,
// então procuramos o molotov do mesmo autor que sumiu mais perto dali.
func (l *leitor) fogo(inf *common.Inferno) {
	if !l.valendo() {
		return
	}
	dono, pos := id(inf.Thrower()), inf.Entity.Position()
	var melhor *granada
	for _, g := range l.atual.granadas {
		if g.Detonou || (g.Tipo != "molotov" && g.Tipo != "incendiaria") || (dono != "" && string(g.Autor) != dono) {
			continue
		}
		if p := l.gs.GrenadeProjectiles()[g.entidade]; p != nil && g.noAr {
			g.ultimaP = p.Position()
		}
		if melhor == nil || g.ultimaP.Sub(pos).Norm() < melhor.ultimaP.Sub(pos).Norm() {
			melhor = g
		}
	}
	if melhor != nil {
		l.detonar(melhor, pos)
	}
}

func (l *leitor) detonar(g *granada, pos r3.Vector) {
	tick := l.gs.IngameTick()
	seg := l.segundos(tick)
	g.Detonou, g.TickDetonacao, g.SegDetonacao = true, &tick, &seg
	g.detonada = pos
	g.PosDetonacao = vetor(pos, "") // o nome do local é preenchido em montar()
}

// ---------------------------------------------------------------- fim de cada tick

func (l *leitor) fimQuadro() {
	tick := l.gs.IngameTick()
	l.quadros++
	l.verificarFase()
	ativos := l.jogando()

	for _, pl := range ativos {
		if !pl.IsAlive() {
			continue
		}
		m := l.movimento[id(pl)]
		if m == nil {
			m = &movimento{}
			l.movimento[id(pl)] = m
		}
		if tick != m.tick {
			m.tickAnt, m.posAnt = m.tick, m.pos
		}
		m.tick, m.pos, m.local = tick, pl.Position(), pl.LastPlaceName()

		// De tempos em tempos anotamos "nesta célula do mapa, o jogo diz que o
		// local se chama X". Isso dá nome ao ponto onde cada granada detona.
		if l.quadros%16 == 0 && m.local != "" {
			c := celula(m.pos)
			if _, ok := l.locais[c]; !ok {
				l.locais[c] = m.local
			}
		}
	}

	// A demo não traz velocidade. Calculamos pela distância andada no último tick.
	for _, t := range l.tirosDoTick {
		m := l.movimento[t.Jogador]
		if m == nil || m.tick <= m.tickAnt || m.tick-m.tickAnt > 4 {
			continue
		}
		v := m.pos.Sub(m.posAnt).Mul(l.p.TickRate() / float64(m.tick-m.tickAnt))
		x, y, z := arredondar(v.X, 1), arredondar(v.Y, 1), arredondar(v.Z, 1)
		h := arredondar(math.Hypot(v.X, v.Y), 0)
		t.VelX, t.VelY, t.VelZ, t.Velocidade = &x, &y, &z, &h
	}
	l.tirosDoTick = l.tirosDoTick[:0]

	// Depois do fim, quem sai do servidor "morre" para o mundo, e o jogo soma essa
	// morte no placar. Paramos de copiar os totais assim que a primeira aparece.
	if l.encerrada && (l.mortesFalsas > 0 || tick > l.tickFim+64) {
		return
	}
	if l.quadros%32 == 0 || l.encerrada {
		l.copiarTotais()
	}
}

func (l *leitor) placarPorLado() placarLado {
	return placarLado{ct: l.gs.TeamCounterTerrorists().Score(), tr: l.gs.TeamTerrorists().Score()}
}

func (l *leitor) copiarTotais() {
	if l.atual != nil && l.atual.fimReal {
		l.placarFinal = l.placarPorLado()
		l.conf.RoundsJogo = l.gs.TotalRoundsPlayed()
	}
	for _, pl := range l.gs.Participants().All() {
		if pl.Entity == nil || lado(pl.Team) == "" {
			continue
		}
		j := l.jogs[id(pl)]
		if j == nil {
			continue
		}
		j.Nickname = pl.Name
		total := func(campo string) int {
			v, ok := pl.Entity.PropertyValue("m_pActionTrackingServices." + campo)
			if !ok || v.Any == nil {
				return 0
			}
			return v.Int()
		}
		j.TotaisDoJogo = &modelo.Totais{
			Kills:         total("m_iKills"),
			Deaths:        total("m_iDeaths"),
			Assists:       total("m_iAssists"),
			Headshots:     total("m_iHeadShotKills"),
			Dano:          total("m_iDamage"),
			UtilityDamage: total("m_iUtilityDamage"),
		}
	}
}

func (l *leitor) rank(e events.RankUpdate) {
	sid := strconv.FormatUint(e.SteamID64(), 10)
	tipo := 0
	if e.Player != nil {
		tipo = e.Player.RankType()
	}
	l.conf.TiposRank[tipo]++
	j := l.jogs[sid]
	if j == nil {
		return
	}
	j.Classificacao = &modelo.Classificado{Tipo: nomeRank(tipo), Vitorias: e.WinCount}
	if e.RankOld > 0 { // zero significa "sem classificação", não uma nota zero
		j.Classificacao.Antes = &e.RankOld
	}
	if e.RankNew > 0 {
		j.Classificacao.Depois = &e.RankNew
	}
}

// ---------------------------------------------------------------- utilidades

func (l *leitor) avisar(formato string, args ...any) {
	l.conf.Avisos = append(l.conf.Avisos, fmt.Sprintf(formato, args...))
}

// segundos desde o fim do freeze. Antes dele o valor é negativo.
func (l *leitor) segundos(tick int) float64 {
	base := l.atual.TickInicio
	if l.atual.TickFimFreeze != nil {
		base = *l.atual.TickFimFreeze
	}
	return arredondar(float64(tick-base)/l.p.TickRate(), 3)
}

// porUserID acha o jogador de um evento. Usa AllByUserID porque quem acabou de
// desconectar ainda pode ser creditado, por exemplo com uma assist.
func (l *leitor) porUserID(v int32) *common.Player {
	if v < 0 || v == math.MaxUint16 {
		return nil
	}
	return l.gs.Participants().AllByUserID()[int(v&0xff)]
}

// jogando devolve os jogadores em campo, sempre na mesma ordem.
func (l *leitor) jogando() []*common.Player {
	ps := l.gs.Participants().Playing()
	sort.Slice(ps, func(i, j int) bool { return id(ps[i]) < id(ps[j]) })
	return ps
}

func (l *leitor) jogador(pl *common.Player) *jogador {
	chave := id(pl)
	if chave == "" || lado(pl.Team) == "" {
		return nil
	}
	j := l.jogs[chave]
	if j == nil {
		j = &jogador{lados: map[int]string{}}
		j.SteamID, j.Bot = chave, pl.IsBot
		l.jogs[chave] = j
	}
	j.Nickname = pl.Name
	return j
}

func (l *leitor) anotarLado(pl *common.Player) {
	if j := l.jogador(pl); j != nil {
		j.lados[l.atual.Numero] = lado(pl.Team)
	}
}

// posicao usa a posição atual ou, se o corpo já sumiu, a última conhecida.
func (l *leitor) posicao(pl *common.Player) *modelo.Posicao {
	if pl.PlayerPawnEntity() != nil {
		if v := pl.Position(); v != (r3.Vector{}) {
			return vetor(v, pl.LastPlaceName())
		}
	}
	if m := l.movimento[id(pl)]; m != nil {
		return vetor(m.pos, m.local)
	}
	return nil
}

func vetor(v r3.Vector, local string) *modelo.Posicao {
	return &modelo.Posicao{
		X: int(math.Round(v.X)), Y: int(math.Round(v.Y)), Z: int(math.Round(v.Z)),
		Local: modelo.Texto(local),
	}
}

func distancia(a, b *modelo.Posicao) *float64 {
	if a == nil || b == nil {
		return nil
	}
	dx, dy, dz := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
	m := arredondar(math.Sqrt(dx*dx+dy*dy+dz*dz)*metrosPorUnidade, 2)
	return &m
}

// id é o SteamID64 como texto. Números desse tamanho perdem precisão em vários
// leitores de JSON, por isso ele nunca sai como número.
func id(pl *common.Player) string {
	if pl == nil {
		return ""
	}
	if pl.SteamID64 == 0 {
		return "BOT " + pl.Name
	}
	return strconv.FormatUint(pl.SteamID64, 10)
}

func lado(t common.Team) string {
	switch t {
	case common.TeamCounterTerrorists:
		return modelo.CT
	case common.TeamTerrorists:
		return modelo.TR
	}
	return ""
}

func relacao(autor, vitima *common.Player) string {
	return relacaoID(id(autor), lado(autor.Team), vitima)
}

func relacaoID(autor, ladoAutor string, vitima *common.Player) string {
	switch {
	case autor == id(vitima):
		return modelo.Proprio
	case ladoAutor == lado(vitima.Team):
		return modelo.Teammate
	}
	return modelo.Inimigo
}

func arredondar(v float64, casas int) float64 {
	p := math.Pow(10, float64(casas))
	return math.Round(v*p) / p
}

func primeiraLinha(err error) string {
	s, _, _ := strings.Cut(err.Error(), "\n") // o resto é um stack trace enorme
	return s
}

func versaoBiblioteca() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, d := range info.Deps {
			if d.Path == caminhoBiblioteca {
				return d.Version
			}
		}
	}
	return "desconhecida"
}

func silenciarStderr() (restaurar func()) {
	nulo, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return func() {}
	}
	original := os.Stderr
	os.Stderr = nulo
	return func() { os.Stderr = original; nulo.Close() }
}
