package controladores

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las secuencias de seguimiento y sus inscripciones.
//
// Va en su propio controlador y no en ControladorVentas porque ventas.go ya
// tiene el embudo, las tarjetas, la ficha y los reportes, y meterle 8 rutas mas
// lo convertiria en el archivo donde todo se toca. Las rutas cuelgan igual de
// /api/ventas: para quien llama es el mismo recurso.

type ControladorSecuencias struct {
	Secuencias *servicios.ServicioSecuencias
}

func (c *ControladorSecuencias) Rutas(r chi.Router) {
	r.Get("/api/ventas/secuencias", c.Listar)
	r.Post("/api/ventas/secuencias", c.Crear)
	r.Patch("/api/ventas/secuencias/{id}", c.Editar)

	r.Get("/api/ventas/seguimientos", c.Inscripciones)
	r.Post("/api/ventas/seguimientos", c.Inscribir)
	r.Post("/api/ventas/seguimientos/{id}/pausar", c.Pausar)
	r.Post("/api/ventas/seguimientos/{id}/reanudar", c.Reanudar)
	r.Post("/api/ventas/seguimientos/{id}/posponer", c.Posponer)
	r.Post("/api/ventas/seguimientos/{id}/saltar", c.Saltar)
	r.Post("/api/ventas/seguimientos/{id}/cancelar", c.Cancelar)
}

func (c *ControladorSecuencias) listo(w http.ResponseWriter) bool {
	if c.Secuencias == nil {
		escribirError(w, http.StatusServiceUnavailable, "el seguimiento no esta configurado")
		return false
	}
	return true
}

// pasoDelPedido es un paso tal como llega del navegador.
type pasoDelPedido struct {
	EsperaHoras int     `json:"esperaHoras"`
	Texto       string  `json:"texto"`
	Etapas      []int64 `json:"etapas"`
}

func (p pasoDelPedido) aServicio() servicios.NuevoPaso {
	return servicios.NuevoPaso{EsperaHoras: p.EsperaHoras, Texto: p.Texto, Etapas: p.Etapas}
}

func (c *ControladorSecuencias) Listar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	secuencias, err := c.Secuencias.Listar(r.Context())
	if err != nil {
		responderErrorSecuencias(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(secuencias))
	for _, s := range secuencias {
		salida = append(salida, vistaSecuencia(s))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"secuencias": salida})
}

func (c *ControladorSecuencias) Crear(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var pedido struct {
		Nombre     string          `json:"nombre"`
		EmbudoID   *int64          `json:"embudoId"`
		Huso       string          `json:"huso"`
		Dias       []string        `json:"dias"`
		HoraInicio string          `json:"horaInicio"`
		HoraFin    string          `json:"horaFin"`
		Pasos      []pasoDelPedido `json:"pasos"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil {
		escribirError(w, http.StatusBadRequest, "no entiendo el pedido")
		return
	}
	pasos := make([]servicios.NuevoPaso, 0, len(pedido.Pasos))
	for _, p := range pedido.Pasos {
		pasos = append(pasos, p.aServicio())
	}
	creada, err := c.Secuencias.Crear(r.Context(), servicios.NuevaSecuencia{
		Nombre:     pedido.Nombre,
		EmbudoID:   pedido.EmbudoID,
		Huso:       pedido.Huso,
		Dias:       pedido.Dias,
		HoraInicio: pedido.HoraInicio,
		HoraFin:    pedido.HoraFin,
		Pasos:      pasos,
	})
	if err != nil {
		responderErrorSecuencias(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, map[string]any{"secuencia": vistaSecuencia(creada)})
}

func (c *ControladorSecuencias) Editar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeSecuencia(w, r)
	if !ok {
		return
	}
	var pedido struct {
		Nombre     *string          `json:"nombre"`
		Activa     *bool            `json:"activa"`
		Huso       *string          `json:"huso"`
		Dias       *[]string        `json:"dias"`
		HoraInicio *string          `json:"horaInicio"`
		HoraFin    *string          `json:"horaFin"`
		EmbudoID   *int64           `json:"embudoId"`
		Pasos      *[]pasoDelPedido `json:"pasos"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil {
		escribirError(w, http.StatusBadRequest, "no entiendo el pedido")
		return
	}

	cambio := servicios.CambioSecuenciaEntrada{
		Nombre: pedido.Nombre, Activa: pedido.Activa, Huso: pedido.Huso,
		Dias: pedido.Dias, HoraInicio: pedido.HoraInicio, HoraFin: pedido.HoraFin,
	}
	if pedido.EmbudoID != nil {
		embudo := pedido.EmbudoID
		cambio.EmbudoID = &embudo
	}
	if pedido.Pasos != nil {
		pasos := make([]servicios.NuevoPaso, 0, len(*pedido.Pasos))
		for _, p := range *pedido.Pasos {
			pasos = append(pasos, p.aServicio())
		}
		cambio.Pasos = &pasos
	}

	actualizada, err := c.Secuencias.Editar(r.Context(), id, cambio)
	if err != nil {
		responderErrorSecuencias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"secuencia": vistaSecuencia(actualizada)})
}

