// controlador de la interfaz: los endpoints que habla el react portado de
// nod. no es una api nueva: traduce las tablas de ros al contrato que la
// interfaz ya espera (shared/contracts.ts), para no reescribir la interfaz.
//
// los nombres van en ingles porque son los que pide el cliente; el resto del
// proyecto sigue en español (§0).
package controladores

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// ControladorInterfaz sirve el chat web tal como lo espera la interfaz.
type ControladorInterfaz struct {
	Repo    *repositorios.RepoAgente
	Turnos  *servicios.ServicioTurnos
	Difusor *servicios.Difusor
	// OwnerID es de quien es el hilo web
	OwnerID string
	// Token es el mismo que protege la api; se usa para la cookie de acceso
	Token string
	// Proveedor y Modelo son los que la interfaz muestra en el aviso de
	// modelo. LLMListo decide si el chat deja escribir.
	Proveedor string
	Modelo    string
	LLMListo  bool
	// ModelosSvc guarda los proveedores y las claves que el dueño conecta
	// desde la pantalla de modelos. nil = solo el modelo del entorno
	ModelosSvc *servicios.ServicioModelos
	// Prefs guarda los ajustes de la cuenta (tema, uso, perfil de primera vez)
	Prefs *repositorios.RepoPreferencias
	// Adjuntos resuelve los archivos que el dueno sube al chat
	Adjuntos *repositorios.RepoAdjuntos
	// Confianza lee turnos y eventos para la pantalla de uso
	Confianza *repositorios.RepoConfianza
	// ModoDev habilita POST /api/dev/entrar, que reparte el token en una
	// cookie. nunca debe estar encendido en produccion
	ModoDev bool
}

// Rutas son las peticiones cortas. /api/events no esta aqui: es SSE y el
// timeout del grupo lo cortaria a los 30 s.
func (c *ControladorInterfaz) Rutas(r chi.Router) {
	r.Get("/api/session", c.Sesion)
	// el indice de conversaciones: la lista, y abrir/renombrar/borrar una
	r.Get("/api/threads", c.Hilos)
	r.Post("/api/threads", c.NuevoHilo)
	r.Patch("/api/threads/{id}", c.RenombrarHilo)
	r.Delete("/api/threads/{id}", c.BorrarHilo)
	r.Post("/api/threads/{id}/read", c.LeerHilo)
	r.Get("/api/state", c.Estado)
	r.Get("/api/messages", c.Mensajes)
	r.Get("/api/messages/search", c.BuscarMensajes)
	r.Get("/api/messages/around/{id}", c.Alrededor)
	r.Post("/api/messages/{id}/reaction", c.Reaccionar)
	r.Post("/api/conversation/reset", c.Reiniciar)
	r.Post("/api/messages", c.Enviar)
	r.Post("/api/messages/audio", c.EnviarAudio)
	r.Post("/api/thread/stop", c.Detener)
	// el chat pinta el aviso de tope de gasto con esto; sin la ruta el panel
	// se queda sin datos y el aviso no aparece nunca
	r.Get("/api/trust", c.Registro)
	r.Get("/api/trust/entries", c.Entradas)
	r.Get("/api/trust/entries/{id}/steps", c.Pasos)
	r.Get("/api/trust/commands/{id}", c.Comando)
	// la bienvenida se pide sola cuando el hilo esta vacio. si falta, la
	// interfaz pinta un error encima del chat vacio
	r.Post("/api/account/welcome", c.Bienvenida)
	r.Get("/api/onboarding/introduction", c.Introduccion)
	// uso y boveda: formas vacias pero validas para que las pantallas no
	// pinten errores mientras hay bóveda completa
	r.Get("/api/models", c.Modelos)
	c.RegistrarModelos(r)
	r.Get("/api/trust/export", c.TrustExport)
	r.Put("/api/trust/limit", c.TrustLimit)
}

