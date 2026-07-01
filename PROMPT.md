# PROMPT.md — Registro do uso de IA

## Contexto

- **Ferramenta de IA utilizada:** Claude (modelo Opus 4.8) via Claude Code, em uma
  dinâmica de dois agentes — um agente "IA" responde os prompts; este estudante
  analisa criticamente e implementa o código.
- **Ambiente:** Go 1.22.2, Linux (Pop!_OS, kernel 6.18), CPU com 12 núcleos.
- **Data:** 2026-07-01.

## Etapas

### Etapa 1 — Compreensão do problema

#### Prompt usado

> Quero implementar em Go um programa de contagem de frequência de palavras em um
> arquivo texto. O programa deve ter uma versão sequencial e uma versão concorrente.
> Explique o problema, as principais decisões de implementação e os cuidados
> necessários para garantir que as duas versões produzam exatamente o mesmo resultado.

#### Resumo da resposta da IA

- **Separar processamento de execução:** colocar a normalização/tokenização em
  funções puras compartilhadas, para que as duas versões nunca divirjam.
- **`normalizar()`:** `ToLower` + `TrimFunc` removendo não-letras/não-números apenas
  das **bordas** + descartar se `len([]rune) < 3` (contar em runes, não bytes, por
  causa dos acentos UTF-8).
- **`tokenizar()`:** `strings.Fields` (quebra por qualquer espaço em branco).
- **Sequencial:** `os.Open` + `bufio.Scanner` linha a linha, `freq[p]++`. É o
  gabarito — sem concorrência, correto por construção.
- **Concorrente:** fan-out/fan-in (MapReduce): um produtor lê linhas → canal → N
  workers, cada um com um map **local** → canal de parciais → 1 agregador que soma
  tudo. Nada de map compartilhado; soma é comutativa ⇒ mesmo resultado.
- **Comparação:** `reflect.DeepEqual` dos mapas (igualdade de conteúdo independe da
  ordem de iteração do map).
- **Riscos:** *concurrent map writes* (fatal), ordem não determinística do map na
  saída, deadlock/goroutine leak se esquecer `close()` do canal, ler o global antes
  do `wg.Wait()`, e a recomendação de usar `-race`.

#### Análise crítica (estudante)

- **Concordo com a separação processamento × execução.** É a decisão mais importante:
  se `normalizar`/`tokenizar` forem funções puras compartilhadas, a única diferença
  entre as versões é *como* as linhas são distribuídas, e a igualdade dos resultados
  vira consequência natural, não coincidência.

- **Concordo com `TrimFunc` só nas bordas, e ele é adequado às regras do roteiro.** O
  roteiro pede "remover pontuação simples". No `teste_pequeno.txt` a pontuação
  aparece grudada nas bordas: `casa!`, `árvore;`, `árvore?`, `azul.`, `Go.`, `útil,`,
  `erra.`. `TrimFunc` de bordas remove exatamente esses casos. **Decisão consciente:**
  não vamos remover pontuação *interna* (ex.: hífens ou apóstrofos no meio da
  palavra), porque o roteiro não pede e isso poderia fundir/quebrar tokens de forma
  indesejada. Se o dataset tivesse pontuação interna relevante, reavaliaríamos.

- **Concordo com contar em `[]rune`.** Em UTF-8, `é`/`á`/`Á` ocupam 2 bytes; usar
  `len(string)` (bytes) faria "azul" (4) e "é" (2 bytes, mas 1 rune) serem tratados
  errado no corte `< 3`. Contar runes é o correto para o critério de tamanho mínimo.
  Observação: `ToLower` deve vir *antes* do corte, e cuidamos que `Árvore` → `árvore`
  colapse com `árvore` minúsculo — as duas ocorrências do teste devem somar 2.

- **Concordo com o fan-out/fan-in com maps locais.** Evita `concurrent map writes`
  (que em Go é *fatal*, não um simples data race) sem precisar de mutex no caminho
  quente. O agregador único serializa a soma final.

- **Observação crítica registrada (importante):** a comparação de corretude precisa
  garantir que o **mapa completo** bata entre sequencial e concorrente — não apenas o
  top-20 exibido. Vou comparar os mapas inteiros com `reflect.DeepEqual` (ou
  equivalente), e só depois derivar o top-20 para exibição. Além disso, a **ordenação
  do top-20 precisa de desempate determinístico**: ordenar por frequência decrescente
  e, em empate, por palavra em ordem alfabética (`sort.Slice` com critério composto).
  Sem o desempate, palavras de mesma frequência sairiam em ordem arbitrária e as duas
  versões (ou execuções repetidas) poderiam imprimir listas diferentes mesmo com
  mapas idênticos — o que confundiria a verificação visual.

- **Ressalva sobre o limite de ~64 KB do `bufio.Scanner`:** o default do Scanner
  estoura em linhas muito longas. Para o `teste_pequeno.txt` e para *A Christmas
  Carol* (texto com quebras de linha normais) não deve ser problema, mas vou manter
  isso em mente e, se necessário, aumentar o buffer com `scanner.Buffer(...)`.

#### Respostas aos 6 itens da Etapa 1

- **(a) Como o arquivo será lido:** com `os.Open` + `bufio.Scanner` no modo padrão
  (`ScanLines`), processando **linha a linha**. Na versão concorrente, cada linha
  lida pelo produtor é enviada por um canal aos workers. Atenção ao limite default de
  ~64 KB por linha do Scanner (aumentar o buffer se algum arquivo exigir).

- **(b) Como as palavras serão separadas:** com `strings.Fields`, que quebra a linha
  por qualquer sequência de espaços em branco (espaço, tab, etc.), já descartando
  campos vazios.

- **(c) Como serão normalizadas:** `strings.ToLower` para unificar maiúsculas/
  minúsculas, `strings.TrimFunc` removendo caracteres que não são letra nem dígito
  **apenas nas bordas** (tira a pontuação simples grudada), e **descarte** de tokens
  com `len([]rune) < 3` (contagem em runes por causa do UTF-8). Tudo isso em uma
  função pura `normalizar`, compartilhada pelas duas versões.

- **(d) Como as frequências serão armazenadas:** em `map[string]int` (palavra →
  contagem). Na sequencial, um único map global. Na concorrente, **um map local por
  worker**, depois somados em um **map global** pelo agregador — nunca um map
  compartilhado sob escrita concorrente.

- **(e) Como a sequencial serve de referência:** por não ter concorrência, ela é
  correta por construção e vira o **gabarito** e o **baseline** de desempenho. A saída
  da concorrente será validada comparando o **mapa completo** contra o mapa da
  sequencial (`reflect.DeepEqual`); se baterem, a concorrente está correta.

