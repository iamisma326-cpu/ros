package controladores

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/herramientas"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// ControladorAgentes expone los agentes de IA: su lista, sus versiones y sus
// ejecuciones.
//
// Un agente se edita por versiones: guardar crea una versión y publicar la
// hace viva. Así nunca hay dos verdades y siempre se puede volver atrás.

// ControladorAgentes sirve la sección de agentes.
type ControladorAgentes struct {
	Agentes *servicios.ServicioAgentes
	// Herramientas son las herramientas que el agente puede usar: el editor
	// las muestra para que se elijan.
	Herramientas func() []herramientas.CatalogoHerramienta
	// Probar es la prueba del panel: una conversación simulada que no manda
	// nada por WhatsApp. nil = no hay panel de prueba.
	Probar func(ctx context.Context, agenteID int64, versionID int64, prompt string, mensaje string) (servicios.PruebaAgente, error)
	// Conocimiento es de dónde salen las fuentes asignadas a cada versión.
	Conocimiento *servicios.ServicioConocimiento
}

func (c *ControladorAgentes) Rutas(r chi.Router) {
	r.Get("/api/agentes", c.Listar)
	r.Post("/api/agentes", c.Crear)
	r.Get("/api/agentes/herramientas", c.HerramientasDisponibles)
	r.Get("/api/agentes/{id}", c.Detalle)
	r.Patch("/api/agentes/{id}", c.Editar)
	r.Delete("/api/agentes/{id}", c.Archivar)
	r.Get("/api/agentes/{id}/versiones", c.Versiones)
	r.Post("/api/agentes/{id}/versiones", c.GuardarVersion)
	r.Post("/api/agentes/{id}/publicar", c.Publicar)
	r.Post("/api/agentes/{id}/deshacer", c.Deshacer)
	r.Post("/api/agentes/{id}/rollback", c.Rollback)
	r.Post("/api/agentes/{id}/probar", c.ProbarAgente)
	r.Get("/api/agentes/{id}/runs", c.Runs)
	r.Get("/api/agentes/{id}/consumo", c.Consumo)
	r.Post("/api/agentes/asignar", c.Asignar)
}

func (c *ControladorAgentes) listo(w http.ResponseWriter) bool {
	if c.Agentes == nil {
		escribirError(w, http.StatusServiceUnavailable, "los agentes no estan configurados")
		return false
	}
	return true
}

func idDeAgente(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "agente invalido")
		return 0, false
	}
	return id, true
}

// Listar devuelve los agentes con su estado y su consumo.
func (c *ControladorAgentes) Listar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	lista, err := c.Agentes.Listar(r.Context())
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(lista))
	for _, a := range lista {
		salida = append(salida, vistaAgente(a))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"agentes": salida})
}

// Crear da de alta un agente.
func (c *ControladorAgentes) Crear(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Nombre      string `json:"nombre"`
		Descripcion string `json:"descripcion"`
		Color       string `json:"color"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	agente, err := c.Agentes.Crear(r.Context(), entrada.Nombre, entrada.Descripcion, entrada.Color)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaAgente(agente))
}

// Detalle devuelve un agente con su historial de versiones.
func (c *ControladorAgentes) Detalle(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	agente, err := c.Agentes.PorID(r.Context(), id)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	versiones, err := c.Agentes.Versiones(r.Context(), id)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	vista := vistaAgente(agente)
	// En el detalle, «versiones» es la lista; en la lista es un numero. Por
	// eso el numero se llama distinto.
	vista["totalVersiones"] = vista["versiones"]
	delete(vista, "versiones")
	vista["versiones"] = c.vistasConConocimiento(r.Context(), versiones)
	escribirJSON(w, http.StatusOK, vista)
}

// Editar cambia los datos del agente.
func (c *ControladorAgentes) Editar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Nombre      *string `json:"nombre"`
		Descripcion *string `json:"descripcion"`
		Color       *string `json:"color"`
		Estado      *string `json:"estado"`
		EsDefecto   *bool   `json:"esDefecto"`
		Prioridad   *int    `json:"prioridad"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	agente, err := c.Agentes.Actualizar(r.Context(), id, repositorios.CambioAgente{
		Nombre:      entrada.Nombre,
		Descripcion: entrada.Descripcion,
		Color:       entrada.Color,
		Estado:      entrada.Estado,
		EsDefecto:   entrada.EsDefecto,
		Prioridad:   entrada.Prioridad,
	})
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaAgente(agente))
}

// Archivar retira al agente sin borrar su historial.
func (c *ControladorAgentes) Archivar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	if err := c.Agentes.Archivar(r.Context(), id); err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Versiones devuelve el historial del agente.
func (c *ControladorAgentes) Versiones(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	versiones, err := c.Agentes.Versiones(r.Context(), id)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"versiones": c.vistasConConocimiento(r.Context(), versiones)})
}

