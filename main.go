// Lê demos de CS2 e gera um JSON de análise para cada uma.
//
//	go run main.go                          processa as demos novas
//	go run main.go --forcar "partida.dem"   refaz uma demo
//	go run main.go --forcar-todas           refaz todas
//	go run main.go --help                   mostra as opções
package main

import (
	"flag"
	"fmt"
	"os"

	"csdemo/src/analise"
	"csdemo/src/lote"
)

func main() {
	var c lote.Config
	flag.StringVar(&c.PastaDemos, "demos", "/mnt/d/cs2demos", "pasta com os arquivos .dem (o programa só lê)")
	flag.StringVar(&c.PastaAnalises, "analises", "/mnt/d/cs2demos_analises", "pasta onde os JSONs são gravados (D:\\cs2demos_analises)")
	flag.StringVar(&c.ArquivoEstado, "estado", "src/estado.json", "arquivo que lembra o que já foi analisado")
	flag.StringVar(&c.Forcar, "forcar", "", "refaz só esta demo, mesmo já analisada")
	flag.BoolVar(&c.ForcarTodas, "forcar-todas", false, "refaz todas as demos da pasta")
	flag.StringVar(&c.SteamID, "jogador", "76561198122704881", "SteamID64 do jogador analisado")
	flag.Float64Var(&c.MortePrecoce, "morte-precoce", analise.Padrao.MortePrecoceS, "segundos após o freeze que contam como morte precoce")
	flag.Parse()

	if err := lote.Rodar(c, lote.ProcessarDemo(c), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "ERRO:", err)
		os.Exit(1)
	}
}
