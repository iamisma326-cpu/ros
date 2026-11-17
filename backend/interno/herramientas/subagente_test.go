package herramientas

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

func registroConSubagente(correr CorredorSubagente) *Registro {
	r := NuevoRegistro()
	ctx := &Contexto{OwnerID: "dueno", CorrerSubagente: correr}
	RegistrarPrioritarias(r, ctx)
	RegistrarSubagente(r, ctx)
	return r
}

func subagenteDe(t *testing.T, r *Registro, encargo, nombre string) (string, error) {
	t.Helper()
	args, _ := json.Marshal(map[string]any{"encargo": encargo, "nombre": nombre})
	return r.Ejecutar(context.Background(), "subagente", args)
}

func TestElSubagenteDevuelveLaRespuestaDelEncargo(t *testing.T) {
	r := registroConSubagente(func(_ context.Context, encargo string) (string, error) {
		if !strings.Contains(encargo, "tiendas") {
			t.Errorf("el encargo llego cambiado: %q", encargo)
		}
		return "la B es la mas barata", nil
	})

	salida, err := subagenteDe(t, r, "mira los precios de las tiendas A, B y C", "")
	if err != nil {
		t.Fatal(err)
	}
	if salida != "la B es la mas barata" {
		t.Errorf("salida=%q", salida)
	}
}

func TestElSubagentePoneElNombreDelante(t *testing.T) {
	r := registroConSubagente(func(context.Context, string) (string, error) {
		return "8 euros", nil
	})
	salida, err := subagenteDe(t, r, "mira el precio de la tienda B", "tienda B")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(salida, "[tienda B]") {
		t.Errorf("no distingue de donde viene: %q", salida)
	}
}

// un encargo de una palabra no se puede ejecutar: el subagente no ve la
// conversacion, asi que no sabria que hacer
func TestElSubagenteExigeUnEncargoQueSeExpliqueSolo(t *testing.T) {
	var corrio int32
	r := registroConSubagente(func(context.Context, string) (string, error) {
		atomic.AddInt32(&corrio, 1)
		return "no deberia", nil
	})
	if _, err := subagenteDe(t, r, "eso", ""); err == nil {
		t.Fatal("deberia rechazar un encargo vacio de contenido")
	}
	if corrio != 0 {
		t.Error("se ejecuto un encargo que no se explica")
	}
}

// ni un turno se convierte en un arbol: cuatro encargos y se acabo
func TestElSubagenteTieneTope(t *testing.T) {
	r := registroConSubagente(func(context.Context, string) (string, error) {
		return "hecho", nil
	})
	for i := 0; i < maximoSubagentes; i++ {
		if _, err := subagenteDe(t, r, fmt.Sprintf("mira la tienda numero %d", i), ""); err != nil {
			t.Fatalf("el encargo %d deberia correr: %v", i, err)
		}
	}
	if _, err := subagenteDe(t, r, "mira una tienda mas, la ultima", ""); err == nil {
		t.Fatal("el quinto encargo deberia rechazarse")
	}
}

// dentro de un encargo no se reparte trabajo: seria un arbol sin fondo
func TestUnEncargoNoReparteEncargos(t *testing.T) {
	r := NuevoRegistro()
	ctx := &Contexto{
		OwnerID:         "dueno",
		CorrerSubagente: func(context.Context, string) (string, error) { return "ok", nil },
		EsSubagente:     true,
	}
	RegistrarPrioritarias(r, ctx)
	RegistrarSubagente(r, ctx)

	if _, esta := r.Buscar("subagente"); esta {
		t.Error("un encargo puede repartir mas encargos")
	}
	// y tampoco puede hablar con el dueno ni preguntarle
	for _, nombre := range []string{"send_message", "ask_user"} {
		if _, esta := r.Buscar(nombre); esta {
			t.Errorf("un encargo tiene %s", nombre)
		}
	}
}

// sin corredor (un turno que no puede repartir) la herramienta no aparece, en
// vez de aparecer y fallar al llamarla
func TestSinCorredorNoHaySubagente(t *testing.T) {
	r := NuevoRegistro()
	RegistrarPrioritarias(r, &Contexto{OwnerID: "dueno"})
	RegistrarSubagente(r, &Contexto{OwnerID: "dueno"})
	if _, esta := r.Buscar("subagente"); esta {
		t.Error("se ofrece un subagente que no puede correr")
	}
}
