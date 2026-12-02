package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

type AvisosTope interface {
	AvisoTopeEnviado(ctx context.Context, clave, zona string) (bool, error)
	MarcarAvisoTope(ctx context.Context, clave, zona string) error
}

// ResolutorDeAgentes resuelve qué agente atiende una conversación. Lo
// cumple el servicio de agentes; nil = el agente del entorno, como antes.
type ResolutorDeAgentes interface {
	PerfilDeConversacion(ctx context.Context, chatJID string) (*PerfilAgente, error)
}

type ServicioTurnos struct {
	Repo  *repositorios.RepoAgente
	WA    canal.Transporte
	Armar func() *Agente
	// Agentes resuelve el agente de cada conversación. Si es nil, todos los
	// chats usan el agente del entorno.
	Agentes ResolutorDeAgentes

	OwnerID              string
	GastoMaximoDiarioUSD float64
	// Webhooks avisa de los turnos que fallan: es un cliente que se quedó sin
	// respuesta, y el dueño quiere saberlo antes que nada.
	Webhooks     *ServicioWebhooks
	Zona         string
	Aviso        AvisosTope
	ChatAviso    string
	Difusor      *Difusor
	Intervalo    time.Duration
	EsperaMaxima time.Duration

	// Mensajes y Pausador solo se usan para el traspaso a una persona: hay
	// que guardar el aviso y dejar la conversación callada. Sin ellos el
	// traspaso se hace a medias, así que se avisa en el log.
	Mensajes RegistroDeMensajes
	Pausador PausadorDeConversaciones
	// Casos deja abierto el caso cuando un chat pasa a una persona.
	Casos CasosDeConversacion
}

// PausadorDeConversaciones deja la IA callada en un chat. Lo cumple el
// repositorio de la bandeja.
type PausadorDeConversaciones interface {
	Pausar(ctx context.Context, chatJID, ownerID string, pausado bool, motivo string) error
}

func (s *ServicioTurnos) EncolarMensaje(ctx context.Context, chatJID, msgID, texto string) (bool, error) {
	if s == nil || s.Repo == nil {
		return false, nil
	}
	if s.OwnerID == "" {
		s.OwnerID = "dueno"
	}

	if strings.HasSuffix(chatJID, "@newsletter") {
		return false, nil
	}

	hilo, err := s.Repo.HiloDeChat(ctx, s.OwnerID, chatJID)
	if err != nil {
		return false, err
	}
	if hilo.Pausado {
		return false, nil
	}

	// Las reglas del agente: quién atiende este chat y si hay que pasarlo a
	// una persona. Va antes de reanudar una pregunta viva porque «quiero
	// hablar con alguien» tiene que ganarle a la pregunta pendiente.
	if s.Agentes != nil {
		if enrutador, ok := s.Agentes.(EnrutadorDeConversaciones); ok {
			evaluada, err := enrutador.EvaluarEntrada(ctx, chatJID, texto)
			if err != nil {
				slog.Error("no pude evaluar las reglas del agente", "chat", chatJID, "error", err)
			} else {
				if evaluada.AgenteAsignado != 0 {
					// La bandeja tiene que ver el agente nuevo sin recargar.
					slog.Info("agente asignado a la conversación", "chat", chatJID,
						"agente", evaluada.AgenteNombre, "id", evaluada.AgenteAsignado)
					if s.Difusor != nil {
						s.Difusor.Publicar(Difusion{Tipo: "refresh"})
					}
				}
				if len(evaluada.Automatizaciones) > 0 {
					slog.Info("las automatizaciones actuaron antes del turno",
						"chat", chatJID, "hechas", len(evaluada.Automatizaciones))
				}
				if evaluada.MensajeFueraDeHorario != "" {
					s.avisarFueraDeHorario(ctx, chatJID, evaluada.MensajeFueraDeHorario)
				}
				if evaluada.PausarConMotivo != "" {
					// Una regla del enrutador manda el chat a una persona: no
					// se levanta turno, la conversación queda esperando.
					s.pausarPorRegla(ctx, chatJID, evaluada.PausarConMotivo)
					return false, nil
				}
				if evaluada.Traspaso != nil {
					s.traspasar(ctx, chatJID, *evaluada.Traspaso)
					return false, nil
				}
			}
		}
	}

	if esperando, ok, errEsp := s.Repo.PreguntaViva(ctx, hilo.ID); errEsp != nil {
		slog.Error("no pude mirar si el hilo esperaba respuesta", "error", errEsp)
	} else if ok {
		if s.caducada(esperando) {
			_ = s.Repo.CancelarEspera(ctx, esperando.ID, "la pregunta caduco sin respuesta")
			slog.Info("pregunta caducada, se encola un turno nuevo", "turno", esperando.ID)
		} else if err := s.Repo.Reanudar(ctx, esperando.ID, texto); err != nil {
			slog.Error("no pude reanudar el turno que esperaba", "error", err)
		} else {
			s.guardarEnElHilo(ctx, hilo.ID, texto, esperando.ID)
			slog.Info("turno reanudado con la respuesta del cliente", "turno", esperando.ID)
			return true, nil
		}
	}

	canal := hilo.Canal
	if canal == "" {
		canal = repositorios.CanalDeJID(chatJID)
	}

	id, nuevo, err := s.Repo.Encolar(ctx, modelos.Turno{
		HiloID:      hilo.ID,
		Origen:      "mensaje",
		SourceID:    msgID,
		Instruccion: texto,
		Canal:       canal,
	})
	if err != nil {
		return false, err
	}
	if nuevo {
		s.guardarEnElHilo(ctx, hilo.ID, texto, id)
	}
	return nuevo, nil
}

