package controladores

import (
	"bytes"
	"encoding/csv"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type ControladorBandeja struct {
	Bandeja *servicios.ServicioBandeja
	// Ventas abre negocios desde la conversación: el que está en la bandeja
	// no tiene por qué saber de embudos.
	Ventas *servicios.ServicioVentas
	// Agentes propone la respuesta del compositor. nil = sin sugerencias.
	Agentes *servicios.ServicioAgentes
}

func (c *ControladorBandeja) Rutas(r chi.Router) {
	r.Get("/api/bandeja", c.Listar)
	r.Get("/api/bandeja/resumen", c.Resumen)
	r.Get("/api/bandeja/etiquetas", c.Etiquetas)
	r.Get("/api/bandeja/plantillas", c.Plantillas)
	r.Post("/api/bandeja/plantillas", c.CrearPlantilla)
	r.Delete("/api/bandeja/plantillas/{id}", c.BorrarPlantilla)
	r.Get("/api/bandeja/{jid}", c.Detalle)
	r.Post("/api/bandeja/{jid}/leido", c.MarcarLeido)
	r.Post("/api/bandeja/{jid}/estado", c.CambiarEstado)
	r.Post("/api/bandeja/vaciar", c.Vaciar)
	r.Post("/api/bandeja/{jid}/pausar", c.Pausar)
	r.Post("/api/bandeja/{jid}/fijar", c.Fijar)
	r.Post("/api/bandeja/{jid}/posponer", c.Posponer)
	r.Post("/api/bandeja/{jid}/nota", c.AgregarNota)
	r.Post("/api/bandeja/{jid}/negocio", c.CrearNegocio)
	r.Delete("/api/bandeja/{jid}/notas/{id}", c.BorrarNota)
	r.Post("/api/bandeja/{jid}/etiquetas", c.GuardarEtiquetas)
	r.Post("/api/bandeja/lote", c.EnLote)
	r.Post("/api/bandeja/{jid}/reenviar", c.Reenviar)
	r.Post("/api/bandeja/{jid}/sugerencia", c.Sugerencia)
	r.Get("/api/bandeja/{jid}/exportar", c.Exportar)

	// Compatibilidad: la bandeja vieja leia el hilo por aqui. Devuelve los
	// mensajes con el mismo contrato nuevo para no romper enlaces guardados.
	r.Get("/api/hilos/{jid}", c.Hilo)
}

func (c *ControladorBandeja) Listar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limite := enteroDe(q.Get("limite"), 40)
	if limite < 1 || limite > 100 {
		limite = 40
	}
	atencion := q.Get("atencion")
	if atencion != "" && atencion != "ia" && atencion != "humano" {
		escribirError(w, http.StatusBadRequest, "atencion tiene que ser ia o humano")
		return
	}
	grupos := q.Get("grupos")
	if grupos != "" && grupos != "ocultar" && grupos != "solo" {
		escribirError(w, http.StatusBadRequest, "grupos tiene que ser ocultar o solo")
		return
	}
	filtro := repositorios.FiltroBandeja{
		Estado: q.Get("estado"), Busqueda: q.Get("q"), Etiqueta: q.Get("etiqueta"),
		Atencion:     atencion,
		Grupos:       grupos,
		SoloNoLeidos: q.Get("noLeidos") == "1" || q.Get("noLeidos") == "true",
		Limite:       limite,
	}
	if antes := strings.TrimSpace(q.Get("antes")); antes != "" {
		fecha, err := time.Parse(time.RFC3339, antes)
		if err != nil {
			escribirError(w, http.StatusBadRequest, "antes tiene que ser una fecha RFC3339")
			return
		}
		filtro.Antes = fecha
		filtro.AntesJID = q.Get("antesJid")
		filtro.AntesFijada = q.Get("antesFijada") == "1" || q.Get("antesFijada") == "true"
	}

	pagina, err := c.Bandeja.Listar(r.Context(), filtro)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, pagina)
}

func (c *ControladorBandeja) Resumen(w http.ResponseWriter, r *http.Request) {
	resumen, err := c.Bandeja.Resumen(r.Context())
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, resumen)
}

func (c *ControladorBandeja) Exportar(w http.ResponseWriter, r *http.Request) {
	mensajes, err := c.Bandeja.Exportar(r.Context(), jidDe(r))
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	datos, err := csvDeConversacion(mensajes)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude preparar la exportacion")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="conversacion-`+time.Now().Format("2006-01-02")+`.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(datos)
}

