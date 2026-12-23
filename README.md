# csdemo

Lê demos de CS2 (`.dem`) e gera um JSON de análise para cada partida: placar, rounds, economia, kills, dano, tiros, granadas e um resumo por jogador com KAST, trades, clutches e rating 2.0. Ele separa o desempenho de um jogador escolhido e confere os números com o placar do próprio jogo.

Feito em Go com a biblioteca [demoinfocs-golang](https://github.com/markus-wa/demoinfocs-golang).

## Como usar

Precisa do Go 1.27 ou mais novo.

1. Coloque as demos em `D:\cs2demos` (no WSL, `/mnt/d/cs2demos`).
2. Rode:

   ```bash
   go run main.go
   ```

3. Os JSONs saem em `D:\cs2demos_analises`, um por partida, com o nome `match_<plataforma>_<mapa>_<data>_<hash>.json`.

Na próxima execução, só as demos novas são processadas. O programa só lê a pasta das demos: nunca grava, move ou apaga nada lá.

## Opções

| Opção | O que faz |
|---|---|
| `--demos PASTA` | lê as demos de outra pasta |
| `--analises PASTA` | grava os JSONs em outra pasta |
| `--forcar "nome.dem"` | refaz uma demo já analisada |
| `--forcar-todas` | refaz todas as demos da pasta |
| `--jogador STEAMID64` | escolhe o jogador analisado |
| `--morte-precoce SEGUNDOS` | muda o limite da morte precoce (padrão: 30) |
| `--estado ARQUIVO` | muda onde fica o registro do que já foi analisado (padrão: `src/estado.json`) |

`go run main.go --help` mostra todas.

## Data da partida

O programa usa a primeira fonte disponível:

1. um `.meta.json` ao lado da demo, se você escrever um (veja abaixo);
2. o `.dem.info` que a Valve baixa junto com as demos de Premier e Competitive. Copie os dois juntos;
3. o nome do arquivo das demos da GC (`2026-12-18__1359__...dem`, horário em UTC);
4. a data do arquivo, marcada como estimada.

## Arquivo `.meta.json` (opcional)

Mesmo nome da demo, terminando em `.meta.json`. Serve para corrigir a plataforma ou a data e para anotar o contexto da partida:

```json
{"plataforma": "gc", "data": "2026-12-18", "anotacoes": {"com_quem": "duo", "estado_mental": "cansado"}}
```

Se a demo já tiver sido analisada, rode com `--forcar` para ele pegar a mudança.

## O que tem no JSON

| Bloco | Conteúdo |
|---|---|
| `metadata` | mapa, plataforma, data, placar e se a partida entra na análise de evolução |
| `quality` | validações contra o placar do jogo e da Valve, avisos e como cada métrica é obtida |
| `focus` | o desempenho do jogador analisado, round a round |
| `summary` | métricas de cada um dos 10 jogadores, no total e por lado |
| `players`, `rounds`, `economy` | jogadores, rounds e compras |
| `kills`, `damage`, `shots`, `grenades` | os eventos da partida |

Só entram na análise de evolução as partidas de Premier, GC e FACEIT. Ficam de fora (`elegivel_evolucao: false`, com o motivo em `motivos_inelegivel`) as partidas de Competitive, de Cobblestone, de plataforma desconhecida, as demos incompletas e as que falham em alguma validação.

O `rating_2_0` é uma aproximação feita pela comunidade, a mesma do CS Demo Manager. A HLTV nunca publicou a fórmula.

## Estrutura

```
main.go          lê as opções e chama o lote
src/lote/        acha as demos novas, processa uma a uma e grava os JSONs
src/leitor/      abre o .dem e anota os fatos (kills, dano, tiros, rounds...)
src/analise/     calcula as métricas e valida os números
src/modelo/      define o formato do JSON e grava o arquivo
```

## Testes

```bash
go test ./src/...
```
