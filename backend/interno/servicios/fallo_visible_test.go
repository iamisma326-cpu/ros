// un turno fallado tiene que dejar algo en el hilo: el dueño no ve la columna
// `error` de la base, ve la conversación.
package servicios

import (
	"errors"
	"strings"
	"testing"
)

// TestElFalloSeCuentaEnCastellano: el motivo interno no se le enseña crudo.
//
// "el agente cerro el turno sin decir nada (turno 125)" en un chat es ruido.
func TestElFalloSeCuentaEnCastellano(t *testing.T) {
	casos := []struct {
		motivo   string
		esperado string
	}{
		{"el modelo no devolvio texto ni herramienta en la ultima vuelta", "sin nada que decir"},
		{"el agente cerro el turno sin decir nada (turno 125)", "sin respuesta"},
		{"el agente no termino en 8 vueltas", "sin vueltas"},
		{"tope de gasto diario alcanzado", "presupuesto"},
		{"no hay agente configurado", "modelo configurado"},
	}
	for _, c := range casos {
		texto := textoDeFallo(errors.New(c.motivo))
		if !strings.Contains(texto, c.esperado) {
			t.Errorf("motivo %q → %q, queria contener %q", c.motivo, texto, c.esperado)
		}
		if !strings.HasPrefix(texto, "Me ") && !strings.HasPrefix(texto, "Cer") &&
			!strings.HasPrefix(texto, "Se ") && !strings.HasPrefix(texto, "No ") {
			t.Errorf("no empieza como una frase para el dueño: %q", texto)
		}
		if strings.Contains(texto, "(turno") {
			t.Errorf("le enseña el id del turno: %q", texto)
		}
	}
}

// TestUnFalloRaroLlevaElMotivoTecnico: sin el, no se puede rastrear despues.
func TestUnFalloRaroLlevaElMotivoTecnico(t *testing.T) {
	texto := textoDeFallo(errors.New("dial tcp 10.0.0.1:5432: connect: connection refused"))
	if !strings.Contains(texto, "dial tcp") {
		t.Errorf("perdio el motivo tecnico: %q", texto)
	}
	if len([]rune(texto)) > 260 {
		t.Errorf("demasiado largo: %d runas", len([]rune(texto)))
	}
}

// TestUnFalloMuyLargoSeRecorta: el chat no es un log.
func TestUnFalloMuyLargoSeRecorta(t *testing.T) {
	texto := textoDeFallo(errors.New(strings.Repeat("ñ", 5000)))
	if len([]rune(texto)) > 260 {
		t.Errorf("no recorto: %d runas", len([]rune(texto)))
	}
	if !strings.HasSuffix(texto, ")") {
		t.Errorf("no cierra el parentesis: %q", texto[len(texto)-40:])
	}
}

// TestSinErrorNoHayNadaQueContar: no inventar avisos en turnos buenos.
func TestSinErrorNoHayNadaQueContar(t *testing.T) {
	if texto := textoDeFallo(nil); texto != "" {
		t.Errorf("con err nil devolvio %q", texto)
	}
}
