package servicios

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// un encargo corre aparte: su propia conversación, sus herramientas, y devuelve
// solo lo que averiguó.
func TestUnEncargoCorreAparteYDevuelveSuRespuesta(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{
		{Llamadas: []LlamadaHerramienta{{ID: "s1", Nombre: "buscar"}}},
		{Texto: "tres tiendas, la más barata es la B"},
	}}
	ej := &ejecutorFalso{
		defs:       []DefinicionHerramienta{{Nombre: "buscar"}},
		resultados: map[string]string{"buscar": "tienda A 10€, B 8€, C 12€"},
	}

	var visto ContextoHerramientas
	a := &Agente{
		LLM:  llm,
		Repo: &repoFalso{},
		Registrar: func(ch ContextoHerramientas) EjecutorHerramientas {
			visto = ch
			return ej
		},
	}

	respuesta, err := a.correrSubagente(context.Background(),
		transporteNulo{}, EntradaAgente{ChatJID: "j", OwnerID: "dueno", TurnoID: 7}, nil,
		"mira los precios de las tiendas A, B y C y dime cuál es la más barata")
	if err != nil {
		t.Fatalf("el encargo fallo: %v", err)
	}
	if respuesta != "tres tiendas, la más barata es la B" {
		t.Errorf("respuesta=%q", respuesta)
	}
	if !visto.EsSubagente {
		t.Error("el encargo se armo como turno normal")
	}
	// sus herramientas se ejecutaron de verdad, dentro del encargo
	if len(ej.llamadas) != 1 || ej.llamadas[0] != "buscar" {
		t.Errorf("el encargo no uso sus herramientas: %v", ej.llamadas)
	}
	// y el encargo queda en la traza del turno, para poder depurarlo
	var anotado bool
	for _, e := range a.Repo.(*repoFalso).eventos {
		if e.Herramienta == "subagente" {
			anotado = true
		}
	}
	if !anotado {
		t.Error("el encargo no quedo anotado en el turno")
	}
}

// el encargo no puede dejar el turno esperando al dueño ni entregarle nada.
func TestElEncargoNoHablaConElDueno(t *testing.T) {
	var visto ContextoHerramientas
	a := &Agente{
		LLM:  &llmFalso{},
		Repo: &repoFalso{},
		Registrar: func(ch ContextoHerramientas) EjecutorHerramientas {
			visto = ch
			return &ejecutorFalso{}
		},
	}

	if _, err := a.correrSubagente(context.Background(), transporteNulo{},
		EntradaAgente{ChatJID: "j", TurnoID: 7}, nil, "averigua el precio del dólar hoy"); err != nil {
		t.Fatal(err)
	}
	if visto.Pregunta != nil {
		t.Error("el encargo puede preguntar al dueño")
	}
	if !visto.EsSubagente {
		t.Error("el encargo no se marca como subagente")
	}
}

// un encargo que se atasca contesta con lo que tenga, no se queda mudo.
func TestUnEncargoAtascadoContestaIgual(t *testing.T) {
	vueltas := make([]RespuestaLLM, 0, 20)
	for i := 0; i < 20; i++ {
		vueltas = append(vueltas, RespuestaLLM{
			Llamadas: []LlamadaHerramienta{{ID: "x", Nombre: "buscar"}},
		})
	}
	llm := &llmFalso{respuestas: vueltas}
	a := &Agente{
		LLM:  llm,
		Repo: &repoFalso{},
		Registrar: func(ContextoHerramientas) EjecutorHerramientas {
			return &ejecutorFalso{defs: []DefinicionHerramienta{{Nombre: "buscar"}}}
		},
	}

	respuesta, err := a.correrSubagente(context.Background(), transporteNulo{},
		EntradaAgente{ChatJID: "j", TurnoID: 7}, nil, "mira lo que sea")
	if err != nil {
		t.Fatalf("un encargo atascado deberia contestar: %v", err)
	}
	if respuesta == "" {
		t.Error("el encargo volvio vacio")
	}
}

// los encargos de una misma vuelta van a la vez: es para lo que existen.
func TestLosEncargosDeUnaVueltaVanALaVez(t *testing.T) {
	var ahora, maximo int32
	ej := &ejecutorFalsoConcurrencia{llamadas: func() {
		n := atomic.AddInt32(&ahora, 1)
		for {
			m := atomic.LoadInt32(&maximo)
			if n <= m || atomic.CompareAndSwapInt32(&maximo, m, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		atomic.AddInt32(&ahora, -1)
	}}

	a := &Agente{LLM: &llmFalso{}, Repo: &repoFalso{}}
	llamadas := []LlamadaHerramienta{
		{ID: "1", Nombre: "subagente"},
		{ID: "2", Nombre: "subagente"},
		{ID: "3", Nombre: "subagente"},
	}
	salidas, errores := a.ejecutarLlamadas(context.Background(), ej, llamadas, 7)

	if len(salidas) != 3 || len(errores) != 3 {
		t.Fatalf("salidas=%d errores=%d", len(salidas), len(errores))
	}
	if maximo < 2 {
		t.Errorf("los encargos fueron de uno en uno (maximo %d a la vez)", maximo)
	}
}

// todo lo que no es un encargo va en orden: dos escrituras a la vez sobre los
// mismos datos del dueño no las pidió nadie.
func TestLoQueNoEsEncargoVaEnOrden(t *testing.T) {
	var ahora, maximo int32
	ej := &ejecutorFalsoConcurrencia{llamadas: func() {
		n := atomic.AddInt32(&ahora, 1)
		if n > atomic.LoadInt32(&maximo) {
			atomic.StoreInt32(&maximo, n)
		}
		time.Sleep(10 * time.Millisecond)
		atomic.AddInt32(&ahora, -1)
	}}

	a := &Agente{LLM: &llmFalso{}, Repo: &repoFalso{}}
	llamadas := []LlamadaHerramienta{
		{ID: "1", Nombre: "escribir"},
		{ID: "2", Nombre: "subagente"},
		{ID: "3", Nombre: "enviar"},
	}
	a.ejecutarLlamadas(context.Background(), ej, llamadas, 7)

	if maximo > 1 {
		t.Errorf("se ejecutaron %d a la vez sin ser encargos", maximo)
	}
}

// ejecutorFalsoConcurrencia avisa cuando se le llama y cuenta solapamientos.
type ejecutorFalsoConcurrencia struct {
	llamadas func()
	mu       sync.Mutex
	nombres  []string
}

func (e *ejecutorFalsoConcurrencia) Definiciones() []DefinicionHerramienta {
	return []DefinicionHerramienta{
		{Nombre: "subagente"}, {Nombre: "escribir"}, {Nombre: "enviar"},
	}
}

func (e *ejecutorFalsoConcurrencia) Ejecutar(_ context.Context, nombre string, _ json.RawMessage) (string, error) {
	e.mu.Lock()
	e.nombres = append(e.nombres, nombre)
	e.mu.Unlock()
	e.llamadas()
	return "hecho", nil
}
