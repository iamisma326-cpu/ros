package controladores

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type ControladorLateral struct {
	Repo    *repositorios.RepoAgente
	OwnerID string
	// Ventas sirve para poner el nombre del negocio al lado de sus tareas.
	Ventas *repositorios.RepoVentas
}

func (c *ControladorLateral) Rutas(r chi.Router) {
	r.Get("/api/tasks", c.Tareas)
	r.Get("/api/tasks/{id}", c.TareaDetalle)
	r.Get("/api/tasks/{id}/commands", c.TareaComandos)
	r.Post("/api/tasks/{id}/stop", c.DetenerTarea)

	for _, ruta := range c.rutasDeAgenda() {
		r.Method(ruta.metodo, ruta.patron, ruta.maneja)
	}
	r.Get("/api/schedules", c.Programaciones)
	r.Post("/api/schedules/{id}/preview", c.VistaPreviaProgramacion)
	r.Get("/api/schedule-runs", c.Ejecuciones)

	r.Get("/api/memory", c.Memoria)
	r.Patch("/api/memory", c.PreferenciasMemoria)
	r.Post("/api/memory/notes", c.CrearNota)
	r.Patch("/api/memory/notes/{area}/{slug}", c.EditarNota)
	r.Delete("/api/memory/notes/{area}/{slug}", c.BorrarNota)
	r.Post("/api/memory/notes/{area}/{slug}/archive", c.ArchivarNota)
	r.Post("/api/memory/archive/restore", c.RestaurarNota)
	r.Post("/api/memory/archive/forget", c.OlvidarNota)
	r.Get("/api/memory/export", c.ExportarMemoria)
	r.Post("/api/memory/import", c.ImportarMemoria)
}

func (c *ControladorLateral) dueno() string {
	if c.OwnerID != "" {
		return c.OwnerID
	}
	return "dueno"
}

