package leitor

import (
	"slices"
	"strings"

	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/common"
)

type classe int

const (
	classeOutra classe = iota
	classePistola
	classeSMG
	classePesada
	classeRifle
	classeSniper
	classeZeus
	classeFaca
	classeGranada
)

type arma struct {
	Nome   string
	Classe classe
}

// armas traduz o nome interno do jogo (sem o "weapon_") para o nome usado no JSON.
var armas = map[string]arma{
	"glock":         {"Glock-18", classePistola},
	"hkp2000":       {"P2000", classePistola},
	"usp_silencer":  {"USP-S", classePistola},
	"p250":          {"P250", classePistola},
	"cz75a":         {"CZ75-Auto", classePistola},
	"fiveseven":     {"Five-SeveN", classePistola},
	"tec9":          {"Tec-9", classePistola},
	"elite":         {"Dual Berettas", classePistola},
	"deagle":        {"Desert Eagle", classePistola},
	"revolver":      {"R8 Revolver", classePistola},
	"mac10":         {"MAC-10", classeSMG},
	"mp9":           {"MP9", classeSMG},
	"mp7":           {"MP7", classeSMG},
	"mp5sd":         {"MP5-SD", classeSMG},
	"ump45":         {"UMP-45", classeSMG},
	"p90":           {"P90", classeSMG},
	"bizon":         {"PP-Bizon", classeSMG},
	"nova":          {"Nova", classePesada},
	"xm1014":        {"XM1014", classePesada},
	"mag7":          {"MAG-7", classePesada},
	"sawedoff":      {"Sawed-Off", classePesada},
	"m249":          {"M249", classePesada},
	"negev":         {"Negev", classePesada},
	"galilar":       {"Galil AR", classeRifle},
	"famas":         {"FAMAS", classeRifle},
	"ak47":          {"AK-47", classeRifle},
	"m4a1":          {"M4A4", classeRifle},
	"m4a1_silencer": {"M4A1-S", classeRifle},
	"sg556":         {"SG 553", classeRifle},
	"aug":           {"AUG", classeRifle},
	"ssg08":         {"SSG 08", classeSniper},
	"awp":           {"AWP", classeSniper},
	"scar20":        {"SCAR-20", classeSniper},
	"g3sg1":         {"G3SG1", classeSniper},
	"taser":         {"Zeus x27", classeZeus},
	"hegrenade":     {"HE", classeGranada},
	"flashbang":     {"Flashbang", classeGranada},
	"smokegrenade":  {"Smoke", classeGranada},
	"decoy":         {"Decoy", classeGranada},
	"molotov":       {"Molotov", classeGranada},
	"incgrenade":    {"Incendiaria", classeGranada},
	"inferno":       {"Fogo", classeGranada},
	"planted_c4":    {"C4", classeOutra},
	"c4":            {"C4", classeOutra},
	"world":         {"Mundo", classeOutra},
	"worldspawn":    {"Mundo", classeOutra},
	"":              {"Mundo", classeOutra},
}

func buscarArma(nomeInterno string) arma {
	n := strings.TrimPrefix(nomeInterno, "weapon_")
	if a, ok := armas[n]; ok {
		return a
	}
	// "usp_silencer_off" e "m4a1_silencer_off" são a mesma arma sem o silenciador.
	if a, ok := armas[strings.TrimSuffix(n, "_off")]; ok {
		return a
	}
	if strings.Contains(n, "knife") || strings.Contains(n, "bayonet") {
		return arma{"Faca", classeFaca}
	}
	return arma{n, classeOutra}
}

func (a arma) atira() bool {
	return a.Classe >= classePistola && a.Classe <= classeZeus
}

// nomeInterno traduz os códigos da biblioteca (usados no inventário) para o nome do jogo.
var nomeInterno = map[common.EquipmentType]string{
	common.EqGlock: "glock", common.EqP2000: "hkp2000", common.EqUSP: "usp_silencer",
	common.EqP250: "p250", common.EqCZ: "cz75a", common.EqFiveSeven: "fiveseven",
	common.EqTec9: "tec9", common.EqDualBerettas: "elite", common.EqDeagle: "deagle",
	common.EqRevolver: "revolver", common.EqMac10: "mac10", common.EqMP9: "mp9",
	common.EqMP7: "mp7", common.EqMP5: "mp5sd", common.EqUMP: "ump45", common.EqP90: "p90",
	common.EqBizon: "bizon", common.EqNova: "nova", common.EqXM1014: "xm1014",
	common.EqMag7: "mag7", common.EqSawedOff: "sawedoff", common.EqM249: "m249",
	common.EqNegev: "negev", common.EqGalil: "galilar", common.EqFamas: "famas",
	common.EqAK47: "ak47", common.EqM4A4: "m4a1", common.EqM4A1: "m4a1_silencer",
	common.EqSG553: "sg556", common.EqAUG: "aug", common.EqSSG08: "ssg08", common.EqAWP: "awp",
	common.EqScar20: "scar20", common.EqG3SG1: "g3sg1", common.EqZeus: "taser",
	common.EqHE: "hegrenade", common.EqFlash: "flashbang", common.EqSmoke: "smokegrenade",
	common.EqDecoy: "decoy", common.EqMolotov: "molotov", common.EqIncendiary: "incgrenade",
}

func nomeEquipamento(t common.EquipmentType) string {
	if n, ok := nomeInterno[t]; ok {
		return armas[n].Nome
	}
	return t.String()
}

// alternativas: o evento de dano só conhece a arma "padrão" do slot. Uma USP-S
// aparece como P2000, uma M4A1-S como M4A4, e assim por diante.
var alternativas = map[string][]string{
	"P2000":        {"USP-S"},
	"M4A4":         {"M4A1-S"},
	"P250":         {"CZ75-Auto"},
	"Five-SeveN":   {"CZ75-Auto"},
	"Tec-9":        {"CZ75-Auto"},
	"Desert Eagle": {"R8 Revolver"},
	"MP7":          {"MP5-SD"},
}

// mesmaArma diz se o disparo pode ser a origem do dano.
func mesmaArma(doDano, doTiro string) bool {
	return doDano == doTiro || slices.Contains(alternativas[doDano], doTiro)
}
