package servicios

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// El conocimiento de punta a punta contra Postgres: indexar dos veces no
// duplica, la búsqueda encuentra, la asignación a una versión acota y el
// prompt cita con número.

func montarConocimiento(t *testing.T) (*ServicioConocimiento, *ServicioAgentes, string) {
	t.Helper()
	pool := poolDeReglas(t)
	owner := "prueba-conocimiento-" + uuid.NewString()
	servicio := NuevoServicioConocimiento(repositorios.NuevoRepoConocimiento(pool), owner)
	agentes := NuevoServicioAgentes(repositorios.NuevoRepoAgentes(pool), owner)
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `delete from conocimiento_fuentes where owner_id = $1`, owner)
		_, _ = pool.Exec(ctx, `delete from agentes where owner_id = $1`, owner)
	})
	return servicio, agentes, owner
}

const manualDeEnvio = `Envíos y devoluciones

Llegamos a Lima en 24 horas y a provincias en 72 horas.

Las devoluciones se aceptan dentro de 15 días con el comprobante de compra.
Después de ese plazo no se acepta ningún cambio.

Los pagos se aceptan por transferencia, tarjeta y efectivo contra entrega.`

func TestIndexarDosVecesNoDuplica(t *testing.T) {
	conocimiento, _, _ := montarConocimiento(t)
	ctx := context.Background()

	fuente, err := conocimiento.Crear(ctx, "Manual de envíos", "texto", "", manualDeEnvio)
	if err != nil {
		t.Fatalf("no pude crear la fuente: %v", err)
	}
	if fuente.Estado != modelos.FuentePendiente {
		t.Errorf("una fuente nueva nace pendiente y quedó %q", fuente.Estado)
	}

	indexada, err := conocimiento.Indexar(ctx, fuente.ID)
	if err != nil {
		t.Fatalf("no pude indexar: %v", err)
	}
	if indexada.Estado != modelos.FuenteIndexada {
		t.Fatalf("la fuente quedó %q (%s)", indexada.Estado, indexada.Motivo)
	}
	if indexada.Fragmentos == 0 {
		t.Fatal("una fuente indexada tiene que tener fragmentos")
	}

	// segunda pasada: mismo texto, mismo hash, ni un fragmento más
	otra, err := conocimiento.Indexar(ctx, fuente.ID)
	if err != nil {
		t.Fatalf("no pude reindexar: %v", err)
	}
	if otra.Fragmentos != indexada.Fragmentos {
		t.Fatalf("reindexar duplicó: %d y luego %d", indexada.Fragmentos, otra.Fragmentos)
	}
	if otra.Documentos != 1 {
		t.Fatalf("esperaba un documento y hay %d", otra.Documentos)
	}
}

func TestLaBusquedaEncuentraYLuegoSeAcota(t *testing.T) {
	conocimiento, agentes, _ := montarConocimiento(t)
	ctx := context.Background()

	fuente, err := conocimiento.Crear(ctx, "Manual de envíos", "texto", "", manualDeEnvio)
	if err != nil {
		t.Fatalf("no pude crear la fuente: %v", err)
	}
	if _, err := conocimiento.Indexar(ctx, fuente.ID); err != nil {
		t.Fatalf("no pude indexar: %v", err)
	}

	// el agente: sin fuente asignada no ve nada
	agente, err := agentes.Crear(ctx, "Ventas", "", "")
	if err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	version, err := agentes.GuardarVersion(ctx, agente.ID, VersionNueva{Prompt: "vende"})
	if err != nil {
		t.Fatalf("no pude guardar la versión: %v", err)
	}
	if _, err := agentes.Publicar(ctx, agente.ID, version.ID); err != nil {
		t.Fatalf("no pude publicar: %v", err)
	}

	if fragmentos, err := conocimiento.BuscarEnVersion(ctx, version.ID, "devoluciones", 5); err != nil {
		t.Fatalf("no pude buscar: %v", err)
	} else if len(fragmentos) != 0 {
		t.Fatalf("sin fuentes asignadas no puede citar nada y citó %d", len(fragmentos))
	}

	if err := conocimiento.Asignar(ctx, version.ID, []int64{fuente.ID}); err != nil {
		t.Fatalf("no pude asignar: %v", err)
	}
	fragmentos, err := conocimiento.BuscarEnVersion(ctx, version.ID, "devoluciones", 5)
	if err != nil {
		t.Fatalf("no pude buscar: %v", err)
	}
	if len(fragmentos) == 0 {
		t.Fatal("con la fuente asignada tiene que encontrar «devoluciones»")
	}
	if !strings.Contains(fragmentos[0].Texto, "devoluciones") &&
		!strings.Contains(strings.ToLower(fragmentos[0].Texto), "devolución") {
		t.Fatalf("el fragmento no habla de devoluciones: %q", fragmentos[0].Texto)
	}
	if fragmentos[0].Fuente != "Manual de envíos" {
		t.Errorf("la cita perdió el nombre de la fuente: %q", fragmentos[0].Fuente)
	}

	// una pregunta que no está en el documento no inventa resultados
	if vacios, err := conocimiento.BuscarEnVersion(ctx, version.ID, "criptomonedas", 5); err != nil {
		t.Fatalf("no pude buscar: %v", err)
	} else if len(vacios) != 0 {
		t.Fatalf("no debería encontrar nada y encontró %d", len(vacios))
	}
}

func TestElPromptCitaElConocimiento(t *testing.T) {
	prompt := ArmarSystemPrompt(ContextoPrompt{
		NombreDueno: "Isma",
		Zona:        "America/Lima",
		Conocimiento: []modelos.FragmentoDeConocimiento{
			{Fuente: "Manual de envíos", Ordinal: 0, Texto: "Llegamos a Lima en 24 horas."},
			{Fuente: "Manual de envíos", Ordinal: 1, Texto: "Devoluciones en 15 días."},
		},
	})

	for _, quiero := range []string{"Conocimiento del negocio", "[K1]", "[K2]", "datos", "24 horas"} {
		if !strings.Contains(prompt, quiero) {
			t.Errorf("el prompt no contiene %q", quiero)
		}
	}
	if !strings.Contains(prompt, "no la inventes") {
		t.Error("el prompt tiene que decir que no invente lo que no está")
	}
}

func TestSinConocimientoElPromptNoLoMenciona(t *testing.T) {
	prompt := ArmarSystemPrompt(ContextoPrompt{NombreDueno: "Isma"})
	if strings.Contains(prompt, "Conocimiento del negocio") {
		t.Error("sin fragmentos no puede aparecer la sección")
	}
}