type tareaUI struct {
	ID string `json:"id"`
	// Negocio y Vence sirven para filtrar la agenda: sin ellos no se puede
	// agrupar por cliente ni decir «lo que vence hoy».
	NegocioID   *int64   `json:"negocioId,omitempty"`
	Negocio     string   `json:"negocio,omitempty"`
	Vence       *string  `json:"vence,omitempty"`
	Title       string   `json:"title"`
	DoneWhen    string   `json:"doneWhen"`
	Now         string   `json:"now"`
	Result      string   `json:"result"`
	Status      string   `json:"status"`
	Question    *string  `json:"question"`
	WaitingFor  []any    `json:"waitingFor"`
	NextCheck   *string  `json:"nextCheck"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
	ClosedAt    *string  `json:"closedAt"`
	Steps       []string `json:"steps,omitempty"`
	StepIndex   int      `json:"stepIndex,omitempty"`
	MessageID   *string  `json:"messageId,omitempty"`
	BrowserHand bool     `json:"browserHandoff,omitempty"`
}

func estadoTareaUI(estado string) string {
	switch estado {
	case modelos.TareaHecha:
		return "done"
	case modelos.TareaCancelada:
		return "cancelled"
	case modelos.TareaEnCurso:
		return "working"
	case modelos.TareaPendiente:
		return "queued"
	}
	return "queued"
}

func (c *ControladorLateral) Tareas(w http.ResponseWriter, r *http.Request) {
	// Los filtros de la agenda: estado, negocio (puede ser varios) y
	// vencimiento. Lo que no viene, no filtra.
	filtro := repositorios.FiltroTareas{
		Estado:       strings.TrimSpace(r.URL.Query().Get("estado")),
		SoloAbiertas: r.URL.Query().Get("abiertas") != "false",
		Vencimiento:  strings.TrimSpace(r.URL.Query().Get("vencimiento")),
		Limite:       200,
	}
	for _, bruto := range strings.Split(r.URL.Query().Get("negocio"), ",") {
		bruto = strings.TrimSpace(bruto)
		if bruto == "" {
			continue
		}
		id, err := strconv.ParseInt(bruto, 10, 64)
		if err != nil {
			escribirError(w, http.StatusBadRequest, "negocio no valido: "+bruto)
			return
		}
		filtro.Negocios = append(filtro.Negocios, id)
	}

	filas, err := c.Repo.ListarTareasFiltradas(r.Context(), c.dueno(), filtro)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las tareas: "+err.Error())
		return
	}

	salida := make([]tareaUI, 0, len(filas))
	for _, t := range filas {
		vista := tareaAUITarea(t)
		if t.NegocioID != nil {
			vista.NegocioID = t.NegocioID
			if titulo, err := c.tituloNegocio(r, *t.NegocioID); err == nil {
				vista.Negocio = titulo
			}
		}
		if t.Vence != nil {
			vence := t.Vence.UTC().Format(time.RFC3339Nano)
			vista.Vence = &vence
		}
		salida = append(salida, vista)
	}
	escribirJSON(w, http.StatusOK, salida)
}

// tituloNegocio busca el nombre de un negocio del crm. Si no se encuentra, se
// devuelve vacío sin fallar: la tarea se sigue mostrando, solo que sin el
// nombre al lado.
func (c *ControladorLateral) tituloNegocio(r *http.Request, id int64) (string, error) {
	if c.Ventas == nil {
		return "", nil
	}
	negocio, err := c.Ventas.NegocioPorID(r.Context(), c.dueno(), id)
	if err != nil {
		return "", err
	}
	return negocio.Titulo, nil
}

func tareaAUITarea(t modelos.Tarea) tareaUI {
	return tareaUI{
		ID:         fmt.Sprintf("%d", t.ID),
		Title:      t.Titulo,
		DoneWhen:   t.Detalle,
		Now:        "",
		Result:     "",
		Status:     estadoTareaUI(t.Estado),
		Question:   nil,
		WaitingFor: []any{},
		NextCheck:  nil,
		CreatedAt:  t.Creada.UTC().Format(time.RFC3339Nano),
		UpdatedAt:  t.Actualizada.UTC().Format(time.RFC3339Nano),
		ClosedAt:   fechaUI(t.Cerrada),
	}
}

func (c *ControladorLateral) TareaDetalle(w http.ResponseWriter, r *http.Request) {
	id, ok := idDeRuta(w, r)
	if !ok {
		return
	}
	t, err := c.Repo.TareaPorID(r.Context(), c.dueno(), id)
	if err != nil {
		escribirError(w, http.StatusNotFound, "esa tarea no existe")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"task":   tareaAUITarea(t),
		"events": []any{},
	})
}

func (c *ControladorLateral) TareaComandos(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"commands": []any{}})
}

func (c *ControladorLateral) DetenerTarea(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"stopped": false})
}

type programacionUI struct {
	ID                  string  `json:"id"`
	Title               string  `json:"title"`
	Prompt              string  `json:"prompt"`
	Kind                string  `json:"kind"`
	Cron                *string `json:"cron"`
	RunAt               *string `json:"runAt"`
	TimeZone            string  `json:"timeZone"`
	Enabled             bool    `json:"enabled"`
	Revision            int64   `json:"revision"`
	NextRun             *string `json:"nextRun"`
	LastRun             any     `json:"lastRun"`
	ActiveRun           any     `json:"activeRun"`
	BaselineObservation any     `json:"baselineObservation"`
	Watch               any     `json:"watch"`
	MonthlyUsd          any     `json:"monthlyUsd"`
	// ChatJID distingue un mensaje de WhatsApp programado de una tarea del
	// agente. La interfaz lo usa para mostrar el destino y para no ofrecer
	// "ejecutar ahora", que no tendria sentido sin despertar al modelo.
	ChatJID *string `json:"chatJid"`
}

func (c *ControladorLateral) Programaciones(w http.ResponseWriter, r *http.Request) {
	filas, err := c.Repo.TodasLasProgramaciones(r.Context(), c.dueno(), "")
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las programaciones: "+err.Error())
		return
	}

	salida := make([]programacionUI, 0, len(filas))
	for _, p := range filas {
		var activo *programacionActivaUI
		if vivo, ok := activoDe(c, r, p.ID).(programacionActivaUI); ok {
			activo = &vivo
		}
		salida = append(salida, programacionAUI(p, activo))
	}
	escribirJSON(w, http.StatusOK, salida)
}

type ejecucionUI struct {
	ID         string  `json:"id"`
	ScheduleID string  `json:"scheduleId"`
	Title      string  `json:"title"`
	TurnID     *string `json:"turnId"`
	Status     string  `json:"status"`
	StartedAt  string  `json:"startedAt"`
	FinishedAt *string `json:"finishedAt"`
	Summary    *string `json:"summary"`
}

func (c *ControladorLateral) Ejecuciones(w http.ResponseWriter, r *http.Request) {
	idTexto := strings.TrimSpace(r.URL.Query().Get("scheduleId"))
	if idTexto == "" {
		escribirJSON(w, http.StatusOK, []any{})
		return
	}
	id, err := idDeTexto(idTexto)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "scheduleId invalido")
		return
	}

	ejecuciones, err := c.Repo.EjecucionesDe(r.Context(), id, 50)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las ejecuciones: "+err.Error())
		return
	}

	nombre := ""
	if p, errP := c.Repo.ProgramacionPorID(r.Context(), id); errP == nil {
		nombre = p.Nombre
	}

	salida := make([]ejecucionUI, 0, len(ejecuciones))
	for _, e := range ejecuciones {
		var turno *string
		if e.TurnoID != nil && *e.TurnoID > 0 {
			s := fmt.Sprintf("%d", *e.TurnoID)
			turno = &s
		}
		var resumen *string
		if e.Motivo != "" {
			resumen = &e.Motivo
		}
		estado := estadoEjecucionUI(e.Resultado)
		if vivo, vale := estadoTurnoUI(e.EstadoTurno); vale {
			estado = vivo
		}
		salida = append(salida, ejecucionUI{
			ID:         fmt.Sprintf("%d", e.ID),
			ScheduleID: fmt.Sprintf("%d", e.ProgramacionID),
			Title:      nombre,
			TurnID:     turno,
			Status:     estado,
			StartedAt:  e.Toca.UTC().Format(time.RFC3339Nano),
			FinishedAt: nil,
			Summary:    resumen,
		})
	}
	escribirJSON(w, http.StatusOK, salida)
}

func estadoEjecucionUI(resultado string) string {
	switch resultado {
	case "hecha", "ejecutada", "enviada":
		return "succeeded"
	case "fallida":
		return "failed"
	}
	return "queued"
}

type notaUI struct {
	Path       string  `json:"path"`
	Area       string  `json:"area"`
	Title      string  `json:"title"`
	Content    string  `json:"content"`
	UpdatedAt  string  `json:"updatedAt"`
	ArchivedAt *string `json:"archivedAt,omitempty"`
}

func (c *ControladorLateral) Memoria(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	areas := modelos.AreasMemoria
	notas := make([]notaUI, 0, 32)
	conteo := map[string]int{}

	for _, area := range areas {
		filas, err := c.Repo.MemoriaDeArea(ctx, c.dueno(), area)
		if err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude leer la memoria: "+err.Error())
			return
		}
		conteo[area] = 0
		for _, m := range filas {
			conteo[area]++
			notas = append(notas, notaUI{
				Path:       m.Area + "/" + m.Slug,
				Area:       m.Area,
				Title:      m.Slug,
				Content:    m.Texto,
				UpdatedAt:  m.Actualizada.UTC().Format(time.RFC3339Nano),
				ArchivedAt: fechaUI(m.ArchivadaEn),
			})
		}
	}

	escribirJSON(w, http.StatusOK, map[string]any{
		"notes":  notas,
		"areas":  areas,
		"counts": conteo,
		"skills": []any{},
		"settings": map[string]any{
			"paused": false,
		},
	})
}

func (c *ControladorLateral) PreferenciasMemoria(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *ControladorLateral) CrearNota(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Area    string `json:"area"`
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	if strings.TrimSpace(in.Title) == "" {
		escribirError(w, http.StatusBadRequest, "la nota necesita un titulo")
		return
	}

	area := in.Area
	if area == "" {
		area = modelos.AreasMemoria[0]
	}
	slug := slugDeTitulo(in.Title)

	if _, err := c.Repo.GuardarMemoria(r.Context(), modelos.Memoria{
		OwnerID: c.dueno(),
		Area:    area,
		Slug:    slug,
		Texto:   in.Content,
		Estado:  modelos.MemoriaDicha,
	}); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar la nota: "+err.Error())
		return
	}

	escribirJSON(w, http.StatusOK, notaUI{
		Path:      area + "/" + slug,
		Area:      area,
		Title:     slug,
		Content:   in.Content,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func (c *ControladorLateral) EditarNota(w http.ResponseWriter, r *http.Request) {
	area, slug, ok := c.areaYSlug(w, r)
	if !ok {
		return
	}

	var in struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}

	if in.Title != "" && slugDeTitulo(in.Title) != slug {
		nuevoSlug := slugDeTitulo(in.Title)
		if _, err := c.Repo.GuardarMemoria(r.Context(), modelos.Memoria{
			OwnerID: c.dueno(),
			Area:    area,
			Slug:    nuevoSlug,
			Texto:   in.Content,
			Estado:  modelos.MemoriaDicha,
		}); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude guardar la nota: "+err.Error())
			return
		}
		_ = c.Repo.ArchivarMemoria(r.Context(), c.dueno(), area, slug, "renombrada", "dueno")
		escribirJSON(w, http.StatusOK, map[string]any{"path": area + "/" + nuevoSlug})
		return
	}

	if _, err := c.Repo.GuardarMemoria(r.Context(), modelos.Memoria{
		OwnerID: c.dueno(),
		Area:    area,
		Slug:    slug,
		Texto:   in.Content,
		Estado:  modelos.MemoriaDicha,
	}); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar la nota: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"path": area + "/" + slug})
}

func (c *ControladorLateral) BorrarNota(w http.ResponseWriter, r *http.Request) {
	area, slug, ok := c.areaYSlug(w, r)
	if !ok {
		return
	}
	if err := c.Repo.ArchivarMemoria(r.Context(), c.dueno(), area, slug, "borrada desde la interfaz", "dueno"); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude borrar la nota: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *ControladorLateral) ArchivarNota(w http.ResponseWriter, r *http.Request) {
	c.BorrarNota(w, r)
}

func (c *ControladorLateral) RestaurarNota(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Paths []string `json:"paths"`
		Path  string   `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	rutas := in.Paths
	if in.Path != "" {
		rutas = append(rutas, in.Path)
	}
	for _, ruta := range rutas {
		area, slug, ok := partirRuta(ruta)
		if !ok {
			continue
		}
		if err := c.Repo.RestaurarMemoria(r.Context(), c.dueno(), area, slug); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude restaurar: "+err.Error())
			return
		}
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *ControladorLateral) OlvidarNota(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Paths []string `json:"paths"`
		Path  string   `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	rutas := in.Paths
	if in.Path != "" {
		rutas = append(rutas, in.Path)
	}
	for _, ruta := range rutas {
		area, slug, ok := partirRuta(ruta)
		if !ok {
			continue
		}
		if err := c.Repo.OlvidarMemoria(r.Context(), c.dueno(), area, slug); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude olvidar: "+err.Error())
			return
		}
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *ControladorLateral) ExportarMemoria(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var b strings.Builder
	b.WriteString("# Memoria de Rous ✨\n")

	for _, area := range modelos.AreasMemoria {
		filas, err := c.Repo.MemoriaDeArea(ctx, c.dueno(), area)
		if err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude exportar: "+err.Error())
			return
		}
		if len(filas) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s\n", area)
		for _, m := range filas {
			fmt.Fprintf(&b, "\n### %s\n\n%s\n", m.Slug, m.Texto)
		}
	}

	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rous-memory.md"`)
	_, _ = w.Write([]byte(b.String()))
}