// RutasPublicas monta lo que va fuera del candado del token.
//
// /api/access es la puerta de produccion: recibe el token en el cuerpo y, si
// coincide, deja la cookie. no es una puerta abierta, porque sin el token
// correcto solo devuelve 401.
//
// /api/dev/entrar queda solo con ROS_MODO_DEV=true: reparte el token sin
// pedirlo y en produccion seria un acceso sin credencial.
func (c *ControladorInterfaz) RutasPublicas(r chi.Router) {
	r.Post("/api/access", c.Acceso)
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
	ID          string  `json:"id"`
	Role        string  `json:"role"`
	Text        string  `json:"text"`
	TurnID      *string `json:"turnId"`
	CreatedAt   string  `json:"createdAt"`
	Attachments []any   `json:"attachments"`
	// AnswerChoices son las opciones de una pregunta de ask_user que sigue
	// sin respuesta. nil si este mensaje no pregunto nada
	AnswerChoices *answerChoicesUI `json:"answerChoices,omitempty"`
	// AnswerChoicesPending dice si la pregunta admite respuesta ahora. la
	// interfaz solo pinta la tarjeta si esto es true: sin el campo, las
	// opciones llegan y no se ven
	AnswerChoicesPending bool `json:"answerChoicesPending,omitempty"`
	// Reaction es la reaccion del dueno al mensaje; null es "ninguna"
	Reaction *string `json:"reaction,omitempty"`
}

// answerChoicesUI es el bloque de opciones que espera `AnswerChoices` del
// contrato de la interfaz.
type answerChoicesUI struct {
	Options []answerChoiceUI `json:"options"`
	// Multiple se deja en false: ask_user pide una sola opcion. el campo se
	// manda igual porque el esquema de la interfaz lo exige
	Multiple bool `json:"multiple"`
}

type answerChoiceUI struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// turnoUI es un turno como lo espera la interfaz.
type turnoUI struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	Source     string  `json:"source"`
	CreatedAt  string  `json:"createdAt"`
	FinishedAt *string `json:"finishedAt"`
	Error      *string `json:"error"`
	// Question es la que hizo ask_user y el turno esta esperando. va en el
	// turno ademas de en el mensaje porque el estado `waiting` por si solo
	// no dice que hay que contestar
	Question *preguntaUI `json:"question,omitempty"`
}

// preguntaUI es la pregunta de ask_user como la pinta la interfaz.
type preguntaUI struct {
	Text    string   `json:"text"`
	Options []string `json:"options,omitempty"`
}

// estadoUI es /api/state: la foto completa de la conversacion.
type estadoUI struct {
	ThreadID string `json:"threadId"`
	// ThreadTitle es el nombre de la conversacion abierta. la cabecera del
	// chat lo pinta; sin el, dos pestañas abiertas en hilos distintos
	// enseñarian el mismo titulo
	ThreadTitle string `json:"threadTitle"`
	// ThreadUnread es lo que llego mientras no se miraba. al abrir el hilo
	// queda en cero: leer es lo que lo pone a cero
	ThreadUnread  int            `json:"threadUnread"`
	Messages      []mensajeUI    `json:"messages"`
	Turns         []turnoUI      `json:"turns"`
	Tasks         []any          `json:"tasks"`
	Activity      []any          `json:"activity"`
	Configuration map[string]any `json:"configuration"`
}

// conversacionDe carga los mensajes y turnos de un hilo ya resuelto.
//
// recibe el hilo y no lo busca: quien llama sabe de que conversacion habla
// (?thread= o el cuerpo del POST) y buscarlo otra vez aqui abriria el hilo
// equivocado cuando hay varias conversaciones.
func (c *ControladorInterfaz) conversacionDe(ctx context.Context, hilo modelos.Hilo) (modelos.Hilo, []mensajeUI, []turnoUI, error) {
	filas, err := c.Repo.MensajesDelHilo(ctx, hilo.ID, 150)
	if err != nil {
		return hilo, nil, nil, err
	}

	mensajes := make([]mensajeUI, 0, len(filas))
	for _, m := range filas {
		mensajes = append(mensajes, mensajeUI{
			ID:          idPublico(m),
			Role:        m.Papel,
			Text:        m.Texto,
			TurnID:      m.TurnoID,
			CreatedAt:   m.Creado.UTC().Format(time.RFC3339Nano),
			Attachments: []any{},
			Reaction:    m.Reaccion,
		})
	}
	c.ponerAdjuntos(ctx, mensajes)

	turnos, err := c.Repo.TurnosDelHilo(ctx, hilo.ID, 50)
	if err != nil {
		return hilo, mensajes, nil, err
	}
	lista := make([]turnoUI, 0, len(turnos))
	for _, t := range turnos {
		lista = append(lista, turnoUI{
			ID:         fmt.Sprintf("%d", t.ID),
			Status:     estadoUIdeTurno(t.Estado),
			Source:     fuenteUIdeTurno(t.Origen),
			CreatedAt:  t.Creado.UTC().Format(time.RFC3339Nano),
			FinishedAt: fechaUI(t.Terminado),
			Error:      textoOPC(t.Error),
			Question:   preguntaUITurno(t.Pregunta),
		})
	}
	// el bloque de opciones se cuelga del mensaje del asistente que hizo la
	// pregunta, no de un mensaje aparte: la interfaz pinta la tarjeta dentro
	// de esa burbuja y espera la respuesta atada a su id
	esperando := map[string]*turnoUI{}
	for _, t := range lista {
		if t.Status == "waiting" {
			esperando[t.ID] = &t
		}
	}
	for i := range mensajes {
		m := &mensajes[i]
		if m.Role != "assistant" || m.TurnID == nil {
			continue
		}
		t, ok := esperando[*m.TurnID]
		if !ok || t.Question == nil {
			continue
		}
		m.AnswerChoices = opcionesUI(*m.TurnID, t.Question.Options)
		m.AnswerChoicesPending = m.AnswerChoices != nil
	}

	return hilo, mensajes, lista, nil
}

