package herramientas

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"ros/backend/interno/modelos"
)

func appEnorme() []modelos.AppDelTurno {
	acciones := []modelos.HerramientaDescubierta{
		{
			Nombre:      "enviar_mensaje",
			Descripcion: "Manda un mensaje a un canal de Slack.",
			Esquema:     []byte(`{"type":"object","properties":{"canal":{"type":"string"},"texto":{"type":"string"}},"required":["canal","texto"]}`),
		},
		{
			Nombre:      "listar_canales",
			Descripcion: "Lista los canales del espacio de trabajo.",
			Esquema:     []byte(`{"type":"object","properties":{}}`),
		},
	}
	for i := 0; i < 28; i++ {
		acciones = append(acciones, modelos.HerramientaDescubierta{
			Nombre:      fmt.Sprintf("relleno_%02d", i),
			Descripcion: "Una acción cualquiera del espacio de trabajo.",
			Esquema:     []byte(`{"type":"object","properties":{}}`),
		})
	}
	return []modelos.AppDelTurno{{
		Slug:         "slack",
		Nombre:       "Slack",
		Herramientas: acciones,
	}}
}

func registroConBusqueda(t *testing.T, apps []modelos.AppDelTurno) *Registro {
	t.Helper()
	r := NuevoRegistro()
	ctx := &Contexto{OwnerID: "dueno", AppsConectadas: apps}
	RegistrarApps(r, ctx)
	RegistrarBuscarHerramientas(r, ctx)
	return r
}

func buscar(t *testing.T, r *Registro, consulta string) string {
	t.Helper()
	crudo, _ := json.Marshal(map[string]any{"consulta": consulta})
	salida, err := r.Ejecutar(context.Background(), "buscar_herramientas", crudo)
	if err != nil {
		t.Fatalf("buscar fallo: %v", err)
	}
	return salida
}

func TestBuscarHerramientasEncuentraLoQueNoCabeEnLaLista(t *testing.T) {
	r := registroConBusqueda(t, appEnorme())

	if _, esta := r.Buscar("slack_enviar_mensaje"); esta {
		t.Fatal("la prueba necesita que la accion NO este expuesta")
	}

	salida := buscar(t, r, "enviar mensaje a un canal")
	if !strings.Contains(salida, "enviar_mensaje") {
		t.Fatalf("no encontro la accion: %s", salida)
	}
	if !strings.Contains(salida, `"app":"slack"`) {
		t.Errorf("no dice como llamarla: %s", salida)
	}
	if !strings.Contains(salida, "canal") || !strings.Contains(salida, "texto") {
		t.Errorf("no trae los argumentos reales: %s", salida)
	}
}

func TestBuscarHerramientasDiceCuandoYaEsUnaHerramienta(t *testing.T) {
	r := registroConBusqueda(t, []modelos.AppDelTurno{{
		Slug:   "googlesheets",
		Nombre: "Google Sheets",
		Herramientas: []modelos.HerramientaDescubierta{{
			Nombre:      "crear_hoja",
			Descripcion: "Crea una hoja de cálculo y la llena de una vez.",
			Esquema:     []byte(`{"type":"object","properties":{"titulo":{"type":"string"}}}`),
		}},
	}})

	if _, esta := r.Buscar("googlesheets_crear_hoja"); !esta {
		t.Fatal("googlesheets_crear_hoja deberia estar expuesta")
	}

	salida := buscar(t, r, "crear una hoja de calculo")
	if !strings.Contains(salida, "googlesheets_crear_hoja") {
		t.Fatalf("no la encontro: %s", salida)
	}
	if strings.Contains(salida, "app_tool") {
		t.Errorf("manda a app_tool cuando ya es una herramienta: %s", salida)
	}
}

func TestBuscarHerramientasPrefiereElNombreExacto(t *testing.T) {
	r := registroConBusqueda(t, appEnorme())
	salida := buscar(t, r, "enviar_mensaje")
	if !strings.HasPrefix(strings.TrimSpace(salida), "una herramienta") {
		t.Errorf("esperaba un solo resultado: %s", salida)
	}
	if !strings.Contains(salida, "enviar_mensaje") {
		t.Errorf("no devolvio la herramienta pedida: %s", salida)
	}
}

func TestBuscarHerramientasSinResultadosDiceQueAppsHay(t *testing.T) {
	r := registroConBusqueda(t, []modelos.AppDelTurno{{Slug: "slack", Nombre: "Slack"}})
	salida := buscar(t, r, "firmar un contrato con docusign")
	if !strings.Contains(salida, "no hay ninguna herramienta") {
		t.Fatalf("deberia decir que no hay: %s", salida)
	}
	if !strings.Contains(salida, "slack") {
		t.Errorf("no dice que apps hay conectadas: %s", salida)
	}
}

func TestBuscarHerramientasAceptaEspaciosPorGuionesBajos(t *testing.T) {
	r := registroConBusqueda(t, appEnorme())
	salida := buscar(t, r, "listar canales")
	if !strings.Contains(salida, "listar_canales") {
		t.Errorf("no encontro listar_canales buscando «listar canales»: %s", salida)
	}
}

func TestBuscarHerramientasExigeConsulta(t *testing.T) {
	r := registroConBusqueda(t, nil)
	if _, err := r.Ejecutar(context.Background(), "buscar_herramientas", json.RawMessage(`{"consulta":"  "}`)); err == nil {
		t.Fatal("una consulta vacia deberia fallar claro")
	}
}
