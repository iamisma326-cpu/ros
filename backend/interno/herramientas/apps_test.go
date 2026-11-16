// las dos herramientas de la fase 7: ver apps y usarlas.
package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"crm-wa/backend/interno/modelos"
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
