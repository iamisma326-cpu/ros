// pruebas de conversation_list.
//
// la herramienta existe por una respuesta concreta del turno real: «no tengo
// acceso a la bandeja del CRM para contar tus conversaciones». lo que se prueba
// aqui es que el numero sale del indice y que el formateo no invente datos.
package herramientas

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// conversacionesFalsas es el indice que la herramienta ve en las pruebas.
type conversacionesFalsas struct {
	hilos   []repositorios.HiloWeb
	pedidos []string
	err     error
}

func (c *conversacionesFalsas) HilosWeb(_ context.Context, ownerID string, _ int) ([]repositorios.HiloWeb, error) {
	c.pedidos = append(c.pedidos, ownerID)
	return c.hilos, c.err
}

func (c *conversacionesFalsas) ResumenConversaciones(_ context.Context, _ string, _ int64) (int, string, error) {
	return len(c.hilos), "", c.err
}

var _ servicios.AlmacenConversaciones = (*conversacionesFalsas)(nil)

func ejecutarConversaciones(t *testing.T, ctx *Contexto, args string) (string, error) {
	t.Helper()
	var h Herramienta
	r := NuevoRegistro()
	RegistrarConversaciones(r, ctx)
	for _, nombre := range r.Nombres() {
		if nombre == "conversation_list" {
			h, _ = r.Buscar(nombre)
		}
	}
	if h.Nombre == "" {
		t.Fatal("conversation_list no quedo registrada")
	}
	return h.Ejecutar(context.Background(), json.RawMessage(args))
}

func TestConversationListCuentaYNoInventa(t *testing.T) {
	ahora := time.Date(2026, 11, 17, 23, 11, 0, 0, time.UTC)
	indice := &conversacionesFalsas{hilos: []repositorios.HiloWeb{
		{
			ID: 7, UUID: uuid.New(), Titulo: "hola",
			Actualizado: ahora, Mensajes: 3, SinLeer: 2, Esperando: true,
		},
		{
			ID: 5, UUID: uuid.New(), Titulo: "Di exactamente: prohibido decir ok",
			Actualizado: ahora.Add(-18 * time.Minute), Mensajes: 1,
		},
	}}
	ctx := &Contexto{Conversaciones: indice, HiloID: 7, OwnerID: "dueno"}

	salida, err := ejecutarConversaciones(t, ctx, `{}`)
	if err != nil {
		t.Fatalf("la herramienta fallo: %v", err)
	}
	for _, quiero := range []string{
		"tiene 2 conversaciones",
		"«hola»",
		"3 mensajes",
		"2 sin leer",
		"te espera una respuesta",
		"es la que está abierta ahora",
		"«Di exactamente: prohibido decir ok»",
		"1 mensaje",
	} {
		if !strings.Contains(salida, quiero) {
			t.Errorf("la salida no dice %q:\n%s", quiero, salida)
		}
	}
	// la marca de «abierta» es solo de la 7
	if strings.Count(salida, "está abierta ahora") != 1 {
		t.Errorf("la marca de abierta se fue de madre:\n%s", salida)
	}
}

func TestConversationListSinConversacionesLoDice(t *testing.T) {
	ctx := &Contexto{Conversaciones: &conversacionesFalsas{}, OwnerID: "dueno"}
	salida, err := ejecutarConversaciones(t, ctx, `{}`)
	if err != nil {
		t.Fatalf("la herramienta fallo: %v", err)
	}
	if !strings.Contains(salida, "ninguna conversación") {
		t.Errorf("con el indice vacio queria «ninguna conversación», salio:\n%s", salida)
	}
}

func TestConversationListSinAlmacenNoMiente(t *testing.T) {
	ctx := &Contexto{}
	if _, err := ejecutarConversaciones(t, ctx, `{}`); err == nil {
		t.Fatal("sin almacen tiene que fallar, no devolver cero conversaciones")
	}
}

func TestConversationListAceptaLimiteComoTextoRaro(t *testing.T) {
	indice := &conversacionesFalsas{hilos: []repositorios.HiloWeb{
		{ID: 1, Titulo: "uno", Actualizado: time.Now(), Mensajes: 1},
	}}
	ctx := &Contexto{Conversaciones: indice, HiloID: 1, OwnerID: "dueno"}
	for _, args := range []string{`{"limite":"muchas"}`, `{"limite":-3}`, `no es json`, ``} {
		if _, err := ejecutarConversaciones(t, ctx, args); err != nil {
			t.Errorf("con args %q no deberia fallar: %v", args, err)
		}
	}
}

func TestConversationListUsaElDuenoDelTurno(t *testing.T) {
	indice := &conversacionesFalsas{}
	ctx := &Contexto{Conversaciones: indice, OwnerID: ""}
	if _, err := ejecutarConversaciones(t, ctx, `{}`); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(indice.pedidos) != 1 || indice.pedidos[0] != "dueno" {
		t.Errorf("pedidos=%v, queria el dueno por defecto", indice.pedidos)
	}
}