func (c *ControladorLateral) ImportarMemoria(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Notes []struct {
			Area    string `json:"area"`
			Title   string `json:"title"`
			Content string `json:"content"`
		} `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}

	guardadas := 0
	for _, n := range in.Notes {
		if strings.TrimSpace(n.Title) == "" {
			continue
		}
		area := n.Area
		if area == "" {
			area = modelos.AreasMemoria[0]
		}
		if _, err := c.Repo.GuardarMemoria(r.Context(), modelos.Memoria{
			OwnerID: c.dueno(),
			Area:    area,
			Slug:    slugDeTitulo(n.Title),
			Texto:   n.Content,
			Estado:  modelos.MemoriaDicha,
		}); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude importar: "+err.Error())
			return
		}
		guardadas++
	}
	escribirJSON(w, http.StatusOK, map[string]any{"imported": guardadas})
}

func (c *ControladorLateral) areaYSlug(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	area := chi.URLParam(r, "area")
	slug := chi.URLParam(r, "slug")
	if area == "" || slug == "" {
		escribirError(w, http.StatusBadRequest, "la ruta de la nota va como area/titulo")
		return "", "", false
	}
	return area, slug, true
}

func partirRuta(ruta string) (string, string, bool) {
	partes := strings.SplitN(strings.Trim(ruta, "/"), "/", 2)
	if len(partes) != 2 || partes[0] == "" || partes[1] == "" {
		return "", "", false
	}
	return partes[0], partes[1], true
}

func slugDeTitulo(titulo string) string {
	sustituciones := map[rune]rune{
		'á': 'a', 'é': 'e', 'í': 'i', 'ó': 'o', 'ú': 'u', 'ü': 'u', 'ñ': 'n',
		'Á': 'a', 'É': 'e', 'Í': 'i', 'Ó': 'o', 'Ú': 'u', 'Ü': 'u', 'Ñ': 'n',
	}

	var b strings.Builder
	guion := false
	for _, r := range strings.ToLower(strings.TrimSpace(titulo)) {
		if s, hay := sustituciones[r]; hay {
			r = s
		}
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			guion = false
		default:
			if !guion && b.Len() > 0 {
				b.WriteByte('-')
				guion = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func idDeRuta(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := idDeTexto(chi.URLParam(r, "id"))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "id invalido")
		return 0, false
	}
	return id, true
}

func idDeTexto(s string) (int64, error) {
	var id int64
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &id); err != nil || id <= 0 {
		return 0, fmt.Errorf("id invalido")
	}
	return id, nil
}

var _ = context.Background

func (c *ControladorLateral) VistaPreviaProgramacion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Cron     string `json:"cron"`
		RunAt    string `json:"runAt"`
		TimeZone string `json:"timeZone"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	zona := strings.TrimSpace(in.TimeZone)
	if zona == "" {
		zona = "UTC"
	}
	if err := servicios.ValidarZona(zona); err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	ahora := time.Now().UTC()

	if strings.TrimSpace(in.RunAt) != "" {
		momento, err := time.Parse(time.RFC3339, in.RunAt)
		if err != nil {
			escribirError(w, http.StatusBadRequest, "la fecha no es válida")
			return
		}
		if !momento.After(ahora) {
			escribirJSON(w, http.StatusOK, map[string]any{"nextRun": nil})
			return
		}
		escribirJSON(w, http.StatusOK, map[string]any{"nextRun": momento.UTC().Format(time.RFC3339)})
		return
	}

	expresion := strings.TrimSpace(in.Cron)
	if expresion == "" {
		escribirJSON(w, http.StatusOK, map[string]any{"nextRun": nil})
		return
	}
	if err := servicios.ValidarCron(expresion); err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	proxima, err := servicios.ProximaToca(expresion, zona, ahora)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"nextRun": proxima.UTC().Format(time.RFC3339)})
}

