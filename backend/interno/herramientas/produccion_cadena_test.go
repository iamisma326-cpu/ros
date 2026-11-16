// la cadena de produccion tiene que exponer las herramientas nuevas cuando
// hay datos. "se escribio la herramienta pero nunca se registro" es el fallo
// que ya pasó con las programaciones y con ask_user.
package herramientas

import (
	"context"
	"testing"

	"ros/backend/interno/repositorios"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

type buscadorNulo struct{}

func (buscadorNulo) BuscarMensajes(ctx context.Context, ownerID, consulta string, limite int) ([]repositorios.ResultadoBusqueda, error) {
	return nil, nil
}

func TestCadenaDeProduccionIncluyeHistorialYCodemode(t *testing.T) {
	respuesta, estado := "", ""
	var pregunta modelos.Pregunta

	r := RegistrarParaTurno("")(servicios.ContextoHerramientas{
		ChatJID:   "web:dueno",
		OwnerID:   "dueno",
		HiloID:    1,
		Respuesta: &respuesta,
		Estado:    &estado,
		Pregunta:  &pregunta,
		Busqueda:  buscadorNulo{},
	})

	nombres := map[string]bool{}
	for _, d := range r.Definiciones() {
		nombres[d.Nombre] = true
	}
	for _, quiero := range []string{"history_search", "codemode"} {
		if !nombres[quiero] {
			t.Errorf("la cadena de produccion no expone %q", quiero)
		}
	}
}

func TestCadenaDeProduccionSinHistorialNoExponeCodemode(t *testing.T) {
	respuesta, estado := "", ""
	var pregunta modelos.Pregunta

	r := RegistrarParaTurno("")(servicios.ContextoHerramientas{
		ChatJID:   "web:dueno",
		OwnerID:   "dueno",
		Respuesta: &respuesta,
		Estado:    &estado,
		Pregunta:  &pregunta,
	})

	for _, d := range r.Definiciones() {
		if d.Nombre == "codemode" {
			t.Error("codemode no deberia registrarse sin historial")
		}
	}
}