- **(f) Problemas que podem aparecer na concorrente:**
  1. *Concurrent map writes* (erro fatal em Go) se houver map compartilhado —
     evitado com maps locais.
  2. Ordem de iteração do map é não determinística ⇒ a saída precisa de ordenação
     com **desempate determinístico** (freq desc, depois palavra asc).
  3. *Deadlock* / *goroutine leak* se esquecer de `close` no canal de linhas ou no de
     parciais.
  4. Ler o map global **antes** do `wg.Wait()` (resultado incompleto/inconsistente).
  5. Data races em geral ⇒ validar sempre com `go run -race` / `go test -race`.

#### Decisões tomadas nesta etapa

1. Funções puras compartilhadas `normalizar` e `tokenizar`; a diferença entre as
   versões fica só na estratégia de execução.
2. Normalização = `ToLower` + `TrimFunc` (bordas, não-letra/não-dígito) + descarte de
   `len([]rune) < 3`. Sem remoção de pontuação interna.
3. Leitura linha a linha com `bufio.Scanner`; atenção ao buffer de 64 KB.
4. Armazenamento em `map[string]int`; concorrente usa maps locais + agregador único
   (fan-out/fan-in), sem map compartilhado.
5. Corretude = comparar o **mapa completo** sequencial × concorrente com
   `reflect.DeepEqual`, não só o top-20.
6. Exibição do top-20 com ordenação **determinística**: frequência decrescente e, em
   empate, palavra em ordem alfabética crescente.
7. Validar concorrência com a flag `-race`.

### Etapa 2 — Investigação das alternativas concorrentes

#### Prompt usado

> Em Go, quais são as principais formas de implementar uma contagem concorrente de
> frequência de palavras em um arquivo texto? Compare alternativas como goroutines
> com channels, goroutines com WaitGroup, mapa global com Mutex, sync.Map, mapas
> locais com redução final e pool de workers. Para cada alternativa, indique
> vantagens, desvantagens, riscos de condição de corrida e custo de sincronização.

#### Resumo da resposta da IA

Insight central: as alternativas vivem em **dois eixos** que costumam ser
confundidos. **Eixo 1 = orquestração** (como as goroutines coordenam e terminam):
channels, WaitGroup, pool de workers. **Eixo 2 = estado** (onde/como o mapa é
acessado): mapa global+Mutex, `sync.Map`, mapas locais+redução. A escolha "correta"
combina uma opção de cada eixo — elas não são mutuamente exclusivas.

#### Alternativas: vantagens, desvantagens, corrida e custo de sincronização

**Eixo do ESTADO (onde mora o mapa):**

| Alternativa | Vantagens | Desvantagens | Risco de corrida | Custo de sincronização |
|---|---|---|---|---|
| **Mapa global + Mutex** | Simples de escrever e entender | Lock serializa *todo* incremento ⇒ contenção altíssima; ganho ~nulo ou negativo | Fatal `concurrent map writes` se esquecer o lock | Alto: um Lock/Unlock por palavra; `RWMutex` não ajuda (carga é 100% escrita) |
| **`sync.Map`** | Thread-safe pronto | Otimizado para "escreve-uma-vez/lê-muitas" ou chaves disjuntas — o oposto do nosso caso (escrita repetida na MESMA chave); sem `++` atômico (precisa `LoadOrStore`/`atomic`); boxing `interface{}` ⇒ lento | Sem corrida no acesso, mas o `++` não é atômico ⇒ perda de contagem se malfeito | Médio/alto: overhead de boxing e de load-modify-store por palavra |
| **Mapas locais + redução** | Zero estado compartilhado durante a contagem ⇒ zero contenção, escala ~linear | Mais memória (N mapas); exige uma fase de redução | Nenhum durante a contagem (cada map é privado da goroutine) | Mínimo: sincronização só no fim (redução por 1 goroutine) |

**Eixo da ORQUESTRAÇÃO (como as goroutines coordenam):**

| Alternativa | Vantagens | Desvantagens | Risco | Custo de sincronização |
|---|---|---|---|---|
| **Channels** | Idiomático; *backpressure* natural via buffer | Antipadrão mandar 1 palavra por vez (granularidade fina demais) | Deadlock / goroutine leak (não é data race) se esquecer `close` | Custo por mensagem ⇒ enviar **lotes/linhas/blocos**, não palavras |
| **WaitGroup** | Leve; ideal para sinalizar término | *Só* coordena término: não transporta dados nem protege o mapa | Erro clássico: WaitGroup + mapa global **sem** Mutex ⇒ ainda há corrida | Muito baixo (Add/Done/Wait) |
| **Pool de workers** | Nº fixo (~`NumCPU`) evita explosão de goroutines; reduz contenção | Precisa dimensionar bem | — | Baixo; CPU-bound ⇒ ~`NumCPU`; I/O-bound ⇒ pode passar de `NumCPU` |

**Veredito da IA:** mapas locais + redução é o melhor custo/benefício; Mutex só para
arquivos pequenos/didático; `sync.Map` é "a ferramenta certa para o problema errado".
A solução idiomática **combina**: pool de workers + channel de trabalho com buffer +
map local por worker + WaitGroup para término + redução final. Combinações que **não**
fazem sentido: mapas locais + Mutex (redundante), `sync.Map` + Mutex, pool + mapa
global sob Mutex (anula o paralelismo do pool).

#### Análise crítica (estudante)

- **Concordo com o veredito de mapas locais + redução**, e a explicação por eixos é
  esclarecedora: o erro comum (WaitGroup "protegendo" o mapa) fica óbvio quando se vê
  que WaitGroup é orquestração, não estado. Adoto a combinação idiomática: **pool de
  ~`NumCPU` workers + channel bufferizado + map local por worker + WaitGroup +
  redução por um agregador único**.

- **Concordo que `sync.Map` é a escolha errada aqui.** Nosso padrão é escrita
  repetida na mesma chave (a palavra "the" incrementa milhares de vezes); `sync.Map`
  brilha justamente no caso oposto. Além do boxing, o `++` exigiria `LoadOrStore`
  mais laço de CAS — mais complexo *e* mais lento que um map local.

- **Ressalva importante sobre desempenho no dataset pequeno (a registrar honestamente
  na Etapa 12):** o dataset é pequeno (~29k palavras / ~160 KB). Nessa escala o
  trabalho útil por linha é minúsculo, então o **overhead de criar goroutines, alocar
  N maps e passar mensagens por channel pode tornar a versão concorrente MAIS LENTA
  que a sequencial**. Isso é um resultado esperado e legítimo — não vou "esconder"
  nem forçar um número bonito; vou reportar honestamente e explicar que o ganho da
  concorrência aparece em entradas grandes (por isso também rodaremos em *A Christmas
  Carol* e, se útil, em versões replicadas do texto para ver a tendência).

- **Discordo (na prática) da granularidade linha-a-linha pura do channel.** Mandar uma
  linha por mensagem é fino demais e o custo de sincronização do channel pode dominar.
  **Decisão:** considerar enviar **lotes de linhas** (ex.: blocos de N linhas por
  mensagem) para amortizar o custo por mensagem. Começarei simples (linha a linha,
  mais fácil de validar a corretude) e, se o perfil mostrar o channel como gargalo,
  passo a lotes — registrando a comparação.