type rutaAgenda struct {
	metodo string
	patron string
	maneja http.HandlerFunc
}

func (c *ControladorLateral) rutasDeAgenda() []rutaAgenda {
	return []rutaAgenda{
		{http.MethodPost, "/api/schedules", c.CrearProgramacion},
		{http.MethodPatch, "/api/schedules/{id}", c.EditarProgramacion},
		{http.MethodDelete, "/api/schedules/{id}", c.BorrarProgramacion},
		{http.MethodPost, "/api/schedules/{id}/run", c.EjecutarProgramacion},
	}
}

type entradaProgramacion struct {
	Title            *string `json:"title"`
	Prompt           *string `json:"prompt"`
	Kind             *string `json:"kind"`
	Cron             *string `json:"cron"`
	RunAt            *string `json:"runAt"`
	TimeZone         *string `json:"timeZone"`
	Enabled          *bool   `json:"enabled"`
	ExpectedRevision *int64  `json:"expectedRevision"`
	ChatJID          *string `json:"chatJid"`
}

func resolverTiempos(kind, cron, runAt, zona string, ahora time.Time) (tipo, cronLimpio string,
	fecha *time.Time, proxima time.Time, mensaje string) {

	tipo = modelos.TipoRepetida
	if kind == "once" {
		tipo = modelos.TipoUnaVez
	}

	if err := servicios.ValidarZona(zona); err != nil {
		return "", "", nil, time.Time{}, err.Error()
	}

	if tipo == modelos.TipoUnaVez {
		if strings.TrimSpace(runAt) == "" {
			return "", "", nil, time.Time{}, "una programación de una sola vez necesita una fecha y una hora"
		}
		momento, err := time.Parse(time.RFC3339, strings.TrimSpace(runAt))
		if err != nil {
			return "", "", nil, time.Time{}, "la fecha no es válida"
		}
		if !momento.After(ahora) {
			return "", "", nil, time.Time{}, "elige una fecha futura"
		}
		return tipo, "", &momento, momento, ""
	}

	cronLimpio = strings.TrimSpace(cron)
	if cronLimpio == "" {
		return "", "", nil, time.Time{}, "una programación repetida necesita una expresión de horario"
	}
	if len(strings.Fields(cronLimpio)) != 5 {
		return "", "", nil, time.Time{}, "el horario debe tener cinco campos (minuto hora día mes día-de-semana)"
	}
	if err := servicios.ValidarCron(cronLimpio); err != nil {
		return "", "", nil, time.Time{}, err.Error()
	}
	calculada, err := servicios.ProximaToca(cronLimpio, zona, ahora)
	if err != nil {
		return "", "", nil, time.Time{}, "revisa el horario y la zona horaria"
	}
	return tipo, cronLimpio, nil, calculada, ""
}