func (s *ServicioTurnos) guardarEnElHilo(ctx context.Context, hiloID int64, texto string, turnoID int64) {
	if strings.TrimSpace(texto) == "" {
		return
	}
	turno := turnoID
	if _, err := s.Repo.AgregarMensajeAlHilo(ctx, hiloID, "", "user", texto, &turno); err != nil {
		slog.Error("no pude guardar el mensaje en el hilo", "hilo", hiloID, "error", err)
	}
}

func (s *ServicioTurnos) Correr(ctx context.Context) {
	if s == nil || s.Repo == nil || s.Armar == nil {
		slog.Info("agente apagado: no hay turnos que drenar")
		return
	}

	intervalo := s.Intervalo
	if intervalo <= 0 {
		intervalo = 2 * time.Second
	}

	tick := time.NewTicker(intervalo)
	defer tick.Stop()

	slog.Info("drenaje de turnos arrancado", "cada", intervalo.String())

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.drenar(ctx)
		}
	}
}

func (s *ServicioTurnos) Drenar(ctx context.Context) { s.drenar(ctx) }

func (s *ServicioTurnos) drenar(ctx context.Context) {
	for i := 0; i < 5; i++ {
		if err := ctx.Err(); err != nil {
			return
		}

		hiloID, hay, err := s.Repo.SiguientePendiente(ctx, s.OwnerID)
		if err != nil {
			slog.Error("no pude mirar la cola", "error", err)
			return
		}
		if !hay {
			return
		}

		turnos, err := s.Repo.Reclamar(ctx, hiloID)
		if err != nil {
			slog.Error("no pude reclamar el turno", "error", err)
			return
		}
		for _, t := range turnos {
			s.ejecutar(ctx, t)
		}
	}
}

func (s *ServicioTurnos) zona() string {
	if strings.TrimSpace(s.Zona) != "" {
		return s.Zona
	}
	return "America/Lima"
}

// anotarAgente deja en el turno que agente y que version lo atendieron.
// Sin esto no hay forma de atribuir el gasto ni de comparar versiones.
func (s *ServicioTurnos) anotarAgente(ctx context.Context, turnoID int64, perfil *PerfilAgente) {
	if s.Agentes == nil || perfil == nil {
		return
	}
	anotador, ok := s.Agentes.(AnotadorDeTurno)
	if !ok {
		return
	}
	if err := anotador.AnotarAgenteEnTurno(ctx, turnoID, perfil.AgenteID, perfil.Version.ID, perfil.Version.Numero); err != nil {
		slog.Error("no pude anotar el agente en el turno", "error", err)
	}
}

// AnotadorDeTurno es el que sabe escribir en el turno que agente lo atendio.
type AnotadorDeTurno interface {
	AnotarAgenteEnTurno(ctx context.Context, turnoID, agenteID, versionID int64, versionNumero int) error
}

// NivelDeGasto dice en qué tramo va el gasto del día. Es una función aparte
// para poder probarla sin base de datos ni WhatsApp.
func NivelDeGasto(gastado, tope float64) string {
	if tope <= 0 {
		return "sin-tope"
	}
	if gastado >= tope {
		return "tope"
	}
	if gastado >= tope*0.8 {
		return "aviso"
	}
	return "ok"
}

