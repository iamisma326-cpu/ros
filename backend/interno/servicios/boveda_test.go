package servicios_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"testing"

	"crm-wa/backend/interno/servicios"
)

func claveDePrueba(t *testing.T) string {
	t.Helper()
	c := make([]byte, servicios.TamanioClave)
	if _, err := rand.Read(c); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(c)
}

// TestLaBovedaGuardaYDevuelve: el camino bueno.
func TestLaBovedaGuardaYDevuelve(t *testing.T) {
	b, err := servicios.NuevaBoveda(claveDePrueba(t))
	if err != nil {
		t.Fatal(err)
	}
	if !b.Configurada() {
		t.Fatal("deberia estar configurada")
	}

	claro := []byte(`{"access_token":"ya29.secreto","refresh_token":"1//refresco"}`)
	blob, err := b.Sellar(claro)
	if err != nil {
		t.Fatal(err)
	}

	// lo cifrado no puede contener el secreto en claro: es todo el punto
	if bytes.Contains(blob, []byte("ya29.secreto")) {
		t.Fatal("el token viaja en claro dentro del blob")
	}

	vuelto, err := b.Abrir(blob)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(vuelto, claro) {
		t.Errorf("no coincide:\nesperaba %q\nobtuve   %q", claro, vuelto)
	}
}

// TestDosSelladosSonDistintos: el nonce es aleatorio, no fijo.
func TestDosSelladosSonDistintos(t *testing.T) {
	b, _ := servicios.NuevaBoveda(claveDePrueba(t))

	a, _ := b.Sellar([]byte("lo mismo"))
	c, _ := b.Sellar([]byte("lo mismo"))

	if bytes.Equal(a, c) {
		t.Fatal("dos sellados del mismo texto son iguales: el nonce no es aleatorio")
	}
}

// TestOtraClaveNoAbre: si la clave cambia, el gcm tiene que rechazar.
func TestOtraClaveNoAbre(t *testing.T) {
	origen, _ := servicios.NuevaBoveda(claveDePrueba(t))
	blob, _ := origen.Sellar([]byte("secreto"))

	otra, _ := servicios.NuevaBoveda(claveDePrueba(t))
	if _, err := otra.Abrir(blob); err == nil {
		t.Fatal("otra clave pudo abrir el blob")
	}
}

// TestUnBlobAlteradoNoAbre: cambiar un byte se detecta.
func TestUnBlobAlteradoNoAbre(t *testing.T) {
	b, _ := servicios.NuevaBoveda(claveDePrueba(t))
	blob, _ := b.Sellar([]byte("secreto"))

	blob[len(blob)-1] ^= 0x01
	if _, err := b.Abrir(blob); err == nil {
		t.Fatal("un blob alterado se abrio sin error")
	}
}

// TestSinClaveFallaRuidosa: sin clave no se puede sellar ni abrir.
func TestSinClaveFallaRuidosa(t *testing.T) {
	if _, err := servicios.NuevaBoveda(""); err == nil {
		t.Fatal("una clave vacia deberia fallar")
	}

	// y una clave del tamanio equivocado tampoco vale
	corta := base64.StdEncoding.EncodeToString([]byte("corta"))
	if _, err := servicios.NuevaBoveda(corta); err == nil {
		t.Fatal("una clave de 5 bytes deberia fallar")
	}

	var nula *servicios.Boveda
	if nula.Configurada() {
		t.Fatal("una boveda nula no puede estar configurada")
	}
}
