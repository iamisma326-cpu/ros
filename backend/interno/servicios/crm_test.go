package servicios

import (
	"context"
	"errors"
	"testing"

	"ros/backend/interno/repositorios"
)

// Las reglas del CRM que no dependen de la base: sin nombre no hay empresa, y
// el error que ve la interfaz dice lo que pasó.

func TestCrearEmpresaPideNombre(t *testing.T) {
	servicio := NuevoServicioCRM(nil)
	_, err := servicio.CrearEmpresa(context.Background(), "   ", "", "", "", "", nil)
	if !errors.Is(err, ErrNombreEmpresaVacio) {
		t.Fatalf("una empresa sin nombre tiene que fallar: %v", err)
	}
}

func TestActualizarEmpresaPideNombre(t *testing.T) {
	servicio := NuevoServicioCRM(nil)
	vacio := "  "
	_, err := servicio.ActualizarEmpresa(context.Background(), "id", repositorios.CambioEmpresa{Nombre: &vacio})
	if !errors.Is(err, ErrNombreEmpresaVacio) {
		t.Fatalf("borrar el nombre de una empresa tiene que fallar: %v", err)
	}
}