func (c *ControladorSecuencias) Inscripciones(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var secuenciaID int64
	if crudo := r.URL.Query().Get("secuencia"); crudo != "" {
		valor, err := strconv.ParseInt(crudo, 10, 64)
		if err != nil {
			escribirError(w, http.StatusBadRequest, "secuencia invalida")
			return
		}
		secuenciaID = valor
	}
	inscripciones, err := c.Secuencias.Inscripciones(r.Context(), secuenciaID, r.URL.Query().Get("estado"))
	if err != nil {
		responderErrorSecuencias(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(inscripciones))
	for _, i := range inscripciones {
		salida = append(salida, vistaInscripcion(i))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"seguimientos": salida})
}

func (c *ControladorSecuencias) Inscribir(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var pedido struct {
		Negocio   string `json:"negocio"`
		Secuencia int64  `json:"secuencia"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil {
		escribirError(w, http.StatusBadRequest, "no entiendo el pedido")
		return
	}
	inscripcion, err := c.Secuencias.Inscribir(r.Context(), pedido.Negocio, pedido.Secuencia)
	if err != nil {
		responderErrorSecuencias(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, map[string]any{"seguimiento": vistaInscripcionDe(inscripcion)})
}

func (c *ControladorSecuencias) Pausar(w http.ResponseWriter, r *http.Request) {
	c.accion(w, r, "pausar")
}
func (c *ControladorSecuencias) Reanudar(w http.ResponseWriter, r *http.Request) {
	c.accion(w, r, "reanudar")
}
func (c *ControladorSecuencias) Saltar(w http.ResponseWriter, r *http.Request) {
	c.accion(w, r, "saltar")
}
func (c *ControladorSecuencias) Cancelar(w http.ResponseWriter, r *http.Request) {
	c.accion(w, r, "cancelar")
}

func (c *ControladorSecuencias) Posponer(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeSeguimiento(w, r)
	if !ok {
		return
	}
	var pedido struct {
		Horas int `json:"horas"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil {
		escribirError(w, http.StatusBadRequest, "no entiendo el pedido")
		return
	}
	guardada, err := c.Secuencias.Posponer(r.Context(), id, pedido.Horas)
	if err != nil {
		responderErrorSecuencias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"seguimiento": vistaInscripcionDe(guardada)})
}

// accion ejecuta las cuatro operaciones que no llevan cuerpo. Una sola funcion
// para que las cuatro respondan igual y ninguna se olvide de traducir errores.
func (c *ControladorSecuencias) accion(w http.ResponseWriter, r *http.Request, cual string) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeSeguimiento(w, r)
	if !ok {
		return
	}
	var (
		guardada repositorios.Inscripcion
		err      error
	)
	switch cual {
	case "pausar":
		guardada, err = c.Secuencias.Pausar(r.Context(), id)
	case "reanudar":
		guardada, err = c.Secuencias.Reanudar(r.Context(), id)
	case "saltar":
		guardada, err = c.Secuencias.Saltar(r.Context(), id)
	case "cancelar":
		guardada, err = c.Secuencias.Cancelar(r.Context(), id)
	default:
		escribirError(w, http.StatusNotFound, "esa accion no existe")
		return
	}
	if err != nil {
		responderErrorSecuencias(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"seguimiento": vistaInscripcionDe(guardada)})
}

