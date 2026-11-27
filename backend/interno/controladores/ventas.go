package controladores

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// ControladorVentas expone el embudo, las tarjetas y su linea de tiempo.
//
// Aqui solo se valida lo que llega y se traduce el error del servicio a un
// codigo HTTP. Las reglas —donde nace un negocio, que pasa al moverlo— estan en
// servicios.ServicioVentas y son las mismas que usa el agente.

type ControladorVentas struct {
	Ventas     *servicios.ServicioVentas
	Reportes   *servicios.ServicioReportes
	Tareas     *servicios.ServicioTareas
	Secuencias *servicios.ServicioSecuencias
	OwnerID    string
}

func (c *ControladorVentas) Rutas(r chi.Router) {
	r.Get("/api/ventas/embudos", c.Embudos)
	r.Post("/api/ventas/embudos", c.CrearEmbudo)
	r.Patch("/api/ventas/embudos/{id}", c.EditarEmbudo)
	r.Post("/api/ventas/embudos/{id}/etapas", c.CrearEtapa)
	r.Patch("/api/ventas/etapas/{id}", c.EditarEtapa)

	r.Get("/api/ventas/tablero", c.Tablero)

	r.Post("/api/ventas/negocios", c.CrearNegocio)
	r.Get("/api/ventas/negocios/{uuid}", c.Negocio)
	r.Patch("/api/ventas/negocios/{uuid}", c.EditarNegocio)
	r.Post("/api/ventas/negocios/{uuid}/mover", c.Mover)
	r.Post("/api/ventas/negocios/{uuid}/nota", c.Anotar)
	r.Post("/api/ventas/negocios/{uuid}/cerrar", c.Cerrar)

	if c.Reportes != nil {
		r.Get("/api/ventas/reportes/resumen", c.ReporteResumen)
		r.Get("/api/ventas/reportes/embudo", c.ReporteEmbudo)
		r.Get("/api/ventas/reportes/perdidas", c.ReportePerdidas)
		r.Get("/api/ventas/reportes/serie", c.ReporteSerie)
		r.Get("/api/ventas/reportes/ventas.csv", c.ReporteCSV)
	}
}

func (c *ControladorVentas) listo(w http.ResponseWriter) bool {
	if c.Ventas == nil {
		escribirError(w, http.StatusServiceUnavailable, "las ventas no estan configuradas")
		return false
	}
	return true
}

func uuidDeRuta(r *http.Request) (uuid.UUID, error) {
	return uuid.Parse(chi.URLParam(r, "uuid"))
}

func (c *ControladorVentas) Embudos(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	embudos, err := c.Ventas.Embudos(r.Context())
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(embudos))
	for _, embudo := range embudos {
		salida = append(salida, vistaEmbudo(embudo, true))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"embudos": salida})
}

func (c *ControladorVentas) CrearEmbudo(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Nombre string `json:"nombre"`
		Moneda string `json:"moneda"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	embudo, err := c.Ventas.CrearEmbudo(r.Context(), entrada.Nombre, entrada.Moneda)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaEmbudo(embudo, true))
}

func (c *ControladorVentas) EditarEmbudo(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeRuta(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Nombre     *string `json:"nombre"`
		PorDefecto *bool   `json:"porDefecto"`
		Archivado  *bool   `json:"archivado"`
		Moneda     *string `json:"moneda"`
		// AgenteEtapas es la lista de etapas donde el agente PUEDE mover. Vacia =
		// ninguna, que es el valor con el que nace un embudo.
		AgenteEtapas *[]int64 `json:"agenteEtapas"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	cambio := repositorios.CambioEmbudo{
		Nombre:     entrada.Nombre,
		PorDefecto: entrada.PorDefecto,
		Archivado:  entrada.Archivado,
		Moneda:     entrada.Moneda,
	}
	if entrada.AgenteEtapas != nil {
		cambio.Ajustes = map[string]any{"agente_etapas": *entrada.AgenteEtapas}
	}
	embudo, err := c.Ventas.EditarEmbudo(r.Context(), id, cambio)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaEmbudo(embudo, true))
}

func (c *ControladorVentas) CrearEtapa(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	embudoID, ok := idDeRuta(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Nombre string `json:"nombre"`
		Tipo   string `json:"tipo"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	etapa, err := c.Ventas.CrearEtapa(r.Context(), embudoID, entrada.Nombre, entrada.Tipo)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaEtapa(etapa))
}

func (c *ControladorVentas) EditarEtapa(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeRuta(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Nombre    *string  `json:"nombre"`
		Posicion  *float64 `json:"posicion"`
		Tipo      *string  `json:"tipo"`
		Archivada *bool    `json:"archivada"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	etapa, err := c.Ventas.EditarEtapa(r.Context(), id, repositorios.CambioEtapa{
		Nombre:    entrada.Nombre,
		Posicion:  entrada.Posicion,
		Tipo:      entrada.Tipo,
		Archivada: entrada.Archivada,
	})
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaEtapa(etapa))
}

