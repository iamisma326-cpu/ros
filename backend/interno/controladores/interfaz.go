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

type ControladorInterfaz struct {
	Repo       *repositorios.RepoAgente
	Turnos     *servicios.ServicioTurnos
	Difusor    *servicios.Difusor
	OwnerID    string
	Token      string
	Proveedor  string
	Modelo     string
	LLMListo   bool
	ModelosSvc *servicios.ServicioModelos
	Prefs      *repositorios.RepoPreferencias
	Adjuntos   *repositorios.RepoAdjuntos
	Confianza  *repositorios.RepoConfianza
	ModoDev    bool
	// IntegracionesListas dice si el servicio de apps arrancó (bóveda y
	// callback configurados). Sin esto la UI avisaba de que las conexiones no
	// estaban disponibles aunque sí lo estuvieran.
	IntegracionesListas bool
	// CRMSuite decide si la interfaz nueva (Bandeja y navegación por grupos)
	// está encendida. Se puede apagar con CRM_SUITE=off sin borrar datos.
	CRMSuite bool
	// Transcripcion convierte las notas de voz en texto. Si es nil o no tiene
	// clave, el audio se guarda y se manda como "Nota de voz", como antes.
	Transcripcion *servicios.Transcripcion
}

func (c *ControladorInterfaz) Rutas(r chi.Router) {
	r.Get("/api/session", c.Sesion)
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
	r.Get("/api/trust", c.Registro)
	r.Get("/api/trust/entries", c.Entradas)
	r.Get("/api/trust/entries/{id}/steps", c.Pasos)
	r.Get("/api/trust/commands/{id}", c.Comando)
	r.Post("/api/account/welcome", c.Bienvenida)
	r.Get("/api/onboarding/introduction", c.Introduccion)
	r.Get("/api/models", c.Modelos)
	c.RegistrarModelos(r)
	r.Get("/api/trust/export", c.TrustExport)
	r.Put("/api/trust/limit", c.TrustLimit)
	r.Post("/api/logout", c.CerrarSesion)
}

func (c *ControladorInterfaz) RutasPublicas(r chi.Router) {
	r.Post("/api/access", c.Acceso)
	if !c.ModoDev {
		return
	}
	r.Post("/api/dev/entrar", c.Entrar)
	r.Get("/api/dev/entrar", c.Entrar)
}

func (c *ControladorInterfaz) RutasStream(r chi.Router) {
	r.Get("/api/events", c.Eventos)
}

type mensajeUI struct {
	ID string `json:"id"`
	// idInterno es la clave de la fila en mensajes_hilo. no sale al cliente:
	// el id publico de un mensaje web es un uuid, y con el no se puede buscar
	// a que adjuntos esta enlazado
	idInterno            int64            `json:"-"`
	Role                 string           `json:"role"`
	Text                 string           `json:"text"`
	TurnID               *string          `json:"turnId"`
	CreatedAt            string           `json:"createdAt"`
	Attachments          []any            `json:"attachments"`
	AnswerChoices        *answerChoicesUI `json:"answerChoices,omitempty"`
	AnswerChoicesPending bool             `json:"answerChoicesPending,omitempty"`
	Reaction             *string          `json:"reaction,omitempty"`
}

type answerChoicesUI struct {
	Options  []answerChoiceUI `json:"options"`
	Multiple bool             `json:"multiple"`
}

type answerChoiceUI struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type turnoUI struct {
	ID         string      `json:"id"`
	Status     string      `json:"status"`
	Source     string      `json:"source"`
	CreatedAt  string      `json:"createdAt"`
	FinishedAt *string     `json:"finishedAt"`
	Error      *string     `json:"error"`
	Question   *preguntaUI `json:"question,omitempty"`
}

type preguntaUI struct {
	Text    string   `json:"text"`
	Options []string `json:"options,omitempty"`
}

type estadoUI struct {
	ThreadID      string         `json:"threadId"`
	ThreadTitle   string         `json:"threadTitle"`
	ThreadUnread  int            `json:"threadUnread"`
	Messages      []mensajeUI    `json:"messages"`
	Turns         []turnoUI      `json:"turns"`
	Tasks         []any          `json:"tasks"`
	Activity      []any          `json:"activity"`
	Configuration map[string]any `json:"configuration"`
}

