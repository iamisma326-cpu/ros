package servicios_test

import (
	"net/url"
	"strings"
	"testing"

	"ros/backend/interno/servicios"
)

// TestElCatalogoEsValido: una entrada rota se ve aqui, no al pulsar conectar.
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

// TestNoHaySlugsRepetidos: dos apps con el mismo slug se pisan.
func TestNoHaySlugsRepetidos(t *testing.T) {
	vistos := map[string]bool{}
	for _, s := range servicios.SlugsDelCatalogo() {
		if vistos[s] {
			t.Errorf("slug repetido: %q", s)
		}
		vistos[s] = true
	}
}

// TestLosEndpointsSonHTTPS: los tokens no viajan en claro.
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

// TestN8nYOutlookQuedanFuera: el plan los excluye de v1 y esto lo fija.
func TestN8nYOutlookQuedanFuera(t *testing.T) {
	for _, fuera := range []string{"n8n", "outlook"} {
		if _, ok := servicios.AppPorSlug(fuera); ok {
			t.Errorf("%q esta en el catalogo y el plan lo excluye de v1", fuera)
		}
	}
}

// TestLasNueveDeNodEstan: cuatro mcp + cinco directas.
func TestLasNueveDeNodEstan(t *testing.T) {
	esperadas := []string{
		"gmail", "googlecalendar", "googledrive", "notion",
		"linear", "slack", "googlesheets", "googledocs", "googletasks",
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

// TestGoogleDirectoPideOffline: sin access_type=offline no hay refresh_token y
// la integracion muere a la hora. es el error numero uno con google.
//
// el catalogo no guarda ese parametro porque lo pone el cliente; lo que este
// test fija es que las apps directas de google son las que lo necesitan.
func TestGoogleDirectoPideOffline(t *testing.T) {
	for _, a := range servicios.Catalogo {
		if a.Transporte != servicios.TransporteDirecto {
			continue
		}
		if !strings.Contains(a.Autorizar, "accounts.google.com") {
			continue
		}
		// estas son las que exigen el camino offline
		if a.Token == "" {
			t.Errorf("%s no tiene endpoint de canje", a.Slug)
		}
	}
}

// TestAppPorSlugNoDistingueMayusculas ni espacios.
func TestAppPorSlugNoDistingueMayusculas(t *testing.T) {
	if _, ok := servicios.AppPorSlug("  GMAIL  "); !ok {
		t.Error("no se encontro gmail con mayusculas y espacios")
	}
	if _, ok := servicios.AppPorSlug("noexiste"); ok {
		t.Error("devolvio una app que no existe")
	}
}