- **Concordo que Mutex é aceitável só como baseline didático.** Pode valer a pena
  implementá-lo *como comparação* (para mostrar empiricamente a contenção que a IA
  descreveu), mas a solução "oficial" concorrente será a de mapas locais + redução.

#### Decisões tomadas nesta etapa

1. Estratégia concorrente oficial: **mapas locais por worker + redução final**
   (zero estado compartilhado na contagem).
2. Orquestração: **pool de ~`NumCPU` workers + channel bufferizado + WaitGroup**;
   agregação final feita por **uma única** goroutine.
3. Descartar `sync.Map` (problema errado) e mapa global+Mutex (contenção) para a
   versão oficial; Mutex fica como possível baseline didático de comparação.
4. Granularidade: começar linha a linha (fácil de validar) e avaliar **lotes de
   linhas** se o channel virar gargalo.
5. Registrar honestamente na Etapa 12 que, para o dataset pequeno, a concorrente pode
   perder para a sequencial por overhead — e analisar a tendência em entradas maiores.

### Etapa 3 — Escolha da estratégia

#### Prompt usado

> Considerando o problema de contar frequência de palavras em um arquivo texto, qual
> estratégia concorrente em Go parece mais adequada? Justifique considerando correção,
> simplicidade, risco de condição de corrida, custo de sincronização e desempenho.

#### Resumo da recomendação da IA

Estratégia recomendada: **pool de workers configurável por linha de comando + mapas
locais por worker + redução final**, orquestrado com **channels** (dados) e
**WaitGroup** (término). Justificativa por critério:

- **Correção:** nada compartilhado no *hot path*; soma comutativa ⇒ resultado idêntico
  ao sequencial; validar com `reflect.DeepEqual`.
- **Simplicidade:** fácil raciocinar sobre a correção; Mutex *parece* simples, mas um
  `Lock` esquecido é falha fatal.
- **Risco de corrida:** praticamente nulo; menor superfície; único ponto sensível é a
  redução, que fica isolada em uma goroutine.
- **Custo de sincronização:** mínimo; sem contenção de lock no *hot path*.
- **Desempenho (honesto):** 160 KB é minúsculo; o overhead fixo da concorrência pode
  dominar; a leitura é I/O e não é paralelizada; a concorrente pode empatar ou ficar
  mais lenta — resultado esperado e legítimo de mostrar.

Implicações práticas: prioridade = (1) correção, (2) simplicidade/clareza, (3)
demonstrar fan-out/fan-in. Nº de workers configurável (flag/arg); `workers==1` é
baseline válido; **não** paralelizar a leitura (um único produtor); granularidade em
lote (linhas/blocos) para escalar; medir as duas versões e rodar `-race`.

#### DECISÃO: ACEITO + COMBINO

Decido **ACEITAR** a estratégia recomendada e **COMBINAR** explicitamente os
mecanismos de orquestração: **pool de workers (configurável) + channel de dados
bufferizado + WaitGroup para término + mapas locais por worker + redução final por uma
goroutine única**. A comparação com mapa global + Mutex fica apenas como raciocínio
mental (a contenção já foi analisada na Etapa 2); **não será implementada**, para não
gastar esforço num caminho que sabemos inferior.

Justificativa alinhada aos cinco critérios:

- **Correção:** é o critério de maior prioridade e a razão principal da escolha. Sem
  estado compartilhado na contagem, cada worker opera sobre um map privado; a
  agregação é uma soma comutativa e associativa, então a ordem de chegada das parciais
  não altera o total. Isso torna a igualdade com o sequencial uma *consequência* da
  arquitetura, verificável com `reflect.DeepEqual` do mapa completo.
- **Simplicidade:** o modelo fan-out/fan-in tem fluxo de dados claro (produtor →
  channel → workers → parciais → agregador) e é mais fácil de auditar do que lembrar
  de travar/destravar um Mutex em todo incremento. Menos oportunidades de erro fatal.
- **Risco de corrida:** minimizado por construção — a única região sensível (redução)
  é isolada e serial. Ainda assim, validarei com `-race`.
- **Custo de sincronização:** praticamente zero no caminho quente (nenhum lock por
  palavra); a sincronização só ocorre no envio pelo channel e na barreira final do
  WaitGroup/redução.
- **Desempenho:** aceito a análise honesta da IA. Para o dataset pequeno a concorrente
  pode não ganhar; isso será medido e reportado sem maquiagem na Etapa 12, com a
  tendência avaliada em entradas maiores. O objetivo aqui é demonstrar a técnica
  correta, não fabricar um speedup irreal.

Ajustes que combino/adiciono à recomendação:
- Nº de workers **configurável** por argumento/flag, com `workers==1` tratado como
  baseline concorrente válido.
- Um **único produtor** lendo o arquivo (leitura não paralelizada).
- Começar com granularidade linha a linha (mais fácil de validar) e migrar para
  **lotes de linhas** se o profiling apontar o channel como gargalo (decisão herdada
  da Etapa 2).

### Etapa 4 — Planejamento do programa

#### Prompt usado

> Proponha a estrutura de um programa em Go para resolver esse problema. O programa
> deve conter uma versão sequencial, uma versão concorrente, medição de tempo para as
> duas versões, comparação dos resultados e impressão das 20 palavras mais frequentes.
> Não escreva o código ainda; descreva apenas as principais funções necessárias.

#### Estrutura proposta pela IA (4 camadas)

**1. Leitura**
- `readFile(caminho string) ([]string, error)` — lê o arquivo **uma vez** para
  `[]string` com `bufio.Scanner`, **antes** de qualquer medição (a medição não inclui
  I/O).

**2. Processamento puro (compartilhado pelas duas versões)**
- `tokenizar(linha string) []string` — `strings.Fields`.
- `normalizeWord(palavra string) string` — `ToLower` + `TrimFunc` nas bordas + retorna
  `""` se `len([]rune) < 3`. Funções puras ⇒ regras idênticas nas duas versões.

**3. Contagem**
- `countWordsSequential(linhas []string) map[string]int` — o gabarito.
- `countWordsConcurrent(linhas []string, workers int) map[string]int` — pool
  alimentado por channel, map local por worker, `WaitGroup`, redução via
  `mergeCounts`; `workers <= 1` = caminho degenerado (~sequencial).
- `mergeCounts(destino, parcial map[string]int)` — soma `parcial` em `destino`; feita
  por 1 goroutine agregadora.

**4. Comparação / saída**
- `sameCounts(a, b map[string]int) bool` — compara o **mapa completo** (mesmo tamanho
  + toda chave com mesmo valor); equivalente a `reflect.DeepEqual`, mas explícito e
  didático.
- `type wordCount struct { Word string; Count int }`.
- `topN(freq map[string]int, n int) []wordCount` — `sort.Slice`: frequência
  decrescente, empate por palavra crescente ⇒ saída reproduzível.

