package controladores

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las campanias: crear, ver a quien le llega, arrancar y parar.
//
// Controlador propio, igual que el del seguimiento: ventas.go ya carga con el
// embudo, la ficha y los reportes. Las rutas cuelgan de /api/ventas porque para
// quien llama es el mismo recurso.

type ControladorCampanias struct {
	Campanias *servicios.ServicioCampanias
}

func (c *ControladorCampanias) Rutas(r chi.Router) {
	r.Get("/api/ventas/campanias", c.Listar)
	r.Post("/api/ventas/campanias", c.Crear)
	r.Post("/api/ventas/campanias/previa", c.Previa)

	r.Get("/api/ventas/campanias/{id}", c.Ver)
	r.Patch("/api/ventas/campanias/{id}", c.Editar)
	r.Get("/api/ventas/campanias/{id}/destinatarios", c.Destinatarios)
	r.Post("/api/ventas/campanias/{id}/preparar", c.Preparar)
	r.Post("/api/ventas/campanias/{id}/iniciar", c.Iniciar)
	r.Post("/api/ventas/campanias/{id}/pausar", c.Pausar)
	r.Post("/api/ventas/campanias/{id}/reanudar", c.Reanudar)
	r.Post("/api/ventas/campanias/{id}/cancelar", c.Cancelar)
	r.Post("/api/ventas/campanias/{id}/programar", c.Programar)
}

func (c *ControladorCampanias) listo(w http.ResponseWriter) bool {
	if c.Campanias == nil {
		escribirError(w, http.StatusServiceUnavailable, "las campanias no estan configuradas")
		return false
	}
	return true
}

// filtrosDelPedido es la audiencia tal como llega del navegador o del agente.
type filtrosDelPedido struct {
	Etapas    []int64  `json:"etapas"`
	Dias      int      `json:"dias"`
	Contactos []string `json:"contactos"`
}

func (f filtrosDelPedido) aRepositorio() repositorios.FiltrosDeAudiencia {
	return repositorios.FiltrosDeAudiencia{Etapas: f.Etapas, Dias: f.Dias, Contactos: f.Contactos}
}

func (c *ControladorCampanias) Listar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	campanias, err := c.Campanias.Listar(r.Context())
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(campanias))
	for _, campania := range campanias {
		salida = append(salida, vistaCampania(campania))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"campanias": salida})
}

func (c *ControladorCampanias) Crear(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var pedido struct {
		Nombre        string           `json:"nombre"`
		Plantilla     string           `json:"plantilla"`
		Filtros       filtrosDelPedido `json:"filtros"`
		PorMinuto     int              `json:"porMinuto"`
		PlantillaWAID int64            `json:"plantillaWaId"`
		VariablesWA   []string         `json:"variablesWa"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil {
		escribirError(w, http.StatusBadRequest, "no entiendo el pedido")
		return
	}
	creada, err := c.Campanias.Crear(r.Context(), servicios.NuevaCampania{
		Nombre:        pedido.Nombre,
		Plantilla:     pedido.Plantilla,
		Filtros:       pedido.Filtros.aRepositorio(),
		PorMinuto:     pedido.PorMinuto,
		PlantillaWAID: pedido.PlantillaWAID,
		VariablesWA:   pedido.VariablesWA,
	})
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, map[string]any{"campania": vistaCampania(creada)})
}

func (c *ControladorCampanias) Ver(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCampania(w, r)
	if !ok {
		return
	}
	campania, err := c.Campanias.PorID(r.Context(), id)
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"campania": vistaCampania(campania)})
}

func (c *ControladorCampanias) Editar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCampania(w, r)
	if !ok {
		return
	}
	var pedido struct {
		Nombre        *string           `json:"nombre"`
		Plantilla     *string           `json:"plantilla"`
		Filtros       *filtrosDelPedido `json:"filtros"`
		PorMinuto     *int              `json:"porMinuto"`
		PlantillaWAID *int64            `json:"plantillaWaId"`
		VariablesWA   *[]string         `json:"variablesWa"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil {
		escribirError(w, http.StatusBadRequest, "no entiendo el pedido")
		return
	}
	entrada := servicios.CambioCampaniaEntrada{
		Nombre: pedido.Nombre, Plantilla: pedido.Plantilla, PorMinuto: pedido.PorMinuto,
		PlantillaWAID: pedido.PlantillaWAID, VariablesWA: pedido.VariablesWA,
	}
	if pedido.Filtros != nil {
		filtros := pedido.Filtros.aRepositorio()
		entrada.Filtros = &filtros
	}
	actualizada, err := c.Campanias.Editar(r.Context(), id, entrada)
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"campania": vistaCampania(actualizada)})
}

