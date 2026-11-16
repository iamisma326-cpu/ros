// middleware propio. el CORS lo escribo a mano porque el frontend vive en
// otro dominio (vercel) y necesito control exacto de los origenes permitidos.
package controladores

import (
	"net/http"
	"strings"
)

func cors(origenes []string) func(http.Handler) http.Handler {
	permitidos := make(map[string]bool, len(origenes))
	for _, o := range origenes {
		permitidos[strings.TrimSpace(o)] = true
	}

	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origen := r.Header.Get("Origin")

			// sin origin no es un navegador: curl, railway, tests
			if origen == "" || permitidos[origen] {
				if origen != "" {
					w.Header().Set("Access-Control-Allow-Origin", origen)
				}
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			siguiente.ServeHTTP(w, r)
		})
	}
}
