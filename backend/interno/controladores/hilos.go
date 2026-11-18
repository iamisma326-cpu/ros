// controlador de las conversaciones web: el indice de chats de la izquierda.
//
// antes la interfaz tenia una sola conversacion (el hilo web del dueno) y el
// boton de "nueva conversacion" la archivaba. ahora son varias, cada una con
// su uuid, su nombre y su cursor de lectura. los hilos de whatsapp no salen
// aqui: se ven en Canales, que es su sitio.
package controladores

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
)

// hiloUI es una conversacion como la pinta la lista.
type hiloUI struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Preview es el ultimo mensaje del hilo, recortado. la lista lo pinta en
	// gris debajo del nombre
	Preview string `json:"preview"`
	// PreviewRole dice quien escribio ese ultimo mensaje, para que la lista
	// pueda poner "Tu:" delante cuando lo escribio el dueno
	PreviewRole string `json:"previewRole"`
	UpdatedAt   string `json:"updatedAt"`
	CreatedAt   string `json:"createdAt"`
	Unread      int    `json:"unread"`
	Messages    int    `json:"messages"`
	// Waiting dice si Rous pregunto algo y sigue esperando. la lista lo pinta
	// con el punto verde: esa conversacion pide al dueno
	Waiting bool `json:"waiting"`
}

// Hilos sirve GET /api/threads: el indice de conversaciones.
func (c *ControladorInterfaz) Hilos(w http.ResponseWriter, r *http.Request) {
	owner := c.dueno()
	limite := 60
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limite = n
	}
	// asegurar el hilo: la primera vez que se abre la app la lista no puede
	// venir vacia y dejar el chat sin conversacion donde escribir
	activo, err := c.Repo.AsegurarHiloWeb(r.Context(), owner)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude abrir la conversacion: "+err.Error())
		return
	}
	filas, err := c.Repo.HilosWeb(r.Context(), owner, limite)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las conversaciones: "+err.Error())
		return
	}

	lista := make([]hiloUI, 0, len(filas))
	for _, h := range filas {
		lista = append(lista, hiloUI{
			ID:          h.UUID.String(),
			Title:       tituloVisible(h.Titulo),
			Preview:     recorte(h.UltimoTexto, 120),
			PreviewRole: h.UltimoPapel,
			UpdatedAt:   h.Actualizado.UTC().Format(time.RFC3339Nano),
			CreatedAt:   h.Creado.UTC().Format(time.RFC3339Nano),
			Unread:      h.SinLeer,
			Messages:    h.Mensajes,
			Waiting:     h.Esperando,
		})
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"threads":   lista,
		"activeId":  activo.UUID.String(),
		"canCreate": true,
	})
}

// NuevoHilo sirve POST /api/threads: abre una conversacion en blanco.
func (c *ControladorInterfaz) NuevoHilo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	// el cuerpo es opcional: el boton "+" manda {} y el titulo lo pone el
	// primer mensaje
	_ = json.NewDecoder(r.Body).Decode(&in)

	hilo, err := c.Repo.CrearHiloWeb(r.Context(), c.dueno(), in.Title)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude crear la conversacion: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"id":        hilo.UUID.String(),
		"title":     tituloVisible(hilo.Titulo),
		"createdAt": hilo.Creado.UTC().Format(time.RFC3339Nano),
	})
}

// RenombrarHilo sirve PATCH /api/threads/{id}.
func (c *ControladorInterfaz) RenombrarHilo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	if strings.TrimSpace(in.Title) == "" {
		escribirError(w, http.StatusBadRequest, "el titulo esta vacio")
		return
	}
	ok, err := c.Repo.RenombrarHilo(r.Context(), c.dueno(), chi.URLParam(r, "id"), in.Title)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude renombrar: "+err.Error())
		return
	}
	if !ok {
		escribirError(w, http.StatusNotFound, "esa conversacion no existe")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// BorrarHilo sirve DELETE /api/threads/{id}.
func (c *ControladorInterfaz) BorrarHilo(w http.ResponseWriter, r *http.Request) {
	ok, err := c.Repo.BorrarHilo(r.Context(), c.dueno(), chi.URLParam(r, "id"))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude borrar: "+err.Error())
		return
	}
	if !ok {
		escribirError(w, http.StatusNotFound, "esa conversacion no existe")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// LeerHilo sirve POST /api/threads/{id}/read: pone el cursor de lectura.
func (c *ControladorInterfaz) LeerHilo(w http.ResponseWriter, r *http.Request) {
	ok, err := c.Repo.MarcarHiloLeido(r.Context(), c.dueno(), chi.URLParam(r, "id"))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude marcar como leido: "+err.Error())
		return
	}
	if !ok {
		escribirError(w, http.StatusNotFound, "esa conversacion no existe")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// hiloObjetivo resuelve de que conversacion habla una peticion.
//
// el id llega por la query (?thread=<uuid>) porque es lo que la interfaz puede
// cambiar sin tocar el cuerpo de cada POST. sin id, la conversacion es la mas
// reciente: asi un cliente viejo, o una peticion a mano, siguen funcionando.
func (c *ControladorInterfaz) hiloObjetivo(ctx context.Context, r *http.Request) (modelos.Hilo, error) {
	// la interfaz manda "threadId" en el historial y "thread" en el estado;
	// se aceptan los dos para no tener dos formas de decir lo mismo
	id := strings.TrimSpace(r.URL.Query().Get("thread"))
	if id == "" {
		id = strings.TrimSpace(r.URL.Query().Get("threadId"))
	}
	if id == "" {
		return c.Repo.AsegurarHiloWeb(ctx, c.dueno())
	}
	hilo, ok, err := c.Repo.HiloWebPorUUID(ctx, c.dueno(), id)
	if err != nil {
		return modelos.Hilo{}, err
	}
	if !ok {
		// un id que ya no existe (conversacion borrada en otra pestaña) no
		// puede dejar la pantalla en blanco: se sigue con la mas reciente
		return c.Repo.AsegurarHiloWeb(ctx, c.dueno())
	}
	return hilo, nil
}

// hiloPedido es lo mismo que hiloObjetivo pero para el cuerpo del POST: la
// interfaz manda el hilo junto al mensaje, no en la url.
func (c *ControladorInterfaz) hiloPedido(ctx context.Context, id string) (modelos.Hilo, error) {
	if strings.TrimSpace(id) == "" {
		return c.Repo.AsegurarHiloWeb(ctx, c.dueno())
	}
	hilo, ok, err := c.Repo.HiloWebPorUUID(ctx, c.dueno(), id)
	if err != nil {
		return modelos.Hilo{}, err
	}
	if !ok {
		return c.Repo.CrearHiloWeb(ctx, c.dueno(), "")
	}
	return hilo, nil
}

// tituloVisible es el nombre que la lista puede enseñar. una conversacion sin
// primer mensaje todavia no tiene nombre: se le pone uno honesto en vez de
// dejar la fila vacia.
func tituloVisible(titulo string) string {
	titulo = strings.Join(strings.Fields(titulo), " ")
	if titulo == "" {
		return "Conversación nueva"
	}
	return titulo
}

// recorte deja el texto en una linea y sin pasarse: la lista no pinta parrafos
func recorte(texto string, maximo int) string {
	linea := strings.Join(strings.Fields(texto), " ")
	if len(linea) <= maximo {
		return linea
	}
	corte := maximo
	if i := strings.LastIndex(linea[:corte], " "); i > corte-20 {
		corte = i
	}
	return strings.TrimSpace(linea[:corte]) + "…"
}
