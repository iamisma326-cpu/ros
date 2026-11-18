package repositorios

import (
	"strings"
	"testing"
)

func TestLaMigracion0023BorraLaBovedaYNadaMas(t *testing.T) {
	crudo, err := migracionesFS.ReadFile("migraciones/0023_sin_boveda.sql")
	if err != nil {
		t.Fatalf("no encuentro la migración: %v", err)
	}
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
	if strings.Contains(sql, "drop table boveda") {
		t.Error("un drop sin `if exists` rompe el arranque de una base nueva")
	}
}
