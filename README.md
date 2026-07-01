# Conta-palavras Concorrente em Go

Programa em Go que conta a frequência de palavras em um arquivo texto, em duas
versões — **sequencial** e **concorrente** — que produzem exatamente o mesmo
resultado. A sequencial serve de gabarito de corretude e de baseline de desempenho.

## Problema

Dado um arquivo texto, contar quantas vezes cada palavra aparece e imprimir as **20
palavras mais frequentes**. O programa implementa a contagem de duas formas — uma
sequencial e uma concorrente (fan-out/fan-in) — mede o tempo de cada uma, **compara os
mapas completos** para garantir que são idênticos e imprime o top-20.

## Compilação e execução

O dataset `AChristmasCarol_CharlesDickens_English.txt` já está no repositório. Caso
precise baixá-lo novamente:

```sh
curl -L -o AChristmasCarol_CharlesDickens_English.txt https://raw.githubusercontent.com/FilipeLopesPires/LargeText-WordCount/main/datasets/AChristmasCarol_CharlesDickens/AChristmasCarol_CharlesDickens_English.txt
```

Compilar e rodar (o número de workers é opcional; default = `runtime.NumCPU()`):

```sh
# rodar direto
go run . AChristmasCarol_CharlesDickens_English.txt 4

# ou compilar um binário e executar
go build -o contapalavras .
./contapalavras AChristmasCarol_CharlesDickens_English.txt 4
```

Há também um arquivo `teste_pequeno.txt` (3 linhas, com acentos e pontuação) usado
como caso de corretude nos testes automatizados:

```sh
go run . teste_pequeno.txt
go test ./...          # testes de corretude
go test -race ./...    # testes sob o detector de corrida
```

Uso: `contapalavras <caminho-do-arquivo> [workers]`. Sem argumento, ou com `workers`
inválido (`< 1` ou não-inteiro), o programa imprime a mensagem de uso em `stderr` e sai
com código 1.

### Saída (exemplo)

```
Workers: 4
Tempo sequencial: 2.921ms
Tempo concorrente: 2.538ms
Resultados iguais: sim

Top 20:
 1. the                  1622
 2. and                  1072
 3. was                  435
 ...
```

## Estratégia concorrente escolhida

Padrão **fan-out / fan-in (MapReduce)** com estado privado por goroutine:

- **Produtor único**: uma goroutine lê o arquivo (leitura não paralelizada), fatia as
  linhas em **chunks de 256 linhas** e os envia por um channel bufferizado; ao
  terminar, fecha o canal.
- **Pool de workers** (número configurável por argumento; `workers < 1` cai para
  `NumCPU`): cada worker consome chunks e conta em um **mapa local** privado
  (`map[string]int`) — nenhum estado compartilhado no caminho quente.
- **`WaitGroup`** sinaliza o término dos workers; ao final, cada worker envia seu mapa
  parcial por um segundo channel.
- **Agregador único** (a `main`) soma os parciais em um mapa global via `mergeCounts`.
  A soma é comutativa/associativa ⇒ o total independe da ordem de chegada.

Assim não há `concurrent map writes`, não há Mutex no hot path, e a igualdade com o
sequencial é consequência da arquitetura.

## Alternativas consideradas

| Alternativa | Papel | Avaliação |
|---|---|---|
| Mapa global + Mutex | estado | Lock por incremento ⇒ contenção altíssima; ganho ~nulo. Descartada. |
| `sync.Map` | estado | Otimizado para escrita-única/leitura-múltipla ou chaves disjuntas — o oposto do nosso `++` repetido na mesma chave; boxing lento. Descartada. |
| Channels | orquestração | Idiomático; backpressure via buffer. **Adotada** (com lotes de linhas, não palavra a palavra). |
| WaitGroup | orquestração | Sinaliza término; não protege estado. **Adotada.** |
| Pool de workers | orquestração | Nº fixo ~`NumCPU`; evita explosão de goroutines. **Adotada.** |
| **Mapas locais + redução** | estado | Zero estado compartilhado na contagem; escala bem. **Escolhida.** |

## Justificativa

Priorizando **correção**, depois **simplicidade** e **demonstração da técnica**: sem
estado compartilhado no hot path, o risco de condição de corrida é praticamente nulo, a
sincronização é mínima (só o `WaitGroup` + a redução serial) e o resultado é idêntico
ao sequencial por construção. Mutex e `sync.Map` foram descartados por contenção e por
serem a "ferramenta certa para o problema errado", respectivamente.

## Normalização das palavras

Funções puras compartilhadas pelas duas versões (garantem regras idênticas):

