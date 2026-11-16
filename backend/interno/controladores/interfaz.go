// controlador de la interfaz: los endpoints que habla el react portado de
// nod. no es una api nueva: traduce las tablas de ros al contrato que la
// interfaz ya espera (shared/contracts.ts), para no reescribir la interfaz.
//
// los nombres van en ingles porque son los que pide el cliente; el resto del
// proyecto sigue en español (§0).
package controladores

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// ControladorInterfaz sirve el chat web tal como lo espera la interfaz.
type ControladorInterfaz struct {
	Repo   *repositorios.RepoAgente
	Turnos *servicios.ServicioTurnos
	Difusor *servicios.Difusor
	// OwnerID es de quien es el hilo web
	OwnerID string
	// Token es el mismo que protege la api; se usa solo para la cookie de
	// desarrollo
	Token string
	// Proveedor y Modelo son los que la interfaz muestra en el aviso de
	// modelo. LLMListo decide si el chat deja escribir.
	Proveedor string
	Modelo    string
	LLMListo  bool
	// ModoDev habilita POST /api/dev/entrar, que reparte el token en una
	// cookie. nunca debe estar encendido en produccion
	ModoDev bool
}

// Rutas son las peticiones cortas. /api/events no esta aqui: es SSE y el
// timeout del grupo lo cortaria a los 30 s.
func (c *ControladorInterfaz) Rutas(r chi.Router) {
	r.Get("/api/session", c.Sesion)
	r.Get("/api/state", c.Estado)
	r.Get("/api/messages", c.Mensajes)
	r.Post("/api/messages", c.Enviar)
	r.Post("/api/thread/stop", c.Detener)
}

// RutasPublicas monta lo que va fuera del candado del token.
//
// solo la entrada de desarrollo: si estuviera protegida, no serviria para
// nada, porque su proposito es justamente entregar el token.
func (c *ControladorInterfaz) RutasPublicas(r chi.Router) {
	if !c.ModoDev {
		return
	}
	r.Post("/api/dev/entrar", c.Entrar)
	r.Get("/api/dev/entrar", c.Entrar)
}

// RutasStream monta el SSE, en el grupo sin timeout.
func (c *ControladorInterfaz) RutasStream(r chi.Router) {
	r.Get("/api/events", c.Eventos)
}

// --- formas del contrato de la interfaz ---

// mensajeUI es un mensaje como lo pinta la interfaz.
type mensajeUI struct {
	ID          string        `json:"id"`
	Role        string        `json:"role"`
	Text        string        `json:"text"`
	TurnID      *string       `json:"turnId"`
	CreatedAt   string        `json:"createdAt"`
	Attachments []any         `json:"attachments"`
}

// turnoUI es un turno como lo espera la interfaz.
type turnoUI struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	Source     string  `json:"source"`
	CreatedAt  string  `json:"createdAt"`
	FinishedAt *string `json:"finishedAt"`
	Error      *string `json:"error"`
}

// estadoUI es /api/state: la foto completa de la conversacion.
type estadoUI struct {
	ThreadID   string                 `json:"threadId"`
	Messages   []mensajeUI            `json:"messages"`
	Turns      []turnoUI              `json:"turns"`
	Tasks      []any                  `json:"tasks"`
	Activity   []any                  `json:"activity"`
	Configuration map[string]any      `json:"configuration"`
}

// conversacion carga el hilo web del dueno y sus mensajes.
func (c *ControladorInterfaz) conversacion(ctx context.Context) (modelos.Hilo, []mensajeUI, []turnoUI, error) {
	owner := c.dueno()
	hilo, err := c.Repo.HiloDeChat(ctx, owner, repositorios.ChatWeb(owner))
	if err != nil {
		return modelos.Hilo{}, nil, nil, err
	}

	filas, err := c.Repo.MensajesDelHilo(ctx, hilo.ID, 150)
	if err != nil {
		return hilo, nil, nil, err
	}

	mensajes := make([]mensajeUI, 0, len(filas))
	for _, m := range filas {
		mensajes = append(mensajes, mensajeUI{
			ID:          fmt.Sprintf("%d", m.ID),
			Role:        m.Papel,
			Text:        m.Texto,
			TurnID:      m.TurnoID,
			CreatedAt:   m.Creado.UTC().Format(time.RFC3339Nano),
			Attachments: []any{},
		})
	}

	turnos, err := c.Repo.TurnosDelHilo(ctx, hilo.ID, 50)
	if err != nil {
		return hilo, mensajes, nil, err
	}
	lista := make([]turnoUI, 0, len(turnos))
	for _, t := range turnos {
		lista = append(lista, turnoUI{
			ID:        fmt.Sprintf("%d", t.ID),
			Status:    estadoUIdeTurno(t.Estado),
			Source:    fuenteUIdeTurno(t.Origen),
			CreatedAt: t.Creado.UTC().Format(time.RFC3339Nano),
			FinishedAt: fechaUI(t.Terminado),
			Error:     textoOPC(t.Error),
		})
	}
	return hilo, mensajes, lista, nil
}

