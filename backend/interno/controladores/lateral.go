// lateral: las pantallas de la barra lateral (memoria, tareas, programaciones).
//
// el react portado de nod pide estas rutas al abrir cada pantalla. sin ellas la
// app carga, el chat funciona, y al pulsar "Memory" o "Tasks" da 404: parece
// una app rota aunque el producto este bien.
//
// aqui se traduce cada tabla de ros al contrato que la interfaz ya espera
// (shared/contracts.ts). no es una api nueva: es el mismo json que nod servia.
package controladores

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type ControladorLateral struct {
	Repo *repositorios.RepoAgente
	// OwnerID es de quien son la memoria, las tareas y las programaciones
	OwnerID string
}

func (c *ControladorLateral) Rutas(r chi.Router) {
	r.Get("/api/tasks", c.Tareas)
	r.Get("/api/tasks/{id}", c.TareaDetalle)
	r.Get("/api/tasks/{id}/commands", c.TareaComandos)
	r.Post("/api/tasks/{id}/stop", c.DetenerTarea)

	r.Get("/api/schedules", c.Programaciones)
	r.Post("/api/schedules/{id}/preview", c.VistaPreviaProgramacion)
	r.Get("/api/schedule-runs", c.Ejecuciones)

	r.Get("/api/memory", c.Memoria)
	r.Patch("/api/memory", c.PreferenciasMemoria)
	r.Post("/api/memory/notes", c.CrearNota)
	// la ruta de una nota es area/slug, dos segmentos: chi no casa una barra
	// dentro de un solo parametro, y pedirla codificada (%2F) no la matchea
	// tampoco. se declaran los dos segmentos por separado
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

// --- tareas ---

// tareaUI es una tarea como la pinta la pantalla de tareas.
type tareaUI struct {
	ID          string   `json:"id"`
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

// estadoTareaUI traduce el estado interno al vocabulario de la interfaz.
//
// la interfaz conoce open | working | done | failed | cancelled. los estados de
// ros (pendiente | haciendo | hecha | abandonada) van en español y sin
// traduccion la pantalla pintaria todas las tareas iguales.
func estadoTareaUI(estado string) string {
	switch estado {
	case modelos.TareaHecha:
		return "done"
	case modelos.TareaCancelada:
		return "cancelled"
	case modelos.TareaEnCurso:
		return "working"
	}
	return "open"
}

func (c *ControladorLateral) Tareas(w http.ResponseWriter, r *http.Request) {
	filas, err := c.Repo.ListarTareas(r.Context(), c.dueno(), "", true, 200)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las tareas: "+err.Error())
		return
	}

	salida := make([]tareaUI, 0, len(filas))
	for _, t := range filas {
		salida = append(salida, tareaAUITarea(t))
	}
	escribirJSON(w, http.StatusOK, salida)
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

// TareaComandos: ros todavia no ejecuta comandos de workspace. se responde
// lista vacia y no 404, para que la pantalla no se rompa al abrir el detalle.
func (c *ControladorLateral) TareaComandos(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"commands": []any{}})
}

// DetenerTarea: no hay nada que detener todavia (las tareas son registros, no
// procesos). se responde ok para que el boton no de error.
func (c *ControladorLateral) DetenerTarea(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"stopped": false})
}

// --- programaciones ---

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
}

func (c *ControladorLateral) Programaciones(w http.ResponseWriter, r *http.Request) {
	filas, err := c.Repo.TodasLasProgramaciones(r.Context(), c.dueno(), "")
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las programaciones: "+err.Error())
		return
	}

	salida := make([]programacionUI, 0, len(filas))
	for _, p := range filas {
		// una programacion de una sola vez se distingue por no tener cron
		tipo := "recurring"
		var cron *string
		if p.Cron == "" {
			tipo = "once"
		} else {
			valor := p.Cron
			cron = &valor
		}
		salida = append(salida, programacionUI{
			ID:        fmt.Sprintf("%d", p.ID),
			Title:     p.Nombre,
			Prompt:    p.Instruccion,
			Kind:      tipo,
			Cron:      cron,
			RunAt:     nil,
			TimeZone:  p.Zona,
			Enabled:   p.Estado == modelos.ProgramacionActiva,
			Revision:  p.Revision,
			NextRun:   fechaUI(&p.Proxima),
			LastRun:   nil,
			ActiveRun: nil,
		})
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
	// la pantalla pide /api/schedule-runs?scheduleId=7&limit=10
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

	// el titulo se resuelve una vez, no por ejecucion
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
		salida = append(salida, ejecucionUI{
			ID:         fmt.Sprintf("%d", e.ID),
			ScheduleID: fmt.Sprintf("%d", e.ProgramacionID),
			Title:      nombre,
			TurnID:     turno,
			Status:     estadoEjecucionUI(e.Resultado),
			StartedAt:  e.Toca.UTC().Format(time.RFC3339Nano),
			FinishedAt: nil,
			Summary:    resumen,
		})
	}
	escribirJSON(w, http.StatusOK, salida)
}

func estadoEjecucionUI(resultado string) string {
	switch resultado {
	case "hecha", "ejecutada":
		return "succeeded"
	case "fallida":
		return "failed"
	}
	return "queued"
}

// --- memoria ---
//
// la pantalla de memoria pide una sola foto con las cinco areas y sus notas.
// no hay una ruta por area: se manda todo junto y la pantalla agrupa.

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

// PreferenciasMemoria acepta los ajustes de la pantalla y los ignora.
// cambiar el cuerpo no es un fallo: la interfaz manda el objeto entero y
// espera 200.
func (c *ControladorLateral) PreferenciasMemoria(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// CrearNota guarda una nota con area y titulo.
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

// EditarNota: la ruta llega como /api/memory/notes/<area>/<slug>, que chi
// entrega en {path}.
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

	// el titulo nuevo es el slug nuevo: se archiva la vieja y se guarda la
	// nueva, porque el slug es la identidad de la nota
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

// RestaurarNota devuelve una nota archivada a su area.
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

// OlvidarNota borra de verdad una nota archivada.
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

// ExportarMemoria devuelve un markdown con toda la memoria viva.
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

// ImportarMemoria acepta la lista de notas que devuelve la exportacion.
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

// --- utilidades ---

// areaYSlug lee /api/memory/notes/<area>/<slug>. van como dos segmentos
// porque chi no casa una barra dentro de un solo parametro.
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

// slugDeTitulo hace un slug estable: minusculas, sin acentos, con guiones.
//
// el slug es la identidad de la nota, asi que dos titulos que difieran solo en
// mayusculas o tildes tienen que dar el mismo, o se duplicarian.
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
			// un solo guion seguido, y nunca al principio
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

// silenciar context si algun dia sobra
var _ = context.Background

// VistaPreviaProgramacion sirve POST /api/schedules/{id}/preview.
//
// la pantalla de programaciones pregunta, antes de guardar, cuándo tocaría la
// próxima vez. el cálculo es el mismo que usa el planificador (ProximaToca), así
// que la vista previa no puede contradecir lo que va a pasar de verdad.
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

	// de una sola vez: la fecha que mandó la pantalla, si todavía no pasó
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