// avisarCercaDelTope manda un solo aviso al día cuando el gasto pasa del 80 %.
// Antes del tope, no después: cuando se alcanza, el agente ya dejó de contestar
// y el aviso solo sirve para explicar por qué.
func (s *ServicioTurnos) avisarCercaDelTope(ctx context.Context, gastado float64) {
	if s.Aviso == nil || NivelDeGasto(gastado, s.GastoMaximoDiarioUSD) != "aviso" {
		return
	}
	clave := "agente.aviso_tope_80"
	ya, err := s.Aviso.AvisoTopeEnviado(ctx, clave, s.zona())
	if err != nil || ya {
		return
	}
	if err := s.Aviso.MarcarAvisoTope(ctx, clave, s.zona()); err != nil {
		slog.Error("no pude marcar el aviso del 80 %", "error", err)
		return
	}
	if s.ChatAviso != "" && s.WA != nil {
		texto := fmt.Sprintf("El agente va por %.0f%% de su gasto de hoy (%.2f de %.2f USD). "+
			"Cuando llegue al tope deja de responder hasta mañana.",
			gastado/s.GastoMaximoDiarioUSD*100, gastado, s.GastoMaximoDiarioUSD)
		if _, err := s.WA.Enviar(ctx, s.ChatAviso, texto); err != nil {
			slog.Error("no pude mandar el aviso del 80 %", "error", err)
		}
	}
	slog.Warn("aviso de gasto al 80 % enviado al dueño", "gastado", gastado,
		"tope", s.GastoMaximoDiarioUSD)
}

func (s *ServicioTurnos) avisarTope(ctx context.Context, gastado float64) {
	if s.Aviso == nil {
		return
	}
	clave := "agente.aviso_tope"

	ya, err := s.Aviso.AvisoTopeEnviado(ctx, clave, s.zona())
	if err != nil || ya {
		return
	}
	if err := s.Aviso.MarcarAvisoTope(ctx, clave, s.zona()); err != nil {
		slog.Error("no pude marcar el aviso de tope", "error", err)
		return
	}
	if s.ChatAviso != "" && s.WA != nil {
		texto := fmt.Sprintf("⚠️ El agente llegó a su tope de gasto de hoy (%.2f de %.2f USD) y dejó de responder. Se reanuda solo mañana.",
			gastado, s.GastoMaximoDiarioUSD)
		if _, err := s.WA.Enviar(ctx, s.ChatAviso, texto); err != nil {
			slog.Error("no pude mandar el aviso de tope", "error", err)
		}
	}
	slog.Warn("aviso de tope enviado al dueño", "gastado", gastado,
		"tope", s.GastoMaximoDiarioUSD)
}

func (s *ServicioTurnos) avisarHiloNuevo(ctx context.Context, hiloID, turnoID int64) {
	if s.Difusor == nil {
		return
	}
	var uuid string
	if h, errHilo := s.Repo.HiloPorID(ctx, hiloID); errHilo == nil {
		uuid = h.UUID.String()
	}
	s.Difusor.Publicar(EventoDeHiloNuevo(uuid, turnoID))
}

func EventoDeHiloNuevo(threadUUID string, turnoID int64) Difusion {
	return Difusion{Tipo: "refresh", Dato: map[string]any{
		"type":     "refresh",
		"threadId": threadUUID,
		"turnId":   fmt.Sprintf("%d", turnoID),
	}}
}

func (s *ServicioTurnos) avisarTurnoProgramadoFallido(ctx context.Context, chatGolpeado string, err error) {
	destino := s.ChatAviso
	if destino == "" || destino == chatGolpeado || s.WA == nil {
		return
	}

	texto := fmt.Sprintf("⚠️ Una programación no pudo completarse.\n\nDetalle: %s\n\nPuedes revisarla o pausarla cuando quieras.",
		recortar(err.Error(), 300))
	if _, err := s.WA.Enviar(ctx, destino, texto); err != nil {
		slog.Error("no pude avisar del fallo de una programacion", "error", err)
	}
}

func textoPregunta(p modelos.Pregunta) string {
	return strings.TrimSpace(p.Texto)
}