func textoDe(valor *string) string {
	if valor == nil {
		return ""
	}
	return strings.TrimSpace(*valor)
}

func programacionAUI(p modelos.Programacion, activo *programacionActivaUI) programacionUI {
	tipo := "recurring"
	var cron *string
	if p.Cron == "" {
		tipo = "once"
	} else {
		valor := p.Cron
		cron = &valor
	}
	salida := programacionUI{
		ID:        fmt.Sprintf("%d", p.ID),
		Title:     p.Nombre,
		Prompt:    p.Instruccion,
		Kind:      tipo,
		Cron:      cron,
		RunAt:     fechaUI(p.RunAt),
		TimeZone:  p.Zona,
		Enabled:   p.Estado == modelos.ProgramacionActiva,
		Revision:  p.Revision,
		NextRun:   fechaUI(&p.Proxima),
		LastRun:   nil,
		ActiveRun: nil,
	}
	if p.ChatJID != "" {
		destino := p.ChatJID
		salida.ChatJID = &destino
	}
	if activo != nil {
		salida.ActiveRun = activo
	}
	return salida
}

type programacionActivaUI struct {
	TurnID string `json:"turnId"`
	Status string `json:"status"`
}

func estadoDelTurno(estado string) (string, bool) {
	switch estado {
	case "queued", "running", "esperando":
		return estadoTurnoUI(estado)
	}
	return "", false
}