func (c *ControladorInterfaz) conversacionDe(ctx context.Context, hilo modelos.Hilo) (modelos.Hilo, []mensajeUI, []turnoUI, error) {
	filas, err := c.Repo.MensajesDelHilo(ctx, hilo.ID, 150)
	if err != nil {
		return hilo, nil, nil, err
	}

	mensajes := make([]mensajeUI, 0, len(filas))
	for _, m := range filas {
		mensajes = append(mensajes, mensajeUI{
			ID:          idPublico(m),
			idInterno:   m.ID,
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

func (c *ControladorInterfaz) textoDeOpciones(ctx context.Context, hiloID int64, ids []string) string {
	esperando, ok, err := c.Repo.PreguntaViva(ctx, hiloID)
	if err != nil || !ok || esperando.Pregunta == nil {
		return ""
	}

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

func (c *ControladorInterfaz) Entrar(w http.ResponseWriter, r *http.Request) {
	c.ponerCookie(w, r)
	if r.Method == http.MethodGet {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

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
	if len(esperado) == 0 || subtle.ConstantTimeCompare(esperado, presentado) != 1 {
		escribirError(w, http.StatusUnauthorized, "token invalido")
		return
	}

	c.ponerCookie(w, r)
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// cookieDeSesion junta los atributos de la cookie de acceso. ponerla y borrarla
// tienen que usar los mismos: una cookie borrada con otro path, otro dominio o
// sin Secure se queda viva en el navegador y la sesion no se cierra de verdad.
func (c *ControladorInterfaz) cookieDeSesion(r *http.Request) *http.Cookie {
	return &http.Cookie{
		Name:     "ros_token",
		Value:    c.Token,
		Path:     "/",
		HttpOnly: true,
		MaxAge:   30 * 24 * 60 * 60,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		SameSite: http.SameSiteLaxMode,
	}
}

func (c *ControladorInterfaz) ponerCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, c.cookieDeSesion(r))
}

func (c *ControladorInterfaz) borrarCookie(w http.ResponseWriter, r *http.Request) {
	cookie := c.cookieDeSesion(r)
	cookie.Value = ""
	cookie.MaxAge = -1
	cookie.Expires = time.Unix(1, 0)
	http.SetCookie(w, cookie)
}

// CerrarSesion borra la cookie de acceso. Vive entre las rutas protegidas a
// proposito: solo una sesion abierta puede cerrarse, asi una pagina ajena no
// puede sacar al dueno de su propio Rous con un POST cruzado.
func (c *ControladorInterfaz) CerrarSesion(w http.ResponseWriter, r *http.Request) {
	c.borrarCookie(w, r)
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *ControladorInterfaz) configuracionUI(ctx context.Context) map[string]any {
	proveedor, modelo := c.Proveedor, c.Modelo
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
		"integrationsReady":        c.IntegracionesListas,
		"conversationResetEnabled": true,
	}
}

func (c *ControladorInterfaz) Sesion(w http.ResponseWriter, r *http.Request) {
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
			"crmSuite":     c.CRMSuite,
		},
	})
}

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

func (c *ControladorInterfaz) Enviar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ThreadID        string `json:"threadId"`
		ClientMessageID string `json:"clientMessageId"`
		Text            string `json:"text"`
		QuestionAnswer  *struct {
			ChoiceIDs []string `json:"choiceIds"`
			Custom    bool     `json:"custom"`
		} `json:"questionAnswer"`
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

type registroEntrante struct {
	ThreadID        string
	Texto           string
	ClientMessageID string
	QuestionAnswer  *struct {
		ChoiceIDs []string `json:"choiceIds"`
		Custom    bool     `json:"custom"`
	}
	AttachmentIDs []string
	YaGuardados   []repositorios.Adjunto
	NotaExtra     string
}

func (c *ControladorInterfaz) registrarMensajeDelDueno(w http.ResponseWriter, r *http.Request, in registroEntrante) {
	texto := strings.TrimSpace(in.Texto)

	ctx := r.Context()
	owner := c.dueno()
	hilo, err := c.hiloPedido(ctx, in.ThreadID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude abrir el hilo: "+err.Error())
		return
	}

	if in.QuestionAnswer != nil && !in.QuestionAnswer.Custom && len(in.QuestionAnswer.ChoiceIDs) > 0 {
		if elegido := c.textoDeOpciones(ctx, hilo.ID, in.QuestionAnswer.ChoiceIDs); elegido != "" {
			texto = elegido
		}
	}
	if texto == "" {
		escribirError(w, http.StatusBadRequest, "el mensaje esta vacio")
		return
	}

	msg, err := c.Repo.AgregarMensajeAlHilo(ctx, hilo.ID, in.ClientMessageID, "user", texto, nil)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar el mensaje: "+err.Error())
		return
	}

	if err := c.Repo.TitularSiFalta(ctx, hilo.ID, texto); err != nil {
		slog.Warn("no pude poner titulo al hilo", "hilo", hilo.ID, "error", err)
	}
	if err := c.Repo.TocarHilo(ctx, hilo.ID); err != nil {
		slog.Warn("no pude tocar el hilo", "hilo", hilo.ID, "error", err)
	}
	if _, err := c.Repo.MarcarHiloLeido(ctx, owner, hilo.UUID.String()); err != nil {
		slog.Warn("no pude marcar el hilo como leido", "hilo", hilo.UUID, "error", err)
	}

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

	instruccion := texto + in.NotaExtra + c.notaDeAdjuntos(ctx, adjuntos)
	turnoID, _, err := c.Turnos.EncolarWeb(ctx, hilo, instruccion, msg.ID)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude encolar el turno: "+err.Error())
		return
	}

	c.publicarRefresh(hilo.UUID.String())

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

	// Un primer evento inmediato: sin el, los proxies que almacenan en búfer
	// (Vite en desarrollo, algunos reverse proxies) no reenvían las cabeceras
	// hasta el primer latido y el navegador se queda en "conectando".
	fmt.Fprint(w, "data: {\"type\":\"listo\"}\n\n")
	flusher.Flush()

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

