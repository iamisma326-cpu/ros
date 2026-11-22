package controladores

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func nuevoWebhook(token, secreto string, procesar func([]byte) error) chi.Router {
	r := chi.NewRouter()
	c := &ControladorWebhookMeta{
		Credenciales: func(context.Context) (string, string, bool) {
			return secreto, token, token != "" && secreto != ""
		},
		Procesar: procesar,
	}
	c.Rutas(r)
	return r
}

func TestVerificarDevuelveElReto(t *testing.T) {
	r := nuevoWebhook("mi-token", "sec", nil)

	peticion := httptest.NewRequest(http.MethodGet,
		"/api/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=mi-token&hub.challenge=123", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, peticion)

	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d, queria 200", rec.Code)
	}
	if rec.Body.String() != "123" {
		t.Fatalf("cuerpo %q, queria exactamente \"123\"", rec.Body.String())
	}
}

func TestVerificarRechazaTokenMalo(t *testing.T) {
	r := nuevoWebhook("mi-token", "sec", nil)

	peticion := httptest.NewRequest(http.MethodGet,
		"/api/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=otro&hub.challenge=123", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, peticion)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("codigo %d, queria 403", rec.Code)
	}
	if rec.Body.String() == "123" {
		t.Fatal("no deberia devolver el reto con token malo")
	}
}

func TestVerificarRechazaModoIncorrecto(t *testing.T) {
	r := nuevoWebhook("mi-token", "sec", nil)

	peticion := httptest.NewRequest(http.MethodGet,
		"/api/webhooks/whatsapp?hub.mode=unsubscribe&hub.verify_token=mi-token&hub.challenge=123", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, peticion)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("codigo %d, queria 403", rec.Code)
	}
}

func TestVerificarSinTokenConfiguradoRechaza(t *testing.T) {
	r := nuevoWebhook("", "", nil)

	peticion := httptest.NewRequest(http.MethodGet,
		"/api/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=&hub.challenge=123", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, peticion)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("codigo %d: sin token configurado debe rechazar, no aceptar vacio", rec.Code)
	}
}

func TestRecibirConFirmaBuena(t *testing.T) {
	secreto := "sec"
	var recibido []byte
	r := nuevoWebhook("t", secreto, func(b []byte) error {
		recibido = append([]byte(nil), b...)
		return nil
	})

	cuerpo := `{"object":"whatsapp_business_account","entry":[]}`
	peticion := httptest.NewRequest(http.MethodPost, "/api/webhooks/whatsapp", strings.NewReader(cuerpo))
	peticion.Header.Set("X-Hub-Signature-256", "sha256="+hmacHex([]byte(cuerpo), secreto))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, peticion)

	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d, queria 200", rec.Code)
	}
	if string(recibido) != cuerpo {
		t.Fatalf("el procesador recibio %q, queria el cuerpo exacto", string(recibido))
	}
}

func TestRecibirSinFirmaDa401(t *testing.T) {
	r := nuevoWebhook("t", "sec", func([]byte) error {
		t.Fatal("no deberia procesarse un cuerpo sin firma")
		return nil
	})

	peticion := httptest.NewRequest(http.MethodPost, "/api/webhooks/whatsapp",
		strings.NewReader(`{"object":"x"}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, peticion)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("codigo %d, queria 401", rec.Code)
	}
}

func TestRecibirFirmaMalaDa401(t *testing.T) {
	r := nuevoWebhook("t", "sec", func([]byte) error {
		t.Fatal("no deberia procesarse")
		return nil
	})

	peticion := httptest.NewRequest(http.MethodPost, "/api/webhooks/whatsapp",
		strings.NewReader(`{"object":"x"}`))
	peticion.Header.Set("X-Hub-Signature-256", "sha256=0000")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, peticion)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("codigo %d, queria 401", rec.Code)
	}
}

func TestRecibirProcesadorFalla(t *testing.T) {
	secreto := "sec"
	r := nuevoWebhook("t", secreto, func([]byte) error {
		return errFalso
	})

	cuerpo := `{}`
	peticion := httptest.NewRequest(http.MethodPost, "/api/webhooks/whatsapp", strings.NewReader(cuerpo))
	peticion.Header.Set("X-Hub-Signature-256", "sha256="+hmacHex([]byte(cuerpo), secreto))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, peticion)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("codigo %d, queria 400", rec.Code)
	}
}

func hmacHex(cuerpo []byte, secreto string) string {
	mac := hmac.New(sha256.New, []byte(secreto))
	mac.Write(cuerpo)
	return hex.EncodeToString(mac.Sum(nil))
}

type errorFalso struct{}

func (errorFalso) Error() string { return "fallo simulado" }

var errFalso = errorFalso{}