func (c *ControladorVentas) Tablero(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var embudoID int64
	if crudo := strings.TrimSpace(r.URL.Query().Get("embudo")); crudo != "" {
		parseado, err := strconv.ParseInt(crudo, 10, 64)
		if err != nil {
			escribirError(w, http.StatusBadRequest, "embudo invalido")
			return
		}
		embudoID = parseado
	}
	tablero, err := c.Ventas.Tablero(r.Context(), embudoID)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}

	columnas := make([]map[string]any, 0, len(tablero.Columnas))
	for _, columna := range tablero.Columnas {
		negocios := make([]map[string]any, 0, len(columna.Negocios))
		for _, n := range columna.Negocios {
			negocios = append(negocios, vistaNegocio(n))
		}
		columnas = append(columnas, map[string]any{
			"etapa":    vistaEtapa(columna.Etapa),
			"negocios": negocios,
			"abiertos": columna.Abiertos,
			"totales":  columna.Totales,
			"sinValor": columna.SinValor,
		})
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"embudo":   vistaEmbudo(tablero.Embudo, false),
		"columnas": columnas,
		"abiertos": tablero.Abiertos,
		"ocultos":  tablero.Ocultos,
	})
}

func (c *ControladorVentas) CrearNegocio(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		EmbudoID      int64          `json:"embudoId"`
		EtapaID       int64          `json:"etapaId"`
		ContactoJID   string         `json:"contactoJid"`
		Titulo        string         `json:"titulo"`
		ValorCentavos *int64         `json:"valorCentavos"`
		Moneda        string         `json:"moneda"`
		Campos        map[string]any `json:"campos"`
		Origen        string         `json:"origen"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	negocio, err := c.Ventas.Crear(r.Context(), servicios.EntradaNegocio{
		EmbudoID:      entrada.EmbudoID,
		EtapaID:       entrada.EtapaID,
		ContactoJID:   entrada.ContactoJID,
		Titulo:        entrada.Titulo,
		ValorCentavos: entrada.ValorCentavos,
		Moneda:        entrada.Moneda,
		Campos:        entrada.Campos,
		Origen:        entrada.Origen,
	})
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaNegocio(negocio))
}

func (c *ControladorVentas) Negocio(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, err := uuidDeRuta(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "negocio invalido")
		return
	}
	ficha, err := c.Ventas.Ficha(r.Context(), id)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	actividades := make([]map[string]any, 0, len(ficha.Actividades))
	for _, a := range ficha.Actividades {
		actividades = append(actividades, vistaActividad(a))
	}

	// las tareas van con la ficha: la pantalla que las pinta es la misma, y
	// pedirlas en otra llamada solo agrega una forma de que la ficha salga a
	// medias. Si el servicio de tareas no esta, se devuelve lista vacia y no un
	// error: ver un negocio sin tareas es mejor que no ver el negocio.
	tareas := make([]map[string]any, 0, 8)
	if c.Tareas != nil {
		if suyas, err := c.Tareas.DelNegocio(r.Context(), id.String(), false, 50); err == nil {
			for _, t := range suyas {
				tareas = append(tareas, vistaTarea(t))
			}
		}
	}

	// el seguimiento va con la ficha por lo mismo que las tareas: la pantalla
	// que lo pinta es la misma, y sin esto la ficha no podria decir "a este
	// cliente le escribimos el jueves".
	seguimientos := make([]map[string]any, 0, 2)
	if c.Secuencias != nil {
		if suyos, err := c.Secuencias.DelNegocio(r.Context(), ficha.Negocio.ID); err == nil {
			for _, s := range suyos {
				seguimientos = append(seguimientos, vistaInscripcion(s))
			}
		}
	}

	escribirJSON(w, http.StatusOK, map[string]any{
		"negocio":      vistaNegocio(ficha.Negocio),
		"etapa":        vistaEtapa(ficha.Etapa),
		// con las etapas: la ficha tiene el desplegable «Mover a…» y sin la
		// lista de etapas salia vacio, sin forma de mover el negocio desde
		// ahi (solo arrastrandolo en el tablero).
		"embudo":       vistaEmbudo(ficha.Embudo, true),
		"contacto":     vistaContacto(ficha.Contacto),
		"actividades":  actividades,
		"tareas":       tareas,
		"seguimientos": seguimientos,
	})
}

func (c *ControladorVentas) EditarNegocio(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, err := uuidDeRuta(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "negocio invalido")
		return
	}
	var entrada struct {
		Titulo        *string        `json:"titulo"`
		Moneda        *string        `json:"moneda"`
		ContactoJID   *string        `json:"contactoJid"`
		Campos        map[string]any `json:"campos"`
		ValorCentavos *int64         `json:"valorCentavos"`
		LimpiarValor  bool           `json:"limpiarValor"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	negocio, err := c.Ventas.Editar(r.Context(), id, repositorios.CambioNegocio{
		Titulo:        entrada.Titulo,
		Moneda:        entrada.Moneda,
		ContactoJID:   entrada.ContactoJID,
		Campos:        entrada.Campos,
		ValorCentavos: entrada.ValorCentavos,
		LimpiarValor:  entrada.LimpiarValor,
	}, "")
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaNegocio(negocio))
}

