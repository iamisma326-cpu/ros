// helpers compartidos por los controladores
package controladores

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
)

// escribirJSON centraliza el content-type y evita olvidarlo en algun handler
func escribirJSON(w http.ResponseWriter, codigo int, cuerpo any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(codigo)
	if err := json.NewEncoder(w).Encode(cuerpo); err != nil {
		slog.Error("no pude escribir la respuesta", "error", err)
	}
}

// escribirError mantiene el formato de error igual en toda la api
func escribirError(w http.ResponseWriter, codigo int, mensaje string) {
	escribirJSON(w, codigo, map[string]string{"error": mensaje})
}

// leerJSON limita el cuerpo: un cliente malo no debe poder agotar la memoria
func leerJSON(r *http.Request, destino any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(destino)
}