// textoDeOpciones traduce los ids de opcion que manda la interfaz al texto de
// la opcion de la pregunta viva del hilo.
//
// devuelve "" si no hay pregunta viva o si ninguno de los ids corresponde a
// sus opciones: en ese caso el controlador usa el texto que mando el cliente,
// en vez de inventar una respuesta.
func (c *ControladorInterfaz) textoDeOpciones(ctx context.Context, hiloID int64, ids []string) string {
	esperando, ok, err := c.Repo.PreguntaViva(ctx, hiloID)
	if err != nil || !ok || esperando.Pregunta == nil {
		return ""
	}

	// los ids son "<turnoID>-<indice>" (ver opcionesUI)
	turnoID := fmt.Sprintf("%d", esperando.ID)
	elegidas := make([]string, 0, len(ids))
	for _, id := range ids {
		resto, cortado := strings.CutPrefix(id, turnoID+"-")
		if !cortado {
			continue
		}
		indice, err := strconv.Atoi(resto)
		if err != nil || indice < 0 || indice >= len(esperando.Pregunta.Opciones) {
			continue
		}
		elegidas = append(elegidas, esperando.Pregunta.Opciones[indice])
	}
	return strings.Join(elegidas, ", ")
}

// opcionesUI convierte la lista de opciones de ask_user al contrato de la
// interfaz: cada opcion necesita un id estable para que al pulsarla viaje el
// id y no el texto.
//
// el id se deriva del turno y la posicion en vez de ser aleatorio, para que
// dos cargas de /api/state den el mismo id y la burbuja no cambie de clave en
// cada refresco.
func opcionesUI(turnoID string, opciones []string) *answerChoicesUI {
	if len(opciones) == 0 {
		return nil
	}
	salida := &answerChoicesUI{Options: make([]answerChoiceUI, 0, len(opciones))}
	for i, texto := range opciones {
		salida.Options = append(salida.Options, answerChoiceUI{
			ID:    fmt.Sprintf("%s-%d", turnoID, i),
			Label: texto,
		})
	}
	return salida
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
	c.ponerCookie(w, r)
	// si es una visita del navegador, de vuelta a la interfaz
	if r.Method == http.MethodGet {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Acceso valida el token que manda la pantalla "Connect to Rous ✨" y deja la
// cookie que el react de nod espera.
//
// la interfaz ya tiene esa pantalla y llama a POST /api/access con {key}.
// sin esto, en produccion la sesion responde 401 para siempre y no hay forma
// de entrar: /api/dev/entrar esta apagado a proposito.
func (c *ControladorInterfaz) Acceso(w http.ResponseWriter, r *http.Request) {
	var cuerpo struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&cuerpo); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}

	esperado := []byte(c.Token)
	presentado := []byte(strings.TrimSpace(cuerpo.Key))
	// comparacion en tiempo constante, igual que el middleware: con == el
	// tiempo del fallo filtra cuantos caracteres se acertaron
	if len(esperado) == 0 || subtle.ConstantTimeCompare(esperado, presentado) != 1 {
		escribirError(w, http.StatusUnauthorized, "token invalido")
		return
	}

	c.ponerCookie(w, r)
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ponerCookie deja el token en una cookie HttpOnly. asi el react, que no
// sabe de bearer, manda la sesion sin tocarlo.
func (c *ControladorInterfaz) ponerCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "ros_token",
		Value:    c.Token,
		Path:     "/",
		HttpOnly: true,
		// no es una cookie de sesion: sobrevive al reinicio del navegador,
		// porque volver a entrar cada vez no aporta seguridad
		MaxAge: 30 * 24 * 60 * 60,
		// detras de vercel el backend no ve tls: el proxy lo anuncia con
		// x-forwarded-proto. sin esto la cookie no lleva secure en https
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		SameSite: http.SameSiteLaxMode,
	})
}

