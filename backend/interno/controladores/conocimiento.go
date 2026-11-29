package controladores

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// El conocimiento: las fuentes que los agentes pueden citar.

type ControladorConocimiento struct {
	Conocimiento *servicios.ServicioConocimiento
}

func (c *ControladorConocimiento) Rutas(r chi.Router) {
	r.Get("/api/conocimiento/fuentes", c.Listar)
	r.Post("/api/conocimiento/fuentes", c.Crear)
	r.Post("/api/conocimiento/archivo", c.SubirArchivo)
	r.Patch("/api/conocimiento/fuentes/{id}", c.Editar)
	r.Delete("/api/conocimiento/fuentes/{id}", c.Borrar)
	r.Post("/api/conocimiento/fuentes/{id}/indexar", c.Indexar)
	r.Post("/api/conocimiento/probar", c.Probar)
	r.Get("/api/agentes/{id}/versiones/{version}/conocimiento", c.FuentesDeVersion)
	r.Put("/api/agentes/{id}/versiones/{version}/conocimiento", c.Asignar)
}

func (c *ControladorConocimiento) listo(w http.ResponseWriter) bool {
	if c.Conocimiento == nil {
		escribirError(w, http.StatusServiceUnavailable, "el conocimiento no está configurado")
		return false
	}
	return true
}

func idDeFuente(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "fuente invalida")
		return 0, false
	}
	return id, true
}

func (c *ControladorConocimiento) Listar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	fuentes, err := c.Conocimiento.Listar(r.Context())
	if err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(fuentes))
	for _, f := range fuentes {
		salida = append(salida, vistaFuente(f))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"fuentes": salida})
}

func (c *ControladorConocimiento) Crear(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Nombre    string `json:"nombre"`
		Tipo      string `json:"tipo"`
		URL       string `json:"url"`
		Contenido string `json:"contenido"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	fuente, err := c.Conocimiento.Crear(r.Context(), entrada.Nombre, entrada.Tipo, entrada.URL, entrada.Contenido)
	if err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaFuente(fuente))
}

// topePdf = cuánto puede pesar el PDF que sube el dueño. Diez megas cubre de
// sobra los catálogos, facturas y manuales de una pyme.
const topePdf = 10 << 20

// SubirArchivo crea una fuente desde un PDF que sube el dueño desde su
// computadora. Se saca el texto aquí mismo y la fuente queda de tipo texto:
// el indexado y el buscado son los de siempre. Sin capa de texto (un
// escaneo) se rechaza con un aviso claro. Si el indexado falla, la fuente
// queda guardada y el dueño puede reintentar «Preparar» desde la lista.
func (c *ControladorConocimiento) SubirArchivo(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, topePdf+1<<20)
	archivo, cabecera, err := r.FormFile("file")
	if err != nil {
		var demasiado *http.MaxBytesError
		if errors.As(err, &demasiado) {
			escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 10 MB")
			return
		}
		escribirError(w, http.StatusBadRequest, "falta el archivo")
		return
	}
	defer archivo.Close()

	datos, err := io.ReadAll(io.LimitReader(archivo, topePdf+1))
	if err != nil {
		var demasiado *http.MaxBytesError
		if errors.As(err, &demasiado) {
			escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 10 MB")
			return
		}
		escribirError(w, http.StatusBadRequest, "no pude leer el archivo")
		return
	}
	if int64(len(datos)) > topePdf {
		escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 10 MB")
		return
	}
	if !bytes.HasPrefix(datos, servicios.MagiaPdf) {
		escribirError(w, http.StatusUnsupportedMediaType, "solo acepto archivos PDF")
		return
	}
	texto, err := servicios.TextoDePdf(datos)
	if err != nil {
		escribirError(w, http.StatusUnsupportedMediaType, err.Error())
		return
	}

	nombre := strings.TrimSpace(r.FormValue("nombre"))
	if nombre == "" {
		nombre = nombreSeguro(strings.TrimSuffix(cabecera.Filename, ".pdf"))
	}
	fuente, err := c.Conocimiento.Crear(r.Context(), nombre, "texto", "", texto)
	if err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	// Ya que el texto está en la mano, se indexa de una: el dueño no debería
	// tener que apretar «Preparar» en algo que acaba de subir.
	if indexada, err := c.Conocimiento.Indexar(r.Context(), fuente.ID); err == nil {
		fuente = indexada
	}
	escribirJSON(w, http.StatusCreated, vistaFuente(fuente))
}

func (c *ControladorConocimiento) Editar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeFuente(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Nombre    string `json:"nombre"`
		URL       string `json:"url"`
		Contenido string `json:"contenido"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	fuente, err := c.Conocimiento.Repo.ActualizarFuente(r.Context(),
		c.Conocimiento.OwnerID, id, entrada.Nombre, entrada.Contenido, entrada.URL)
	if err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaFuente(fuente))
}

