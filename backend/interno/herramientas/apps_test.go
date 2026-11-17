// las dos herramientas de la fase 7: ver apps y usarlas.
package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"ros/backend/interno/modelos"
)

// appsFalsas es un doble de la interfaz Apps.
type appsFalsas struct {
	lista      []modelos.AppDelTurno
	errListar  error
	salida     string
	errLlamar  error
	llamadas   []string // "slug/herramienta"
	argumentos []map[string]any
}

func (a *appsFalsas) ListarApps(_ context.Context, _ string) ([]modelos.AppDelTurno, error) {
	if a.errListar != nil {
		return nil, a.errListar
	}
	return a.lista, nil
}

func (a *appsFalsas) LlamarApp(_ context.Context, _, slug, herramienta string, argumentos map[string]any) (string, error) {
	a.llamadas = append(a.llamadas, slug+"/"+herramienta)
	a.argumentos = append(a.argumentos, argumentos)
	return a.salida, a.errLlamar
}

// invocar corre una herramienta con sus argumentos.
func invocar(t *testing.T, r *Registro, nombre string, args map[string]any) (string, error) {
	t.Helper()
	crudo, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	h, ok := r.Buscar(nombre)
	if !ok {
		t.Fatalf("no existe la herramienta %q", nombre)
	}
	return h.Ejecutar(context.Background(), crudo)
}

// TestLasDosHerramientasDeAppsExisten.
func TestLasDosHerramientasDeAppsExisten(t *testing.T) {
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: &appsFalsas{}})

	for _, esperado := range []string{"apps", "app_tool"} {
		if _, existe := r.Buscar(esperado); !existe {
			t.Errorf("falta la herramienta %q", esperado)
		}
	}
}

// TestSinAppsElAgenteLoDice: no inventar que puede o no puede.
func TestSinAppsElAgenteLoDice(t *testing.T) {
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno"}) // sin Apps

	texto, err := invocar(t, r, "apps", map[string]any{})
	if err != nil {
		t.Fatalf("sin apps devolvio error: %v", err)
	}
	if !strings.Contains(texto, "no hay") {
		t.Errorf("el texto es %q", texto)
	}
}

// TestLasAppsConectadasSeListanConSusAcciones.
func TestLasAppsConectadasSeListanConSusAcciones(t *testing.T) {
	falsas := &appsFalsas{lista: []modelos.AppDelTurno{{
		Slug: "gmail", Nombre: "Gmail", Cuenta: "yo@ejemplo.com",
		Herramientas: []modelos.HerramientaDescubierta{
			{Nombre: "leer_correo"}, {Nombre: "enviar_correo"},
		},
	}}}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	texto, err := invocar(t, r, "apps", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	for _, esperado := range []string{"gmail", "Gmail", "yo@ejemplo.com", "leer_correo", "enviar_correo"} {
		if !strings.Contains(texto, esperado) {
			t.Errorf("el listado no menciona %q:\n%s", esperado, texto)
		}
	}
}

// TestListarUnaAppQueNoEstaConectadaLoDice.
//
// el modelo tiende a inventar que la app esta puesta; decirle "no esta
// conectada" le ahorra una llamada que iba a fallar.
func TestListarUnaAppQueNoEstaConectadaLoDice(t *testing.T) {
	falsas := &appsFalsas{lista: []modelos.AppDelTurno{{Slug: "gmail", Nombre: "Gmail"}}}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	texto, _ := invocar(t, r, "apps", map[string]any{"slug": "notion"})
	if !strings.Contains(texto, "no está conectada") {
		t.Errorf("el texto es %q", texto)
	}
}

// TestListarUnaAppConcretaSoloMuestraEsa.
func TestListarUnaAppConcretaSoloMuestraEsa(t *testing.T) {
	falsas := &appsFalsas{lista: []modelos.AppDelTurno{
		{Slug: "gmail", Nombre: "Gmail"},
		{Slug: "notion", Nombre: "Notion"},
	}}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	texto, _ := invocar(t, r, "apps", map[string]any{"slug": "notion"})
	if strings.Contains(texto, "gmail") {
		t.Errorf("el listado trae gmail cuando se pidio notion:\n%s", texto)
	}
	if !strings.Contains(texto, "notion") {
		t.Errorf("el listado no trae notion:\n%s", texto)
	}
}

// TestAppToolPasaLosArgumentos.
func TestAppToolPasaLosArgumentos(t *testing.T) {
	falsas := &appsFalsas{salida: "el correo dice hola"}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	texto, err := invocar(t, r, "app_tool", map[string]any{
		"slug": "gmail", "herramienta": "leer_correo",
		"argumentos": map[string]any{"id": "123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if texto != "el correo dice hola" {
		t.Errorf("el texto es %q", texto)
	}
	if len(falsas.llamadas) != 1 || falsas.llamadas[0] != "gmail/leer_correo" {
		t.Errorf("llamo a %v", falsas.llamadas)
	}
	if falsas.argumentos[0]["id"] != "123" {
		t.Errorf("los argumentos llegaron como %v", falsas.argumentos[0])
	}
}

// TestAppToolSinSlugNoLlama: una llamada sin destino es un error del modelo.
func TestAppToolSinSlugNoLlama(t *testing.T) {
	falsas := &appsFalsas{}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	if _, err := invocar(t, r, "app_tool", map[string]any{"herramienta": "leer"}); err == nil {
		t.Fatal("llamo sin slug")
	}
	if len(falsas.llamadas) != 0 {
		t.Errorf("llamo igualmente: %v", falsas.llamadas)
	}
}

// TestAppToolPropagaElErrorDeLaApp: el modelo tiene que saber que fallo.
func TestAppToolPropagaElErrorDeLaApp(t *testing.T) {
	falsas := &appsFalsas{errLlamar: errors.New("la conexión caducó")}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	_, err := invocar(t, r, "app_tool", map[string]any{"slug": "gmail", "herramienta": "leer"})
	if err == nil {
		t.Fatal("el error de la app se perdio")
	}
	if !strings.Contains(err.Error(), "caducó") {
		t.Errorf("el error es %v", err)
	}
}

// TestElListadoNoVuelcaCienAcciones: slack expone muchas.
func TestElListadoNoVuelcaCienAcciones(t *testing.T) {
	var muchas []modelos.HerramientaDescubierta
	for i := 0; i < 100; i++ {
		muchas = append(muchas, modelos.HerramientaDescubierta{Nombre: "accion"})
	}
	falsas := &appsFalsas{lista: []modelos.AppDelTurno{
		{Slug: "slack", Nombre: "Slack", Herramientas: muchas},
	}}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	texto, _ := invocar(t, r, "apps", map[string]any{})
	if strings.Count(texto, "accion") > maximoHerramientasPorApp+1 {
		t.Errorf("el listado vuelca mas de %d acciones", maximoHerramientasPorApp)
	}
	if !strings.Contains(texto, "más") {
		t.Errorf("no avisa de que hay mas acciones:\n%s", texto)
	}
}

// appConAcciones arma el doble con una app directa y su esquema real.
func appConAcciones() []modelos.AppDelTurno {
	esquema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"titulo":  map[string]any{"type": "string", "description": "nombre"},
			"valores": map[string]any{"type": "array", "items": map[string]any{"type": "array"}},
		},
		"required": []string{"titulo"},
	})
	return []modelos.AppDelTurno{{
		Slug:   "googlesheets",
		Nombre: "Google Sheets",
		Herramientas: []modelos.HerramientaDescubierta{{
			Nombre:      "crear_hoja",
			Descripcion: "Crea una hoja de cálculo nueva.",
			Esquema:     esquema,
		}},
	}}
}