func csvDeConversacion(mensajes []servicios.MensajeBandeja) ([]byte, error) {
	var salida bytes.Buffer
	salida.WriteString("\xEF\xBB\xBF")
	escritor := csv.NewWriter(&salida)
	if err := escritor.Write([]string{"fecha", "direccion", "tipo", "texto", "pie", "estado", "archivo", "mime", "error"}); err != nil {
		return nil, err
	}
	for _, m := range mensajes {
		direccion := "entrante"
		if m.DesdeMi {
			direccion = "saliente"
		}
		archivo := ""
		mime := ""
		if m.Media != nil {
			archivo, mime = m.Media.Nombre, m.Media.MIME
		}
		if err := escritor.Write([]string{
			m.Momento, direccion, m.Tipo, celdaCsv(m.Texto), celdaCsv(m.Caption), m.Estado,
			celdaCsv(archivo), mime, celdaCsv(m.Error),
		}); err != nil {
			return nil, err
		}
	}
	escritor.Flush()
	if err := escritor.Error(); err != nil {
		return nil, err
	}
	return salida.Bytes(), nil
}

func celdaCsv(valor string) string {
	if valor != "" && strings.ContainsRune("=+-@\t\r", rune(valor[0])) {
		return "'" + valor
	}
	return valor
}

func (c *ControladorBandeja) Etiquetas(w http.ResponseWriter, r *http.Request) {
	etiquetas, err := c.Bandeja.Etiquetas(r.Context())
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, etiquetas)
}

func (c *ControladorBandeja) Detalle(w http.ResponseWriter, r *http.Request) {
	limite := enteroDe(r.URL.Query().Get("limite"), 80)
	if limite < 1 || limite > 200 {
		limite = 80
	}
	antes := int64(enteroDe(r.URL.Query().Get("antes"), 0))
	detalle, err := c.Bandeja.Detalle(r.Context(), jidDe(r), limite, antes)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, detalle)
}

func (c *ControladorBandeja) Hilo(w http.ResponseWriter, r *http.Request) {
	limite := enteroDe(r.URL.Query().Get("limite"), 80)
	detalle, err := c.Bandeja.Detalle(r.Context(), jidDe(r), limite, 0)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, detalle.Mensajes)
}

func (c *ControladorBandeja) MarcarLeido(w http.ResponseWriter, r *http.Request) {
	if err := c.Bandeja.MarcarLeido(r.Context(), jidDe(r)); err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *ControladorBandeja) CambiarEstado(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Estado string `json:"estado"`
	}
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	if err := c.Bandeja.CambiarEstado(r.Context(), jidDe(r), p.Estado); err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]string{"estado": strings.ToLower(strings.TrimSpace(p.Estado))})
}

