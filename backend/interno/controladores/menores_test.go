package controladores

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func montarMenores(c *ControladorMenores) http.Handler {
	r := chi.NewRouter()
	c.Rutas(r)
	return r
}

// preparar la cuenta comprueba algo de verdad: sin modelo no se puede decir
// que sí.
func TestPrepararCuentaSinModelo(t *testing.T) {
	rec := httptest.NewRecorder()
	montarMenores(&ControladorMenores{LLMListo: false}).ServeHTTP(rec,
		httptest.NewRequest(http.MethodPost, "/api/account/prepare", strings.NewReader("{}")))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("codigo %d", rec.Code)
	}
}

func TestPrepararCuentaConModelo(t *testing.T) {
	rec := httptest.NewRecorder()
	montarMenores(&ControladorMenores{LLMListo: true, Proveedor: "openrouter", Modelo: "m"}).ServeHTTP(rec,
		httptest.NewRequest(http.MethodPost, "/api/account/prepare", strings.NewReader("{}")))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("cuerpo: %s", rec.Body.String())
	}
}

// ros no lee archivos del disco: la sección no debe pintarse prometiendo una
// protección que no existe.
func TestCarpetasProtegidasNoAplica(t *testing.T) {
	rec := httptest.NewRecorder()
	montarMenores(&ControladorMenores{}).ServeHTTP(rec,
		httptest.NewRequest(http.MethodGet, "/api/local-files/keep-out", nil))
	var cuerpo struct {
		Available bool `json:"available"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cuerpo)
	if cuerpo.Available {
		t.Fatal("no puede decir que protege carpetas")
	}
}

// telegram no es un canal de ros: 409 con motivo, no 404.
func TestSinTelegram(t *testing.T) {
	rec := httptest.NewRecorder()
	montarMenores(&ControladorMenores{}).ServeHTTP(rec,
		httptest.NewRequest(http.MethodPut, "/api/channel-settings/telegram/bot", strings.NewReader("{}")))
	if rec.Code != http.StatusConflict {
		t.Fatalf("codigo %d", rec.Code)
	}
}

// una solicitud de credencial no puede existir sin la herramienta que la abre.
func TestSinSolicitudDeCredencial(t *testing.T) {
	rec := httptest.NewRecorder()
	montarMenores(&ControladorMenores{}).ServeHTTP(rec,
		httptest.NewRequest(http.MethodGet, "/api/credential-requests/abc/status", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("codigo %d", rec.Code)
	}
}

// el comentario se guarda y la respuesta aclara que no viajó a ningún servidor.
func TestComentarioGuardadoLocal(t *testing.T) {
	r := chi.NewRouter()
	(&ControladorComentarios{}).Rutas(r)
	rec := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodPost, "/api/feedback",
		strings.NewReader(`{"submissionId":"s1","category":"bug","feedback":"no anda el botón"}`))
	r.ServeHTTP(rec, peticion)
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "no se envía a ningún servidor") {
		t.Fatalf("respuesta: %s", rec.Body.String())
	}
}

// el contexto del botón existe con la forma completa.
func TestContextoDeComentarios(t *testing.T) {
	r := chi.NewRouter()
	(&ControladorComentarios{}).Rutas(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/feedback/context", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	for _, campo := range []string{"enabled", "recipient", "source", "platform"} {
		if !strings.Contains(rec.Body.String(), campo) {
			t.Errorf("falta %s en %s", campo, rec.Body.String())
		}
	}
}
