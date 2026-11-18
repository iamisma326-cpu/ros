package controladores

import (
	"net/url"
	"testing"
)

func TestJIDDecodificado(t *testing.T) {
	casos := map[string]string{
		"243735216566499%40lid":        "243735216566499@lid",
		"51934707514%40s.whatsapp.net": "51934707514@s.whatsapp.net",
		"51934707514@s.whatsapp.net":   "51934707514@s.whatsapp.net",
	}

	for entrada, esperado := range casos {
		obtenido, err := url.PathUnescape(entrada)
		if err != nil {
			t.Fatalf("%q dio error: %v", entrada, err)
		}
		if obtenido != esperado {
			t.Errorf("%q -> %q, queria %q", entrada, obtenido, esperado)
		}
	}
}

func TestJIDDobleDecodificadoNoRompe(t *testing.T) {
	if _, err := url.PathUnescape("243735%2540lid"); err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
}
