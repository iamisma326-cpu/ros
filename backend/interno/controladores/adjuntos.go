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

const topeAdjunto = 25 << 20

type ControladorAdjuntos struct {
	Repo    *repositorios.RepoAdjuntos
	OwnerID string
}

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

func artefactoUI(a repositorios.Adjunto) map[string]any {
	return map[string]any{
		"id":       a.UUID,
		"name":     a.Nombre,
		"mimeType": a.MIME,
		"size":     a.Tamano,
		"url":      "/api/artifacts/" + a.UUID,
	}
}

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
	w.Header().Set("Cache-Control", "private, max-age=600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(datos)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(datos)
}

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
	if tipo == "application/ogg" {
		tipo = "audio/ogg"
	}
	if tipo == "text/html" || tipo == "image/svg+xml" || tipo == "application/xhtml+xml" {
		return "text/plain; charset=utf-8"
	}
	if tipo == "" {
		return "application/octet-stream"
	}
	return tipo
}