func idPublico(m repositorios.MensajeDeHilo) string {
	if m.PublicID != "" {
		return m.PublicID
	}
	return fmt.Sprintf("%d", m.ID)
}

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

func preguntaUITurno(p *modelos.Pregunta) *preguntaUI {
	if p == nil || strings.TrimSpace(p.Texto) == "" {
		return nil
	}
	return &preguntaUI{Text: p.Texto, Options: p.Opciones}
}

var _ = errors.New

func (c *ControladorInterfaz) Bienvenida(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *ControladorInterfaz) Introduccion(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"messageId": nil})
}

func (c *ControladorInterfaz) TrustLimit(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *ControladorInterfaz) TrustExport(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Rous ✨ — registro de confianza (vacío)\n"))
}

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

func (c *ControladorInterfaz) Reaccionar(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in struct {
		Reaction string `json:"reaction"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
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

func reaccionPermitida(valor string) bool {
	switch valor {
	case "👍", "👎", "❤️", "😂", "🎉", "😮", "🙏":
		return true
	}
	return false
}

func (c *ControladorInterfaz) Reiniciar(w http.ResponseWriter, r *http.Request) {
	hilo, err := c.Repo.ReiniciarConversacion(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude reiniciar: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true, "threadId": hilo.UUID})
}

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
			idInterno:   m.ID,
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
	var audio []byte
	var audioNombre, audioTipo string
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
		audio = datos
		audioNombre = nombreSeguro(cabecera.Filename)
		audioTipo = mimeSeguro(cabecera.Filename, datos, cabecera.Header.Get("Content-Type"))
		if c.Adjuntos != nil {
			guardado, err := c.Adjuntos.Crear(r.Context(), c.dueno(),
				audioNombre,
				audioTipo,
				datos)
			if err != nil {
				escribirError(w, http.StatusInternalServerError, "no pude guardar la grabación: "+err.Error())
				return
			}
			guardados = append(guardados, guardado)
		}
	}

	texto := strings.TrimSpace(in.Text)
	nota := ""
	// Si ya hay texto, el audio es un adjunto y no hace falta gastar una
	// transcripción. Si el texto viene vacío, la nota de voz es el mensaje.
	if texto == "" && len(audio) > 0 && c.Transcripcion != nil && c.Transcripcion.Disponible() {
		contexto, cancelar := context.WithTimeout(r.Context(), 25*time.Second)
		transcrito, err := c.Transcripcion.Transcribir(contexto, audio, audioNombre, audioTipo)
		cancelar()
		if err == nil {
			texto = transcrito
		} else {
			slog.Warn("no pude transcribir la nota de voz", "error", err)
		}
	}
	if texto == "" {
		texto = "Nota de voz"
		nota = "\n\n[el dueño mandó una nota de voz. no podés escucharla: " +
			"decíselo y pedile que te lo escriba, sin inventar lo que dice]"
	}
	c.registrarMensajeDelDueno(w, r, registroEntrante{
		Texto:           texto,
		ClientMessageID: in.ClientMessageID,
		AttachmentIDs:   in.AttachmentIDs,
		YaGuardados:     guardados,
		NotaExtra:       nota,
	})
}