- `strings.Fields` para tokenizar (quebra por qualquer espaço em branco).
- `strings.ToLower` para unificar caixa.
- `strings.TrimFunc` removendo caracteres que não são letra nem dígito **apenas nas
  bordas** (remove a pontuação simples grudada, ex.: `casa!`, `árvore?`, `azul.`).
- Descarte de tokens com `utf8.RuneCountInString(palavra) < 3` (contagem em **runes**,
  por causa do UTF-8; acentos como `á`/`é` contam como 1 rune).

Números são preservados (`unicode.IsNumber`), e pontuação **interna** não é removida —
o roteiro pede apenas "remover pontuação simples", e essa escolha mantém a semântica
esperada (validada no `teste_pequeno.txt`).

## Comparação entre resultados

A corretude é verificada comparando o **mapa completo** (não apenas o top-20) da versão
concorrente contra o da sequencial, via `sameCounts` (mesmo tamanho + toda chave com o
mesmo valor; equivalente a `reflect.DeepEqual`). O top-20 é só apresentação — um bug de
concorrência tende a errar contagens de palavras **raras**, invisíveis no top-20 mas
detectáveis no mapa inteiro.

Os testes automatizados (`main_test.go`) comparam seq × conc para workers **{1, 2, 3,
4, 8}** — inclusive `3`, que exercita o último chunk parcial — tanto no
`teste_pequeno.txt` quanto no **dataset grande**, todos rodados sob `go test -race`. Em
todas as execuções o resultado foi `Resultados iguais: sim`.

## Medição do tempo

O cronômetro (`time.Now`/`time.Since`) envolve **apenas a contagem**. A leitura do
arquivo é feita **uma única vez, fora do cronômetro**, e a **mesma** `[]string` alimenta
as duas versões; a ordenação e a impressão também ficam fora da medição. Assim a
comparação seq × conc reflete só o trabalho de contagem, sem ruído de I/O de disco.

### Tabela de tempos

Mediana de 5 execuções do binário (sem `-race`) sobre o dataset (~160 KB / ~29k
palavras):

| Versão | Tempo | Speedup |
|---|---|---|
| Sequencial (referência) | ~3.0 ms | 1.00× |
| Concorrente — 1 worker | 4.553 ms | 0.71× |
| Concorrente — 2 workers | 2.958 ms | 1.07× |
| Concorrente — 4 workers | 2.538 ms | 1.15× |
| Concorrente — 8 workers | 2.684 ms | 1.14× |

## Análise de desempenho

Para este dataset a concorrência **quase não compensa**:

- **1 worker é o pior caso** (0.71×): sem paralelismo, paga só o overhead de setup
  (criar goroutines, 2 channels, fatiar/enviar chunks, redução) — um "piso" de ~1.5 ms.
- **2-4 workers** superam o sequencial, mas o ganho é **marginal (~1.15× no melhor
  caso)**. Os valores de **4 workers (1.15×) e 8 workers (1.14×) são estatisticamente um
  empate**: estão dentro do ruído de medição, já que o próprio tempo sequencial oscila
  ~2.9-3.2 ms entre execuções. **Não** se pode afirmar que "8 é pior que 4" — ambos
  **saturam** no mesmo patamar.
- O gargalo é **falta de trabalho**, não de núcleos (a máquina tem 12): o arquivo é
  pequeno demais para amortizar o overhead fixo; leitura não paralelizada + redução
  serial limitam o ganho (lei de Amdahl).

O tamanho do arquivo é o fator dominante. Num arquivo ordens de grandeza maior, o
overhead fixo se tornaria desprezível e o **mesmo código** tenderia a um speedup real
(estimado 6-10×, não 12×, pela fração serial). O valor da versão concorrente aqui é
**pedagógico** (fan-out/fan-in correto, resultado idêntico) e de **escalabilidade
futura** — os chunks de 256 (granularidade grossa) existem justamente para isso.

Para conclusões de desempenho mais firmes, o ideal seria usar `testing.B` (benchmark) e
entradas maiores; a tendência aqui, porém, é clara e coerente com a teoria.

## Condições de corrida

Sem condição de corrida e sem deadlock, confirmado por análise e por `go test -race`:

- O mapa `local` de cada worker é **estritamente privado**; a posse é transferida ao
  agregador pelo envio no channel (que estabelece *happens-before*).
- `linhas` é **só-leitura** após `readFile`; leituras concorrentes sem escrita não são
  corrida no modelo de memória do Go.
- Sem deadlock: `close(chunks)` encerra o `range` dos workers; `wg.Wait()` **antes** de
  `close(parciais)` evita envio em canal fechado; o buffer evita bloqueio dos emissores.