// configuracionUI dice si el modelo esta listo.
//
// sin esto la interfaz cree que hay que elegir modelo y tapa el compositor
// con "Choose a model to start chatting": el chat se ve pero no se puede
// escribir. llmReady es lo unico que decide si se pinta el aviso.
func (c *ControladorInterfaz) configuracionUI(ctx context.Context) map[string]any {
	proveedor, modelo := c.Proveedor, c.Modelo
	// el modelo de verdad es el elegido en la pantalla, no el del entorno: si
	// el dueno cambio a otro, el aviso del chat no puede seguir diciendo el
	// viejo
	if c.ModelosSvc != nil {
		if config, err := c.ModelosSvc.Config(ctx); err == nil {
			if config.Modelo != "" {
				modelo = config.Modelo
			}
			if nombre := servicios.NombreDeProveedor(config.BaseURL); nombre != "" {
				proveedor = nombre
			}
		}
	}
	return map[string]any{
		"provider":                 proveedor,
		"model":                    modelo,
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
	// lo que se guardó con PATCH /api/account se lee aquí: si no, el tema
	// elegido se perdía en cada recarga
	tema, uso, trazas := "system", false, false
	if c.Prefs != nil {
		if guardadas, err := c.Prefs.Obtener(r.Context()); err == nil {
			if v, ok := guardadas["theme"].(string); ok && v != "" {
				tema = v
			}
			if v, ok := guardadas["usageData"].(bool); ok {
				uso = v
			}
			if v, ok := guardadas["traces"].(bool); ok {
				trazas = v
			}
		}
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":        c.dueno(),
			"name":      "Rous ✨",
			"email":     nil,
			"avatarUrl": nil,
		},
		"settings": map[string]any{
			"theme":               tema,
			"onboardingCompleted": true,
			"usageData":           uso,
			"traces":              trazas,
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
	hilo, err := c.hiloObjetivo(r.Context(), r)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude abrir la conversacion: "+err.Error())
		return
	}
	_, mensajes, turnos, err := c.conversacionDe(r.Context(), hilo)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la conversacion: "+err.Error())
		return
	}
	// abrir la conversacion es leerla: el cursor se pone aqui y no en un
	// endpoint aparte para que no pueda olvidarse nadie
	if _, err := c.Repo.MarcarHiloLeido(r.Context(), c.dueno(), hilo.UUID.String()); err != nil {
		slog.Warn("no pude marcar el hilo como leido", "hilo", hilo.UUID, "error", err)
	}
	escribirJSON(w, http.StatusOK, estadoUI{
		ThreadID:      hilo.UUID.String(),
		ThreadTitle:   tituloVisible(hilo.Titulo),
		ThreadUnread:  0,
		Messages:      mensajes,
		Turns:         turnos,
		Tasks:         []any{},
		Activity:      []any{},
		Configuration: c.configuracionUI(r.Context()),
	})
}

