package repositorios

import (
	"strings"
	"testing"
)

func TestRecortarTituloDejaUnaLinea(t *testing.T) {
	casos := []struct{ entrada, esperado string }{
		{"hola", "hola"},
		{"  hola\n\n  mundo ", "hola mundo"},
		{"", ""},
	}
	for _, c := range casos {
		if salida := recortarTitulo(c.entrada); salida != c.esperado {
			t.Fatalf("recortarTitulo(%q) = %q, esperaba %q", c.entrada, salida, c.esperado)
		}
	}
}

func TestRecortarTituloNoCortaPalabras(t *testing.T) {
	largo := strings.Repeat("palabra ", 30)
	salida := recortarTitulo(largo)
	if len([]rune(salida)) > tituloMaximo+1 {
		t.Fatalf("el titulo se paso de largo: %d", len([]rune(salida)))
	}
	if !strings.HasSuffix(salida, "…") {
		t.Fatalf("un titulo recortado tiene que avisar con puntos suspensivos: %q", salida)
	}
	cuerpo := strings.TrimSuffix(salida, "…")
	if cuerpo == "" || strings.HasSuffix(cuerpo, " ") {
		t.Fatalf("el corte dejo un hueco raro: %q", salida)
	}
	if !strings.HasPrefix(largo, cuerpo) {
		t.Fatalf("el corte invento texto: %q", salida)
	}
}
