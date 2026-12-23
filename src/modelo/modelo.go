// Package modelo descreve o JSON de saída.
//
// Cada struct vira um objeto no JSON. O texto entre crases (`json:"..."`) é o
// nome do campo no arquivo. Um ponteiro (*float64, *int) pode ser nil, e nil
// vira null: é assim que dizemos "não deu para medir", em vez de escrever zero.
package modelo

import "encoding/json"

// Mudar a definição de uma métrica ou o nome de um campo exige subir SchemaVersao
// e reprocessar o histórico com --forcar-todas.
const (
	SchemaVersao   = "1.2.0"
	ProgramaVersao = "0.3.0"
)

// Lados. Usamos "TR" porque é como o guia chama o lado terrorista.
const (
	CT = "CT"
	TR = "TR"
)

// Relação entre quem causou e quem sofreu um dano ou uma cegueira.
const (
	Inimigo  = "inimigo"
	Teammate = "teammate"
	Proprio  = "proprio"
	Bomba    = "bomba"
	Mundo    = "mundo"
)

// Tipos de morte. Só TipoKill conta como kill.
const (
	TipoKill     = "kill"
	TipoTeamKill = "team_kill"
	TipoSuicidio = "suicidio"
	TipoBomba    = "bomba"
	TipoMundo    = "mundo"
)

// Texto é uma string que vira null no JSON quando está vazia.
type Texto string

func (t Texto) MarshalJSON() ([]byte, error) {
	if t == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(t))
}

// Partida é o arquivo inteiro. A ordem dos campos é a ordem no JSON: primeiro o
// que se lê para entender a partida, depois os eventos brutos.
type Partida struct {
	Metadata Metadata   `json:"metadata"`
	Quality  Qualidade  `json:"quality"`
	Players  []Jogador  `json:"players"`
	Focus    Foco       `json:"focus"`
	Summary  []Resumo   `json:"summary"`
	Rounds   []Round    `json:"rounds"`
	Economy  []Economia `json:"economy"`
	Kills    []Kill     `json:"kills"`
	Grenades []Granada  `json:"grenades"`
	Damage   []Dano     `json:"damage"`
	Shots    []Tiro     `json:"shots"`
}

type Metadata struct {
	SchemaVersao      string         `json:"schema_versao"`
	ProgramaVersao    string         `json:"programa_versao"`
	Biblioteca        Biblioteca     `json:"biblioteca"`
	Demo              Demo           `json:"demo"`
	Plataforma        string         `json:"plataforma"`
	PlataformaOrigem  string         `json:"plataforma_origem"`
	Servidor          string         `json:"servidor"`
	Mapa              string         `json:"mapa"`
	Data              string         `json:"data"`
	DataHora          Texto          `json:"data_hora"`
	DataOrigem        string         `json:"data_origem"`
	VersaoJogo        int            `json:"versao_jogo"`
	Tickrate          float64        `json:"tickrate"`
	Times             Times          `json:"times"`
	Placar            Placar         `json:"placar"`
	RoundsJogados     int            `json:"rounds_jogados"`
	Overtime          bool           `json:"overtime"`
	TipoTermino       string         `json:"tipo_termino"`
	ElegivelEvolucao  bool           `json:"elegivel_evolucao"`
	MotivosInelegivel []string       `json:"motivos_inelegivel"`
	JogadorAnalisado  string         `json:"jogador_analisado"`
	Anotacoes         map[string]any `json:"anotacoes"`
	Parametros        Parametros     `json:"parametros"`
	Unidades          Unidades       `json:"unidades"`
}

type Biblioteca struct {
	Nome   string `json:"nome"`
	Versao string `json:"versao"`
}

type Demo struct {
	Arquivo      string `json:"arquivo"`
	LastModified string `json:"lastmodified"`
	SHA256       string `json:"sha256"`
	TamanhoBytes int64  `json:"tamanho_bytes"`
}

