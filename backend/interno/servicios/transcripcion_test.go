package servicios

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTranscribirMandaElAudioYDevuelveTexto(t *testing.T) {
	var modelo, idioma string
	var audio []byte
	var nombre string
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("método %s", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer clave-de-prueba" {
			t.Errorf("autorización %q", r.Header.Get("Authorization"))
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}
		modelo = r.FormValue("model")
		idioma = r.FormValue("language")
		archivo, cabecera, err := r.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		defer archivo.Close()
		nombre = cabecera.Filename
		audio, _ = io.ReadAll(archivo)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"text":"  Hola, ¿cómo estás?  "}`)
	}))
	defer servidor.Close()

	transcripcion := NuevaTranscripcion("clave-de-prueba", "modelo-de-prueba", "es")
	transcripcion.URL = servidor.URL
	transcripcion.Cliente = servidor.Client()

	texto, err := transcripcion.Transcribir(
		context.Background(),
		[]byte("contenido-de-audio"),
		"nota.webm",
		"audio/webm",
	)
	if err != nil {
		t.Fatal(err)
	}
	if texto != "Hola, ¿cómo estás?" {
		t.Errorf("texto %q", texto)
	}
	if modelo != "modelo-de-prueba" || idioma != "es" {
		t.Errorf("modelo=%q idioma=%q", modelo, idioma)
	}
	if nombre != "nota.webm" || string(audio) != "contenido-de-audio" {
		t.Errorf("archivo=%q audio=%q", nombre, audio)
	}
}

func TestTranscribirReintentaUn429(t *testing.T) {
	var intentos atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if intentos.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"message":"demasiadas peticiones"}}`)
			return
		}
		fmt.Fprint(w, `{"text":"segunda vez"}`)
	}))
	defer servidor.Close()

	transcripcion := NuevaTranscripcion("clave", "modelo", "es")
	transcripcion.URL = servidor.URL
	transcripcion.Cliente = servidor.Client()

	texto, err := transcripcion.Transcribir(context.Background(), []byte("audio"), "a.webm", "audio/webm")
	if err != nil {
		t.Fatal(err)
	}
	if texto != "segunda vez" || intentos.Load() != 2 {
		t.Errorf("texto=%q intentos=%d", texto, intentos.Load())
	}
}

func TestTranscribirNoReintentaUn400(t *testing.T) {
	var intentos atomic.Int32
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		intentos.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"message":"modelo inválido"}}`)
	}))
	defer servidor.Close()

	transcripcion := NuevaTranscripcion("clave", "modelo", "es")
	transcripcion.URL = servidor.URL
	transcripcion.Cliente = servidor.Client()

	_, err := transcripcion.Transcribir(context.Background(), []byte("audio"), "a.webm", "audio/webm")
	if err == nil || !strings.Contains(err.Error(), "modelo inválido") {
		t.Fatalf("error %v", err)
	}
	if intentos.Load() != 1 {
		t.Errorf("intentos %d", intentos.Load())
	}
}

func TestTranscripcionSinClaveNoEstaDisponible(t *testing.T) {
	transcripcion := NuevaTranscripcion("", "", "")
	if transcripcion.Disponible() {
		t.Error("sin clave no puede estar disponible")
	}
	if _, err := transcripcion.Transcribir(context.Background(), []byte("audio"), "", ""); err == nil {
		t.Error("debería fallar sin clave")
	}
}