// Previa calcula la audiencia sin guardar nada. Es la misma cuenta que hace
// preparar, para que lo que se ve sea lo que despues se manda.
func (c *ControladorCampanias) Previa(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var pedido struct {
		Filtros   filtrosDelPedido `json:"filtros"`
		PorMinuto int              `json:"porMinuto"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil {
		escribirError(w, http.StatusBadRequest, "no entiendo el pedido")
		return
	}
	previa, err := c.Campanias.Previa(r.Context(), pedido.Filtros.aRepositorio(), pedido.PorMinuto)
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"previa": previa})
}

func (c *ControladorCampanias) Preparar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCampania(w, r)
	if !ok {
		return
	}
	campania, previa, err := c.Campanias.Preparar(r.Context(), id)
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"campania": vistaCampania(campania),
		"previa":   previa,
	})
}

func (c *ControladorCampanias) Iniciar(w http.ResponseWriter, r *http.Request) {
	c.accion(w, r, "iniciar")
}
func (c *ControladorCampanias) Reanudar(w http.ResponseWriter, r *http.Request) {
	c.accion(w, r, "reanudar")
}
func (c *ControladorCampanias) Cancelar(w http.ResponseWriter, r *http.Request) {
	c.accion(w, r, "cancelar")
}

func (c *ControladorCampanias) Pausar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCampania(w, r)
	if !ok {
		return
	}
	var pedido struct {
		Motivo string `json:"motivo"`
	}
	// el cuerpo es opcional: pausar desde la pantalla no dice nada y el servicio
	// deja el motivo vacio
	_ = json.NewDecoder(r.Body).Decode(&pedido)
	campania, err := c.Campanias.Pausar(r.Context(), id, pedido.Motivo)
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"campania": vistaCampania(campania)})
}

func (c *ControladorCampanias) Programar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCampania(w, r)
	if !ok {
		return
	}
	var pedido struct {
		Para time.Time `json:"para"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil || pedido.Para.IsZero() {
		escribirError(w, http.StatusBadRequest, "necesito la fecha y la hora")
		return
	}
	campania, err := c.Campanias.Programar(r.Context(), id, pedido.Para)
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"campania": vistaCampania(campania)})
}

func (c *ControladorCampanias) Destinatarios(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCampania(w, r)
	if !ok {
		return
	}
	destinatarios, err := c.Campanias.Destinatarios(r.Context(), id, r.URL.Query().Get("estado"))
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"destinatarios": destinatarios})
}

// accion ejecuta las que no llevan cuerpo, para que las tres respondan igual y
// ninguna se olvide de traducir errores.
func (c *ControladorCampanias) accion(w http.ResponseWriter, r *http.Request, cual string) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeCampania(w, r)
	if !ok {
		return
	}
	var (
		campania repositorios.Campania
		err      error
	)
	switch cual {
	case "iniciar":
		campania, err = c.Campanias.Iniciar(r.Context(), id)
	case "reanudar":
		campania, err = c.Campanias.Reanudar(r.Context(), id)
	case "cancelar":
		campania, err = c.Campanias.Cancelar(r.Context(), id)
	default:
		escribirError(w, http.StatusNotFound, "esa accion no existe")
		return
	}
	if err != nil {
		responderErrorCampanias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"campania": vistaCampania(campania)})
}

func idDeCampania(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "campania invalida")
		return uuid.UUID{}, false
	}
	return id, true
}

func vistaCampania(c repositorios.Campania) map[string]any {
	return map[string]any{
		"id":                c.UUID.String(),
		"nombre":            c.Nombre,
		"estado":            c.Estado,
		"plantilla":         c.Plantilla,
		"filtros":           c.Filtros,
		"porMinuto":         c.PorMinuto,
		"programadoPara":    c.ProgramadoPara,
		"motivoPausa":       c.MotivoPausa,
		"cuentas":           c.Cuentas,
		"plantillaWaId":     c.PlantillaWAID,
		"plantillaWaNombre": c.PlantillaWANombre,
		"variablesWa":       listaSeguraDeTexto(c.VariablesWA),
		"creado":            c.Creado,
		"actualizado":       c.Actualizado,
	}
}

func responderErrorCampanias(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrCampaniaNoExiste):
		escribirError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, servicios.ErrCampaniaSinNombre),
		errors.Is(err, servicios.ErrCampaniaSinPlantilla),
		errors.Is(err, servicios.ErrPlantillaInvalida),
		errors.Is(err, servicios.ErrRitmoInvalido),
		errors.Is(err, servicios.ErrSinAudiencia),
		errors.Is(err, servicios.ErrAudienciaDemasiadoGrande),
		errors.Is(err, servicios.ErrProgramacionInvalida):
		// errores de la peticion, no del servidor
		escribirError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, servicios.ErrCampaniaCerrada),
		errors.Is(err, servicios.ErrCampaniaEnMarcha),
		errors.Is(err, servicios.ErrCampaniaSinPreparar),
		errors.Is(err, servicios.ErrCampaniaPausada),
		errors.Is(err, servicios.ErrCampaniaYaEnCurso),
		errors.Is(err, servicios.ErrTransicionInvalida):
		escribirError(w, http.StatusConflict, err.Error())
	default:
		escribirError(w, http.StatusInternalServerError, err.Error())
	}
}