func idDeSecuencia(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "secuencia invalida")
		return 0, false
	}
	return id, true
}

func idDeSeguimiento(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "seguimiento invalido")
		return 0, false
	}
	return id, true
}

func vistaSecuencia(s repositorios.Secuencia) map[string]any {
	pasos := make([]map[string]any, 0, len(s.Pasos))
	for _, p := range s.PasosOrdenados() {
		pasos = append(pasos, map[string]any{
			"orden":       p.Orden,
			"esperaHoras": p.EsperaHoras,
			"texto":       p.Texto,
			"etapas":      p.Etapas,
		})
	}
	return map[string]any{
		"id":          s.ID,
		"nombre":      s.Nombre,
		"embudoId":    s.EmbudoID,
		"activa":      s.Activa,
		"huso":        s.Huso,
		"dias":        s.Dias,
		"horaInicio":  s.HoraInicio,
		"horaFin":     s.HoraFin,
		"pasos":       pasos,
		"actualizado": s.Actualizado,
	}
}

func vistaInscripcion(i repositorios.InscripcionEnCurso) map[string]any {
	salida := vistaInscripcionDe(i.Inscripcion)
	salida["secuencia"] = map[string]any{"id": i.SecuenciaID, "nombre": i.SecuenciaNombre}
	salida["negocio"] = map[string]any{
		"id":     i.NegocioUUID.String(),
		"titulo": i.NegocioTitulo,
		"estado": i.NegocioEstado,
		"etapa":  i.NegocioEtapa,
	}
	salida["contacto"] = map[string]any{"jid": i.ContactoJID, "nombre": i.ContactoNombre}
	salida["pasosTotal"] = i.PasosTotal
	return salida
}

// vistaInscripcionDe es la parte que no necesita los datos del negocio: sirve
// para responder a las acciones, donde solo se devolvio el estado nuevo.
func vistaInscripcionDe(i repositorios.Inscripcion) map[string]any {
	return map[string]any{
		"id":           i.ID,
		"secuenciaId":  i.SecuenciaID,
		"negocioId":    i.NegocioID,
		"contactoJid":  i.ContactoJID,
		"pasoActual":   i.PasoActual,
		"estado":       i.Estado,
		"proximoEnvio": i.ProximoEnvio,
		"motivoFin":    i.MotivoFin,
		"intentos":     i.Intentos,
		"ultimoError":  i.UltimoError,
		"creado":       i.Creado,
	}
}

func responderErrorSecuencias(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrSecuenciaNoExiste),
		errors.Is(err, servicios.ErrInscripcionNoExiste),
		errors.Is(err, repositorios.ErrNegocioNoExiste):
		escribirError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, servicios.ErrSecuenciaSinNombre),
		errors.Is(err, servicios.ErrSecuenciaSinPasos),
		errors.Is(err, servicios.ErrPasoVacio),
		errors.Is(err, servicios.ErrEsperaInvalida),
		errors.Is(err, servicios.ErrDiasInvalidos),
		errors.Is(err, servicios.ErrHorasInvalidas),
		errors.Is(err, servicios.ErrSinVentana),
		errors.Is(err, servicios.ErrNegocioInvalido),
		errors.Is(err, servicios.ErrNegocioSinContacto),
		errors.Is(err, servicios.ErrEmbudoDistinto):
		// errores de la peticion, no del servidor
		escribirError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, servicios.ErrSecuenciaInactiva),
		errors.Is(err, servicios.ErrSecuenciaEnUso),
		errors.Is(err, servicios.ErrInscripcionCerrada),
		errors.Is(err, servicios.ErrInscripcionPausada),
		errors.Is(err, servicios.ErrInscripcionActiva),
		errors.Is(err, servicios.ErrYaEnSeguimiento),
		errors.Is(err, servicios.ErrNegocioCerrado),
		errors.Is(err, servicios.ErrContactoVetado),
		errors.Is(err, servicios.ErrNegocioDeOtroDueno):
		escribirError(w, http.StatusConflict, err.Error())
	default:
		escribirError(w, http.StatusInternalServerError, err.Error())
	}
}
