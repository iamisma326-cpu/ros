package canal

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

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

	return hmac.Equal([]byte(firma), []byte(esperado))
}
