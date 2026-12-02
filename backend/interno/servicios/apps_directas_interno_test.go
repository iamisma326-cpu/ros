package servicios

import (
	"strings"
	"testing"
)

func TestPartesDelRango(t *testing.T) {
	id, rango, resto, ok := partesDelRango(
		"/spreadsheets/abc123/values/Sheet%201!A1%3AB2?valueInputOption=USER_ENTERED")
	if !ok || id != "abc123" || rango != "A1:B2" || resto != "?valueInputOption=USER_ENTERED" {
		t.Errorf("id=%q rango=%q resto=%q ok=%v", id, rango, resto, ok)
	}

	if _, _, _, ok := partesDelRango("/spreadsheets/abc/values/A1"); ok {
		t.Error("un rango sin pestaña no debería corregirse")
	}

	if _, _, _, ok := partesDelRango("/spreadsheets/abc?fields=sheets.properties"); ok {
		t.Error("esa ruta no lleva rango")
	}
}

func TestIdDeCurso(t *testing.T) {
	// casos que deben pasar tal cual
	buenos := map[string]string{
		"43152397723":              "43152397723",
		" 43152397723 ":            "43152397723",
		"courses/43152397723":      "43152397723",
		"https://classroom.google.com/c/43152397723": "43152397723",
	}
	for crudo, quiero := range buenos {
		tengo, err := idDeCurso(crudo)
		if err != nil || tengo != quiero {
			t.Errorf("idDeCurso(%q) = %q, %v; quería %q", crudo, tengo, err, quiero)
		}
	}

	// casos que deben rechazarse con una pista de qué hacer
	malos := []string{"", "Legislación e Inserción Lab", "courseWork/abc"}
	for _, crudo := range malos {
		if _, err := idDeCurso(crudo); err == nil {
			t.Errorf("idDeCurso(%q) debió rechazarse", crudo)
		} else if !strings.Contains(err.Error(), "listar_cursos") {
			t.Errorf("el error de %q no guía al modelo a listar_cursos: %v", crudo, err)
		}
	}
}