// GuardarVersion crea una versión nueva. Las versiones no se editan.
func (c *ControladorAgentes) GuardarVersion(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	var entrada servicios.VersionNueva
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	version, err := c.Agentes.GuardarVersion(r.Context(), id, entrada)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaVersion(version))
}

// Publicar hace viva una versión.
func (c *ControladorAgentes) Publicar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	var entrada struct {
		VersionID int64 `json:"versionId"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	if entrada.VersionID <= 0 {
		escribirError(w, http.StatusBadRequest, "falta la version a publicar")
		return
	}
	version, err := c.Agentes.Publicar(r.Context(), id, entrada.VersionID)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaVersion(version))
}

// Rollback vuelve a una versión anterior.
func (c *ControladorAgentes) Rollback(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	var entrada struct {
		VersionID int64 `json:"versionId"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	if entrada.VersionID <= 0 {
		escribirError(w, http.StatusBadRequest, "falta la version a la que volver")
		return
	}
	version, err := c.Agentes.Rollback(r.Context(), id, entrada.VersionID)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaVersion(version))
}

// ProbarAgente corre una conversación simulada: no manda nada por WhatsApp.
func (c *ControladorAgentes) ProbarAgente(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Mensaje   string `json:"mensaje"`
		VersionID int64  `json:"versionId"`
		// Prompt es lo que el dueño tiene escrito ahora mismo: se prueba
		// eso, sin guardar.
		Prompt string `json:"prompt"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	if strings.TrimSpace(entrada.Mensaje) == "" {
		escribirError(w, http.StatusBadRequest, "escribe algo para probar")
		return
	}
	if c.Probar == nil {
		escribirError(w, http.StatusNotImplemented, "no hay modelo configurado para probar")
		return
	}
	prueba, err := c.Probar(r.Context(), id, entrada.VersionID, entrada.Prompt, entrada.Mensaje)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"respuesta":     prueba.Respuesta,
		"herramientas":  prueba.Herramientas,
		"tokensEntrada": prueba.TokensEntrada,
		"tokensSalida":  prueba.TokensSalida,
		"costeUSD":      prueba.CosteUSD,
		"vueltas":       prueba.Vueltas,
		"turnoId":       prueba.TurnoID,
	})
}

// Deshacer vuelve al cambio anterior del agente.
func (c *ControladorAgentes) Deshacer(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	version, err := c.Agentes.Deshacer(r.Context(), id)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaVersion(version))
}

// Runs lista las ejecuciones del agente.
func (c *ControladorAgentes) Runs(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	limite := 50
	if l, err := strconv.Atoi(r.URL.Query().Get("limite")); err == nil && l > 0 && l <= 200 {
		limite = l
	}
	runs, err := c.Agentes.Runs(r.Context(), id, limite)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(runs))
	for _, run := range runs {
		vista := map[string]any{
			"id":            run.ID,
			"conversacion":  run.Conversacion,
			"estado":        run.Estado,
			"instruccion":   run.Instruccion,
			"respuesta":     run.Respuesta,
			"error":         run.Error,
			"tokensEntrada": run.TokensEntrada,
			"tokensSalida":  run.TokensSalida,
			"costeUSD":      run.CosteUSD,
			"latenciaMs":    run.LatenciaMs,
			"canal":         run.Canal,
			"creado":        run.Creado,
			"terminado":     run.Terminado,
			"herramientas":  run.Herramientas,
			"version":       run.VersionNumero,
			"origen":        run.Origen,
		}
		salida = append(salida, vista)
	}
	escribirJSON(w, http.StatusOK, map[string]any{"runs": salida})
}

// Consumo cuenta lo que el agente gastó en la ventana pedida.
func (c *ControladorAgentes) Consumo(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeAgente(w, r)
	if !ok {
		return
	}
	desde, hasta, err := ventanaDeConsumo(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	consumo, err := c.Agentes.Consumo(r.Context(), id, desde, hasta)
	if err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"turnos":         consumo.Turnos,
		"tokens":         consumo.Tokens,
		"costeUSD":       consumo.CosteUSD,
		"turnosFallidos": consumo.TurnosFallidos,
		"latenciaMs":     consumo.LatenciaMs,
		"desde":          consumo.Desde,
		"hasta":          consumo.Hasta,
	})
}

// Asignar deja que un agente atienda una conversación.
func (c *ControladorAgentes) Asignar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		ChatJID  string `json:"chatJid"`
		AgenteID int64  `json:"agenteId"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	if strings.TrimSpace(entrada.ChatJID) == "" {
		escribirError(w, http.StatusBadRequest, "falta la conversacion")
		return
	}
	if err := c.Agentes.Asignar(r.Context(), entrada.ChatJID, entrada.AgenteID); err != nil {
		responderErrorAgentes(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HerramientasDisponibles lista las herramientas que el agente puede usar.
func (c *ControladorAgentes) HerramientasDisponibles(w http.ResponseWriter, r *http.Request) {
	if c.Herramientas == nil {
		escribirJSON(w, http.StatusOK, map[string]any{"herramientas": []any{}})
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"herramientas": c.Herramientas()})
}

// ventanaDeConsumo lee el desde y el hasta de la petición. Sin nada, el mes
// en curso.
func ventanaDeConsumo(r *http.Request) (time.Time, time.Time, error) {
	q := r.URL.Query()
	var desde, hasta time.Time
	var err error
	if texto := q.Get("desde"); texto != "" {
		desde, err = time.Parse(time.RFC3339, texto)
		if err != nil {
			return desde, hasta, errors.New("la fecha inicial no se entiende")
		}
	}
	if texto := q.Get("hasta"); texto != "" {
		hasta, err = time.Parse(time.RFC3339, texto)
		if err != nil {
			return desde, hasta, errors.New("la fecha final no se entiende")
		}
	}
	if hasta.IsZero() {
		hasta = time.Now()
	}
	if desde.IsZero() {
		desde = time.Date(hasta.Year(), hasta.Month(), 1, 0, 0, 0, 0, hasta.Location())
	}
	return desde, hasta, nil
}

func vistaAgente(a modelos.Agente) map[string]any {
	vista := map[string]any{
		"id":          a.ID,
		"uuid":        a.UUID.String(),
		"nombre":      a.Nombre,
		"descripcion": a.Descripcion,
		"color":       a.Color,
		"estado":      a.Estado,
		"esDefecto":   a.EsDefecto,
		"prioridad":   a.Prioridad,
		"versiones":   a.Versiones,
		"asignadas":   a.Asignadas,
		"turnos":      a.Turnos,
		"costeUSD":    a.CosteUSD,
		"costeMesUSD": a.CosteMesUSD,
		"ultimoUso":   a.UltimoUso,
		"creado":      a.Creado,
	}
	if a.VersionPublicada != nil {
		vista["versionPublicada"] = vistaVersion(*a.VersionPublicada)
	} else {
		vista["versionPublicada"] = nil
	}
	return vista
}

func vistaVersion(v modelos.VersionAgente) map[string]any {
	return map[string]any{
		"id":           v.ID,
		"numero":       v.Numero,
		"estado":       v.Estado,
		"prompt":       v.Prompt,
		"proveedor":    v.Proveedor,
		"modelo":       v.Modelo,
		"temperatura":  v.Temperatura,
		"maxPasos":     v.MaxPasos,
		"topeTokens":   v.TopeTokens,
		"topeCosto":    v.TopeCosto,
		"herramientas": v.Herramientas,
		"habilidades":  v.Habilidades,
		"disparadores": v.Disparadores,
		"handoff":      v.Handoff,
		"creado":       v.Creado,
		"publicado":    v.Publicado,
	}
}

// vistasConConocimiento añade a cada versión las fuentes que tiene asignadas.
// Son pocas versiones por agente: una consulta por versión es más simple que
// una consulta con agregación y no se nota.
func (c *ControladorAgentes) vistasConConocimiento(ctx context.Context,
	versiones []modelos.VersionAgente) []map[string]any {

	salida := vistasVersiones(versiones)
	if c.Conocimiento == nil {
		return salida
	}
	for i, version := range versiones {
		fuentes, err := c.Conocimiento.FuentesDeVersion(ctx, version.ID)
		if err != nil || fuentes == nil {
			salida[i]["conocimiento"] = []int64{}
			continue
		}
		salida[i]["conocimiento"] = fuentes
	}
	return salida
}

func vistasVersiones(versiones []modelos.VersionAgente) []map[string]any {
	salida := make([]map[string]any, 0, len(versiones))
	for _, v := range versiones {
		salida = append(salida, vistaVersion(v))
	}
	return salida
}

// responderErrorAgentes traduce los errores de los agentes a codigos HTTP.
func responderErrorAgentes(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrNombreAgenteVacio):
		escribirError(w, http.StatusBadRequest, "el agente necesita un nombre")
	case errors.Is(err, servicios.ErrAgenteYaExiste):
		escribirError(w, http.StatusConflict, "ya hay un agente con ese nombre")
	case errors.Is(err, servicios.ErrAgenteArchivado):
		escribirError(w, http.StatusConflict, "el agente está archivado")
	case errors.Is(err, servicios.ErrNoHayCambioAnterior):
		escribirError(w, http.StatusNotFound, "no hay ningún cambio anterior que deshacer")
	case errors.Is(err, servicios.ErrVersionNoPublicada):
		escribirError(w, http.StatusConflict, "el agente todavía no tiene una versión publicada")
	case errors.Is(err, repositorios.ErrAgenteNoExiste):
		escribirError(w, http.StatusNotFound, "el agente no existe")
	case errors.Is(err, repositorios.ErrVersionNoExiste):
		escribirError(w, http.StatusNotFound, "la versión no existe")
	default:
		escribirError(w, http.StatusInternalServerError, err.Error())
	}
}