// Times: A é sempre quem começou de CT. A letra acompanha o time na virada.
type Times struct {
	A Time `json:"A"`
	B Time `json:"B"`
}

type Time struct {
	Nome        Texto  `json:"nome"`
	LadoInicial string `json:"lado_inicial"`
}

type Placar struct {
	A int `json:"A"`
	B int `json:"B"`
}

// Parametros são os limites usados nas métricas que dependem de um corte.
type Parametros struct {
	TradeMaxS           float64 `json:"trade_max_s"`
	MortePrecoceS       float64 `json:"morte_precoce_s"`
	PrimeiroTiroPausaS  float64 `json:"primeiro_tiro_pausa_s"`
	TiroParadoFracao    float64 `json:"tiro_parado_fracao_vel_max"`
	CompraEcoAbaixoDe   int     `json:"compra_eco_abaixo_de"`
	CompraFullAPartirDe int     `json:"compra_full_a_partir_de"`
}

type Unidades struct {
	Posicao    string `json:"posicao"`
	Distancia  string `json:"distancia"`
	Velocidade string `json:"velocidade"`
	Segundos   string `json:"segundos"`
}

type Jogador struct {
	SteamID             string        `json:"steamid"`
	Nickname            string        `json:"nickname"`
	Time                string        `json:"time"`
	LadoInicial         string        `json:"lado_inicial"`
	Bot                 bool          `json:"bot"`
	Desconexoes         []Desconexao  `json:"desconexoes"`
	Classificacao       *Classificado `json:"classificacao"`
	ClassificacaoMotivo string        `json:"classificacao_motivo,omitempty"`
	// TotaisDoJogo é o placar mantido pelo próprio CS2, usado para conferir os eventos.
	TotaisDoJogo *Totais `json:"totais_do_jogo"`
}

type Desconexao struct {
	Round int `json:"round"`
	Tick  int `json:"tick"`
}

type Classificado struct {
	Tipo     string `json:"tipo"`
	Antes    *int   `json:"antes"`
	Depois   *int   `json:"depois"`
	Vitorias int    `json:"vitorias"`
}

type Totais struct {
	Kills         int `json:"kills"`
	Deaths        int `json:"deaths"`
	Assists       int `json:"assists"`
	Headshots     int `json:"headshots"`
	Dano          int `json:"dano"`
	UtilityDamage int `json:"utility_damage"`
}

type Round struct {
	Numero int `json:"numero"`
	// Jogado é false no round "fantasma" criado pela rendição: ele vale no placar,
	// mas não entra no divisor de ADR e KAST.
	Jogado          bool         `json:"jogado"`
	Overtime        int          `json:"overtime"`
	LadoA           string       `json:"lado_A"`
	LadoB           string       `json:"lado_B"`
	Vencedor        Texto        `json:"vencedor"`
	VencedorLado    Texto        `json:"vencedor_lado"`
	CondicaoVitoria string       `json:"condicao_vitoria"`
	PlacarAntes     Placar       `json:"placar_antes"`
	PlacarDepois    Placar       `json:"placar_depois"`
	TickInicio      int          `json:"tick_inicio"`
	TickFimFreeze   *int         `json:"tick_fim_freeze"`
	TickFim         *int         `json:"tick_fim"`
	DuracaoS        *float64     `json:"duracao_s"`
	CompraCT        Texto        `json:"compra_ct"`
	CompraTR        Texto        `json:"compra_tr"`
	Plant           *EventoBomba `json:"plant"`
	Defuse          *EventoBomba `json:"defuse"`
	Explosao        *EventoBomba `json:"explosao"`
}

type EventoBomba struct {
	Tick     int     `json:"tick"`
	Segundos float64 `json:"segundos"`
	Jogador  Texto   `json:"jogador"`
	Bombsite Texto   `json:"bombsite"`
}

