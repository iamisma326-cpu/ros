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

func TestSinTelegram(t *testing.T) {
	rec := httptest.NewRecorder()
	montarMenores(&ControladorMenores{}).ServeHTTP(rec,
		httptest.NewRequest(http.MethodPut, "/api/channel-settings/telegram/bot", strings.NewReader("{}")))
	if rec.Code != http.StatusConflict {
		t.Fatalf("codigo %d", rec.Code)
	}
}

func TestLasSolicitudesPrivadasYaNoEstan(t *testing.T) {
	h := montarMenores(&ControladorMenores{})
	for _, ruta := range []string{
		"/api/credential-requests/abc",
		"/api/credential-requests/abc/status",
		"/api/payment-requests/abc",
		"/api/payment-requests/abc/status",
		"/api/prepared/abc",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ruta, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s contestó %d", ruta, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "no hay ninguna solicitud abierta") {
			t.Errorf("%s sigue sirviendo el stub", ruta)
		}
	}
}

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
	if !strings.Contains(rec.Body.String(), "no se envía a ningún sitio") {
		t.Fatalf("respuesta: %s", rec.Body.String())
	}
}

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
