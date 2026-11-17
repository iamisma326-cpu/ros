// lo que se puede probar sin salir del paquete: el troceo de la ruta que hay
// que corregir cuando google no reconoce el nombre de la pestaña.
package servicios

import "testing"

// TestPartesDelRango: de la ruta de values hay que sacar el id, el rango y la
// query, y solo cuando el rango trae pestaña delante.
func TestPartesDelRango(t *testing.T) {
	id, rango, resto, ok := partesDelRango(
		"/spreadsheets/abc123/values/Sheet%201!A1%3AB2?valueInputOption=USER_ENTERED")
	if !ok || id != "abc123" || rango != "A1:B2" || resto != "?valueInputOption=USER_ENTERED" {
		t.Errorf("id=%q rango=%q resto=%q ok=%v", id, rango, resto, ok)
	}

	// sin pestaña, google ya usa la primera: no hay nada que corregir
	if _, _, _, ok := partesDelRango("/spreadsheets/abc/values/A1"); ok {
		t.Error("un rango sin pestaña no debería corregirse")
	}

	// una ruta que no es de values no se toca
	if _, _, _, ok := partesDelRango("/spreadsheets/abc?fields=sheets.properties"); ok {
		t.Error("esa ruta no lleva rango")
	}
}