func (c *ControladorConocimiento) Borrar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeFuente(w, r)
	if !ok {
		return
	}
	if err := c.Conocimiento.Borrar(r.Context(), id); err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorConocimiento) Indexar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeFuente(w, r)
	if !ok {
		return
	}
	fuente, err := c.Conocimiento.Indexar(r.Context(), id)
	if err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaFuente(fuente))
}

func (c *ControladorConocimiento) Probar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Consulta  string  `json:"consulta"`
		FuenteIDs []int64 `json:"fuenteIds"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	if entrada.FuenteIDs == nil {
		fuentes, err := c.Conocimiento.Listar(r.Context())
		if err != nil {
			responderErrorConocimiento(w, err)
			return
		}
		for _, f := range fuentes {
			if f.Estado == modelos.FuenteIndexada {
				entrada.FuenteIDs = append(entrada.FuenteIDs, f.ID)
			}
		}
	}
	fragmentos, err := c.Conocimiento.Buscar(r.Context(), entrada.Consulta, entrada.FuenteIDs)
	if err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(fragmentos))
	for _, f := range fragmentos {
		salida = append(salida, map[string]any{
			"id": f.ID, "fuenteId": f.FuenteID, "fuente": f.Fuente,
			"ordinal": f.Ordinal, "texto": f.Texto, "ranking": f.Ranking,
		})
	}
	escribirJSON(w, http.StatusOK, map[string]any{"fragmentos": salida})
}

func (c *ControladorConocimiento) FuentesDeVersion(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	versionID, ok := idDeVersion(w, r)
	if !ok {
		return
	}
	ids, err := c.Conocimiento.FuentesDeVersion(r.Context(), versionID)
	if err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	if ids == nil {
		ids = []int64{}
	}
	escribirJSON(w, http.StatusOK, map[string]any{"fuenteIds": ids})
}

func (c *ControladorConocimiento) Asignar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	versionID, ok := idDeVersion(w, r)
	if !ok {
		return
	}
	var entrada struct {
		FuenteIDs []int64 `json:"fuenteIds"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	if err := c.Conocimiento.Asignar(r.Context(), versionID, entrada.FuenteIDs); err != nil {
		responderErrorConocimiento(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func idDeVersion(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "version"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "version invalida")
		return 0, false
	}
	return id, true
}

func vistaFuente(f modelos.FuenteDeConocimiento) map[string]any {
	return map[string]any{
		"id":         f.ID,
		"nombre":     f.Nombre,
		"tipo":       f.Tipo,
		"url":        f.URL,
		"estado":     f.Estado,
		"motivo":     f.Motivo,
		"documentos": f.Documentos,
		"fragmentos": f.Fragmentos,
		"caracteres": len(f.Contenido),
		"creado":     f.Creado,
	}
}

func responderErrorConocimiento(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrFuenteVacia):
		escribirError(w, http.StatusBadRequest, "la fuente no tiene texto que indexar")
	case errors.Is(err, servicios.ErrFuenteMuyGrande):
		escribirError(w, http.StatusRequestEntityTooLarge, "la fuente pasa de 2 MB")
	case errors.Is(err, repositorios.ErrFuenteNoExiste):
		escribirError(w, http.StatusNotFound, "esa fuente no existe")
	case errors.Is(err, repositorios.ErrNombreDeFuenteRepetido):
		escribirError(w, http.StatusConflict, "ya tienes una fuente con ese nombre: elige otro")
	default:
		escribirError(w, http.StatusInternalServerError, "no pude completar la operación: "+err.Error())
	}
}