// Economia é a foto de um jogador no fim do freeze. Existir uma linha aqui também
// significa que o jogador participou daquele round.
type Economia struct {
	Round            int      `json:"round"`
	Jogador          string   `json:"jogador"`
	Time             string   `json:"time"`
	Lado             string   `json:"lado"`
	Dinheiro         int      `json:"dinheiro"`
	ValorEquipamento int      `json:"valor_equipamento"`
	Armas            []string `json:"armas"`
	Granadas         []string `json:"granadas"`
	Colete           int      `json:"colete"`
	Capacete         bool     `json:"capacete"`
	Kit              bool     `json:"kit"`
	C4               bool     `json:"c4"`
}

type Posicao struct {
	X     int   `json:"x"`
	Y     int   `json:"y"`
	Z     int   `json:"z"`
	Local Texto `json:"local"`
}

type Suporte struct {
	Jogador    string  `json:"jogador"`
	DistanciaM float64 `json:"distancia_m"`
}

type Kill struct {
	Round       int      `json:"round"`
	Tick        int      `json:"tick"`
	Segundos    float64  `json:"segundos"`
	Tipo        string   `json:"tipo"`
	Killer      Texto    `json:"killer"`
	KillerLado  Texto    `json:"killer_lado"`
	Vitima      string   `json:"vitima"`
	VitimaLado  string   `json:"vitima_lado"`
	Assister    Texto    `json:"assister"`
	FlashAssist bool     `json:"flash_assist"`
	Arma        string   `json:"arma"`
	Headshot    bool     `json:"headshot"`
	Wallbang    bool     `json:"wallbang"`
	Smoke       bool     `json:"atraves_smoke"`
	NoScope     bool     `json:"no_scope"`
	KillerCego  bool     `json:"killer_cego"`
	PosKiller   *Posicao `json:"pos_killer"`
	PosVitima   *Posicao `json:"pos_vitima"`
	DistanciaM  *float64 `json:"distancia_m"`
	// Vivos em cada time logo depois desta morte.
	VivosCT int `json:"vivos_ct"`
	VivosTR int `json:"vivos_tr"`
	// Teammate vivo mais próximo da vítima. null se ela era a última do time.
	Suporte  *Suporte `json:"suporte"`
	PosRound bool     `json:"pos_round"`
	ViaBot   bool     `json:"via_bot,omitempty"`

	// Preenchidos pela análise, depois da leitura.
	Opening     bool     `json:"opening"`
	Trocada     bool     `json:"trocada"`
	TrocadaPor  Texto    `json:"trocada_por"`
	TempoTrocaS *float64 `json:"tempo_troca_s"`
	// Trade é true quando esta kill vingou a morte recente de um teammate.
	Trade bool `json:"trade"`
}

type Dano struct {
	Round        int      `json:"round"`
	Tick         int      `json:"tick"`
	Segundos     float64  `json:"segundos"`
	Autor        Texto    `json:"autor"`
	AutorLado    Texto    `json:"autor_lado"`
	Vitima       string   `json:"vitima"`
	Relacao      string   `json:"relacao"`
	Arma         string   `json:"arma"`
	DanoBruto    int      `json:"dano_bruto"`
	VidaTirada   int      `json:"vida_tirada"`
	VidaRestante int      `json:"vida_restante"`
	DanoColete   int      `json:"dano_colete"`
	Colete       int      `json:"colete_restante"`
	ParteCorpo   string   `json:"parte_corpo"`
	PosAutor     *Posicao `json:"pos_autor"`
	PosVitima    *Posicao `json:"pos_vitima"`
	// Utility: explosão de HE ou fogo. A granada que só bate no corpo não conta.
	Utility  bool `json:"utility"`
	PosRound bool `json:"pos_round"`
	ViaBot   bool `json:"via_bot,omitempty"`
}

