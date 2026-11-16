// firma del webhook de meta. vive en canal y no en transportes para que
// controladores pueda verificar sin arrastrar el sdk de whatsmeow (§5.3).
package canal

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// FirmaValida comprueba el header X-Hub-Signature-256 contra el cuerpo crudo.
//
// tiene que ser el cuerpo CRUDO: si se firma el json ya parseado y vuelto a
// serializar, cambian los espacios y el orden de claves y nunca coincide. por
// eso el controlador lee los bytes antes de decodificar nada.
func FirmaValida(cuerpoCrudo []byte, cabecera, secreto string) bool {
	if secreto == "" || cabecera == "" {
		return false
	}

	algoritmo, firma, encontrado := strings.Cut(cabecera, "=")
	if !encontrado || algoritmo != "sha256" || firma == "" {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secreto))
	mac.Write(cuerpoCrudo)
	esperado := hex.EncodeToString(mac.Sum(nil))

	// comparacion en tiempo constante: comparar con == filtra por tiempo
	return hmac.Equal([]byte(firma), []byte(esperado))
}
