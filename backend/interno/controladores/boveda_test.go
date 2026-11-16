package controladores

import "testing"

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