**`main()`**
1. lê args (caminho posicional obrigatório + `workers` via flag, default
   `runtime.NumCPU()`);
2. `readFile` uma vez, antes de medir;
3. mede a sequencial (`time.Now`/`time.Since` **só** ao redor de
   `countWordsSequential`);
4. mede a concorrente do mesmo modo;
5. `sameCounts`;
6. imprime `Tempo sequencial:`, `Tempo concorrente:`, `Resultados iguais: sim/não`,
   `Top 20:`.

**Medição (crítico):** mede-se **apenas a contagem** (tokenizar + normalizar +
preencher mapas + redução). **Não** se mede a leitura do arquivo nem a
ordenação/impressão. `time.Now` imediatamente antes / `time.Since` imediatamente
depois de cada `countWords`.

#### Ajustes que eu (estudante) decidi

- **(a) Adotar `readFile` → `[]string` e medir só a contagem.** Concordo: separar I/O
  do processamento é essencial para uma medição justa — a leitura de disco varia com
  cache do SO e poluiria a comparação seq × conc. Vou **documentar no README** que "o
  que foi medido = apenas a contagem, com a leitura feita uma única vez fora do
  cronômetro". Também carrego o arquivo em memória uma vez e uso a *mesma* `[]string`
  nas duas versões, para que ambas processem exatamente a mesma entrada.
- **(b) Manter os nomes de função propostos.** As assinaturas estão claras e coerentes
  com as decisões das Etapas 1-3. Observação de consistência: usarei os nomes como
  propostos; se na implementação (Etapa 5) fizer sentido unificar o par
  `tokenizar`/`normalizeWord` sob um idioma único (pt ou en), ajustarei mantendo a
  semântica — mas o plano registrado são esses nomes.
- **(c) Prever um teste pequeno via `_test.go` na Etapa 7.** Usarei o
  `teste_pequeno.txt` (e/ou entradas embutidas) para: (1) checar que a normalização
  produz o esperado (`Casa`/`casa!`/`casa` → `casa` = 3; `Árvore`/`árvore?` → `árvore`
  = 2; descarte de `a`, `é`, `go`(?) conforme o corte `< 3` em runes); (2) checar que
  `countWordsSequential` e `countWordsConcurrent` produzem mapas iguais via
  `sameCounts` (inclusive com vários valores de `workers`); (3) validar o desempate do
  `topN`. Rodarei com `-race`.

#### Nota de corretude sobre o `teste_pequeno.txt` (a confirmar na Etapa 7)

Com a regra `len([]rune) < 3`, tokens de 1-2 runes são descartados: `a`, `é`, `go`
(2 runes → descartado). Assim, no arquivo de teste, `casa` deve contar 3, `árvore` 2,
`iaa`? não — `ia` tem 2 runes ⇒ **descartado**. Preciso validar isso empiricamente na
Etapa 7 para não firmar expectativa errada (ex.: se o roteiro esperar `ia` contada, o
corte `< 3` teria de ser revisto). Fica como ponto de verificação, não como verdade
assumida.

#### Decisões tomadas nesta etapa

1. `readFile` → `[]string` uma vez, fora do cronômetro; medir **só** a contagem;
   documentar isso no README.
2. Manter a estrutura em 4 camadas e os nomes de função propostos.
3. Mesma `[]string` de entrada para as duas versões.
4. Teste com `teste_pequeno.txt` via `_test.go` planejado para a Etapa 7 (normalização
   + igualdade dos mapas com vários `workers` + desempate do `topN`), rodado com
   `-race`.

### Etapa 5 — Implementação da versão sequencial

#### Prompt usado

> (Prompt obrigatório da etapa) Implemente em Go a versão sequencial do contador de
> palavras conforme a estrutura planejada: leitura do arquivo, tokenização,
> normalização, contagem sequencial, top-20 com ordenação determinística, medição de
> tempo e recebimento do caminho por argumento.

#### Resumo

A IA devolveu um `main.go` completo com: `readFile` (buffer de 1 MB no Scanner),
`tokenizar` (`strings.Fields`), `normalizeWord` (`ToLower` + `TrimFunc` de bordas com
`unicode.IsLetter`/`IsNumber` + descarte `< 3` runes), `countWordsSequential`, `topN`
(`sort.Slice`: freq desc, empate por palavra asc), `imprimirTop` e `main` (valida
arg, lê fora do cronômetro, mede só a contagem com `time.Now`/`time.Since`, imprime
tempo e top-20). Adotei o código como proposto, mantendo estrutura e nomes. Nenhum
ajuste crítico foi necessário nesta etapa.

#### Checklist verificada

| Item | Resultado |
|---|---|
| Compila (`go build ./...`) | **Sim** — `BUILD_OK`, sem erros/avisos |
| Recebe o caminho por argumento | **Sim** — argumento posicional |
| Trata erro (sem arg / arquivo inexistente) | **Sim** — mensagem em stderr + `exit status 1` |
| Normalização correta (teste pequeno) | **Sim** — bate 100% com o esperado |
| Tempo impresso (só a contagem) | **Sim** — `Tempo sequencial: ...` |
| Top-20 ordenado (freq desc, empate alfabético) | **Sim** — verificado nas duas saídas |

#### Saída relevante

**Dataset `AChristmasCarol_CharlesDickens_English.txt`** (`Tempo sequencial:
~4.6 ms`), top-20:

```
 1. the                  1622
 2. and                  1072
 3. was                  435
 4. his                  434
 5. that                 336
 6. scrooge              326
 7. with                 273
 8. you                  236
 9. said                 221
10. had                  206
11. for                  202
12. him                  200
13. have                 188
14. but                  179
15. were                 179
16. they                 178
17. not                  177
18. all                  136
19. its                  131
20. this                 128
```

Observação: o desempate alfabético é visível no par `were`/`they` (ambos 179):
`were` < ... na verdade a ordem é `but`(179), `were`(179), `they`(178) — os dois de
179 saem em ordem alfabética (`but` < `were`), confirmando o critério.

**Teste `teste_pequeno.txt`** (`Tempo sequencial: ~8.5 µs`):

```
 1. casa                 3
 2. árvore               2
 3. azul                 1
 4. erra                 1
 5. mas                  1
 6. verde                1
 7. útil                 1
```

Verificação empírica contra o esperado do roteiro: **bate exatamente**.
`casa:3`, `árvore:2`, `azul:1`, `verde:1`, `útil:1`, `mas:1`, `erra:1`. E as palavras
de menos de 3 runes foram corretamente ignoradas: `a`, `é`, `go` (2 runes), `ia`
(2 runes). Isso confirma empiricamente a nota de corretude levantada na Etapa 4 — o
corte `< 3` descarta `go`/`ia`, e o roteiro de fato não os espera na contagem.

**Tratamento de erro:**

