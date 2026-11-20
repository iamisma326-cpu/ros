package servicios_test

import (
	"strings"
	"testing"

	"ros/backend/interno/servicios"
)

// Los tipos que el codigo escribe HOY. Si alguien agrega uno y se olvida del
// mapa, este test lo caza: la pantalla mostraria el codigo crudo y nadie se
// enteraria hasta verlo en produccion.
var tiposQueElCodigoEscribe = []string{
	"negocio_creado",
	"negocio_editado",
	"etapa_cambiada",
	"valor_cambiado",
	"contacto_vinculado",
	"negocio_ganado",
	"negocio_perdido",
	"nota",
	"mensaje_enviado",
	"envio_vetado",
	"seguimiento_iniciado",
	"seguimiento_enviado",
	"seguimiento_frenado",
	"seguimiento_pausado",
	"seguimiento_reanudado",
	"seguimiento_pospuesto",
	"seguimiento_saltado",
	"seguimiento_terminado",
}

func TestTodoTipoEscritoTieneEtiqueta(t *testing.T) {
	for _, tipo := range tiposQueElCodigoEscribe {
		if !servicios.TipoDeActividadValido(tipo) {
			t.Errorf("el codigo escribe %q y no esta en el vocabulario", tipo)
		}
		if etiqueta := servicios.NombreDeActividad(tipo); etiqueta == tipo {
			t.Errorf("%q no tiene etiqueta legible", tipo)
		}
	}
}

func TestEtiquetasUnicasYEnMinusculas(t *testing.T) {
	vistas := map[string]string{}
	for tipo, etiqueta := range servicios.TiposDeActividad {
		if strings.TrimSpace(etiqueta) == "" {
			t.Errorf("%q tiene la etiqueta vacia", tipo)
		}
		if tipo != strings.ToLower(strings.TrimSpace(tipo)) {
			t.Errorf("el tipo %q tiene que ir en minusculas y sin espacios", tipo)
		}
		if repetido, existe := vistas[etiqueta]; existe {
			t.Errorf("%q y %q comparten la etiqueta %q", repetido, tipo, etiqueta)
		}
		vistas[etiqueta] = tipo
	}
}

func TestTipoDesconocidoSeDiceTalCual(t *testing.T) {
	if etiqueta := servicios.NombreDeActividad("lo_que_sea"); etiqueta != "lo_que_sea" {
		t.Fatalf("un tipo desconocido tiene que devolverse crudo, devolvio %q", etiqueta)
	}
}
