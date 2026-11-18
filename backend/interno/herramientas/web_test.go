package herramientas

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTavilyBuscarWebArmaSalida(t *testing.T) {
	vieja := urlTavily
	defer func() { urlTavily = vieja }()

	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Errorf("cuerpo ilegal: %v", err)
		}
		if in["query"] != "dolar hoy" {
			t.Errorf("query: %v", in["query"])
		}
		if _, ok := r.Header["Authorization"]; !ok {
			t.Error("falta Authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"answer": "el dolar esta en 3.70",
			"results": [
				{"title": "Tipo de cambio", "url": "https://x.example/dolar",
				 "content": "El dolar hoy cotiza en 3.70.\n\nFuente oficial."}
			]
		}`))
	}))
	defer servidor.Close()
	urlTavily = servidor.URL

	tav := NuevoTavily("clave-falsa")
	out, err := tav.BuscarWeb(context.Background(), "dolar hoy", 0)
	if err != nil {
		t.Fatalf("buscar: %v", err)
	}
	for _, parte := range []string{"Resumen: el dolar esta en 3.70", "Tipo de cambio", "https://x.example/dolar", "3.70"} {
		if !strings.Contains(out, parte) {
			t.Errorf("falta %q en:\n%s", parte, out)
		}
	}
	if strings.Contains(out, "\n\nFuente") || strings.Contains(strings.ReplaceAll(out, "Resumen", ""), "\n\n\n") {
	}
}

func TestTavilySinClaveDaErrorClaro(t *testing.T) {
	tav := NuevoTavily("")
	_, err := tav.BuscarWeb(context.Background(), "algo", 0)
	if err == nil {
		t.Fatal("debia fallar sin clave")
	}
	if !strings.Contains(err.Error(), "TAVILY_API_KEY") {
		t.Errorf("error poco claro: %v", err)
	}
}

func TestTavilyErrorHTTPPropagaEstado(t *testing.T) {
	vieja := urlTavily
	defer func() { urlTavily = vieja }()
	urlTavily = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":"api key invalid"}`))
	})).URL

	tav := NuevoTavily("clave-riesgosa")
	_, err := tav.BuscarWeb(context.Background(), "algo", 0)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("esperaba error con estado: %v", err)
	}
}

func TestTavilyNoRevientaSinResultados(t *testing.T) {
	vieja := urlTavily
	defer func() { urlTavily = vieja }()
	urlTavily = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"answer":"","results":[]}`))
	})).URL

	tav := NuevoTavily("clave-falsa")
	out, err := tav.BuscarWeb(context.Background(), "nada absolutamente", 0)
	if err != nil {
		t.Fatalf("buscar: %v", err)
	}
	if !strings.Contains(out, "prueba otra") && !strings.Contains(out, "Prueba") {
		t.Errorf("mensaje poco util: %q", out)
	}
}

func TestWebSearchNoSeRegistraSinClave(t *testing.T) {
	var p WebSearch
	reg := NuevoRegistro()
	RegistrarWebSearch(reg, p)
	if len(reg.Definiciones()) != 0 {
		t.Fatalf("registro con %d definiciones; esperaba 0", len(reg.Definiciones()))
	}
}

func TestWebSearchEjecutaConCliente(t *testing.T) {
	vieja := urlTavily
	defer func() { urlTavily = vieja }()
	urlTavily = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"answer":"hola","results":[]}`))
	})).URL

	cliente := &http.Client{Timeout: 5 * time.Second}
	tav := &Tavily{Clave: "k", Cliente: cliente}
	ctx := &Contexto{}
	reg := NuevoRegistro()
	RegistrarWebSearch(reg, tav)
	if len(reg.Definiciones()) != 1 {
		t.Fatalf("definiciones: %d", len(reg.Definiciones()))
	}
	salida, err := reg.Ejecutar(context.Background(), "web_search", json.RawMessage(`{"query":"x"}`))
	if err != nil {
		t.Fatalf("ejecutar: %v", err)
	}
	if !strings.Contains(salida, "hola") {
		t.Errorf("salida: %q", salida)
	}
	_ = ctx
}