```
$ go run .            -> uso: .../contapalavras <caminho-do-arquivo>   (exit 1)
$ go run . nao_existe.txt -> erro ao ler o arquivo: open nao_existe.txt: no such file or directory (exit 1)
```

#### Problemas / correções

Nenhum. O código compilou de primeira, a normalização bateu 100% com o esperado do
teste pequeno e o tratamento de erro funciona nos dois cenários. A versão concorrente,
sua medição comparativa e os testes automatizados ficam para as etapas seguintes.

### Etapa 6 — Revisão crítica da versão sequencial

#### Prompt usado

> Revise o código sequencial abaixo quanto a correção, robustez, estilo e
> idiomatismo. Sugira melhorias, mas ainda não implemente a versão concorrente.

#### Resumo da revisão da IA

Veredito: núcleo **correto, sem bugs de correção**. Sugestões classificadas por
prioridade:

- **[IMPORTANTE]** `topN` com `n <= 0`: `lista[:n]` com `n` negativo causa `panic`.
  Adicionar guarda `if n < 0 { n = 0 }`. (Com `n = 20` fixo nunca ocorre, mas como
  função reutilizável convém blindar.)
- **[IMPORTANTE]** checagem de args na `main`: sem ela, `os.Args[1]` daria panic
  (index out of range). Verificar se está presente.
- **[opcional]** usar `utf8.RuneCountInString(palavra)` em vez de `len([]rune(...))` —
  evita alocar um slice só para medir o tamanho; idiomático e "grátis".
- **[opcional, decidir e documentar]** `unicode.IsNumber` preserva números ("2024"
  conta); `TrimFunc` só limpa as **bordas**, então pontuação interna (ex.:
  "fim.Início" sem espaço) não é separada. É regra de negócio. `strings.FieldsFunc`
  quebraria em qualquer não-letra/número (mudaria a contagem).
- **[cosmético]** `sort.SliceStable` é desnecessário (desempate por `Word` é total,
  chaves únicas) → manter `sort.Slice`. Pré-alocação de `linhas` irrelevante. Extrair
  o closure do `TrimFunc` para função nomeada (cosmético).
- **[opcional]** medição única é ruidosa em arquivo pequeno; considerar repetir
  medições no relatório.

#### Decisões (aceitas / rejeitadas) e justificativas

| Sugestão | Decisão | Justificativa |
|---|---|---|
| Guarda `if n < 0 { n = 0 }` no `topN` | **ACEITA — aplicada** | Blinda a função reutilizável contra panic com `n` negativo; custo zero. |
| `utf8.RuneCountInString` no lugar de `len([]rune(...))` | **ACEITA — aplicada** | Mais idiomático e evita a alocação do slice de runes só para contar. Import `unicode/utf8` adicionado. |
| Checagem de args na `main` | **JÁ ATENDIDO** | `len(os.Args) < 2` → mensagem em stderr + `os.Exit(1)` já estava no código desde a Etapa 5; confirmado que continua presente. |
| Manter `unicode.IsNumber` + `TrimFunc` de bordas (não migrar para `FieldsFunc`) | **REJEITADA a mudança / mantido por decisão de regra** | O roteiro pede apenas "remover pontuação simples"; o teste pequeno passa exatamente. Migrar para `FieldsFunc` quebraria em qualquer não-letra/dígito, alterando a semântica (separaria pontuação interna e mudaria contagens) sem necessidade. Preservar números é intencional. **Escolha documentada.** |
| `sort.SliceStable` / extrair closure | **REJEITADAS** | Cosméticas. O desempate por `Word` é uma ordem total sobre chaves únicas, então `sort.Slice` já é determinístico; o closure é legível onde está. |
| Repetir medições | **ANOTADA para a Etapa 12** | A medição única é ruidosa; rodarei várias vezes na etapa de desempenho. |

#### Verificação após as mudanças

- `go build ./...` → **BUILD_OK**.
- `teste_pequeno.txt` → **idêntico**: `casa:3, árvore:2, azul:1, erra:1, mas:1,
  verde:1, útil:1`.
- `AChristmasCarol_...txt` → top-5 **inalterado**: `the 1622, and 1072, was 435,
  his 434, that 336`.

Conclusão: as duas mudanças aceitas são melhorias de robustez/idiomatismo e **não
alteraram o comportamento observável** — resultados idênticos aos da Etapa 5.

### Etapa 7 — Teste de correção com entrada pequena

#### Prompts usados

> (1) Qual é, token a token, o mapa de frequência esperado para o `teste_pequeno.txt`
> segundo as regras de normalização definidas?
>
> (2) Escreva um arquivo de teste em Go (`main_test.go`, package main) que valide a
> contagem sequencial e a função de normalização contra esse mapa esperado.

#### Entrada pequena usada (`teste_pequeno.txt`)

```
Casa, casa! A casa é azul.
Árvore; árvore? verde.
Go go Go. IA é útil, mas IA erra.
```

#### Mapa esperado e explicação dos casos-limite

```
casa:3  árvore:2  azul:1  verde:1  útil:1  mas:1  erra:1
```

Análise token a token (após `ToLower` + `TrimFunc` de bordas + corte `< 3` runes):

- `Casa,`→`casa`, `casa!`→`casa`, `casa`→`casa` ⇒ **casa = 3**.
- `Árvore;`→`árvore`, `árvore?`→`árvore` ⇒ **árvore = 2** (o `Á`/`á` colapsam via
  `ToLower`; cada rune acentuada tem 2 bytes mas conta como **1 rune**).
- `azul.`→`azul`, `verde.`→`verde`, `útil,`→`útil`, `mas`→`mas`, `erra.`→`erra`
  ⇒ cada um **= 1**.
- **Casos-limite descartados (`< 3` runes):**
  - `mas` tem **3 runes** ⇒ **entra** (é exatamente o limite inferior aceito).
  - `A`→`a` (1 rune), `é` (1 rune) ⇒ **saem**.
  - `Go`/`go`/`Go.` → `go` tem **2 runes** ⇒ **sai**.
  - `IA`/`IA` → `ia` tem **2 runes** ⇒ **sai**.

Ou seja, o corte `< 3` é o que faz `go` e `ia` desaparecerem, enquanto `mas` (3)
sobrevive — o limite é bem no meio desses casos, por isso são bons testes.

#### Teste implementado (`main_test.go`)

Dois testes em `package main`:

- `TestCountWordsSequential` — lê o `teste_pequeno.txt` real, roda
  `countWordsSequential` e compara o **mapa completo** com o esperado via
  `reflect.DeepEqual`; em caso de falha, detalha palavras faltando/sobrando/divergentes.
- `TestNormalizeWord` — tabela de casos cobrindo pontuação de borda (`Casa,`, `casa!`,
  `árvore?`, `Árvore;`, `azul.`, `útil,`), o caso mínimo aceito (`mas`) e os descartes
  (`é`, `A`, `Go`, `Go.`, `IA`).

#### Resultado produzido

