package servicios

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// La firma del webhook: si esto cambia, el receptor deja de reconocer los
// eventos y los tira como falsos. Se comprueba con un HMAC calculado aparte,
// como lo haría el receptor.

func TestLaFirmaDelWebhookSePuedeReproducir(t *testing.T) {
	cuerpo := []byte(`{"evento":"mensaje.entrante","datos":{}}`)
	firma := FirmaDeWebhook("secreto-de-prueba", cuerpo)

	if !strings.HasPrefix(firma, "sha256=") {
		t.Fatalf("la firma tiene que decir el algoritmo: %q", firma)
	}

	// tal como lo haría el receptor, con la biblioteca estándar
	mac := hmac.New(sha256.New, []byte("secreto-de-prueba"))
	mac.Write(cuerpo)
	esperada := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if firma != esperada {
		t.Errorf("la firma %q no coincide con %q", firma, esperada)
	}

	// un cuerpo distinto da otra firma: es lo que impide reenviar un evento viejo
	if FirmaDeWebhook("secreto-de-prueba", []byte(`{"otro":1}`)) == firma {
		t.Error("dos cuerpos distintos no pueden firmar igual")
	}
	// y otro secreto, también
	if FirmaDeWebhook("otro-secreto", cuerpo) == firma {
		t.Error("dos secretos distintos no pueden firmar igual")
	}
}

func TestLosEventosDeWebhookSonConocidos(t *testing.T) {
	for _, evento := range []string{
		"mensaje.entrante", "mensaje.saliente", "caso.abierto", "campania.terminada",
		"turno.fallido",
	} {
		if _, ok := EventosDeWebhook[evento]; !ok {
			t.Errorf("el evento %q se publica pero no está en el catálogo", evento)
		}
	}
	if _, ok := EventosDeWebhook["todo"]; ok {
		t.Error("un evento «todo» no está: cada webhook dice qué quiere")
	}
}
