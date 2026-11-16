// adjuntos: subir un archivo al chat y volver a bajarlo.
//
// reglas que no son obvias:
//
//   - el tope de 25 MB se comprueba antes de leer el cuerpo entero, con
//     MaxBytesReader; un archivo de 2 GB no debe llegar a la base
//   - el nombre se recorta a su base: un nombre con "../" no puede elegir
//     dónde se guarda porque aquí no hay rutas, pero sí se muestra tal cual en
//     la interfaz
//   - el tipo lo decide el archivo, no el cliente: si dice text/html se sirve
//     como text/plain, para que abrirlo en una pestaña no ejecute nada
package controladores

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
)

// topeAdjunto es el mismo límite que anuncia la interfaz al elegir el archivo.
const topeAdjunto = 25 << 20

// ControladorAdjuntos sirve /api/uploads y /api/artifacts.
type ControladorAdjuntos struct {
	Repo    *repositorios.RepoAdjuntos
	OwnerID string
}

// Rutas registra los endpoints de adjuntos.
func (c *ControladorAdjuntos) Rutas(r chi.Router) {
	r.Post("/api/uploads", c.Subir)
	r.Post("/api/uploads/renew", c.Renovar)
	r.Get("/api/artifacts/{id}", c.Bajar)
	r.Delete("/api/artifacts/{id}", c.Borrar)
}

func (c *ControladorAdjuntos) dueno() string {
	if c.OwnerID == "" {
		return "dueno"
	}
	return c.OwnerID
}

// artefactoUI es el Artifact del contrato: lo que el chat pinta como tarjeta.
func artefactoUI(a repositorios.Adjunto) map[string]any {
	return map[string]any{
		"id":       a.UUID,
		"name":     a.Nombre,
		"mimeType": a.MIME,
		"size":     a.Tamano,
		"url":      "/api/artifacts/" + a.UUID,
	}
}

// Subir sirve POST /api/uploads (multipart, campo `file`).
func (c *ControladorAdjuntos) Subir(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "los adjuntos no estan configurados")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, topeAdjunto+1<<20)

	archivo, cabecera, err := r.FormFile("file")
	if err != nil {
		var demasiado *http.MaxBytesError
		if errors.As(err, &demasiado) {
			escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 25 MB")
			return
		}
		escribirError(w, http.StatusBadRequest, "falta el archivo")
		return
	}
	defer archivo.Close()

	if cabecera.Size > topeAdjunto {
		escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 25 MB")
		return
	}

	datos, err := io.ReadAll(io.LimitReader(archivo, topeAdjunto+1))
	if err != nil {
		var demasiado *http.MaxBytesError
		if errors.As(err, &demasiado) {
			escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 25 MB")
			return
		}
		escribirError(w, http.StatusBadRequest, "no pude leer el archivo")
		return
	}
	if int64(len(datos)) > topeAdjunto {
		escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 25 MB")
		return
	}

	nombre := nombreSeguro(cabecera.Filename)
	mime := mimeSeguro(nombre, datos, cabecera.Header.Get("Content-Type"))

	guardado, err := c.Repo.Crear(r.Context(), c.dueno(), nombre, mime, datos)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar el archivo: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusCreated, artefactoUI(guardado))
}

// Renovar sirve POST /api/uploads/renew: la interfaz lo llama al reabrir un
// borrador con adjuntos y espera de vuelta los que siguen existiendo.
func (c *ControladorAdjuntos) Renovar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	if c.Repo == nil {
		escribirJSON(w, http.StatusOK, []any{})
		return
	}
	lista, err := c.Repo.Varios(r.Context(), c.dueno(), in.IDs)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer los adjuntos: "+err.Error())
		return
	}
	salida := make([]any, 0, len(lista))
	for _, a := range lista {
		salida = append(salida, artefactoUI(a))
	}
	escribirJSON(w, http.StatusOK, salida)
}

// Bajar sirve GET /api/artifacts/{id}: el archivo, con su tipo.
func (c *ControladorAdjuntos) Bajar(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "los adjuntos no estan configurados")
		return
	}
	uuid := chi.URLParam(r, "id")
	a, datos, err := c.Repo.Datos(r.Context(), c.dueno(), uuid)
	if err != nil {
		escribirError(w, http.StatusNotFound, "ese archivo no existe")
		return
	}
	w.Header().Set("Content-Type", a.MIME)
	w.Header().Set("Content-Disposition", "inline; filename=\""+a.Nombre+"\"")
	// es del dueno y va por la cookie: nada de cache compartida
	w.Header().Set("Cache-Control", "private, max-age=600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(datos)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(datos)
}

// Borrar quita un adjunto que el dueno ya no quiere.
func (c *ControladorAdjuntos) Borrar(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "los adjuntos no estan configurados")
		return
	}
	borrado, err := c.Repo.Borrar(r.Context(), c.dueno(), chi.URLParam(r, "id"))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude borrar: "+err.Error())
		return
	}
	if !borrado {
		escribirError(w, http.StatusNotFound, "ese archivo no existe")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// nombreSeguro se queda con la base del nombre y le quita los caracteres que
// romperian la cabecera Content-Disposition.
func nombreSeguro(nombre string) string {
	nombre = path.Base(strings.ReplaceAll(nombre, "\\", "/"))
	nombre = strings.Map(func(r rune) rune {
		switch r {
		case '"', '\r', '\n', 0:
			return -1
		}
		return r
	}, nombre)
	nombre = strings.TrimSpace(nombre)
	if nombre == "" || nombre == "." || nombre == "/" {
		return "archivo"
	}
	if len(nombre) > 120 {
		return nombre[len(nombre)-120:]
	}
	return nombre
}

// mimeSeguro usa el tipo que detecta el contenido y cae al que declaro el
// cliente. html y svg se degradan a texto: abrirlos en una pestaña no debe
// ejecutar nada que venga de un archivo subido.
func mimeSeguro(nombre string, datos []byte, declarado string) string {
	tipo := http.DetectContentType(datos)
	if i := strings.Index(tipo, ";"); i > 0 {
		tipo = strings.TrimSpace(tipo[:i])
	}
	if tipo == "application/octet-stream" || tipo == "" {
		if extension := mime.TypeByExtension(path.Ext(nombre)); extension != "" {
			if i := strings.Index(extension, ";"); i > 0 {
				extension = strings.TrimSpace(extension[:i])
			}
			tipo = extension
		}
	}
	if tipo == "application/octet-stream" && declarado != "" {
		if base, _, err := mime.ParseMediaType(declarado); err == nil {
			tipo = base
		}
	}
	// html y svg se degradan a texto: abrirlos en una pestaña no debe ejecutar
	// nada que venga de un archivo subido
	if tipo == "text/html" || tipo == "image/svg+xml" || tipo == "application/xhtml+xml" {
		return "text/plain; charset=utf-8"
	}
	if tipo == "" {
		return "application/octet-stream"
	}
	return tipo
}