```
=== RUN   TestCountWordsSequential
--- PASS: TestCountWordsSequential (0.00s)
=== RUN   TestNormalizeWord
--- PASS: TestNormalizeWord (0.00s)
PASS
ok  	contapalavras	0.004s
```

**Ambos os testes passaram (PASS)**, sem necessidade de correção — coerente com a
validação manual da Etapa 5. Os testes automatizados agora fixam o comportamento
esperado (regressão), inclusive os casos-limite do corte de 3 runes.

### Etapa 8 — Implementação da versão concorrente

#### Prompt usado

> Implemente a versão concorrente do contador de palavras em Go, usando a estratégia
> escolhida (pool de workers + channel + mapas locais por worker + redução final).
> Forneça também a comparação de resultados e a `main` que mede as duas versões.

#### Estratégia implementada (fan-out / fan-in)

- **Produtor único** (uma goroutine) fatia `linhas` em **chunks de 256 linhas** e os
  envia por `chunks chan []string` (bufferizado com capacidade `workers`); ao terminar,
  fecha o canal. Confirma a decisão da Etapa 2 de usar **lotes de linhas** em vez de
  linha/palavra por mensagem, amortizando o custo por mensagem do channel.
- **Pool de `workers` goroutines**: cada uma consome chunks do canal, mantém um **map
  local** privado (sem estado compartilhado no hot path) e, ao fim do `range chunks`,
  envia seu parcial por `parciais chan map[string]int`.
- **`sync.WaitGroup`** sinaliza o término dos workers; uma goroutine separada faz
  `wg.Wait()` e então `close(parciais)` — padrão que evita ler o total antes de todos
  os parciais chegarem e evita deadlock/goroutine leak.
- **Redução** feita por **uma única** goroutine (a `main`, no `range parciais`) via
  `mergeCounts` — soma comutativa/associativa ⇒ total idêntico ao sequencial,
  independente da ordem de chegada.
- `workers < 1` cai para `runtime.NumCPU()` (baseline degenerado seguro).
- **`sameCounts`** compara o mapa completo (tamanho + toda chave/valor); a `main`
  imprime `Workers`, `Tempo sequencial`, `Tempo concorrente`, `Resultados iguais` e o
  top-20 (derivado de `freqSeq`, o gabarito).

#### Trechos sugeridos pela IA / alterações minhas

Adotei os trechos da IA como fornecidos: imports `runtime`/`strconv`/`sync`, funções
`mergeCounts`, `countWordsConcurrent`, `sameCounts`, nova `main` (com `workers`
opcional por argumento posicional, default `NumCPU`, validado com `strconv.Atoi`).
**Alteração minha nos testes:** além do `TestConcurrentMatchesSequential` (workers
1/2/4/8 no teste pequeno), adicionei **`TestConcurrentMatchesSequentialDataset`**, que
roda a concorrência sobre o **dataset grande** (A Christmas Carol) e compara seq × conc
para os mesmos valores de workers — com `t.Skipf` caso o arquivo não exista. Nenhuma
alteração ao código de produção da IA foi necessária.

#### Problemas de compilação/execução e correções

Nenhum. Compilou de primeira (`BUILD_OK`) e todos os testes passaram **sob o detector
de corrida** — nenhum alarme de data race, confirmando que a arquitetura de maps
locais elimina o `concurrent map writes`.

#### Resultados observados

**`go test -race -v ./...`** (linha final):

```
=== RUN   TestCountWordsSequential --- PASS
=== RUN   TestNormalizeWord --- PASS
=== RUN   TestConcurrentMatchesSequential --- PASS
=== RUN   TestConcurrentMatchesSequentialDataset --- PASS
PASS
ok  	contapalavras	1.095s
```

**`go run . AChristmasCarol_CharlesDickens_English.txt 4`:**

```
Workers: 4
Tempo sequencial: 2.60507ms
Tempo concorrente: 3.106766ms
Resultados iguais: sim
```
Top-5: `the 1622, and 1072, was 435, his 434, that 336` (idêntico ao sequencial).

**`go run -race . AChristmasCarol_CharlesDickens_English.txt 8`:**

```
Workers: 8
Tempo sequencial: 12.959095ms
Tempo concorrente: 10.983353ms
Resultados iguais: sim
```
(`-race` instrumenta e infla os dois tempos; sem alarme de corrida.)

**Observação de desempenho (a aprofundar na Etapa 12):** com 4 workers a concorrente
ficou **mais lenta** que a sequencial (~3.1 ms vs ~2.6 ms) — exatamente o overhead
previsto nas Etapas 2/3 para uma entrada pequena (~160 KB). A comparação sob `-race`
não serve para medir desempenho (instrumentação distorce). A análise honesta de
tempos, com repetições e entradas maiores, fica para a Etapa 12.

### Etapa 9 — Comparação dos resultados

#### Prompt usado

> Adicione ao programa uma função para comparar o mapa de frequências produzido pela
> versão sequencial com o mapa produzido pela versão concorrente. A comparação deve
> garantir que os dois mapas tenham exatamente as mesmas palavras com as mesmas
> frequências. O programa deve imprimir se os resultados são iguais ou diferentes.

#### Resumo da resposta da IA

- `sameCounts` compara o **mapa completo**: primeiro `len(a) != len(b)`; depois um laço
  sobre **todas** as chaves de `a` verificando presença e valor em `b`. Se os tamanhos
  batem e `a ⊆ b` com valores iguais, então `a == b` — não é preciso varrer `b` também
  (não pode haver chave extra em `b` sem violar a igualdade de tamanho).
- A `main` já imprime `Resultados iguais: sim/não` a partir de
  `sameCounts(freqSeq, freqConc)`.
- Teste automatizado: `TestConcurrentMatchesSequential` comparando conc × seq para
  vários workers, rodado com `go test -race`. Sugeriu incluir **workers=3**
  (não-divisor do total de linhas) para exercitar o **último chunk parcial**.
- **Top-20 seria insuficiente:** um bug de concorrência tende a errar contagens
  pontuais de palavras **raras**, invisíveis no top-20 mas detectáveis no mapa
  completo; e comparar mapas compara o **dado bruto**, sem contaminação de
  ordenação/apresentação.

#### Ajuste aplicado

Incluí **workers=3** na lista do `TestConcurrentMatchesSequential`, ficando
`{1, 2, 3, 4, 8}`. O valor 3 não divide o número de chunks/linhas de forma "redonda",
então força o caminho do **último chunk parcial** (o `end > len(linhas)` no produtor) e
uma distribuição desigual de chunks entre workers — bom para pegar erros de fronteira.

#### Resultado observado

- **Os mapas coincidiram?** **Sim.** A `main` imprime `Resultados iguais: sim` no
  dataset (4 e 8 workers, Etapa 8).
- **`go test -race ./...`** → `ok  contapalavras` (PASS) mesmo com workers=3 adicionado.
- **`TestConcurrentMatchesSequentialDataset`** compara seq × conc no **dataset grande**
  (A Christmas Carol) para workers 1/2/3/4/8 → **PASS**, sob o detector de corrida.