func (c *ControladorVentas) Mover(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, err := uuidDeRuta(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "negocio invalido")
		return
	}
	var entrada struct {
		EtapaID int64  `json:"etapaId"`
		Motivo  string `json:"motivo"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	if entrada.EtapaID == 0 {
		escribirError(w, http.StatusBadRequest, "falta la etapa")
		return
	}
	negocio, err := c.Ventas.Mover(r.Context(), id, entrada.EtapaID, entrada.Motivo, "")
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaNegocio(negocio))
}

func (c *ControladorVentas) Anotar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, err := uuidDeRuta(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "negocio invalido")
		return
	}
	var entrada struct {
		Texto string `json:"texto"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	if err := c.Ventas.Anotar(r.Context(), id, entrada.Texto, ""); err != nil {
		responderErrorVentas(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorVentas) Cerrar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, err := uuidDeRuta(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "negocio invalido")
		return
	}
	var entrada struct {
		Resultado string `json:"resultado"`
		Motivo    string `json:"motivo"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	negocio, err := c.Ventas.Cerrar(r.Context(), id, entrada.Resultado, entrada.Motivo, "")
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaNegocio(negocio))
}

func responderErrorVentas(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repositorios.ErrNegocioNoExiste),
		errors.Is(err, repositorios.ErrEmbudoNoExiste),
		errors.Is(err, repositorios.ErrEtapaNoExiste),
		errors.Is(err, servicios.ErrSinEmbudo):
		escribirError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, servicios.ErrMotivoObligatorio),
		errors.Is(err, servicios.ErrEtapaDeOtroEmbudo),
		errors.Is(err, servicios.ErrNotaVacia),
		errors.Is(err, servicios.ErrNoSeCreaPerdido),
		// errores de la peticion, no del servidor: pedir un periodo al reves o
		// 600 dias por dia es culpa de quien lo pide, y un 500 lo escondería
		// como "algo se rompió"
		errors.Is(err, servicios.ErrPeriodoInvalido),
		errors.Is(err, servicios.ErrGranularidad),
		errors.Is(err, servicios.ErrRangoMuyLargo):
		escribirError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, servicios.ErrNegocioYaCerrado):
		escribirError(w, http.StatusConflict, err.Error())
	default:
		escribirError(w, http.StatusInternalServerError, err.Error())
	}
}

func vistaEmbudo(e repositorios.Embudo, conEtapas bool) map[string]any {
	salida := map[string]any{
		"id":         e.ID,
		"nombre":     e.Nombre,
		"porDefecto": e.PorDefecto,
		"archivado":  e.Archivado,
		"moneda":     e.Moneda,
		"ajustes":    e.Ajustes,
	}
	if conEtapas {
		etapas := make([]map[string]any, 0, len(e.Etapas))
		for _, etapa := range e.Etapas {
			etapas = append(etapas, vistaEtapa(etapa))
		}
		salida["etapas"] = etapas
	}
	return salida
}

func vistaEtapa(e repositorios.Etapa) map[string]any {
	return map[string]any{
		"id":        e.ID,
		"embudoId":  e.EmbudoID,
		"nombre":    e.Nombre,
		"posicion":  e.Posicion,
		"tipo":      e.Tipo,
		"archivada": e.Archivada,
	}
}

func vistaNegocio(n repositorios.Negocio) map[string]any {
	return map[string]any{
		"id": n.UUID.String(),
		// idInterno es el número con el que las tareas y las empresas
		// apuntan a un negocio. Sin él, la agenda no puede filtrar por cliente.
		"idInterno":     n.ID,
		"embudoId":      n.EmbudoID,
		"etapaId":       n.EtapaID,
		"contactoJid":   n.ContactoJID,
		"titulo":        n.Titulo,
		"valorCentavos": n.ValorCentavos,
		"moneda":        n.Moneda,
		"estado":        n.Estado,
		"motivoPerdida": n.MotivoPerdida,
		"posicion":      n.Posicion,
		"campos":        n.Campos,
		"origen":        n.Origen,
		"cerradoEn":     n.CerradoEn,
		"creado":        n.Creado,
		"actualizado":   n.Actualizado,
	}
}

func vistaActividad(a repositorios.Actividad) map[string]any {
	return map[string]any{
		"id":      a.ID,
		"tipo":    a.Tipo,
		"nombre":  servicios.NombreDeActividad(a.Tipo),
		"payload": a.Payload,
		"autor":   a.Autor,
		"cuando":  a.Cuando,
	}
}

func vistaContacto(c repositorios.ContactoCRM) map[string]any {
	return map[string]any{
		"jid":    c.JID,
		"numero": c.Numero,
		"nombre": c.Nombre,
		"alias":  c.Alias,
	}
}