func recortar(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func (s *ServicioTurnos) caducada(t modelos.Turno) bool {
	if t.EsperandoDesde == nil {
		return false
	}
	vida := s.EsperaMaxima
	if vida <= 0 {
		vida = 12 * time.Hour
	}
	return time.Since(*t.EsperandoDesde) > vida
}

func (s *ServicioTurnos) ejecutar(ctx context.Context, t modelos.Turno) {
	if s.GastoMaximoDiarioUSD > 0 {
		gastado, err := s.Repo.GastoDeHoy(ctx, s.OwnerID, s.zona())
		if err == nil && gastado >= s.GastoMaximoDiarioUSD {
			t.Estado = modelos.TurnoFallido
			t.Error = "tope de gasto diario alcanzado"
			_ = s.Repo.Terminar(ctx, t)
			slog.Warn("turno rechazado por tope de gasto", "gastado", gastado)

			s.avisarTope(ctx, gastado)
			return
		}
		// el aviso del 80 % llega mientras el agente todavía responde: es el
		// único momento en que el dueño puede hacer algo.
		if err == nil {
			s.avisarCercaDelTope(ctx, gastado)
		}
	}

	agente := s.Armar()
	if agente == nil {
		t.Estado = modelos.TurnoFallido
		t.Error = "no hay agente configurado"
		_ = s.Repo.Terminar(ctx, t)
		return
	}

	chatJID, err := s.Repo.ChatDeHilo(ctx, t.HiloID)
	if err != nil {
		t.Estado = modelos.TurnoFallido
		t.Error = "no pude resolver el chat del hilo"
		_ = s.Repo.Terminar(ctx, t)
		return
	}

	// El agente de esta conversacion: su prompt, su modelo, sus
	// herramientas y su tope de gasto.
	// El chat del panel (canal web) siempre lo atiende Rous tal cual: los
	// agentes de WhatsApp son personas de su canal, y el dueño en la interfaz
	// quiere a Rous, no a la recepcionista de ninguna conversación.
	if s.Agentes != nil && repositorios.CanalDeJID(chatJID) != modelos.CanalWeb {
		perfil, err := s.Agentes.PerfilDeConversacion(ctx, chatJID)
		if err != nil {
			slog.Error("no pude resolver el agente de la conversacion", "error", err)
		} else if perfil != nil {
			if perfil.Detenido {
				// El agente esta pausado o archivado: no contesta.
				t.Estado = modelos.TurnoHecho
				t.Error = "el agente de esta conversacion esta pausado"
				_ = s.Repo.Terminar(ctx, t)
				slog.Info("turno sin responder: agente pausado", "agente", perfil.Nombre)
				return
			}
			agente = agente.ConPerfil(perfil)
			s.anotarAgente(ctx, t.ID, perfil)
		}
	}

	canalTurno := t.Canal
	if canalTurno == "" {
		canalTurno = repositorios.CanalDeJID(chatJID)
	}

	res, err := agente.Ejecutar(ctx, EntradaAgente{
		TurnoID:     t.ID,
		ChatJID:     chatJID,
		Instruccion: t.Instruccion,
		OwnerID:     s.OwnerID,
		HiloID:      t.HiloID,
		Canal:       canalTurno,
	}, s.WA)

	t.Respuesta = res.Respuesta
	t.TokensEntrada = res.TokensEntrada
	t.TokensSalida = res.TokensSalida
	t.CosteUSD = res.CosteUSD

	if res.Pregunta != nil && err == nil {
		ctxCierre := context.WithoutCancel(ctx)

		if texto := textoPregunta(*res.Pregunta); texto != "" {
			if _, errMsg := s.Repo.AgregarMensajeAlHilo(ctxCierre, t.HiloID, "", "assistant", texto, &t.ID); errMsg != nil {
				slog.Error("no pude guardar la pregunta como mensaje", "turno", t.ID, "error", errMsg)
			}
		}

		if errEsp := s.Repo.DejarEsperando(ctxCierre, t.ID, *res.Pregunta); errEsp != nil {
			// El motivo técnico se queda en el registro: lo que ve el dueño es
			// una frase, no el error de la base de datos con su código SQL.
			slog.Error("no pude dejar el turno esperando", "turno", t.ID, "error", errEsp)
			t.Estado = modelos.TurnoFallido
			t.Error = "no pude registrar la pregunta que te hice. Vuelve a escribirla y lo intento otra vez."
		} else {
			slog.Info("turno esperando respuesta", "turno", t.ID,
				"pregunta", res.Pregunta.Texto)

			s.avisarHiloNuevo(ctxCierre, t.HiloID, t.ID)
			return
		}
	}

	if err != nil {
		t.Estado = modelos.TurnoFallido
		t.Error = err.Error()
		slog.Error("un turno fallo", "turno", t.ID, "error", err)

		if t.Origen == "programado" {
			s.avisarTurnoProgramadoFallido(context.WithoutCancel(ctx), chatJID, err)
		}
		if s.Webhooks != nil {
			// el fallo de un turno es lo que el dueño quiere saber antes que
			// nada: es un cliente que se quedó sin respuesta.
			s.Webhooks.Publicar(context.WithoutCancel(ctx), "turno.fallido", map[string]any{
				"chatJid": chatJID,
				"turnoId": t.ID,
				"error":   err.Error(),
			})
		}
	} else {
		t.Estado = modelos.TurnoHecho
		slog.Info("turno terminado", "turno", t.ID, "vueltas", res.Vueltas,
			"tokens", res.TokensEntrada+res.TokensSalida, "coste", res.CosteUSD)
	}

	ctxCierre := context.WithoutCancel(ctx)
	if err := s.Repo.Terminar(ctxCierre, t); err != nil {
		slog.Error("no pude cerrar el turno", "turno", t.ID, "error", err)
	}

	if err != nil {
		if texto := textoDeFallo(err); texto != "" {
			if _, errMsg := s.Repo.AgregarMensajeAlHilo(ctxCierre, t.HiloID, "", "assistant", texto, &t.ID); errMsg != nil {
				slog.Error("no pude guardar el aviso de fallo en el hilo", "turno", t.ID, "error", errMsg)
			} else {
				s.avisarHiloNuevo(ctxCierre, t.HiloID, t.ID)
			}
		}
	}

	if err == nil && strings.TrimSpace(t.Respuesta) != "" {
		if _, errMsg := s.Repo.AgregarMensajeAlHilo(ctxCierre, t.HiloID, "", "assistant", t.Respuesta, &t.ID); errMsg != nil {
			slog.Error("no pude guardar la respuesta en el hilo", "turno", t.ID, "error", errMsg)
		} else {
			s.avisarHiloNuevo(ctxCierre, t.HiloID, t.ID)
		}
	}
}

func (s *ServicioTurnos) EncolarWeb(ctx context.Context, hilo modelos.Hilo, instruccion string, mensajeID int64) (int64, bool, error) {
	if s == nil || s.Repo == nil {
		return 0, false, errors.New("el servicio de turnos no esta disponible")
	}

	if esperando, ok, errEsp := s.Repo.PreguntaViva(ctx, hilo.ID); errEsp != nil {
		slog.Error("no pude mirar si el hilo esperaba respuesta", "error", errEsp)
	} else if ok && !s.caducada(esperando) {
		if err := s.Repo.Reanudar(ctx, esperando.ID, instruccion); err != nil {
			slog.Error("no pude reanudar el turno que esperaba", "error", err)
		} else {
			if mensajeID > 0 {
				if err := s.Repo.LigarMensajeATurno(ctx, mensajeID, esperando.ID); err != nil {
					slog.Error("no pude ligar la respuesta al turno", "mensaje", mensajeID,
						"turno", esperando.ID, "error", err)
				}
			}
			slog.Info("turno reanudado con la respuesta del dueno en web", "turno", esperando.ID)
			return esperando.ID, false, nil
		}
	} else if ok {
		_ = s.Repo.CancelarEspera(ctx, esperando.ID, "la pregunta caduco sin respuesta")
		slog.Info("pregunta caducada, se encola un turno nuevo", "turno", esperando.ID)
	}

	id, nuevo, err := s.Repo.Encolar(ctx, modelos.Turno{
		HiloID:      hilo.ID,
		Origen:      "manual",
		Instruccion: instruccion,
		Canal:       modelos.CanalWeb,
	})
	if err != nil {
		return 0, false, err
	}

	if nuevo && mensajeID > 0 {
		if err := s.Repo.LigarMensajeATurno(ctx, mensajeID, id); err != nil {
			slog.Error("no pude ligar el mensaje al turno", "mensaje", mensajeID, "turno", id, "error", err)
		}
	}
	return id, nuevo, nil
}

func textoDeFallo(err error) string {
	if err == nil {
		return ""
	}
	motivo := err.Error()
	switch {
	case strings.Contains(motivo, "no devolvio texto"):
		return "Me quedé sin nada que decir: el modelo no devolvió respuesta. " +
			"Vuelve a pedírmelo, o pídemelo en dos pasos más pequeños."
	case strings.Contains(motivo, "sin decir nada"):
		return "Cerré el turno sin respuesta y eso no está bien. " +
			"No quedó nada a medias: vuelve a pedírmelo."
	case strings.Contains(motivo, "no termino en"):
		return "Me quedé sin vueltas antes de poder contestarte. " +
			"Lo que alcancé a hacer quedó hecho; pídemelo otra vez si falta algo."
	case strings.Contains(motivo, "tope de gasto"):
		return "Se acabó el presupuesto de este mes. Sube el tope y lo retomo."
	case strings.Contains(motivo, "no hay agente configurado"):
		return "No tengo modelo configurado ahora mismo. Revisa el panel de Ajustes."
	}
	if len(motivo) > 200 {
		motivo = motivo[:200] + "…"
	}
	return "Algo se rompió al ejecutar tu encargo. Nada se envió a medias. (" + motivo + ")"
}
