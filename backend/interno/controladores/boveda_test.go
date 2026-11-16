package controladores

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalizarOrigen(t *testing.T) {
	casos := map[string]string{
		"https://Banco.com/":       "banco.com",
		"http://banco.com/login":   "banco.com",
		"  banco.com  ":            "banco.com",
		"https://mail.google.com/": "mail.google.com",
		"":                         "",
	}
	for entrada, quiero := range casos {
		if salida := normalizarOrigen(entrada); salida != quiero {
			t.Errorf("normalizarOrigen(%q)=%q, queria %q", entrada, salida, quiero)
		}
	}
}

func TestMarcaYUltimos4(t *testing.T) {
	if marcaDe("4111111111111111") != "Visa" {
		t.Error("visa")
	}
	if marcaDe("5555555555554444") != "Mastercard" {
		t.Error("mastercard")
	}
	if marcaDe("378282246310005") != "American Express" {
		t.Error("amex")
	}
	if ultimos4("4111111111111111") != "1111" {
		t.Errorf("ultimos4=%q", ultimos4("4111111111111111"))
	}
}

func TestSoloDigitosReutilizado(t *testing.T) {
	// la de canales.go se reutiliza: una sola definicion en el paquete
	if soloDigitos("4111 1111-1111 1111") != "4111111111111111" {
		t.Error("soloDigitos")
	}
}

// la clave de importación distingue dos cuentas del mismo sitio y une las que
// solo cambian en mayúsculas del usuario: si no, importar duplicaría.
func TestClaveDeImportacion(t *testing.T) {
	uno := claveDeImportacion("banco.com", "Isma")
	dos := claveDeImportacion("banco.com", " isma ")
	if uno != dos {
		t.Errorf("el mismo acceso dio claves distintas: %q y %q", uno, dos)
	}
	if uno == claveDeImportacion("banco.com", "otro") {
		t.Error("dos usuarios distintos no pueden compartir clave")
	}
	if uno == claveDeImportacion("otro.com", "isma") {
		t.Error("dos sitios distintos no pueden compartir clave")
	}
}

func TestRecortarEtiqueta(t *testing.T) {
	if recortar("corto", 120) != "corto" {
		t.Error("no debía recortar")
	}
	larga := recortar(strings.Repeat("a", 200), 120)
	if utf8.RuneCountInString(larga) != 120 {
		t.Errorf("largo %d", utf8.RuneCountInString(larga))
	}
}

// sin accesos no se toca la base: es un 400 antes de abrir nada.
func TestImportarSinLogins(t *testing.T) {
	c := &ControladorBoveda{}
	rec := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodPost, "/api/vault/import", strings.NewReader(`{"logins":[]}`))
	c.Importar(rec, peticion)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("codigo %d", rec.Code)
	}
}