```
=== RUN   TestConcurrentMatchesSequential --- PASS
=== RUN   TestConcurrentMatchesSequentialDataset --- PASS
PASS
ok  	contapalavras	1.074s
```

**Ênfase (decisão de projeto):** a verificação de corretude é feita sobre o **mapa
completo** (`sameCounts` / `reflect.DeepEqual`), **não** sobre o top-20. O top-20 é
apenas apresentação; a garantia real de que a concorrente == sequencial vem da
igualdade palavra a palavra de **todo** o mapa, incluindo as palavras raras onde um bug
de concorrência se esconderia.

### Etapa 10 — Análise de condições de corrida

#### Prompt usado

> Analise a versão concorrente do programa. Existe condição de corrida? Há risco de
> deadlock? A sincronização usada é a necessária? Há contenção desnecessária?

#### Resumo da análise da IA

Veredito: **sem corrida, sem deadlock, sincronização mínima e necessária, sem
contenção desnecessária.** Distinguiu **concorrência** (estrutura do programa) de
**paralelismo** (execução simultânea real). Pontos concretos:

1. **`local` é estritamente privado:** `local := make(...)` dentro do goroutine; a
   única escrita `local[p]++` ocorre no mesmo goroutine; a posse é transferida por
   `parciais <- local` (o envio no channel estabelece *happens-before*, garantindo
   visibilidade ao agregador).
2. **Channels seguros por construção:** `chunks` (1 produtor, N receptores; cada valor
   entregue a exatamente 1 worker) e `parciais` (N emissores, 1 consumidor).
3. **`linhas[start:end]` lido concorrentemente NÃO é corrida:** `linhas` é só-leitura
   após `readFile`; pelo modelo de memória do Go, leituras concorrentes sem escrita
   não são race; sub-slices disjuntos; strings imutáveis. "Ler compartilhado é seguro;
   escrever é que gera corrida."
4. **Sem deadlock:** `close(chunks)` encerra o `range` dos workers; `wg.Wait()` antes
   de `close(parciais)` evita *send em channel fechado* (panic); `close(parciais)`
   encerra o agregador; o buffer de tamanho `workers` evita bloqueio dos emissores.
5. **Sincronização necessária e mínima:** o `WaitGroup` é a única fonte de verdade de
   "todos terminaram" para fechar `parciais` com segurança. Alternativa citada:
   coletar exatamente `workers` parciais com `for i:=0;i<workers;i++{ <-parciais }`,
   dispensando `close`/goroutine fechadora (mais enxuto, porém acoplado ao número de
   workers). O `WaitGroup` em si não é removível sem trocar por essa contagem.
6. **Contenção ~nula:** sem Mutex/estado compartilhado no hot path; sincronização só em
   pontos baratos (channel de chunks amortizado por lotes de 256; redução ocorre N
   vezes). Gargalo teórico leve: `chunks` é ponto único, irrelevante com chunks de 256.
7. **`-race`:** nada reportado esperado; **ressalva honesta** de que `-race` é detector
   **dinâmico** (só acusa corridas que de fato ocorrem na execução), não é prova
   matemática; rodar com dataset grande e vários workers exercita mais intercalações.

#### Avaliação crítica (estudante)

- **A análise foi específica ou genérica?** **Específica.** Não ficou em "não há
  corridas porque usamos channels"; citou cada variável (`local`, `chunks`, `parciais`,
  `linhas`, `total`) e explicou o mecanismo em cada uma.
- **Apontou trechos concretos?** Sim — `local := make(...)`, `local[p]++`,
  `parciais <- local`, `linhas[start:end]`, `close(chunks)`, `wg.Wait()` antes de
  `close(parciais)`. Consegui mapear cada afirmação a uma linha do `main.go`.
- **Confundiu concorrência com paralelismo?** **Não** — distinguiu bem: a estrutura é
  concorrente por desenho; se roda em paralelo depende do runtime/`GOMAXPROCS` e do
  nº de núcleos. Isso é coerente com a análise honesta de desempenho (a concorrência
  não garante speedup).
- **Sugeriu sincronização desnecessária?** **Não.** Pelo contrário, mostrou que a
  sincronização existente é mínima e ofereceu uma alternativa ainda mais enxuta
  (contar parciais) sem recomendar Mutex ou locks supérfluos.
- **Ignorou alguma estrutura compartilhada?** **Não.** Cobriu as cinco relevantes:
  `local` (privado), `chunks` e `parciais` (channels), `linhas` (só-leitura
  compartilhada) e `total` (escrito só pela goroutine agregadora).

**Ponto que valorizo:** a honestidade sobre o `-race` ser detector dinâmico e não
prova formal. Concordo — por isso os testes rodam `-race` sobre o **dataset grande**
com múltiplos workers (1/2/3/4/8), maximizando as intercalações exercitadas.

#### Decisões desta etapa

1. **Manter o desenho atual** (maps locais + channels + WaitGroup + redução única). A
   análise não revelou nenhum defeito a corrigir.
2. **Não** adotar a alternativa "contar `workers` parciais": o `WaitGroup` +
   `close(parciais)` é mais legível e desacoplado do número de emissores; a economia
   seria marginal.
3. Confiar no `-race` como confirmação **empírica** (não prova), rodado sobre entrada
   grande e vários workers — já feito nas Etapas 8-9 sem alarmes.

### Etapa 11 — Testes com diferentes configurações

Binário compilado **sem** `-race` para medir tempo real:
`go build -o contapalavras .`. Cada configuração de workers foi executada **5 vezes**
sobre `AChristmasCarol_CharlesDickens_English.txt`, anotando `Tempo sequencial` e
`Tempo concorrente`. **Em todas as 20 execuções, `Resultados iguais: sim`.**

Lembrete metodológico: o cronômetro mede **apenas a contagem** (leitura fica fora); a
mesma `[]string` alimenta as duas versões. A entrada é pequena (~160 KB / ~29k
palavras), então a medição é ruidosa — por isso 5 repetições e uso da **mediana**.

#### Amostras brutas (ms)

| workers | seq (5x) | conc (5x) |
|---|---|---|
| 1 | 3.409, 2.727, 3.087, 3.926, 3.215 | 4.916, 3.721, 4.553, 5.013, 3.757 |
| 2 | 3.543, 4.929, 3.141, 3.178, 2.952 | 2.958, 3.320, 2.441, 4.208, 2.678 |
| 4 | 2.658, 2.921, 3.221, 3.992, 2.688 | 2.663, 2.216, 2.538, 3.009, 2.173 |
| 8 | 3.943, 2.866, 3.070, 2.778, 3.712 | 2.684, 2.587, 2.761, 2.513, 2.925 |

#### Tabela de tempos (mediana de 5 execuções)

