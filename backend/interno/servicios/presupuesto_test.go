package servicios

import "testing"

// Los tramos del presupuesto: callar hasta el 80 %, avisar una vez, y parar en
// el tope. El orden importa: con el tope primero, el 80 % nunca se avisaría.

func TestNivelDeGasto(t *testing.T) {
	casos := []struct {
		gastado, tope float64
		quiero        string
	}{
		{0, 10, "ok"},
		{7.99, 10, "ok"},
		{8, 10, "aviso"},
		{9.99, 10, "aviso"},
		{10, 10, "tope"},
		{12, 10, "tope"},
		{5, 0, "sin-tope"},
	}
	for _, caso := range casos {
		if got := NivelDeGasto(caso.gastado, caso.tope); got != caso.quiero {
			t.Errorf("NivelDeGasto(%.2f, %.2f) = %q, quiero %q", caso.gastado, caso.tope, got, caso.quiero)
		}
	}
}
