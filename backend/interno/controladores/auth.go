// autenticacion: un solo token compartido, comparado en tiempo constante.
// sin esto cualquiera que alcance el puerto lee tus conversaciones y manda
// mensajes con tu numero.
package controladores

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// Autorizador devuelve un middleware que exige el token.
// acepta tres formas porque cada cliente puede mandar la que pueda:
//   - Authorization: Bearer <token>   (fetch normal)
//   - X-Token: <token>                (clientes simples)
//   - ?token=<token>                  (EventSource, que no admite cabeceras)
func Autorizador(token string) func(http.Handler) http.Handler {
	esperado := []byte(token)

	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			presentado := tokenDePeticion(r)

			// comparacion en tiempo constante: con == el tiempo del fallo
			// filtra cuantos caracteres acertaste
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
		// alguien mando el token sin "Bearer", se tolera
		return strings.TrimSpace(cab)
	}
	if v := r.Header.Get("X-Token"); v != "" {
		return strings.TrimSpace(v)
	}
	// una cookie permite que el navegador mande el token sin que la interfaz
	// lo sepa: el react portado de nod no lo conoce (en nod la sesion es una
	// cookie), asi que sin esto la interfaz pediria /api/state y recibiria 401
	if c, err := r.Cookie("ros_token"); err == nil && c.Value != "" {
		return strings.TrimSpace(c.Value)
	}
	// EventSource no permite cabeceras: el token va en la URL.
	// queda en logs de proxies, por eso el SSE lleva vida maxima corta.
	return r.URL.Query().Get("token")
}
