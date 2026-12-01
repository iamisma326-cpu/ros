package servicios_test

import (
	"net/url"
	"strings"
	"testing"

	"ros/backend/interno/servicios"
)

func TestElCatalogoEsValido(t *testing.T) {
	if len(servicios.Catalogo) == 0 {
		t.Fatal("el catalogo esta vacio")
	}
	for _, a := range servicios.Catalogo {
		if err := a.Valido(); err != nil {
			t.Errorf("entrada invalida: %v", err)
		}
	}
}

func TestNoHaySlugsRepetidos(t *testing.T) {
	vistos := map[string]bool{}
	for _, s := range servicios.SlugsDelCatalogo() {
		if vistos[s] {
			t.Errorf("slug repetido: %q", s)
		}
		vistos[s] = true
	}
}

func TestLosEndpointsSonHTTPS(t *testing.T) {
	for _, a := range servicios.Catalogo {
		for _, crudo := range []string{a.Endpoint, a.Autorizar, a.Token, a.Revocar} {
			if crudo == "" {
				continue
			}
			u, err := url.Parse(crudo)
			if err != nil {
				t.Errorf("%s tiene una url invalida %q: %v", a.Slug, crudo, err)
				continue
			}
			if u.Scheme != "https" {
				t.Errorf("%s usa %q en %q, tiene que ser https", a.Slug, u.Scheme, crudo)
			}
		}
	}
}

func TestN8nYOutlookQuedanFuera(t *testing.T) {
	for _, fuera := range []string{"n8n", "outlook"} {
		if _, ok := servicios.AppPorSlug(fuera); ok {
			t.Errorf("%q esta en el catalogo y el plan lo excluye de v1", fuera)
		}
	}
}

func TestLasDiezDeNodEstan(t *testing.T) {
	esperadas := []string{
		"gmail", "googlecalendar", "googledrive", "notion",
		"linear", "slack", "googlesheets", "googledocs", "googletasks",
		"googleclassroom",
	}
	for _, s := range esperadas {
		if _, ok := servicios.AppPorSlug(s); !ok {
			t.Errorf("falta %q en el catalogo", s)
		}
	}
	if n := len(servicios.Catalogo); n != len(esperadas) {
		t.Errorf("el catalogo tiene %d apps, esperaba %d", n, len(esperadas))
	}
}

func TestGoogleDirectoPideOffline(t *testing.T) {
	for _, a := range servicios.Catalogo {
		if a.Transporte != servicios.TransporteDirecto {
			continue
		}
		if !strings.Contains(a.Autorizar, "accounts.google.com") {
			continue
		}
		if a.Token == "" {
			t.Errorf("%s no tiene endpoint de canje", a.Slug)
		}
	}
}

func TestAppPorSlugNoDistingueMayusculas(t *testing.T) {
	if _, ok := servicios.AppPorSlug("  GMAIL  "); !ok {
		t.Error("no se encontro gmail con mayusculas y espacios")
	}
	if _, ok := servicios.AppPorSlug("noexiste"); ok {
		t.Error("devolvio una app que no existe")
	}
}
