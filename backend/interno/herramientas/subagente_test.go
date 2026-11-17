package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

// la lista de encargos es la forma de repartir que funciona incluso con un
// modelo que solo manda una llamada por vuelta: la paralelidad la pone la
// herramienta, no el proveedor.
func TestLaListaDeEncargosCorreEnParalelo(t *testing.T) {
	var ahora, maximo int32
	r := registroConSubagente(func(_ context.Context, encargo string) (string, error) {
		n := atomic.AddInt32(&ahora, 1)
		for {
			m := atomic.LoadInt32(&maximo)
			if n <= m || atomic.CompareAndSwapInt32(&maximo, m, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		atomic.AddInt32(&ahora, -1)
		return "resultado de " + encargo, nil
	})

	args, _ := json.Marshal(map[string]any{"encargos": []map[string]any{
		{"nombre": "tienda A", "encargo": "mira los precios de la tienda A"},
		{"nombre": "tienda B", "encargo": "mira los precios de la tienda B"},
		{"nombre": "tienda C", "encargo": "mira los precios de la tienda C"},
	}})
	salida, err := r.Ejecutar(context.Background(), "subagente", args)
	if err != nil {
		t.Fatal(err)
	}
	if maximo < 2 {
		t.Errorf("se hicieron de uno en uno (maximo %d a la vez)", maximo)
	}
	for _, nombre := range []string{"tienda A", "tienda B", "tienda C"} {
		if !strings.Contains(salida, nombre) {
			t.Errorf("no aparece %s en la respuesta: %s", nombre, salida)
		}
	}
}

// si ninguno termina, se dice: una respuesta con tres huecos vacíos no es una
// respuesta
func TestLaListaSinNadaQueEntregarEsUnError(t *testing.T) {
	r := registroConSubagente(func(context.Context, string) (string, error) {
		return "", errors.New("sin red")
	})
	args, _ := json.Marshal(map[string]any{"encargos": []map[string]any{
		{"encargo": "mira los precios de la tienda A"},
		{"encargo": "mira los precios de la tienda B"},
	}})
	if _, err := r.Ejecutar(context.Background(), "subagente", args); err == nil {
		t.Fatal("deberia fallar si no vuelve nada")
	}
}

// el tope también cuenta los de la lista: cuatro encargos son cuatro turnos
func TestLaListaRespetaElTope(t *testing.T) {
	var corrieron int32
	r := registroConSubagente(func(context.Context, string) (string, error) {
		atomic.AddInt32(&corrieron, 1)
		return "hecho", nil
	})
	lista := make([]map[string]any, 0, maximoSubagentes+2)
	for i := 0; i < maximoSubagentes+2; i++ {
		lista = append(lista, map[string]any{"encargo": fmt.Sprintf("mira la tienda numero %d", i)})
	}
	args, _ := json.Marshal(map[string]any{"encargos": lista})
	if _, err := r.Ejecutar(context.Background(), "subagente", args); err != nil {
		t.Fatalf("los que caben deberian correr: %v", err)
	}
	if corrieron != maximoSubagentes {
		t.Errorf("corrieron %d encargos, el tope es %d", corrieron, maximoSubagentes)
	}
}