| workers | tempo sequencial (mediana) | tempo concorrente (mediana) | speedup (seq/conc) |
|---|---|---|---|
| 1 | 3.215 ms | 4.553 ms | 0.71× |
| 2 | 3.178 ms | 2.958 ms | 1.07× |
| 4 | 2.921 ms | 2.538 ms | 1.15× |
| 8 | 3.069 ms | 2.684 ms | 1.14× |

Notas (a interpretar na Etapa 12):
- Com **1 worker** a concorrente é a **mais lenta** de todas — como esperado: paga o
  overhead de goroutines/channels/redução sem nenhum paralelismo (equivale ao
  sequencial + burocracia).
- A partir de **2 workers** a concorrente **supera** o baseline, mas o ganho é modesto
  (~1.1×) e **satura** entre 4 e 8 workers — o dataset é pequeno demais para amortizar
  o overhead e a leitura (não paralelizada) e a redução limitam o ganho (lei de
  Amdahl). O `tempo sequencial` varia só por ruído de medição (é o mesmo algoritmo).

### Etapa 12 — Análise de desempenho

#### Prompt usado

> Analise o desempenho da versão concorrente em relação à sequencial, considerando os
> tempos medidos para 1, 2, 4 e 8 workers. Por que a concorrência não acelera (ou
> acelera pouco)? Como o tamanho do arquivo influencia? (Tempos medianos informados:
> seq ~3.2/3.2/2.9/3.1 ms; conc 4.55/2.96/2.54/2.68 ms para 1/2/4/8 workers.)

#### Tempos analisados (mediana de 5 execuções, Etapa 11)

| workers | seq (ms) | conc (ms) | speedup | eficiência = speedup/workers |
|---|---|---|---|---|
| 1 | 3.215 | 4.553 | 0.71× | 71% |
| 2 | 3.178 | 2.958 | 1.07× | 53% |
| 4 | 2.921 | 2.538 | 1.15× | 29% |
| 8 | 3.069 | 2.684 | 1.14× | 14% |

#### Resumo da análise da IA

- **Eficiência colapsa** (71%→53%→29%→14%): num problema que escalasse bem ela ficaria
  perto de 100%; a queda denuncia que o **overhead fixo domina**.
- **(1) 1 worker mais lento (0.71×):** sem paralelismo, paga só overhead (~+1.5 ms ≈
  +50%): criar 3 goroutines (worker + produtor + fechadora), 2 channels, fatiar/enviar
  chunks, `mergeCounts` mesmo com 1 parcial, `WaitGroup`. É o "piso de overhead"
  (~1.5 ms) do desenho.
- **(2) 2-4 workers superam, mas só ~1.1×:** a contagem por worker cai (~1.5 ms com 2,
  ~0.75 ms com 4), mas soma-se o ~1.5 ms de overhead fixo ⇒ ~1.5 ms de contagem +
  ~1.5 ms de overhead ≈ 3 ms. 4w (1.15×) é o melhor.
- **(3) 4→8 piora levemente (1.15→1.14×):** trabalho por worker pequeno demais
  (~0.375 ms) rivaliza com o custo de criar/escalonar goroutine; contenção no channel
  `chunks`; redução serial cresce (8 parciais em vez de 4). O limite é **falta de
  trabalho**, não de núcleos (a máquina tem 12).
- **(4) tamanho do arquivo é o fator dominante:** 160 KB é minúsculo ⇒ overhead
  ~constante domina ~50%. Num arquivo ~1000× maior (centenas de MB), a contagem iria a
  ~segundos, o overhead viraria <0.1%, e o speedup se aproximaria de **6-10×** (não 12×,
  por causa da redução serial + leitura não paralelizada), eficiência 50-80%. O
  **mesmo código** escalaria bem — daí valer a granularidade grossa (chunks de 256).
- **(5) conclusão honesta:** para 160 KB a concorrência quase não vale (melhor caso
  1.15× ≈ 0.46 ms, dentro do ruído); 1 worker é ativamente pior; ponto ideal 2-4
  workers (bem abaixo dos 12 núcleos). O valor da versão concorrente aqui é
  **pedagógico** (fan-out/fan-in correto + mesmo resultado) e de **escalabilidade
  futura**, não de tempo neste dataset.

#### Avaliação crítica (estudante)

- **A análise é consistente com os dados?** Sim. A modelagem "tempo ≈ overhead fixo
  (~1.5 ms) + contagem/serialização/workers" reproduz bem os números: 1w ≈ 3.2 + 1.5 ≈
  4.55 (bate com 4.553); 4w ≈ 1.5 + 3.2/4 ≈ 2.3-2.5 (bate com 2.538). O colapso da
  eficiência é o sintoma clássico de trabalho útil pequeno demais.
- **Concordo com Amdahl + overhead fixo?** Sim. A parte serial não desprezível
  (leitura fora do cronômetro, mas a **redução** é serial e cresce com o nº de
  parciais) e o custo fixo de setup explicam tanto a saturação quanto a leve piora de
  4→8. A estimativa de teto 6-10× em arquivos grandes é plausível justamente porque a
  fração serial não vai a zero.
- **Pontos que questiono / reforço (rigor de medição):** os tempos estão na casa de
  **milissegundos** e o próprio sequencial oscila 2.9-3.2 ms entre execuções — ou seja,
  as diferenças observadas (frações de ms) estão **próximas do nível de ruído**. A
  mediana de 5 amostras mitiga, mas não elimina isso; um `speedup` de 1.14× vs 1.15×
  entre 4 e 8 workers **não é estatisticamente distinguível** com esses dados, então eu
  não afirmaria categoricamente que "8 é pior que 4" — diria que **saturam empatados**.
  Para conclusões firmes o ideal seria (a) usar `testing.B` (benchmark com N
  automático, isolando o custo por operação), (b) fixar `GOMAXPROCS`/reduzir
  interferência do SO, e (c) medir **entradas maiores** (ex.: replicar o texto 100-1000×)
  para confirmar empiricamente a tendência de escala que a IA prevê teoricamente.
- **O que aceito sem ressalva:** a **direção** da análise está correta e é honesta —
  overhead domina em entrada pequena, 1 worker é o pior caso, o ganho é marginal e o
  mérito real aqui é pedagógico + escalabilidade. Isso é coerente com tudo que
  previmos desde as Etapas 2/3 (não fabricamos speedup).

#### Decisões / conclusões desta etapa

1. Reportar os números **como observados**, sem maquiagem: concorrência não compensa
   para 160 KB; 1 worker é o pior; melhor faixa 2-4 workers.
2. Registrar a ressalva metodológica: medições em ms com ruído ⇒ tratar 4w e 8w como
   **empate**; um `testing.B` e/ou entradas maiores dariam conclusões mais firmes
   (trabalho futuro sugerido, fora do escopo do roteiro).
3. Manter o desenho (chunks de 256, mapas locais): é justamente o que permite a boa
   escala em arquivos grandes, mesmo sem ganho no dataset atual.