// TestCadaAccionDeUnaAppEsSuPropiaHerramienta es lo que faltaba respecto de
// nod: con la acción escondida detrás de `app_tool`, el modelo no veía el
// esquema, adivinaba los parámetros y cada error costaba una vuelta del turno.
func TestCadaAccionDeUnaAppEsSuPropiaHerramienta(t *testing.T) {
	falsas := &appsFalsas{lista: appConAcciones(), salida: "ok"}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas, AppsConectadas: falsas.lista})

	h, existe := r.Buscar("googlesheets_crear_hoja")
	if !existe {
		t.Fatalf("no se expuso la acción; hay %v", r.Nombres())
	}
	props, _ := h.Esquema["properties"].(map[string]any)
	if _, hay := props["titulo"]; !hay {
		t.Errorf("la herramienta no lleva el esquema real: %v", h.Esquema)
	}
	if !strings.Contains(h.Descripcion, "Google Sheets") {
		t.Errorf("la descripción no dice de qué app es: %q", h.Descripcion)
	}

	salida, err := invocar(t, r, "googlesheets_crear_hoja",
		map[string]any{"titulo": "Pokemon", "valores": []any{[]any{"Pikachu"}}})
	if err != nil {
		t.Fatal(err)
	}
	if salida != "ok" {
		t.Errorf("la salida es %q", salida)
	}
	if len(falsas.llamadas) != 1 || falsas.llamadas[0] != "googlesheets/crear_hoja" {
		t.Errorf("llamó a %v", falsas.llamadas)
	}
	// los argumentos llegan tal cual, sin pasar por el sobre `argumentos`
	if falsas.argumentos[0]["titulo"] != "Pokemon" {
		t.Errorf("los argumentos son %v", falsas.argumentos[0])
	}
}

// TestUnaAppEnormeSeQuedaDetrasDeAppTool: slack expone más de cien acciones y
// volcarlas al prompt de cada turno cuesta más de lo que ahorra.
func TestUnaAppEnormeSeQuedaDetrasDeAppTool(t *testing.T) {
	var muchas []modelos.HerramientaDescubierta
	for i := 0; i < 120; i++ {
		muchas = append(muchas, modelos.HerramientaDescubierta{Nombre: "accion_" + string(rune('a'+i%26))})
	}
	apps := []modelos.AppDelTurno{{Slug: "slack", Nombre: "Slack", Herramientas: muchas}}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: &appsFalsas{}, AppsConectadas: apps})

	for _, nombre := range r.Nombres() {
		if strings.HasPrefix(nombre, "slack_") {
			t.Fatalf("volcó %d acciones de slack al turno", len(muchas))
		}
	}
}