func estadoTurnoUI(estado string) (string, bool) {
	switch estado {
	case "queued":
		return "queued", true
	case "running":
		return "running", true
	case "esperando":
		return "waiting", true
	case "done":
		return "succeeded", true
	case "failed":
		return "failed", true
	case "cancelled":
		return "cancelled", true
	}
	return "", false
}

func (c *ControladorLateral) CrearProgramacion(w http.ResponseWriter, r *http.Request) {
	var in entradaProgramacion
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer el formulario")
		return
	}

	nombre := textoDe(in.Title)
	if nombre == "" {
		escribirError(w, http.StatusBadRequest, "ponle un nombre a la programación")
		return
	}
	instruccion := textoDe(in.Prompt)
	if instruccion == "" {
		escribirError(w, http.StatusBadRequest, "escribe qué debe hacer la programación")
		return
	}
	if utf8.RuneCountInString(instruccion) > 4000 {
		escribirError(w, http.StatusBadRequest, "el mensaje pasa de 4000 caracteres")
		return
	}

	chatJID := textoDe(in.ChatJID)
	if chatJID != "" && !servicios.EsChatDePersona(chatJID) {
		escribirError(w, http.StatusBadRequest, "el mensaje programado solo se puede enviar a una persona")
		return
	}

	zona := textoDe(in.TimeZone)
	if zona == "" {
		escribirError(w, http.StatusBadRequest, "falta la zona horaria")
		return
	}
	kind := textoDe(in.Kind)
	if kind == "" {
		kind = "recurring"
	}

	tipo, cron, fecha, proxima, problema := resolverTiempos(kind, textoDe(in.Cron), textoDe(in.RunAt), zona, time.Now().UTC())
	if problema != "" {
		escribirError(w, http.StatusBadRequest, problema)
		return
	}

	var hilo modelos.Hilo
	var err error
	if chatJID != "" {
		hilo, err = c.Repo.HiloDeChat(r.Context(), c.dueno(), chatJID)
		if err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude abrir la conversación: "+err.Error())
			return
		}
	} else {
		hilo, err = c.Repo.AsegurarHiloWeb(r.Context(), c.dueno())
		if err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude abrir el chat: "+err.Error())
			return
		}
	}

	id, err := c.Repo.CrearProgramacion(r.Context(), modelos.Programacion{
		OwnerID:     c.dueno(),
		HiloID:      hilo.ID,
		ChatJID:     chatJID,
		Nombre:      nombre,
		Instruccion: instruccion,
		Cron:        cron,
		Zona:        zona,
		RunAt:       fecha,
		Tipo:        tipo,
		Estado:      modelos.ProgramacionActiva,
		Proxima:     proxima,
	})
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar la programación: "+err.Error())
		return
	}

	guardada, err := c.Repo.ProgramacionPorID(r.Context(), id)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "se guardó pero no pude releerla: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusCreated, programacionAUI(guardada, nil))
}

