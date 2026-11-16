package controladores

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func montarModelos(c *ControladorInterfaz) http.Handler {
	r := chi.NewRouter()
	r.Get("/api/models", c.Modelos)
	c.RegistrarModelos(r)
	return r
}

// la pantalla tiene que ver el modelo que de verdad está en uso: con la lista
// vacía el compositor se queda en "elegí un modelo".
func TestModelosEnUso(t *testing.T) {
	rec := httptest.NewRecorder()
	montarModelos(&ControladorInterfaz{Proveedor: "openrouter", Modelo: "openai/gpt-4o-mini"}).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/models", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	var cuerpo struct {
		Connections []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Models []struct {
				ID string `json:"id"`
			} `json:"models"`
		} `json:"connections"`
		Selection *struct {
			ModelID string `json:"modelId"`
		} `json:"selection"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatal(err)
	}
	if len(cuerpo.Connections) != 1 || cuerpo.Connections[0].Status != "connected" {
		t.Fatalf("conexiones: %s", rec.Body.String())
	}
	if cuerpo.Selection == nil || cuerpo.Selection.ModelID != "openai/gpt-4o-mini" {
		t.Fatalf("selección: %s", rec.Body.String())
	}
	if len(cuerpo.Connections[0].Models) != 1 {
		t.Errorf("modelos: %v", cuerpo.Connections[0].Models)
	}
}

// cambiar el modelo desde la interfaz no se puede: 409 y el motivo, no un 200
// que finja haber guardado.
func TestCambiarModeloNoSePuede(t *testing.T) {
	for _, caso := range []struct{ metodo, ruta string }{
		{http.MethodPut, "/api/models/selection"},
		{http.MethodPost, "/api/models/keys"},
		{http.MethodPost, "/api/models/oauth"},
		{http.MethodDelete, "/api/models/connections/entorno"},
	} {
		rec := httptest.NewRecorder()
		montarModelos(&ControladorInterfaz{}).ServeHTTP(rec,
			httptest.NewRequest(caso.metodo, caso.ruta, strings.NewReader("{}")))
		if rec.Code != http.StatusConflict {
			t.Errorf("%s %s dio %d", caso.metodo, caso.ruta, rec.Code)
		}
	}
}

// azure no aplica pero la pantalla pide la lista igual.
func TestModelosAzureVacio(t *testing.T) {
	rec := httptest.NewRecorder()
	montarModelos(&ControladorInterfaz{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/models/azure", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"models":[]`) {
		t.Fatalf("codigo %d cuerpo %s", rec.Code, rec.Body.String())
	}
}

// refrescar la conexión del entorno devuelve la conexión, no un error.
func TestRefrescarConexionDelEntorno(t *testing.T) {
	rec := httptest.NewRecorder()
	montarModelos(&ControladorInterfaz{Proveedor: "openrouter", Modelo: "x"}).ServeHTTP(rec,
		httptest.NewRequest(http.MethodPost, "/api/models/connections/entorno/refresh", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
}
