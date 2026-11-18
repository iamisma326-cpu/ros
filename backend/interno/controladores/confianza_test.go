package controladores

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
)

func TestTituloDeTurno(t *testing.T) {
	if salida := tituloDeTurno("  hola\n\nmundo  "); salida != "hola mundo" {
		t.Errorf("titulo=%q", salida)
	}
	if salida := tituloDeTurno(""); !strings.Contains(salida, "sin instrucción") {
		t.Errorf("titulo vacio=%q", salida)
	}
	if salida := tituloDeTurno(strings.Repeat("a", 300)); len([]rune(salida)) > 121 {
		t.Errorf("no recorto: %d runas", len([]rune(salida)))
	}
}

func TestEntradaDeConfianza(t *testing.T) {
	terminado := time.Now()
	entrada := entradaDeConfianza(repositorios.TurnoConCosto{
		ID:          7,
		Origen:      "manual",
		Canal:       "web",
		Estado:      "done",
		Instruccion: "busca en el historial",
		CosteUSD:    0.0021,
		Creado:      terminado,
		Terminado:   &terminado,
	}, []repositorios.EventoDeTurno{
		{Tipo: "herramienta", Herramienta: "history_search", Contenido: "consulta: deploy"},
		{Tipo: "herramienta", Herramienta: "send_message", Contenido: "texto: listo"},
		{Tipo: "respuesta", Contenido: "ignorado"},
	}, "gpt-4o-mini", "openrouter")

	if entrada["id"] != "t7" {
		t.Errorf("id=%v", entrada["id"])
	}
	if entrada["costUsd"] != 0.0021 {
		t.Errorf("coste=%v", entrada["costUsd"])
	}
	acciones, ok := entrada["actions"].([]any)
	if !ok || len(acciones) != 2 {
		t.Fatalf("acciones=%v", entrada["actions"])
	}
	primera := acciones[0].(map[string]any)
	if primera["label"] != "history_search" || primera["target"] != "consulta: deploy" {
		t.Errorf("accion=%v", primera)
	}
}

func TestEntradaConError(t *testing.T) {
	entrada := entradaDeConfianza(repositorios.TurnoConCosto{
		ID: 3, Canal: "web", Instruccion: "x", Error: "se cayo el modelo", Creado: time.Now(),
	}, nil, "m", "p")
	if entrada["error"] != "se cayo el modelo" {
		t.Errorf("error=%v", entrada["error"])
	}
}

func TestRegistroSinBase(t *testing.T) {
	r := chi.NewRouter()
	c := &ControladorInterfaz{}
	r.Get("/api/trust", c.Registro)
	r.Get("/api/trust/entries", c.Entradas)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/trust", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	var cuerpo map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatal(err)
	}
	if _, ok := cuerpo["entries"]; !ok {
		t.Fatalf("falta entries: %s", rec.Body.String())
	}
	if _, ok := cuerpo["month"]; !ok {
		t.Fatalf("falta month: %s", rec.Body.String())
	}
}

func TestComandoNoExiste(t *testing.T) {
	r := chi.NewRouter()
	c := &ControladorInterfaz{}
	r.Get("/api/trust/commands/{id}", c.Comando)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/trust/commands/x", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("codigo %d", rec.Code)
	}
}
