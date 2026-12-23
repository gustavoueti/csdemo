package leitor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"time"

	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/msg"
	"google.golang.org/protobuf/proto"

	"csdemo/src/modelo"
)

// Info é o resumo que a Valve grava ao lado das demos de matchmaking, num arquivo
// com o mesmo nome e final ".dem.info". É dele que vem a data real da partida.
type Info struct {
	Inicio    time.Time
	Placar    [2]int
	Jogadores map[string]modelo.Totais // só kills, deaths, assists e headshots
}

// LerInfo devolve nil, sem erro, quando a demo não tem o arquivo (GC e FACEIT não têm).
func LerInfo(caminhoDemo string) (*Info, error) {
	b, err := os.ReadFile(caminhoDemo + ".info")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m := new(msg.CDataGCCStrike15V2_MatchInfo)
	if err := proto.Unmarshal(b, m); err != nil {
		return nil, fmt.Errorf("o .dem.info está ilegível: %w", err)
	}
	if m.GetMatchtime() == 0 {
		return nil, errors.New("o .dem.info não tem a data da partida")
	}

	info := &Info{Inicio: time.Unix(int64(m.GetMatchtime()), 0).UTC(), Jogadores: map[string]modelo.Totais{}}
	rounds := m.GetRoundstatsall()
	if len(rounds) == 0 {
		return info, nil
	}
	fim := rounds[len(rounds)-1] // o último registro tem os totais da partida
	if s := fim.GetTeamScores(); len(s) == 2 {
		info.Placar = [2]int{int(s[0]), int(s[1])}
	}
	valor := func(lista []int32, i int) int {
		if i < len(lista) {
			return int(lista[i])
		}
		return 0
	}
	for i, conta := range fim.GetReservation().GetAccountIds() {
		id := strconv.FormatUint(common.ConvertSteamID32To64(conta), 10)
		info.Jogadores[id] = modelo.Totais{
			Kills:     valor(fim.GetKills(), i),
			Deaths:    valor(fim.GetDeaths(), i),
			Assists:   valor(fim.GetAssists(), i),
			Headshots: valor(fim.GetEnemyHeadshots(), i),
		}
	}
	return info, nil
}
