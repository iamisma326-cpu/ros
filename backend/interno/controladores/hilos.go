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

type hiloUI struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Preview     string `json:"preview"`
	PreviewRole string `json:"previewRole"`
	UpdatedAt   string `json:"updatedAt"`
	CreatedAt   string `json:"createdAt"`
	Unread      int    `json:"unread"`
	Messages    int    `json:"messages"`
	Waiting     bool   `json:"waiting"`
}

func (c *ControladorInterfaz) Hilos(w http.ResponseWriter, r *http.Request) {
	owner := c.dueno()
	limite := 60
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limite = n
	}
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

func (c *ControladorInterfaz) NuevoHilo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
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

func (c *ControladorInterfaz) hiloObjetivo(ctx context.Context, r *http.Request) (modelos.Hilo, error) {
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
		return c.Repo.AsegurarHiloWeb(ctx, c.dueno())
	}
	return hilo, nil
}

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

func tituloVisible(titulo string) string {
	titulo = strings.Join(strings.Fields(titulo), " ")
	if titulo == "" {
		return "Conversación nueva"
	}
	return titulo
}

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
