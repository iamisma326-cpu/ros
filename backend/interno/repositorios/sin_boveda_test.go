package repositorios

import (
	"strings"
	"testing"
)

// La migración 0023 se lleva la bóveda de contraseñas y tarjetas, y solo esa.
//
// `boveda_entradas` (0008) NO se toca: ahí viven los tokens cifrados de las
// apps conectadas. Borrarla dejaría a composio y a los mcp propios sin
// credenciales, y el síntoma aparecería lejos, en una app que deja de
// responder.
func TestLaMigracion0023BorraLaBovedaYNadaMas(t *testing.T) {
	crudo, err := migracionesFS.ReadFile("migraciones/0023_sin_boveda.sql")
	if err != nil {
		t.Fatalf("no encuentro la migración: %v", err)
	}
	// se miran las sentencias, no los comentarios: el comentario dice justo que
	// `boveda_entradas` NO se toca
	var lineas []string
	for _, linea := range strings.Split(string(crudo), "\n") {
		if recortada := strings.TrimSpace(linea); !strings.HasPrefix(recortada, "--") {
			lineas = append(lineas, recortada)
		}
	}
	sql := strings.Join(lineas, "\n")

	for _, tabla := range []string{"boveda_actividad", "boveda_sesiones", "boveda_elementos"} {
		if !strings.Contains(sql, "drop table if exists "+tabla) {
			t.Errorf("no borra %s", tabla)
		}
	}
	if strings.Contains(sql, "boveda_entradas") {
		t.Error("toca boveda_entradas, que es la que usan las apps conectadas")
	}
	// sin `if exists` una base nueva (donde 0016 nunca creó nada) rompería el
	// arranque
	if strings.Contains(sql, "drop table boveda") {
		t.Error("un drop sin `if exists` rompe el arranque de una base nueva")
	}
}
