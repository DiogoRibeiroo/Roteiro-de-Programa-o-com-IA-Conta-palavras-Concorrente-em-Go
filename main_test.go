package main

import (
	"reflect"
	"testing"
)

func TestCountWordsSequential(t *testing.T) {
	linhas, err := readFile("teste_pequeno.txt")
	if err != nil {
		t.Fatalf("não foi possível ler teste_pequeno.txt: %v", err)
	}

	esperado := map[string]int{
		"casa":   3,
		"árvore": 2,
		"azul":   1,
		"verde":  1,
		"útil":   1,
		"mas":    1,
		"erra":   1,
	}

	obtido := countWordsSequential(linhas)

	if !reflect.DeepEqual(obtido, esperado) {
		t.Errorf("contagem divergente\n  esperado: %v\n  obtido:   %v", esperado, obtido)
		for palavra, cEsp := range esperado {
			if cObt, ok := obtido[palavra]; !ok {
				t.Errorf("  faltando a palavra %q (esperado %d)", palavra, cEsp)
			} else if cObt != cEsp {
				t.Errorf("  %q: esperado %d, obtido %d", palavra, cEsp, cObt)
			}
		}
		for palavra, cObt := range obtido {
			if _, ok := esperado[palavra]; !ok {
				t.Errorf("  palavra inesperada %q (obtido %d)", palavra, cObt)
			}
		}
	}
}

func TestNormalizeWord(t *testing.T) {
	casos := []struct {
		entrada  string
		esperado string
	}{
		{"Casa,", "casa"},
		{"casa!", "casa"},
		{"árvore?", "árvore"},
		{"Árvore;", "árvore"},
		{"azul.", "azul"},
		{"útil,", "útil"},
		{"mas", "mas"},
		{"é", ""},
		{"A", ""},
		{"Go", ""},
		{"Go.", ""},
		{"IA", ""},
	}

	for _, c := range casos {
		obtido := normalizeWord(c.entrada)
		if obtido != c.esperado {
			t.Errorf("normalizeWord(%q) = %q; esperado %q", c.entrada, obtido, c.esperado)
		}
	}
}

func TestConcurrentMatchesSequential(t *testing.T) {
	linhas, err := readFile("teste_pequeno.txt")
	if err != nil {
		t.Fatalf("erro ao ler: %v", err)
	}
	seq := countWordsSequential(linhas)
	for _, w := range []int{1, 2, 3, 4, 8} {
		conc := countWordsConcurrent(linhas, w)
		if !sameCounts(seq, conc) {
			t.Errorf("workers=%d: mapa concorrente difere do sequencial", w)
		}
	}
}

func TestConcurrentMatchesSequentialDataset(t *testing.T) {
	linhas, err := readFile("AChristmasCarol_CharlesDickens_English.txt")
	if err != nil {
		t.Skipf("dataset indisponível, pulando: %v", err)
	}
	seq := countWordsSequential(linhas)
	for _, w := range []int{1, 2, 4, 8} {
		conc := countWordsConcurrent(linhas, w)
		if !sameCounts(seq, conc) {
			t.Errorf("workers=%d: mapa concorrente difere do sequencial no dataset", w)
		}
	}
}
