package controladores

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

func Autorizador(token string) func(http.Handler) http.Handler {
	esperado := []byte(token)

	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			presentado := tokenDePeticion(r)

			if subtle.ConstantTimeCompare(esperado, []byte(presentado)) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				escribirError(w, http.StatusUnauthorized, "token invalido o ausente")
				return
			}

			siguiente.ServeHTTP(w, r)
		})
	}
}

func tokenDePeticion(r *http.Request) string {
	if cab := r.Header.Get("Authorization"); cab != "" {
		if resto, cortado := strings.CutPrefix(cab, "Bearer "); cortado {
			return strings.TrimSpace(resto)
		}
		return strings.TrimSpace(cab)
	}
	if v := r.Header.Get("X-Token"); v != "" {
		return strings.TrimSpace(v)
	}
	if c, err := r.Cookie("ros_token"); err == nil && c.Value != "" {
		return strings.TrimSpace(c.Value)
	}
	return r.URL.Query().Get("token")
}