func (c *ControladorLateral) EditarProgramacion(w http.ResponseWriter, r *http.Request) {
	id, err := idDeTexto(chi.URLParam(r, "id"))
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	var in entradaProgramacion
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer el formulario")
		return
	}
	if in.ExpectedRevision == nil {
		escribirError(w, http.StatusBadRequest, "falta la revisión que estás editando")
		return
	}

	actual, err := c.Repo.ProgramacionPorID(r.Context(), id)
	if errors.Is(err, repositorios.ErrProgramacionNoExiste) {
		escribirError(w, http.StatusNotFound, "esa programación ya no existe")
		return
	}
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la programación: "+err.Error())
		return
	}

	edicion := repositorios.EdicionProgramacion{Revision: *in.ExpectedRevision}
	if in.Title != nil {
		nombre := textoDe(in.Title)
		if nombre == "" {
			escribirError(w, http.StatusBadRequest, "el nombre no puede quedar vacío")
			return
		}
		edicion.Nombre = &nombre
	}
	if in.Prompt != nil {
		instruccion := textoDe(in.Prompt)
		if instruccion == "" {
			escribirError(w, http.StatusBadRequest, "la instrucción no puede quedar vacía")
			return
		}
		edicion.Instruccion = &instruccion
	}
	if in.TimeZone != nil {
		zona := textoDe(in.TimeZone)
		if err := servicios.ValidarZona(zona); err != nil {
			escribirError(w, http.StatusBadRequest, err.Error())
			return
		}
		edicion.Zona = &zona
	}

	recalcular := in.Cron != nil || in.RunAt != nil || in.Kind != nil || in.TimeZone != nil
	if recalcular {
		kind := ""
		if in.Kind != nil {
			kind = textoDe(in.Kind)
		} else if actual.Cron == "" {
			kind = "once"
		} else {
			kind = "recurring"
		}
		cron := actual.Cron
		if in.Cron != nil {
			cron = textoDe(in.Cron)
		}
		runAt := ""
		if in.RunAt != nil {
			runAt = textoDe(in.RunAt)
		} else if actual.RunAt != nil {
			runAt = actual.RunAt.UTC().Format(time.RFC3339)
		}
		zona := actual.Zona
		if in.TimeZone != nil {
			zona = textoDe(in.TimeZone)
		}

		tipo, cronLimpio, fecha, proxima, problema := resolverTiempos(kind, cron, runAt, zona, time.Now().UTC())
		if problema != "" {
			escribirError(w, http.StatusBadRequest, problema)
			return
		}
		edicion.Tipo = &tipo
		edicion.Cron = &cronLimpio
		edicion.RunAt = fecha
		edicion.Proxima = &proxima
	}

	if in.Enabled != nil {
		estado := modelos.ProgramacionPausada
		if *in.Enabled {
			estado = modelos.ProgramacionActiva
		}
		edicion.Estado = &estado
		if *in.Enabled && actual.Estado == modelos.ProgramacionTerminada {
			if actual.Tipo == modelos.TipoUnaVez && !actual.Proxima.After(time.Now().UTC()) {
				escribirError(w, http.StatusBadRequest,
					"esa programación ya se ejecutó; crea una nueva con otra fecha")
				return
			}
		}
	}

	if err := c.Repo.EditarProgramacion(r.Context(), id, edicion); err != nil {
		if errors.Is(err, repositorios.ErrRevisionVieja) {
			escribirError(w, http.StatusConflict, "la programación cambió mientras la editabas; vuelve a abrirla")
			return
		}
		escribirError(w, http.StatusInternalServerError, "no pude guardar los cambios: "+err.Error())
		return
	}

	guardada, err := c.Repo.ProgramacionPorID(r.Context(), id)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "se guardó pero no pude releerla: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, programacionAUI(guardada, nil))
}

