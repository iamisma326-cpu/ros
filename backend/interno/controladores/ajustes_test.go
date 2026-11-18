package controladores

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func montarAjustes(c *ControladorInterfaz) http.Handler {
	r := chi.NewRouter()
	r.Get("/api/privacy", c.Privacidad)
	c.RegistrarAjustes(r)
	return r
}

// el aviso de privacidad tiene que existir y hablar de lo que ros guarda de
// verdad, no ser un texto vacío que deje la pantalla en blanco. y no puede
// mencionar lo que ya no existe: la bóveda se fue (cbe8aae) y el aviso seguía
// prometiendo contraseñas y tarjetas guardadas.
func TestAvisoDePrivacidad(t *testing.T) {
	h := montarAjustes(&ControladorInterfaz{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/privacy", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	var cuerpo struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatal(err)
	}
	for _, esperado := range []string{"WhatsApp", "Neon", "us-east-1", "Railway"} {
		if !strings.Contains(cuerpo.Content, esperado) {
			t.Errorf("el aviso no menciona %q", esperado)
		}
	}
	// lo que no se puede decir: cosas que no existen o que están en otro sitio
	for _, sobra := range []string{"Bóveda", "tarjetas", "en la UE", "n8n"} {
		if strings.Contains(cuerpo.Content, sobra) {
			t.Errorf("el aviso sigue diciendo %q, que ya no es verdad", sobra)
		}
	}
}

// la configuracion es la misma que viaja dentro de /api/state, para que la
// pantalla de primera vez decida con los mismos datos.
func TestConfiguracion(t *testing.T) {
	h := montarAjustes(&ControladorInterfaz{Proveedor: "openrouter", Modelo: "gpt-4o-mini", LLMListo: true})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/configuration", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	var cuerpo map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &cuerpo)
	if cuerpo["provider"] != "openrouter" || cuerpo["llmReady"] != true {
		t.Fatalf("configuracion inesperada: %v", cuerpo)
	}
}

// la cuenta es el dueño: sin base de datos responde igual y dice quién es.
func TestCuentaSinBase(t *testing.T) {
	h := montarAjustes(&ControladorInterfaz{OwnerID: "dueno"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/account", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	var cuerpo struct {
		User struct{ ID string } `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cuerpo)
	if cuerpo.User.ID != "dueno" {
		t.Fatalf("usuario %q", cuerpo.User.ID)
	}
}

// un tema que no existe se rechaza; no se guarda basura.
func TestCuentaTemaInvalido(t *testing.T) {
	h := montarAjustes(&ControladorInterfaz{})
	rec := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodPatch, "/api/account", strings.NewReader(`{"theme":"neon"}`))
	h.ServeHTTP(rec, peticion)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("codigo %d", rec.Code)
	}
}

// el correo no se envía en ros: se acepta y se dice que no quedó suscrito, sin
// fingir que sí.
func TestCorreoDeOnboarding(t *testing.T) {
	h := montarAjustes(&ControladorInterfaz{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/onboarding/updates-email", strings.NewReader(`{"email":"a@b.c"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"subscribed":false`) {
		t.Fatalf("respuesta: %s", rec.Body.String())
	}
}