func (c *ControladorInterfaz) dueno() string {
	if c.OwnerID != "" {
		return c.OwnerID
	}
	return "dueno"
}

// Entrar pone la cookie del token y redirige al chat.
//
// existe porque el react portado de nod no sabe de tokens: en nod la sesion
// es una cookie. sin esto habria que reescribir su capa de red entera solo
// para pasar un bearer. solo se monta con ROS_MODO_DEV=true, para que en
// produccion no haya una puerta abierta que reparte el token.
func (c *ControladorInterfaz) Entrar(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "ros_token",
		Value:    c.Token,
		Path:     "/",
		HttpOnly: true,
		// no es una cookie de sesion: sobrevive al reinicio del navegador
		// porque en desarrollo no queremos volver a entrar cada vez
		MaxAge: 30 * 24 * 60 * 60,
		// el navegador no la manda entre sitios distintos, pero sin secure
		// en http://localhost no la guardaria
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	// si es una visita del navegador, de vuelta a la interfaz
	if r.Method == http.MethodGet {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// configuracionUI dice si el modelo esta listo.
//
// sin esto la interfaz cree que hay que elegir modelo y tapa el compositor
// con "Choose a model to start chatting": el chat se ve pero no se puede
// escribir. llmReady es lo unico que decide si se pinta el aviso.
func (c *ControladorInterfaz) configuracionUI() map[string]any {
	return map[string]any{
		"provider":                 c.Proveedor,
		"model":                    c.Modelo,
		"llmReady":                 c.LLMListo,
		"modelReconnect":           false,
		"integrationsReady":        false,
		"conversationResetEnabled": true,
	}
}

// Sesion sirve GET /api/session.
//
// ros es de un solo dueno y no tiene cuentas: la interfaz portada pregunta
// quien eres antes de pintar nada, y la respuesta honesta es "el dueno".
// devolver null dejaria la interfaz en la pantalla de entrar.
func (c *ControladorInterfaz) Sesion(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":        c.dueno(),
			"name":      "Ros",
			"email":     nil,
			"avatarUrl": nil,
		},
		"settings": map[string]any{
			"theme":               "system",
			"onboardingCompleted": true,
			"usageData":           false,
			"traces":              false,
		},
		"capabilities": map[string]any{
			"developer":    false,
			"traces":       false,
			"updatesEmail": false,
		},
	})
}

// Estado sirve GET /api/state.
func (c *ControladorInterfaz) Estado(w http.ResponseWriter, r *http.Request) {
	hilo, mensajes, turnos, err := c.conversacion(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la conversacion: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, estadoUI{
		ThreadID:      hilo.UUID.String(),
		Messages:      mensajes,
		Turns:         turnos,
		Tasks:         []any{},
		Activity:      []any{},
		Configuration: c.configuracionUI(),
	})
}

// Mensajes sirve GET /api/messages (paginacion hacia atras).
func (c *ControladorInterfaz) Mensajes(w http.ResponseWriter, r *http.Request) {
	_, mensajes, _, err := c.conversacion(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer los mensajes: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"messages": mensajes,
		"hasMore":  false,
	})
}