- Contenção praticamente nula no hot path (nenhum lock por palavra); a única
  sincronização barata é o channel de chunks (amortizado por lotes de 256) e a redução.

Observação honesta: `-race` é um detector **dinâmico** — confirma ausência de corridas
nas execuções exercitadas, não é prova formal. Por isso rodamos com o dataset grande e
vários workers, maximizando as intercalações.

## Principais dificuldades

- Garantir que as duas versões produzam **exatamente** o mesmo mapa — resolvido com
  funções de normalização puras compartilhadas e comparação do mapa completo.
- Escolher a **granularidade** certa do channel (chunks de 256 linhas em vez de linha
  ou palavra) para não deixar o custo de sincronização dominar.
- Medir de forma **honesta**: isolar a contagem do I/O e reconhecer que, para 160 KB, a
  concorrência não traz ganho relevante — em vez de fabricar um speedup irreal.

---

## Perguntas finais para discussão

1. **Qual ferramenta de IA e ambiente foram usados?** Claude (modelo Opus 4.8) via
   Claude Code, numa dinâmica de dois agentes (um agente "IA" responde os prompts; o
   estudante analisa criticamente e implementa). Ambiente: Go 1.22.2, Linux (Pop!_OS,
   kernel 6.18), CPU com 12 núcleos.

2. **Qual estratégia concorrente foi escolhida?** Pool de workers + **mapas locais por
   worker + redução final** (fan-out/fan-in), orquestrado com channels (dados) e
   `WaitGroup` (término), com um produtor único enviando chunks de 256 linhas.

3. **Quais alternativas foram consideradas?** Mapa global + Mutex, `sync.Map`, channels,
   `WaitGroup`, pool de workers e mapas locais + redução. As de *estado* foram
   comparadas entre si; as de *orquestração* foram combinadas.

4. **Por que a escolhida pareceu mais adequada?** Melhor relação correção/simplicidade:
   sem estado compartilhado no hot path ⇒ risco de corrida praticamente nulo e
   sincronização mínima; o resultado idêntico ao sequencial é consequência da
   arquitetura, não de coincidência.

5. **O resultado concorrente foi exatamente igual ao sequencial?** **Sim.** Verificado
   com `sameCounts` sobre o **mapa completo** (não só top-20), para workers {1,2,3,4,8},
   no arquivo pequeno e no dataset grande, tudo sob `go test -race`. Todas as execuções:
   `Resultados iguais: sim`.

6. **A concorrência melhorou o desempenho?** Apenas **marginalmente** (~1.15× no melhor
   caso, 2-4 workers); com 1 worker ficou **mais lenta** que o sequencial. Para 160 KB
   o overhead domina; o mérito real é **pedagógico** e de **escalabilidade** para
   arquivos grandes.

7. **Onde poderia ocorrer condição de corrida?** Na **escrita simultânea no mesmo
   mapa** de frequências (que em Go é erro fatal). Foi evitada dando a cada worker um
   mapa **local** e fazendo a soma numa **única** goroutine agregadora.

8. **A sincronização era necessária?** Sim, mas **mínima**: o `WaitGroup` é o que
   permite saber quando todos os workers terminaram para fechar o canal de parciais e
   iniciar a redução com segurança. Não há locks no caminho quente.

9. **Houve contenção?** Praticamente **nenhuma** no hot path (sem Mutex/estado
   compartilhado). Há uma contenção teórica leve no channel único de chunks, tornada
   irrelevante pela granularidade grossa (256 linhas por mensagem).

10. **A IA sugeriu alguma solução problemática?** Sim: um comando `curl` **incorreto**,
    apontando para o Project Gutenberg e nomeando o arquivo `carol.txt` — corrigido para
    a URL e o nome reais do projeto. Também sugeriu, na fase de investigação, opções como
    `sync.Map` e mapa global + Mutex, que foram **corretamente descartadas** após a
    análise crítica.

11. **O que precisou ser corrigido na solução da IA?** O `curl`/nome de arquivo; a
    guarda `if n < 0` em `topN` (evitar panic); a troca de `len([]rune(...))` por
    `utf8.RuneCountInString` (idiomático, sem alocação); e a inclusão de `workers=3` no
    teste (para exercitar o último chunk parcial).

12. **Qual a diferença entre usar recursos concorrentes e construir uma boa solução
    concorrente?** Usar goroutines e channels é **fácil**; o difícil é garantir
    **correção idêntica ao sequencial**, **ausência de corrida/deadlock**,
    **sincronização mínima**, **granularidade adequada** e **medição honesta** — e,
    sobretudo, reconhecer **quando a concorrência não compensa**. Concorrência é um meio
    para correção-sob-paralelismo, não um fim que garante velocidade por si só.
