package controladores

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/servicios"
)

func montarVoz() http.Handler {
	r := chi.NewRouter()
	(&ControladorVoz{}).Rutas(r)
	return r
}

func TestEstadoDeVozSinProveedor(t *testing.T) {
	rec := httptest.NewRecorder()
	montarVoz().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/speech", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	var cuerpo struct {
		Transcription bool           `json:"transcription"`
		Synthesis     bool           `json:"synthesis"`
		Voices        []any          `json:"voices"`
		SpeechReply   string         `json:"speechReply"`
		Local         map[string]any `json:"local"`
		VoicesError   string         `json:"voicesError"`
		Extra         map[string]any `json:"-"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatal(err)
	}
	if cuerpo.Transcription || cuerpo.Synthesis {
		t.Error("no hay proveedor: no puede decir que sí")
	}
	if len(cuerpo.Voices) != 0 {
		t.Errorf("voces: %v", cuerpo.Voices)
	}
	if cuerpo.SpeechReply == "" || cuerpo.Local == nil {
		t.Errorf("faltan campos que el cliente exige: %s", rec.Body.String())
	}
	if cuerpo.VoicesError == "" {
		t.Error("falta explicar por qué no hay voces")
	}
}

func TestAccionesDeVozNoDisponibles(t *testing.T) {
	for _, ruta := range []string{"/api/speech/prepare", "/api/speech/preview"} {
		rec := httptest.NewRecorder()
		montarVoz().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, ruta, strings.NewReader("{}")))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s dio %d", ruta, rec.Code)
		}
	}
}

func TestRefrescarVocesSinProveedor(t *testing.T) {
	rec := httptest.NewRecorder()
	montarVoz().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/speech/voices/refresh", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"voices":[]`) {
		t.Fatalf("respuesta: %s", rec.Body.String())
	}
}

func TestModoDeVozInvalido(t *testing.T) {
	rec := httptest.NewRecorder()
	montarVoz().ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/speech", strings.NewReader(`{"speechReply":"gritando"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("codigo %d", rec.Code)
	}
}

func TestEstadoDeVozConTranscripcion(t *testing.T) {
	r := chi.NewRouter()
	(&ControladorVoz{
		Transcripcion: servicios.NuevaTranscripcion("clave", "modelo", "es"),
	}).Rutas(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/speech", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	var cuerpo struct {
		Transcription bool   `json:"transcription"`
		Synthesis     bool   `json:"synthesis"`
		VoicesError   string `json:"voicesError"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatal(err)
	}
	if !cuerpo.Transcription || cuerpo.Synthesis {
		t.Errorf("transcription=%v synthesis=%v", cuerpo.Transcription, cuerpo.Synthesis)
	}
	if !strings.Contains(cuerpo.VoicesError, "dictar") {
		t.Errorf("voicesError=%q", cuerpo.VoicesError)
	}
}
