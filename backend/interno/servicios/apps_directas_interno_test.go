package servicios

import "testing"

func TestPartesDelRango(t *testing.T) {
	id, rango, resto, ok := partesDelRango(
		"/spreadsheets/abc123/values/Sheet%201!A1%3AB2?valueInputOption=USER_ENTERED")
	if !ok || id != "abc123" || rango != "A1:B2" || resto != "?valueInputOption=USER_ENTERED" {
		t.Errorf("id=%q rango=%q resto=%q ok=%v", id, rango, resto, ok)
	}

	if _, _, _, ok := partesDelRango("/spreadsheets/abc/values/A1"); ok {
		t.Error("un rango sin pestaña no debería corregirse")
	}

	if _, _, _, ok := partesDelRango("/spreadsheets/abc?fields=sheets.properties"); ok {
		t.Error("esa ruta no lleva rango")
	}
}