func (c *ControladorLateral) BorrarProgramacion(w http.ResponseWriter, r *http.Request) {
	id, err := idDeTexto(chi.URLParam(r, "id"))
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := c.Repo.BorrarProgramacion(r.Context(), id); err != nil {
		if errors.Is(err, repositorios.ErrProgramacionNoExiste) {
			escribirError(w, http.StatusNotFound, "esa programación ya no existe")
			return
		}
		escribirError(w, http.StatusInternalServerError, "no pude borrarla: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorLateral) EjecutarProgramacion(w http.ResponseWriter, r *http.Request) {
	id, err := idDeTexto(chi.URLParam(r, "id"))
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	var in struct {
		RequestID        string `json:"requestId"`
		ExpectedRevision *int64 `json:"expectedRevision"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer la petición")
		return
	}
	requestID := strings.TrimSpace(in.RequestID)
	if requestID == "" || len(requestID) > 120 {
		escribirError(w, http.StatusBadRequest, "falta el identificador de la ejecución")
		return
	}

	p, err := c.Repo.ProgramacionPorID(r.Context(), id)
	if errors.Is(err, repositorios.ErrProgramacionNoExiste) {
		escribirError(w, http.StatusNotFound, "esa programación ya no existe")
		return
	}
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la programación: "+err.Error())
		return
	}
	if p.ChatJID != "" {
		escribirError(w, http.StatusBadRequest, "ese mensaje se envía solo a su hora; no se puede ejecutar a mano")
		return
	}

	if previo, existe, err := c.Repo.EjecucionManualPrevia(r.Context(), id, requestID); err == nil && existe {
		escribirJSON(w, http.StatusOK, map[string]any{
			"turnId":    fmt.Sprintf("%d", previo),
			"activeRun": activoDe(c, r, id),
		})
		return
	}

	if in.ExpectedRevision != nil && p.Revision != *in.ExpectedRevision {
		escribirError(w, http.StatusConflict,
			"la programación cambió mientras mirabas; vuelve a abrirla antes de ejecutarla")
		return
	}

	if _, estado, hay, err := c.Repo.TurnoActivoDe(r.Context(), id); err == nil && hay {
		motivo := "esa programación ya tiene una ejecución en marcha"
		if estado == "esperando" {
			motivo = "esa programación está esperando tu respuesta"
		}
		escribirError(w, http.StatusConflict, motivo)
		return
	}

	ahora := time.Now().UTC()
	turnoID, nuevo, err := c.Repo.Encolar(r.Context(), modelos.Turno{
		HiloID:      p.HiloID,
		Origen:      "manual",
		SourceID:    "manual:" + requestID,
		Instruccion: p.Instruccion,
	})
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude encolar la ejecución: "+err.Error())
		return
	}
	if !nuevo {
		previo, existe, err := c.Repo.TurnoPorOrigen(r.Context(), p.HiloID, "manual:"+requestID)
		if err != nil || !existe {
			escribirError(w, http.StatusConflict, "esa ejecución ya estaba en cola")
			return
		}
		escribirJSON(w, http.StatusOK, map[string]any{
			"turnId":    fmt.Sprintf("%d", previo),
			"activeRun": activoDe(c, r, id),
		})
		return
	}

	_, err = c.Repo.RegistrarEjecucionManual(r.Context(), modelos.EjecucionProgramacion{
		ProgramacionID: id,
		TurnoID:        &turnoID,
		Resultado:      modelos.EjecucionProgramada,
		Motivo:         "lanzada a mano",
		Toca:           ahora,
	}, requestID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError,
			"la ejecución se encoló pero no pude registrarla: "+err.Error())
		return
	}

	escribirJSON(w, http.StatusAccepted, map[string]any{
		"turnId":    fmt.Sprintf("%d", turnoID),
		"activeRun": activoDe(c, r, id),
	})
}

func activoDe(c *ControladorLateral, r *http.Request, id int64) any {
	turnoID, estado, hay, err := c.Repo.TurnoActivoDe(r.Context(), id)
	if err != nil || !hay {
		return nil
	}
	nombre, vale := estadoDelTurno(estado)
	if !vale {
		return nil
	}
	return programacionActivaUI{TurnID: fmt.Sprintf("%d", turnoID), Status: nombre}
}
