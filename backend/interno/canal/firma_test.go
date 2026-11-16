// webhook de meta: lo que se prueba aqui es la puerta, no el correo.
// si la firma falla, cualquiera puede inyectar mensajes en la base.
package canal

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// firmaDe calcula lo que meta mandaria. se usa en varios tests.
func firmaDe(cuerpo []byte, secreto string) string {
	mac := hmac.New(sha256.New, []byte(secreto))
	mac.Write(cuerpo)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestFirmaValidaAceptaLaBuena(t *testing.T) {
	cuerpo := []byte(`{"object":"whatsapp_business_account"}`)
	secreto := "s3cr3t0"

	if !FirmaValida(cuerpo, firmaDe(cuerpo, secreto), secreto) {
		t.Fatal("una firma correcta deberia pasar")
	}
}

func TestFirmaValidaRechazaManipulado(t *testing.T) {
	original := []byte(`{"texto":"hola"}`)
	alterado := []byte(`{"texto":"otra cosa"}`)
	secreto := "s3cr3t0"

	if FirmaValida(alterado, firmaDe(original, secreto), secreto) {
		t.Fatal("un cuerpo alterado no debe pasar con la firma del original")
	}
}

func TestFirmaValidaRechazaSecretoDistinto(t *testing.T) {
	cuerpo := []byte(`{"a":1}`)
	firma := firmaDe(cuerpo, "secreto-correcto")

	if FirmaValida(cuerpo, firma, "secreto-equivocado") {
		t.Fatal("con otro secreto no deberia coincidir")
	}
}

func TestFirmaValidaRechazaFormatosMalos(t *testing.T) {
	cuerpo := []byte(`{"a":1}`)
	secreto := "s"

	casos := map[string]string{
		"vacio":          "",
		"sin sha256":     "sha1=abc",
		"sin igual":      "sha256abc",
		"sin digest":     "sha256=",
		"solo el digest": "abc123",
		"otro algoritmo": "sha512=" + firmaDe(cuerpo, secreto)[7:],
	}
	for nombre, cabecera := range casos {
		if FirmaValida(cuerpo, cabecera, secreto) {
			t.Errorf("%s: no deberia pasar", nombre)
		}
	}
}

// sin secreto configurado no se puede firmar nada: hay que rechazar, no
// aceptar por omision. es el error que abriria el endpoint a cualquiera.
func TestFirmaValidaSinSecretoRechaza(t *testing.T) {
	cuerpo := []byte(`{"a":1}`)
	if FirmaValida(cuerpo, firmaDe(cuerpo, ""), "") {
		t.Fatal("sin secreto configurado debe rechazar")
	}
}

// el cuerpo vacio con su firma correcta es valido: meta puede mandar un POST
// sin nada util y no debe ser un error de firma
func TestFirmaValidaCuerpoVacio(t *testing.T) {
	cuerpo := []byte{}
	secreto := "s"
	if !FirmaValida(cuerpo, firmaDe(cuerpo, secreto), secreto) {
		t.Fatal("un cuerpo vacio con firma correcta deberia pasar")
	}
}