// TestAppToolAceptaParametrosSueltos: los modelos ponen los parámetros al mismo
// nivel que `slug` en vez de dentro de `argumentos`. rechazarlo es perder una
// vuelta entera del turno por cada acción.
func TestAppToolAceptaParametrosSueltos(t *testing.T) {
	falsas := &appsFalsas{}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	_, err := invocar(t, r, "app_tool", map[string]any{
		"slug":        "googlesheets",
		"herramienta": "crear_hoja",
		"titulo":      "Pokemon",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(falsas.argumentos) != 1 || falsas.argumentos[0]["titulo"] != "Pokemon" {
		t.Errorf("los argumentos son %v", falsas.argumentos)
	}
}

// TestAppToolSigueAceptandoElSobre: la forma documentada no se rompe.
func TestAppToolSigueAceptandoElSobre(t *testing.T) {
	falsas := &appsFalsas{}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	_, err := invocar(t, r, "app_tool", map[string]any{
		"slug":        "googlesheets",
		"herramienta": "crear_hoja",
		"argumentos":  map[string]any{"titulo": "Pokemon"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(falsas.argumentos) != 1 || falsas.argumentos[0]["titulo"] != "Pokemon" {
		t.Errorf("los argumentos son %v", falsas.argumentos)
	}
}

// TestElEsquemaDeLaAccionPierdeLoQueAlgunosProveedoresRechazan: un `pattern`
// en el esquema hace que el proveedor conteste 400 y el turno no arranque.
func TestElEsquemaDeLaAccionPierdeLoQueAlgunosProveedoresRechazan(t *testing.T) {
	esquema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id": map[string]any{"type": "string", "pattern": "^[a-z]+$"},
		},
	})
	apps := []modelos.AppDelTurno{{
		Slug:   "googlesheets",
		Nombre: "Google Sheets",
		Herramientas: []modelos.HerramientaDescubierta{{
			Nombre: "leer_rango", Esquema: esquema,
		}},
	}}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: &appsFalsas{}, AppsConectadas: apps})

	h, ok := r.Buscar("googlesheets_leer_rango")
	if !ok {
		t.Fatal("no se expuso la acción")
	}
	props := h.Esquema["properties"].(map[string]any)
	if _, hay := props["id"].(map[string]any)["pattern"]; hay {
		t.Error("el `pattern` sigue en el esquema")
	}
}

// TestListarGmailEncuentraLaConexionDeComposio.
//
// en el turno 114 el modelo pidió "gmail", la conexión se llama
// "composio-gmail", y la respuesta fue "no está conectada": con eso abandonó
// teniendo la app a mano. el nombre del catálogo no es el de la conexión.
func TestListarGmailEncuentraLaConexionDeComposio(t *testing.T) {
	falsas := &appsFalsas{lista: []modelos.AppDelTurno{
		{Slug: "composio-gmail", Nombre: "Gmail", Herramientas: []modelos.HerramientaDescubierta{
			{Nombre: "fetch_emails"},
		}},
	}}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	texto, _ := invocar(t, r, "apps", map[string]any{"slug": "gmail"})
	if strings.Contains(texto, "no está conectada") {
		t.Fatalf("dijo que gmail no está conectada:\n%s", texto)
	}
	if !strings.Contains(texto, "composio-gmail") {
		t.Errorf("no devolvió el slug real con el que hay que llamarla:\n%s", texto)
	}
}

// TestListarSinNadaDiceCualesHay: un "no está conectada" seco deja al modelo sin
// salida; decir qué sí hay le permite corregir el nombre.
func TestListarSinNadaDiceCualesHay(t *testing.T) {
	falsas := &appsFalsas{lista: []modelos.AppDelTurno{
		{Slug: "composio-gmail", Nombre: "Gmail"},
		{Slug: "googlesheets", Nombre: "Google Sheets"},
	}}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	texto, _ := invocar(t, r, "apps", map[string]any{"slug": "notion"})
	if !strings.Contains(texto, "composio-gmail") || !strings.Contains(texto, "googlesheets") {
		t.Errorf("no enumera las conectadas:\n%s", texto)
	}
}

// TestAppToolAceptaElNombreCompletoDeLaHerramienta.
//
// en el turno 116 el modelo mandó "composio-gmail.fetch_emails" donde iba
// "fetch_emails", y eso costó una vuelta entera antes de encontrar la buena.
func TestAppToolAceptaElNombreCompletoDeLaHerramienta(t *testing.T) {
	falsas := &appsFalsas{salida: "ok"}
	r := NuevoRegistro()
	RegistrarApps(r, &Contexto{OwnerID: "dueno", Apps: falsas})

	for _, forma := range []string{"composio-gmail.fetch_emails", "composio-gmail_fetch_emails", "fetch_emails"} {
		if _, err := invocar(t, r, "app_tool", map[string]any{
			"slug": "composio-gmail", "herramienta": forma,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, llamada := range falsas.llamadas {
		if llamada != "composio-gmail/fetch_emails" {
			t.Errorf("llamó a %q", llamada)
		}
	}
}