// Tiro é um disparo de arma de fogo ou zeus. Faca e granada não entram.
type Tiro struct {
	Round      int      `json:"round"`
	Tick       int      `json:"tick"`
	Segundos   float64  `json:"segundos"`
	Jogador    string   `json:"jogador"`
	Lado       string   `json:"lado"`
	Arma       string   `json:"arma"`
	Pos        *Posicao `json:"pos"`
	Velocidade *float64 `json:"velocidade"`
	VelX       *float64 `json:"vel_x"`
	VelY       *float64 `json:"vel_y"`
	VelZ       *float64 `json:"vel_z"`
	Agachado   bool     `json:"agachado"`
	NoAr       bool     `json:"no_ar"`
	Scope      bool     `json:"scope"`
	Acertou    bool     `json:"acertou"`
	ViaBot     bool     `json:"via_bot,omitempty"`
}

type Granada struct {
	Round         int        `json:"round"`
	Tipo          string     `json:"tipo"`
	Autor         Texto      `json:"autor"`
	AutorLado     Texto      `json:"autor_lado"`
	Tick          int        `json:"tick"`
	Segundos      float64    `json:"segundos"`
	PosLancamento *Posicao   `json:"pos_lancamento"`
	Detonou       bool       `json:"detonou"`
	TickDetonacao *int       `json:"tick_detonacao"`
	SegDetonacao  *float64   `json:"segundos_detonacao"`
	PosDetonacao  *Posicao   `json:"pos_detonacao"`
	DanoInimigos  int        `json:"dano_inimigos"`
	DanoTeammates int        `json:"dano_teammates"`
	Atingidos     []Atingido `json:"atingidos"`
	Cegados       []Cegado   `json:"cegados"`
	ViaBot        bool       `json:"via_bot,omitempty"`
}

type Atingido struct {
	Jogador    string `json:"jogador"`
	Relacao    string `json:"relacao"`
	VidaTirada int    `json:"vida_tirada"`
}

type Cegado struct {
	Jogador  string  `json:"jogador"`
	Relacao  string  `json:"relacao"`
	DuracaoS float64 `json:"duracao_s"`
}

type Resumo struct {
	Jogador  string        `json:"jogador"`
	Nickname string        `json:"nickname"`
	Time     string        `json:"time"`
	Total    Metricas      `json:"total"`
	CT       Metricas      `json:"ct"`
	TR       Metricas      `json:"tr"`
	PorArma  []MetricaArma `json:"por_arma"`
	// Sempre null na v1. O motivo de cada uma está em quality.metricas.
	CrosshairPlacement *float64 `json:"crosshair_placement"`
	TempoReacao        *float64 `json:"tempo_reacao"`
	TTD                *float64 `json:"ttd"`
}

type Metricas struct {
	Rounds        int      `json:"rounds"`
	Kills         int      `json:"kills"`
	Deaths        int      `json:"deaths"`
	Assists       int      `json:"assists"`
	FlashAssists  int      `json:"flash_assists"`
	Headshots     int      `json:"headshots"`
	HeadshotPct   *float64 `json:"headshot_pct"`
	KD            *float64 `json:"kd"`
	TeamKills     int      `json:"team_kills"`
	Dano          *int     `json:"dano"`
	ADR           *float64 `json:"adr"`
	UtilityDamage *int     `json:"utility_damage"`

	OpeningKills  int      `json:"opening_kills"`
	OpeningDeaths int      `json:"opening_deaths"`
	TradeKills    int      `json:"trade_kills"`
	MortesTroca   int      `json:"mortes_trocadas"`
	KASTRounds    int      `json:"kast_rounds"`
	KASTPct       *float64 `json:"kast_pct"`
	Rating20      *float64 `json:"rating_2_0"`

	Multikills Multikills `json:"multikills"`
	Clutches   []Clutches `json:"clutches"`

	MortesPrecoces    int      `json:"mortes_precoces"`
	SuporteMedioM     *float64 `json:"distancia_suporte_media_m"`
	MortesComSuporte  int      `json:"mortes_com_teammate_vivo"`
	GranadasLancadas  Lancadas `json:"granadas_lancadas"`
	InimigosCegados   *int     `json:"inimigos_cegados"`
	CegueiraInimigosS *float64 `json:"cegueira_inimigos_s"`
	TeammatesCegados  *int     `json:"teammates_cegados"`

	Tiros               *int     `json:"tiros"`
	TirosAcertados      *int     `json:"tiros_acertados"`
	PrimeirosTiros      *int     `json:"primeiros_tiros"`
	PrimeirosTirosPct   *float64 `json:"primeiro_tiro_acerto_pct"`
	TirosRifle          *int     `json:"tiros_rifle"`
	TirosRifleParadoPct *float64 `json:"tiro_parado_pct"`
}