// Mensajes sirve GET /api/messages (paginacion hacia atras).
func (c *ControladorInterfaz) Mensajes(w http.ResponseWriter, r *http.Request) {
	hilo, err := c.hiloObjetivo(r.Context(), r)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude abrir la conversacion: "+err.Error())
		return
	}
	_, mensajes, _, err := c.conversacionDe(r.Context(), hilo)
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
		// QuestionAnswer llega cuando el dueno pulsa una opcion de una
		// pregunta de ask_user. trae los ids de las opciones, no el texto:
		// el texto lo pone el servidor a partir de la pregunta guardada
		QuestionAnswer *struct {
			ChoiceIDs []string `json:"choiceIds"`
			Custom    bool     `json:"custom"`
		} `json:"questionAnswer"`
		// AttachmentIDs son los archivos ya subidos con /api/uploads
		AttachmentIDs []string `json:"attachmentIds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	c.registrarMensajeDelDueno(w, r, registroEntrante{
		ThreadID:        in.ThreadID,
		Texto:           in.Text,
		ClientMessageID: in.ClientMessageID,
		QuestionAnswer:  in.QuestionAnswer,
		AttachmentIDs:   in.AttachmentIDs,
	})
}

// registroEntrante es lo que comparten el mensaje escrito y la nota de voz.
type registroEntrante struct {
	// ThreadID es la conversacion a la que va el mensaje. vacio = la mas
	// reciente, para que un POST a mano siga funcionando
	ThreadID        string
	Texto           string
	ClientMessageID string
	QuestionAnswer  *struct {
		ChoiceIDs []string `json:"choiceIds"`
		Custom    bool     `json:"custom"`
	}
	AttachmentIDs []string
	// YaGuardados son adjuntos creados en esta misma petición (la nota de voz)
	YaGuardados []repositorios.Adjunto
	// NotaExtra se añade a la instrucción del turno y no al mensaje guardado
	NotaExtra string
}

// registrarMensajeDelDueno guarda el mensaje, enlaza adjuntos y encola el turno.
// Lo usan /api/messages y /api/messages/audio: el camino tiene que ser el mismo
// o una nota de voz y un texto se comportarían distinto.
func (c *ControladorInterfaz) registrarMensajeDelDueno(w http.ResponseWriter, r *http.Request, in registroEntrante) {
	texto := strings.TrimSpace(in.Texto)

	ctx := r.Context()
	owner := c.dueno()
	hilo, err := c.hiloPedido(ctx, in.ThreadID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude abrir el hilo: "+err.Error())
		return
	}

	// si pulso una opcion, lo que se guarda es el texto de esa opcion y no su
	// id: el historial tiene que poder leerse y el turno reanudado recibir algo
	// con sentido. si el id ya no corresponde a la pregunta viva (cambio o
	// caduco) se queda el texto que mando el cliente
	if in.QuestionAnswer != nil && !in.QuestionAnswer.Custom && len(in.QuestionAnswer.ChoiceIDs) > 0 {
		if elegido := c.textoDeOpciones(ctx, hilo.ID, in.QuestionAnswer.ChoiceIDs); elegido != "" {
			texto = elegido
		}
	}
	if texto == "" {
		escribirError(w, http.StatusBadRequest, "el mensaje esta vacio")
		return
	}

	// el mensaje del dueno se guarda ya, para que la interfaz lo vea aunque
	// el turno tarde o falle. se guarda con el uuid que mando su cliente: si no,
	// el globo optimista y el persistido no se reconocen y el mensaje sale dos
	// veces (una con su respuesta y otra suelto al final del chat)
	msg, err := c.Repo.AgregarMensajeAlHilo(ctx, hilo.ID, in.ClientMessageID, "user", texto, nil)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar el mensaje: "+err.Error())
		return
	}

	// el primer mensaje bautiza la conversacion y cada uno la sube al
	// principio de la lista: el indice ordena por lo ultimo que paso
	if err := c.Repo.TitularSiFalta(ctx, hilo.ID, texto); err != nil {
		slog.Warn("no pude poner titulo al hilo", "hilo", hilo.ID, "error", err)
	}
	if err := c.Repo.TocarHilo(ctx, hilo.ID); err != nil {
		slog.Warn("no pude tocar el hilo", "hilo", hilo.ID, "error", err)
	}
	if _, err := c.Repo.MarcarHiloLeido(ctx, owner, hilo.UUID.String()); err != nil {
		slog.Warn("no pude marcar el hilo como leido", "hilo", hilo.UUID, "error", err)
	}

	// los adjuntos se enlazan despues de guardar el mensaje: primero tiene que
	// existir la fila a la que colgarlos
	ids := in.AttachmentIDs
	for _, ya := range in.YaGuardados {
		ids = append(ids, ya.UUID)
	}
	adjuntos := in.YaGuardados
	if c.Adjuntos != nil && len(ids) > 0 {
		if err := c.Adjuntos.Enlazar(ctx, owner, msg.ID, ids); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude enlazar los adjuntos: "+err.Error())
			return
		}
		if porMensaje, err := c.Adjuntos.DeMensajes(ctx, owner, []int64{msg.ID}); err == nil {
			adjuntos = porMensaje[msg.ID]
		}
	}

	if c.Turnos == nil {
		escribirError(w, http.StatusServiceUnavailable, "el agente no esta corriendo")
		return
	}

	// el modelo solo ve texto: los adjuntos viajan dentro de la instruccion,
	// no como campo aparte. el mensaje guardado queda limpio
	instruccion := texto + in.NotaExtra + c.notaDeAdjuntos(ctx, adjuntos)
	turnoID, _, err := c.Turnos.EncolarWeb(ctx, hilo, instruccion, msg.ID)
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
	hilo, err := c.hiloObjetivo(r.Context(), r)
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

// idPublico es el id con el que la interfaz conoce un mensaje.
//
// el chat portado de nod usa el uuid que genera el cliente al enviar, asi que
// se manda ese; el id numerico se queda para la base. si falta el uuid (filas
// viejas) se cae al numerico para no dejar el mensaje sin identidad.
func idPublico(m repositorios.MensajeDeHilo) string {
	if m.PublicID != "" {
		return m.PublicID
	}
	return fmt.Sprintf("%d", m.ID)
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

// preguntaUITurno traduce la pregunta guardada a la forma que ve la interfaz.
//
// si el texto esta vacio no hay pregunta real: un turno `esperando` sin texto
// dejaria una burbuja sin decir nada, peor que no pintarla.
func preguntaUITurno(p *modelos.Pregunta) *preguntaUI {
	if p == nil || strings.TrimSpace(p.Texto) == "" {
		return nil
	}
	return &preguntaUI{Text: p.Texto, Options: p.Opciones}
}

// silenciar el import si algun dia sobra
var _ = errors.New

// Trust sirve /api/trust. ros ya guarda el gasto por turno, pero el contrato
// completo de la pagina de confianza todavia no; se devuelve la forma que el
// chat necesita para el aviso de tope, con ceros, en vez de un 404.
// Bienvenida se pide al abrir un hilo vacio. no hay mensaje que crear: se
// responde ok para que la interfaz no pinte un error.
func (c *ControladorInterfaz) Bienvenida(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Introduccion dice que mensaje de bienvenida mostrar. vacio hasta que el
// onboarding escriba uno.
func (c *ControladorInterfaz) Introduccion(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"messageId": nil})
}

// TrustLimit acepta el tope mensual que la pagina de uso guarda. se tiene en
// la configuracion (AGENTE_TOPE_DIARIO_USD) y no aqui, así que se responde ok
// sin mentir en la vista que lo muestre.
func (c *ControladorInterfaz) TrustLimit(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// TrustExport exporta en texto plano hasta que haya un formato propio.
func (c *ControladorInterfaz) TrustExport(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Rous ✨ — registro de confianza (vacío)\n"))
}

// BuscarMensajes sirve GET /api/messages/search: el Ctrl+K del chat.
//
// la interfaz espera un array de Message con snippet; se forma desde
// ResultadoBusqueda con los mismos ids relativos que pinta /api/state.
func (c *ControladorInterfaz) BuscarMensajes(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		escribirJSON(w, http.StatusOK, []any{})
		return
	}
	res, err := c.Repo.BuscarMensajes(r.Context(), c.dueno(), q, 20)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude buscar: "+err.Error())
		return
	}
	salida := make([]map[string]any, 0, len(res))
	for _, m := range res {
		fila := map[string]any{
			"id":        idPublico(m.MensajeDeHilo),
			"role":      m.Papel,
			"text":      m.Texto,
			"turnId":    m.TurnoID,
			"createdAt": fechaUI(&m.Creado),
			"snippet":   m.Snippet,
		}
		salida = append(salida, fila)
	}
	escribirJSON(w, http.StatusOK, salida)
}

// Reaccionar sirve POST /api/messages/{id}/reaction: el dueno pone o quita un
// emoji a un mensaje del agente.
func (c *ControladorInterfaz) Reaccionar(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in struct {
		Reaction string `json:"reaction"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	// solo los emojis de la interfaz: aceptar texto libre abre la puerta a
	// guardar cualquier cosa y a que la columna crezca sin control
	if in.Reaction != "" && !reaccionPermitida(in.Reaction) {
		escribirError(w, http.StatusBadRequest, "esa reaccion no esta permitida")
		return
	}
	ok, err := c.Repo.ReaccionarAMensaje(r.Context(), c.dueno(), id, in.Reaction)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar la reaccion: "+err.Error())
		return
	}
	if !ok {
		escribirError(w, http.StatusNotFound, "ese mensaje no existe")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// reaccionPermitida es la lista de la interfaz (lib/reactions.ts). el emoji
// "❤️" lleva dos code points, por eso no basta comparar runas sueltas.
func reaccionPermitida(valor string) bool {
	switch valor {
	case "👍", "👎", "❤️", "😂", "🎉", "😮", "🙏":
		return true
	}
	return false
}

// Reiniciar sirve POST /api/conversation/reset: empieza una conversacion nueva
// sin borrar la anterior (queda archivada y buscable).
func (c *ControladorInterfaz) Reiniciar(w http.ResponseWriter, r *http.Request) {
	hilo, err := c.Repo.ReiniciarConversacion(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude reiniciar: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true, "threadId": hilo.UUID})
}

