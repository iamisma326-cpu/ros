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

func TestLasAccionesDeLasAppsLleganAlTurnoDeProduccion(t *testing.T) {
	respuesta, estado := "", ""
	var pregunta modelos.Pregunta

	apps := []modelos.AppDelTurno{{
		Slug:   "googlesheets",
		Nombre: "Google Sheets",
		Herramientas: []modelos.HerramientaDescubierta{{
			Nombre:      "crear_hoja",
			Descripcion: "Crea una hoja de cálculo y la llena.",
			Esquema:     []byte(`{"type":"object","properties":{"titulo":{"type":"string"}}}`),
		}},
	}}

	r := RegistrarParaTurno("")(servicios.ContextoHerramientas{
		ChatJID:        "web:dueno",
		OwnerID:        "dueno",
		HiloID:         1,
		Respuesta:      &respuesta,
		Estado:         &estado,
		Pregunta:       &pregunta,
		AppsConectadas: apps,
		Apps:           &appsDelTurnoDePrueba{},
	})

	hay := false
	for _, d := range r.Definiciones() {
		if d.Nombre == "googlesheets_crear_hoja" {
			hay = true
		}
	}
	if !hay {
		t.Fatal("la accion no llego al turno")
	}
}

type appsDelTurnoDePrueba struct{}

func (appsDelTurnoDePrueba) ListarApps(context.Context, string) ([]modelos.AppDelTurno, error) {
	return nil, nil
}

func (appsDelTurnoDePrueba) LlamarApp(context.Context, string, string, string, map[string]any) (string, error) {
	return "ok", nil
}

func TestElTurnoDeProduccionPuedeRepartirEncargos(t *testing.T) {
	respuesta, estado := "", ""
	r := RegistrarParaTurno("")(servicios.ContextoHerramientas{
		ChatJID:   "web:dueno",
		OwnerID:   "dueno",
		HiloID:    1,
		Respuesta: &respuesta,
		Estado:    &estado,
		CorrerSubagente: func(context.Context, string) (string, error) {
			return "hecho", nil
		},
	})

	hay := false
	for _, d := range r.Definiciones() {
		if d.Nombre == "subagente" {
			hay = true
		}
	}
	if !hay {
		t.Fatal("el turno de produccion no puede repartir encargos")
	}
}