type Multikills struct {
	K2 int `json:"2k"`
	K3 int `json:"3k"`
	K4 int `json:"4k"`
	K5 int `json:"5k"`
}

type Clutches struct {
	X          int `json:"x"`
	Tentativas int `json:"tentativas"`
	Vitorias   int `json:"vitorias"`
}

type Lancadas struct {
	HE    int `json:"he"`
	Flash int `json:"flash"`
	Smoke int `json:"smoke"`
	Fogo  int `json:"fogo"`
	Decoy int `json:"decoy"`
}

type MetricaArma struct {
	Arma      string `json:"arma"`
	Kills     int    `json:"kills"`
	Headshots int    `json:"headshots"`
	Dano      int    `json:"dano"`
	Tiros     int    `json:"tiros"`
	Acertos   int    `json:"acertos"`
}

type Foco struct {
	Jogador    string      `json:"jogador"`
	Encontrado bool        `json:"encontrado"`
	Nickname   Texto       `json:"nickname"`
	Rounds     []FocoRound `json:"rounds"`
}

type FocoRound struct {
	Round            int         `json:"round"`
	Lado             string      `json:"lado"`
	Resultado        string      `json:"resultado"`
	CondicaoVitoria  string      `json:"condicao_vitoria"`
	CompraTime       Texto       `json:"compra_time"`
	Dinheiro         int         `json:"dinheiro"`
	ValorEquipamento int         `json:"valor_equipamento"`
	Armas            []string    `json:"armas"`
	Granadas         []string    `json:"granadas"`
	Kills            int         `json:"kills"`
	Assists          int         `json:"assists"`
	Morreu           bool        `json:"morreu"`
	Dano             int         `json:"dano"`
	UtilityDamage    int         `json:"utility_damage"`
	InimigosCegados  int         `json:"inimigos_cegados"`
	KAST             bool        `json:"kast"`
	KASTMotivos      []string    `json:"kast_motivos"`
	Opening          Texto       `json:"opening"`
	Clutch           *FocoClutch `json:"clutch"`
	Morte            *FocoMorte  `json:"morte"`
}

type FocoClutch struct {
	X      int  `json:"x"`
	Venceu bool `json:"venceu"`
}

type FocoMorte struct {
	Tick        int      `json:"tick"`
	Segundos    float64  `json:"segundos"`
	Precoce     bool     `json:"precoce"`
	Local       Texto    `json:"local"`
	Killer      Texto    `json:"killer"`
	Arma        string   `json:"arma"`
	DistanciaM  *float64 `json:"distancia_m"`
	Suporte     *Suporte `json:"suporte"`
	Trocada     bool     `json:"trocada"`
	TempoTrocaS *float64 `json:"tempo_troca_s"`
	PosRound    bool     `json:"pos_round"`
}

type Qualidade struct {
	Confiavel  bool        `json:"confiavel"`
	Validacoes []Validacao `json:"validacoes"`
	Avisos     []string    `json:"avisos"`
	Metricas   []Metrica   `json:"metricas"`
}

type Validacao struct {
	Nome       string   `json:"nome"`
	OK         bool     `json:"ok"`
	Diferencas []string `json:"diferencas"`
}

// Metrica declara a natureza de cada número: observada, calculada, estimada,
// externa ou indisponivel.
type Metrica struct {
	Nome      string `json:"nome"`
	Natureza  string `json:"natureza"`
	Definicao string `json:"definicao,omitempty"`
	Motivo    string `json:"motivo,omitempty"`
}
