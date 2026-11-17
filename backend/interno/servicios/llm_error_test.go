package servicios

import (
	"errors"
	"strings"
	"testing"

	openai "github.com/sashabaranov/go-openai"
)

// TestElErrorDelProveedorSeTraduceAAlgoQueSePuedeHacer: el dueno ve "402 Payment
// Required … would exceed your available credits" y no sabe que eso es saldo.
func TestElErrorDelProveedorSeTraduceAAlgoQueSePuedeHacer(t *testing.T) {
	casos := []struct {
		codigo   int
		mensaje  string
		esperado string
	}{
		{402, "This request would exceed your available credits", "añade crédito"},
		{401, "Incorrect API key provided", "rechazó la clave"},
		{429, "Provider returned error", "limitando las peticiones"},
		{404, "model not found", "ya no existe"},
		{500, "boom", "fallo pasajero"},
		{503, "content safety screening is temporarily unavailable", "fallo pasajero"},
	}
	for _, caso := range casos {
		err := traducirErrorDelProveedor(&openai.APIError{
			HTTPStatusCode: caso.codigo,
			Message:        caso.mensaje,
		})
		if !strings.Contains(err.Error(), caso.esperado) {
			t.Errorf("el %d dio %q y se esperaba %q", caso.codigo, err, caso.esperado)
		}
		// el mensaje del proveedor no se pierde: es el que dice cual es el problema
		if !strings.Contains(err.Error(), caso.mensaje) {
			t.Errorf("el %d perdio el mensaje del proveedor: %q", caso.codigo, err)
		}
	}
}

// TestUnErrorQueNoEsDelProveedorNoSeDisfraza.
func TestUnErrorQueNoEsDelProveedorNoSeDisfraza(t *testing.T) {
	err := traducirErrorDelProveedor(errors.New("sin red"))
	if !strings.Contains(err.Error(), "sin red") {
		t.Errorf("se perdio el error original: %v", err)
	}
}