// Alrededor sirve GET /api/messages/around/{id}: el contexto de un mensaje,
// para cuando la interfaz salta a un resultado de busqueda.
func (c *ControladorInterfaz) Alrededor(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	lista, err := c.Repo.MensajesAlrededor(r.Context(), c.dueno(), id, 20)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer los mensajes: "+err.Error())
		return
	}
	mensajes := make([]mensajeUI, 0, len(lista))
	for _, m := range lista {
		mensajes = append(mensajes, mensajeUI{
			ID:          idPublico(m),
			Role:        m.Papel,
			Text:        m.Texto,
			TurnID:      m.TurnoID,
			CreatedAt:   m.Creado.UTC().Format(time.RFC3339Nano),
			Attachments: []any{},
			Reaction:    m.Reaccion,
		})
	}
	c.ponerAdjuntos(r.Context(), mensajes)
	escribirJSON(w, http.StatusOK, mensajes)
}

// EnviarAudio sirve POST /api/messages/audio.
//
// la interfaz manda multipart con el mensaje en el campo `message` y la
// grabación en `file`. ros no transcribe voz (no hay proveedor de STT), así que
// el audio se guarda como adjunto y el turno recibe el aviso: el dueño ve su
// nota en el chat y el modelo sabe que existe y que no puede oírla. fingir que
// la escuchó sería peor que decir que no.
func (c *ControladorInterfaz) EnviarAudio(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, topeAdjunto+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}

	var in struct {
		ThreadID        string   `json:"threadId"`
		ClientMessageID string   `json:"clientMessageId"`
		Text            string   `json:"text"`
		AttachmentIDs   []string `json:"attachmentIds"`
	}
	if crudo := r.FormValue("message"); crudo != "" {
		if err := json.Unmarshal([]byte(crudo), &in); err != nil {
			escribirError(w, http.StatusBadRequest, "el mensaje no es JSON válido")
			return
		}
	}

	guardados := []repositorios.Adjunto(nil)
	if archivo, cabecera, err := r.FormFile("file"); err == nil {
		defer archivo.Close()
		datos, err := io.ReadAll(io.LimitReader(archivo, topeAdjunto+1))
		if err != nil {
			escribirError(w, http.StatusBadRequest, "no pude leer la grabación")
			return
		}
		if int64(len(datos)) > topeAdjunto {
			escribirError(w, http.StatusRequestEntityTooLarge, "la grabación pasa de 25 MB")
			return
		}
		if c.Adjuntos != nil {
			guardado, err := c.Adjuntos.Crear(r.Context(), c.dueno(),
				nombreSeguro(cabecera.Filename),
				mimeSeguro(cabecera.Filename, datos, cabecera.Header.Get("Content-Type")),
				datos)
			if err != nil {
				escribirError(w, http.StatusInternalServerError, "no pude guardar la grabación: "+err.Error())
				return
			}
			guardados = append(guardados, guardado)
		}
	}

	texto := strings.TrimSpace(in.Text)
	if texto == "" {
		texto = "Nota de voz"
	}
	c.registrarMensajeDelDueno(w, r, registroEntrante{
		Texto:           texto,
		ClientMessageID: in.ClientMessageID,
		AttachmentIDs:   in.AttachmentIDs,
		YaGuardados:     guardados,
		NotaExtra: "\n\n[el dueño mandó una nota de voz. no podés escucharla: " +
			"decíselo y pedile que te lo escriba, sin inventar lo que dice]",
	})
}
