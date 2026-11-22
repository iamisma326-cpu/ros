package transportes

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func graphDeMeta(t *testing.T, numero string, numerosWABA []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer TOKEN" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"token invalido"}}`)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/phone_numbers"):
			datos := make([]map[string]string, 0, len(numerosWABA))
			for _, id := range numerosWABA {
				datos = append(datos, map[string]string{"id": id})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": datos})
		case strings.Contains(r.URL.Path, "/subscribed_apps"):
			_, _ = io.WriteString(w, `{"success":true}`)
		case strings.HasSuffix(r.URL.Path, "/1234"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"display_phone_number": numero,
				"verified_name":        "Rous",
				"quality_rating":       "GREEN",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"message":"no encontrado"}}`)
		}
	}))
}

func TestValidarCredencialesMetaAceptaNumeroDeLaWABA(t *testing.T) {
	srv := graphDeMeta(t, "+51 934 707 514", []string{"1234", "5678"})
	defer srv.Close()

	datos, err := ValidarCredencialesMeta(context.Background(), srv.Client(), ConfigMeta{
		TokenAcceso: "TOKEN", IDNumero: "1234",
		VersionGraph: "v21.0", URLGraph: srv.URL,
	}, "999")
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if datos.NumeroVisible != "+51 934 707 514" || datos.NombreVerificado != "Rous" {
		t.Fatalf("datos=%+v", datos)
	}
	if NumeroMetaNormalizado(datos.NumeroVisible) != "51934707514" {
		t.Fatalf("numero normalizado=%q", NumeroMetaNormalizado(datos.NumeroVisible))
	}
}

func TestValidarCredencialesMetaTraeElDetalleDeGraph(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"Invalid OAuth access token",`+
			`"error_data":{"details":"El token de acceso expiro"}}}`)
	}))
	defer srv.Close()

	_, err := ValidarCredencialesMeta(context.Background(), srv.Client(), ConfigMeta{
		TokenAcceso: "TOKEN", IDNumero: "1234", URLGraph: srv.URL,
	}, "")
	if err == nil || !strings.Contains(err.Error(), "El token de acceso expiro") {
		t.Fatalf("error=%v", err)
	}
}

func TestValidarCredencialesMetaRechazaNumeroDeOtraWABA(t *testing.T) {
	srv := graphDeMeta(t, "+51 934 707 514", []string{"5678"})
	defer srv.Close()

	_, err := ValidarCredencialesMeta(context.Background(), srv.Client(), ConfigMeta{
		TokenAcceso: "TOKEN", IDNumero: "1234", URLGraph: srv.URL,
	}, "999")
	if err == nil || !strings.Contains(err.Error(), "no pertenece") {
		t.Fatalf("error=%v", err)
	}
}

func TestValidarCredencialesMetaAvisaSiLaWABANoDevuelveNumeros(t *testing.T) {
	srv := graphDeMeta(t, "+51 934 707 514", nil)
	defer srv.Close()

	_, err := ValidarCredencialesMeta(context.Background(), srv.Client(), ConfigMeta{
		TokenAcceso: "TOKEN", IDNumero: "1234", URLGraph: srv.URL,
	}, "999")
	if err == nil || !strings.Contains(err.Error(), "no devolvio ningun numero") {
		t.Fatalf("error=%v", err)
	}
}

func TestSuscribirAppMetaUsaLaWABA(t *testing.T) {
	var visto string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visto = r.Method + " " + r.URL.Path
		_, _ = io.WriteString(w, `{"success":true}`)
	}))
	defer srv.Close()

	if err := SuscribirAppMeta(context.Background(), srv.Client(), ConfigMeta{
		TokenAcceso: "TOKEN", URLGraph: srv.URL,
	}, "999"); err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if visto != "POST /v21.0/999/subscribed_apps" {
		t.Fatalf("visto=%q", visto)
	}
}