// Enviar sirve POST /api/messages: guarda lo que escribio el dueno y encola un
// turno. responde con lo que la interfaz necesita para pintar el optimista.
func (c *ControladorInterfaz) Enviar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ThreadID        string `json:"threadId"`
		ClientMessageID string `json:"clientMessageId"`
		Text            string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	texto := strings.TrimSpace(in.Text)
	if texto == "" {
		escribirError(w, http.StatusBadRequest, "el mensaje esta vacio")
		return
	}

	ctx := r.Context()
	owner := c.dueno()
	hilo, err := c.Repo.HiloDeChat(ctx, owner, repositorios.ChatWeb(owner))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude abrir el hilo: "+err.Error())
		return
	}

	// el mensaje del dueno se guarda ya, para que la interfaz lo vea aunque
	// el turno tarde o falle
	msg, err := c.Repo.AgregarMensajeAlHilo(ctx, hilo.ID, "user", texto, nil)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar el mensaje: "+err.Error())
		return
	}

	if c.Turnos == nil {
		escribirError(w, http.StatusServiceUnavailable, "el agente no esta corriendo")
		return
	}

	turnoID, _, err := c.Turnos.EncolarWeb(ctx, hilo, texto, msg.ID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude encolar el turno: "+err.Error())
		return
	}

	// avisar a la interfaz de que hay algo nuevo que leer
	c.publicarRefresh(hilo.UUID.String())

	// messageId devuelve el id que mando la interfaz, no el de la base. la
	// interfaz pinta un globo optimista con su propio id y comprueba que le
	// devuelvan el mismo; si no coincide, borra el globo y avisa de que el
	// mensaje no se pudo confirmar, aunque el turno si corrio
	idConfirmado := in.ClientMessageID
	if idConfirmado == "" {
		idConfirmado = fmt.Sprintf("%d", msg.ID)
	}

	escribirJSON(w, http.StatusOK, map[string]any{
		"threadId":  hilo.UUID.String(),
		"turnId":    fmt.Sprintf("%d", turnoID),
		"messageId": idConfirmado,
	})
}

// Detener sirve POST /api/thread/stop.
func (c *ControladorInterfaz) Detener(w http.ResponseWriter, r *http.Request) {
	owner := c.dueno()
	hilo, err := c.Repo.HiloDeChat(r.Context(), owner, repositorios.ChatWeb(owner))
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude abrir el hilo: "+err.Error())
		return
	}
	if err := c.Repo.CancelarPendientes(r.Context(), hilo.ID); err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Eventos sirve GET /api/events: SSE con el protocolo que espera la interfaz.
func (c *ControladorInterfaz) Eventos(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		escribirError(w, http.StatusInternalServerError, "sin streaming")
		return
	}
	if c.Difusor == nil {
		escribirError(w, http.StatusServiceUnavailable, "sin difusor")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	eventos, baja := c.Difusor.Suscribir()
	defer baja()

	// la interfaz usa onmessage, no on<evento>: por eso todo va sin "event:"
	latido := time.NewTicker(20 * time.Second)
	defer latido.Stop()
	limite := time.NewTimer(30 * time.Minute)
	defer limite.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case cuerpo, vivo := <-eventos:
			if !vivo {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", cuerpo)
			flusher.Flush()
		case <-latido.C:
			fmt.Fprint(w, ": latido\n\n")
			flusher.Flush()
		case <-limite.C:
			return
		}
	}
}

func (c *ControladorInterfaz) publicarRefresh(threadID string) {
	if c.Difusor == nil {
		return
	}
	c.Difusor.Publicar(servicios.Difusion{
		Tipo: "refresh",
		Dato: map[string]any{"type": "refresh", "threadId": threadID},
	})
}

// --- traducciones al vocabulario de la interfaz ---

// los estados de la interfaz son TurnStatus en shared/contracts.ts:
// queued | running | succeeded | waiting | failed | cancelled
func estadoUIdeTurno(estado string) string {
	switch estado {
	case modelos.TurnoHecho:
		return "succeeded"
	case modelos.TurnoFallido:
		return "failed"
	case modelos.TurnoCorriendo:
		return "running"
	case modelos.TurnoCancelado:
		return "cancelled"
	case modelos.TurnoEsperando:
		return "waiting"
	}
	return "queued"
}

func fuenteUIdeTurno(origen string) string {
	switch origen {
	case "programado":
		return "schedule"
	case "manual":
		return "user"
	}
	return "user"
}

func fechaUI(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

func textoOPC(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// silenciar el import si algun dia sobra
var _ = errors.New
