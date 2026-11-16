// agente: ver como va.
//
// el estado se lee de la base, no de memoria: es lo que sobrevive a un
// reinicio y lo que de verdad importa.
package controladores

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

type ControladorAgente struct {
	Repo *repositorios.RepoAgente
	// Activo dice si hay agente configurado, para no hacer creer que si
	Activo bool
	// TopeDiario es el presupuesto del dia, para mostrar cuanto queda
	TopeDiario float64
	// Zona decide cuando cambia el dia
	Zona string
	// OwnerID es el dueño del agente. vacio = "dueno"
	OwnerID string
}

// dueno devuelve el dueño configurado.
func (c *ControladorAgente) dueno() string {
	if c.OwnerID != "" {
		return c.OwnerID
	}
	return "dueno"
}

// Gasto muestra lo gastado hoy y cuanto queda.
func (c *ControladorAgente) Gasto(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirJSON(w, http.StatusOK, map[string]any{"disponible": false})
		return
	}
	zona := c.Zona
	if zona == "" {
		zona = "America/Lima"
	}

	g, err := c.Repo.GastoDesglosado(r.Context(), c.dueno(), zona)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el gasto")
		return
	}

	salida := map[string]any{
		"disponible":      true,
		"zona":            zona,
		"turnos":          g.Turnos,
		"turnos_fallidos": g.TurnosFallidos,
		"tokens_entrada":  g.TokensEntrada,
		"tokens_salida":   g.TokensSalida,
		"coste_usd":       g.CosteUSD,
		"tope_usd":        c.TopeDiario,
	}
	if c.TopeDiario > 0 {
		restante := c.TopeDiario - g.CosteUSD
		if restante < 0 {
			restante = 0
		}
		salida["restante_usd"] = restante
		salida["agotado"] = g.CosteUSD >= c.TopeDiario
	}
	escribirJSON(w, http.StatusOK, salida)
}

// Programaciones lista las programaciones, opcionalmente por estado.
func (c *ControladorAgente) Programaciones(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirJSON(w, http.StatusOK, []any{})
		return
	}
	estado := r.URL.Query().Get("estado")
	ps, err := c.Repo.TodasLasProgramaciones(r.Context(), c.dueno(), estado)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las programaciones")
		return
	}
	escribirJSON(w, http.StatusOK, ps)
}

// Ejecuciones lista los despertares de una programacion.
func (c *ControladorAgente) Ejecuciones(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirJSON(w, http.StatusOK, []any{})
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "id invalido")
		return
	}
	ejs, err := c.Repo.EjecucionesDe(r.Context(), id, 20)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las ejecuciones")
		return
	}
	escribirJSON(w, http.StatusOK, ejs)
}

func (c *ControladorAgente) Rutas(r chi.Router) {
	r.Get("/api/agente/estado", c.Estado)
	r.Get("/api/agente/turnos", c.TurnosRecientes)
	r.Get("/api/agente/memoria", c.Memoria)
	r.Get("/api/agente/gasto", c.Gasto)
	r.Get("/api/agente/programaciones", c.Programaciones)
	r.Get("/api/agente/programaciones/{id}/ejecuciones", c.Ejecuciones)
}

// Estado resume el agente: si esta activo, cuantos turnos lleva y cuanto
// gasto hoy.
func (c *ControladorAgente) Estado(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirJSON(w, http.StatusOK, map[string]any{"activo": false})
		return
	}

	e, err := c.Repo.Estadisticas(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el estado del agente")
		return
	}

	escribirJSON(w, http.StatusOK, map[string]any{
		"activo":        c.Activo,
		"turnos":        e.Turnos,
		"en_cola":       e.EnCola,
		"fallidos":      e.Fallidos,
		"gasto_hoy_usd": e.GastoHoy,
		"memorias":      e.Memorias,
	})
}

// TurnosRecientes lista los ultimos turnos con su estado y coste.
func (c *ControladorAgente) TurnosRecientes(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirJSON(w, http.StatusOK, []any{})
		return
	}

	limite := 20
	if v := r.URL.Query().Get("limite"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limite = n
		}
	}

	turnos, err := c.Repo.TurnosRecientes(r.Context(), c.dueno(), limite)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer los turnos")
		return
	}
	escribirJSON(w, http.StatusOK, turnos)
}

// Memoria lista las notas activas del agente.
func (c *ControladorAgente) Memoria(w http.ResponseWriter, r *http.Request) {
	if c.Repo == nil {
		escribirJSON(w, http.StatusOK, []any{})
		return
	}

	area := r.URL.Query().Get("area")
	if area != "" && !modelos.AreaValida(area) {
		escribirError(w, http.StatusBadRequest, "area invalida")
		return
	}

	notas, err := c.Repo.BuscarMemoria(r.Context(), c.dueno(),
		r.URL.Query().Get("q"), area, 100)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la memoria")
		return
	}
	escribirJSON(w, http.StatusOK, notas)
}