// Vaciar borra todo lo de la bandeja. Exige que el dueño escriba VACIAR:
// una limpieza así no se hace con un click equivocado.
func (c *ControladorBandeja) Vaciar(w http.ResponseWriter, r *http.Request) {
	var entrada struct {
		Palabra   string `json:"palabra"`
		Contactos bool   `json:"contactos"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	if strings.ToUpper(strings.TrimSpace(entrada.Palabra)) != "VACIAR" {
		escribirError(w, http.StatusBadRequest, "escribe VACIAR para confirmar la limpieza")
		return
	}
	resumen, err := c.Bandeja.Vaciar(r.Context(), entrada.Contactos)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"mensajes":       resumen.Mensajes,
		"conversaciones": resumen.Conversaciones,
		"contactos":      resumen.Contactos,
		"tareas":         resumen.Tareas,
		"negocios":       resumen.Negocios,
	})
}

func (c *ControladorBandeja) Pausar(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Pausado *bool  `json:"pausado"`
		Motivo  string `json:"motivo"`
	}
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	pausado := true
	if p.Pausado != nil {
		pausado = *p.Pausado
	}
	if err := c.Bandeja.Pausar(r.Context(), jidDe(r), pausado, p.Motivo); err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]bool{"pausado": pausado})
}

func (c *ControladorBandeja) Fijar(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Fijada *bool `json:"fijada"`
	}
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	fijada := true
	if p.Fijada != nil {
		fijada = *p.Fijada
	}
	if err := c.Bandeja.Fijar(r.Context(), jidDe(r), fijada); err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]bool{"fijada": fijada})
}

func (c *ControladorBandeja) Posponer(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Hasta string `json:"hasta"`
	}
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	var hasta *time.Time
	if strings.TrimSpace(p.Hasta) != "" {
		fecha, err := time.Parse(time.RFC3339, p.Hasta)
		if err != nil {
			escribirError(w, http.StatusBadRequest, "hasta tiene que ser una fecha RFC3339")
			return
		}
		hasta = &fecha
	}
	if err := c.Bandeja.Posponer(r.Context(), jidDe(r), hasta); err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"pospuestoHasta": hasta})
}

func (c *ControladorBandeja) Plantillas(w http.ResponseWriter, r *http.Request) {
	plantillas, err := c.Bandeja.Plantillas(r.Context())
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, plantillas)
}

func (c *ControladorBandeja) CrearPlantilla(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Titulo string `json:"titulo"`
		Texto  string `json:"texto"`
	}
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	plantilla, err := c.Bandeja.CrearPlantilla(r.Context(), p.Titulo, p.Texto)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, plantilla)
}

func (c *ControladorBandeja) BorrarPlantilla(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "id invalido")
		return
	}
	if err := c.Bandeja.BorrarPlantilla(r.Context(), id); err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *ControladorBandeja) AgregarNota(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Texto string `json:"texto"`
	}
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	nota, err := c.Bandeja.AgregarNota(r.Context(), jidDe(r), p.Texto, "dueño")
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, nota)
}

func (c *ControladorBandeja) BorrarNota(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "la nota no es valida")
		return
	}
	if err := c.Bandeja.BorrarNota(r.Context(), jidDe(r), id); err != nil {
		responderErrorBandeja(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorBandeja) GuardarEtiquetas(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Etiquetas []string `json:"etiquetas"`
	}
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	etiquetas, err := c.Bandeja.GuardarEtiquetas(r.Context(), jidDe(r), p.Etiquetas)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"etiquetas": etiquetas})
}

func jidDe(r *http.Request) string {
	return jidDeRuta(r)
}

func enteroDe(bruto string, porDefecto int) int {
	n, err := strconv.Atoi(strings.TrimSpace(bruto))
	if err != nil {
		return porDefecto
	}
	return n
}

func responderErrorBandeja(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrBandejaEstadoInvalido),
		errors.Is(err, servicios.ErrBandejaNotaVacia),
		errors.Is(err, servicios.ErrBandejaNotaMuyLarga),
		errors.Is(err, servicios.ErrBandejaEtiquetaInvalida),
		errors.Is(err, servicios.ErrBandejaFechaInvalida),
		errors.Is(err, servicios.ErrBandejaConversacion),
		errors.Is(err, servicios.ErrBandejaPlantillaInvalida):
		escribirError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, servicios.ErrBandejaPlantillaNoExiste):
		escribirError(w, http.StatusNotFound, "no encontre esa plantilla")
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, repositorios.ErrNotaNoExiste):
		escribirError(w, http.StatusNotFound, "no encontre esa conversacion")
	default:
		escribirError(w, http.StatusInternalServerError, err.Error())
	}
}

// CrearNegocio abre un negocio para el contacto de esta conversacion. Quien
// llama solo pone el titulo: el embudo y la etapa los pone el sistema.
func (c *ControladorBandeja) CrearNegocio(w http.ResponseWriter, r *http.Request) {
	if c.Ventas == nil {
		escribirError(w, http.StatusNotImplemented, "sin servicio de ventas")
		return
	}
	var entrada struct {
		Titulo        string `json:"titulo"`
		ValorCentavos *int64 `json:"valorCentavos"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	negocio, err := c.Ventas.CrearDesdeConversacion(r.Context(), jidDe(r), entrada.Titulo, entrada.ValorCentavos)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusCreated, map[string]any{
		"ok":      true,
		"negocio": negocio.Titulo,
		"id":      negocio.ID,
		"uuid":    negocio.UUID.String(),
	})
}

// EnLote aplica una acción a varias conversaciones. Devuelve cuántas cambiaron
// y cuáles no: un lote que falla a la mitad en silencio es peor que no hacerlo.
func (c *ControladorBandeja) EnLote(w http.ResponseWriter, r *http.Request) {
	if c.Bandeja == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin bandeja")
		return
	}
	var entrada struct {
		Accion string   `json:"accion"`
		Chats  []string `json:"chats"`
		Valor  string   `json:"valor"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	resultado, err := c.Bandeja.EnLote(r.Context(), entrada.Accion, entrada.Chats, entrada.Valor)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, resultado)
}

// Reenviar copia un mensaje de este chat a otro.
func (c *ControladorBandeja) Reenviar(w http.ResponseWriter, r *http.Request) {
	if c.Bandeja == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin bandeja")
		return
	}
	var entrada struct {
		MensajeID int64  `json:"mensajeId"`
		Destino   string `json:"destino"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	msgID, err := c.Bandeja.Reenviar(r.Context(), jidDe(r), entrada.MensajeID, entrada.Destino)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"msgId": msgID})
}

// Sugerencia propone una respuesta para el chat, sin enviarla.
func (c *ControladorBandeja) Sugerencia(w http.ResponseWriter, r *http.Request) {
	if c.Bandeja == nil || c.Agentes == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin sugerencias")
		return
	}
	chatJID := jidDe(r)
	detalle, err := c.Bandeja.Detalle(r.Context(), chatJID, 30, 0)
	if err != nil {
		responderErrorBandeja(w, err)
		return
	}
	transcripcion := servicios.TranscripcionDelChat(detalle.Mensajes, 15)
	sugerencia, err := c.Agentes.Sugerir(r.Context(), chatJID, transcripcion)
	if err != nil {
		escribirError(w, http.StatusBadGateway, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, sugerencia)
}
