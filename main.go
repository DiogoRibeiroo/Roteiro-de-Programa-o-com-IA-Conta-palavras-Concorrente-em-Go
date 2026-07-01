package main

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type wordCount struct {
	Word  string
	Count int
}

func readFile(caminho string) ([]string, error) {
	f, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var linhas []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		linhas = append(linhas, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return linhas, nil
}

func tokenizar(linha string) []string {
	return strings.Fields(linha)
}

func normalizeWord(palavra string) string {
	palavra = strings.ToLower(palavra)
	palavra = strings.TrimFunc(palavra, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	if utf8.RuneCountInString(palavra) < 3 {
		return ""
	}
	return palavra
}

func countWordsSequential(linhas []string) map[string]int {
	freq := make(map[string]int)
	for _, linha := range linhas {
		for _, tok := range tokenizar(linha) {
			if p := normalizeWord(tok); p != "" {
				freq[p]++
			}
		}
	}
	return freq
}

func mergeCounts(destino, parcial map[string]int) {
	for palavra, cont := range parcial {
		destino[palavra] += cont
	}
}

func countWordsConcurrent(linhas []string, workers int) map[string]int {
	if workers < 1 {
		workers = runtime.NumCPU()
	}
	const chunkSize = 256
	chunks := make(chan []string, workers)
	parciais := make(chan map[string]int, workers)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make(map[string]int)
			for chunk := range chunks {
				for _, linha := range chunk {
					for _, tok := range tokenizar(linha) {
						if p := normalizeWord(tok); p != "" {
							local[p]++
						}
					}
				}
			}
			parciais <- local
		}()
	}

	go func() {
		for start := 0; start < len(linhas); start += chunkSize {
			end := start + chunkSize
			if end > len(linhas) {
				end = len(linhas)
			}
			chunks <- linhas[start:end]
		}
		close(chunks)
	}()

	go func() {
		wg.Wait()
		close(parciais)
	}()

	total := make(map[string]int)
	for m := range parciais {
		mergeCounts(total, m)
	}
	return total
}

func sameCounts(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for palavra, contA := range a {
		if contB, ok := b[palavra]; !ok || contA != contB {
			return false
		}
	}
	return true
}

func topN(freq map[string]int, n int) []wordCount {
	if n < 0 {
		n = 0
	}
	lista := make([]wordCount, 0, len(freq))
	for palavra, cont := range freq {
		lista = append(lista, wordCount{Word: palavra, Count: cont})
	}
	sort.Slice(lista, func(i, j int) bool {
		if lista[i].Count != lista[j].Count {
			return lista[i].Count > lista[j].Count
		}
		return lista[i].Word < lista[j].Word
	})
	if n > len(lista) {
		n = len(lista)
	}
	return lista[:n]
}

func imprimirTop(titulo string, top []wordCount) {
	fmt.Println(titulo)
	for i, wc := range top {
		fmt.Printf("%2d. %-20s %d\n", i+1, wc.Word, wc.Count)
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "uso: %s <caminho-do-arquivo> [workers]\n", os.Args[0])
		os.Exit(1)
	}
	caminho := os.Args[1]

	workers := runtime.NumCPU()
	if len(os.Args) >= 3 {
		n, err := strconv.Atoi(os.Args[2])
		if err != nil || n < 1 {
			fmt.Fprintf(os.Stderr, "workers inválido %q: use um inteiro >= 1\n", os.Args[2])
			os.Exit(1)
		}
		workers = n
	}

	linhas, err := readFile(caminho)
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro ao ler o arquivo: %v\n", err)
		os.Exit(1)
	}

	inicioSeq := time.Now()
	freqSeq := countWordsSequential(linhas)
	tempoSeq := time.Since(inicioSeq)

	inicioConc := time.Now()
	freqConc := countWordsConcurrent(linhas, workers)
	tempoConc := time.Since(inicioConc)

	iguais := "não"
	if sameCounts(freqSeq, freqConc) {
		iguais = "sim"
	}

	fmt.Printf("Workers: %d\n", workers)
	fmt.Printf("Tempo sequencial: %v\n", tempoSeq)
	fmt.Printf("Tempo concorrente: %v\n", tempoConc)
	fmt.Printf("Resultados iguais: %s\n", iguais)
	fmt.Println()
	imprimirTop("Top 20:", topN(freqSeq, 20))
}
