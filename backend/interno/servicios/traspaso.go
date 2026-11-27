package servicios

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/modelos"
)

// El traspaso: pasar una conversación de la IA a una persona.
//
// No levanta un turno. El cliente ya tiene su respuesta (el aviso) y el modelo
// no tiene nada que decidir: dejar que conteste «vale, te paso» después del
// aviso sería contestar dos veces lo mismo.

// textoDeTraspasoPorDefecto es lo que se dice cuando el agente no configuró
// un mensaje. Callarse del todo sería peor: el cliente quedaría mirando una
// conversación que se apagó sin explicación.
const textoDeTraspasoPorDefecto = "Te paso con una persona que te oriente."

func (s *ServicioTurnos) traspasar(ctx context.Context, chatJID string, t Traspaso) {
	aviso := strings.TrimSpace(t.Mensaje)
	if aviso == "" {
		aviso = textoDeTraspasoPorDefecto
	}

	var msgID string
	if s.WA != nil {
		id, err := s.WA.Enviar(ctx, chatJID, aviso)
		if err != nil {
			// El traspaso sigue: si el aviso no sale, el dueño tiene que
			// enterarse del chat igual, no quedarse esperando al modelo.
			slog.Error("no pude avisar del traspaso", "chat", chatJID, "error", err)
		} else {
			msgID = id
		}
	}

	s.guardarAvisoDeTraspaso(ctx, chatJID, aviso, msgID)

	if t.PausarIA {
		motivo := "traspaso: pidió una persona"
		if t.Palabra != "" {
			motivo = fmt.Sprintf("traspaso por «%s»", t.Palabra)
		}
		switch {
		case s.Pausador == nil:
			slog.Warn("traspaso sin pausador: la conversación quedó sin pausar", "chat", chatJID)
		default:
			if err := s.Pausador.Pausar(ctx, chatJID, s.OwnerID, true, motivo); err != nil {
				slog.Error("no pude pausar la conversación tras el traspaso", "chat", chatJID, "error", err)
			}
		}
	}

	// Un traspaso sin caso es un chat pausado que nadie sabe que existe. El
	// caso es lo que lo pone en la lista de trabajo.
	if s.Casos != nil {
		resumen := strings.TrimSpace(t.Mensaje)
		if resumen == "" {
			resumen = textoDeTraspasoPorDefecto
		}
		if t.Palabra != "" {
			resumen = fmt.Sprintf("pidió una persona («%s»)", t.Palabra)
		}
		if err := s.Casos.AbrirPorTraspaso(ctx, chatJID, modelos.MotivoPidioPersona,
			resumen, t.AgenteID); err != nil {
			slog.Error("no pude abrir el caso del traspaso", "chat", chatJID, "error", err)
		}
	}

	// La pantalla tiene que enterarse de que el chat cambió de manos: sin
	// esto, el panel sigue diciendo «la IA contesta» hasta que alguien
	// recarga.
	if s.Difusor != nil {
		s.Difusor.Publicar(Difusion{Tipo: "refresh"})
	}
	slog.Info("traspaso a una persona", "chat", chatJID, "palabra", t.Palabra, "pausar", t.PausarIA)
}

// guardarAvisoDeTraspaso deja el aviso en el hilo, igual que cualquier
// mensaje que sale de aquí. Si no se guardara, la conversación tendría un
// hueco: el cliente respondió a algo que no existe en el historial.
func (s *ServicioTurnos) guardarAvisoDeTraspaso(ctx context.Context, chatJID, texto, msgID string) {
	if s.Mensajes == nil {
		return
	}
	guardado := msgID
	if guardado == "" {
		guardado = fmt.Sprintf("traspaso-%d", time.Now().UnixNano())
	}
	fila, _, err := s.Mensajes.Guardar(ctx, modelos.Mensaje{
		MsgID:       guardado,
		ChatJID:     chatJID,
		DesdeMi:     true,
		Momento:     time.Now().UTC(),
		Tipo:        "texto",
		Texto:       texto,
		OrigenDatos: "traspaso",
	})
	if err != nil {
		slog.Warn("no pude guardar el aviso del traspaso", "chat", chatJID, "error", err)
		return
	}
	if s.Difusor != nil {
		s.Difusor.Publicar(Difusion{Tipo: "mensaje", Dato: map[string]any{
			"ID": fila, "MsgID": msgID, "ChatJID": chatJID,
			"DesdeMi": true, "Texto": texto, "Tipo": "texto",
		}})
	}
}

// pausarPorRegla deja la conversación en la bandeja sin que la IA conteste.
// Es el destino «a una persona» de una regla de enrutador: no hay mensaje
// automático, porque el dueño no lo configuró y contestar por él sería
// poner palabras en su boca.
func (s *ServicioTurnos) pausarPorRegla(ctx context.Context, chatJID, motivo string) {
	if s.Casos != nil {
		if err := s.Casos.AbrirPorTraspaso(ctx, chatJID, modelos.MotivoRegla, motivo, 0); err != nil {
			slog.Error("no pude abrir el caso de la regla", "chat", chatJID, "error", err)
		}
	}
	if s.Pausador == nil {
		slog.Warn("regla de pausa sin pausador: la conversación no quedó en pausa", "chat", chatJID)
		return
	}
	if err := s.Pausador.Pausar(ctx, chatJID, s.OwnerID, true, motivo); err != nil {
		slog.Error("no pude pausar la conversación por una regla", "chat", chatJID, "error", err)
		return
	}
	if s.Difusor != nil {
		s.Difusor.Publicar(Difusion{Tipo: "refresh"})
	}
	slog.Info("conversación pausada por una regla de enrutamiento", "chat", chatJID, "motivo", motivo)
}

// avisarFueraDeHorario le dice al cliente que el negocio está cerrado, una vez
// al día por chat. Se marca como aviso enviado en `preferences` con la misma
// clave por chat que ya usa el aviso de tope, para no mandarlo en cada mensaje.
func (s *ServicioTurnos) avisarFueraDeHorario(ctx context.Context, chatJID, texto string) {
	if s.WA == nil || strings.TrimSpace(texto) == "" {
		return
	}
	clave := "horario.aviso:" + chatJID
	if s.Aviso != nil {
		ya, err := s.Aviso.AvisoTopeEnviado(ctx, clave, s.zona())
		if err != nil || ya {
			return
		}
		if err := s.Aviso.MarcarAvisoTope(ctx, clave, s.zona()); err != nil {
			slog.Error("no pude marcar el aviso de fuera de horario", "chat", chatJID, "error", err)
			return
		}
	}
	if _, err := s.WA.Enviar(ctx, chatJID, texto); err != nil {
		slog.Error("no pude mandar el aviso de fuera de horario", "chat", chatJID, "error", err)
		return
	}
	if s.Mensajes != nil {
		if _, _, err := s.Mensajes.Guardar(ctx, modelos.Mensaje{
			MsgID: fmt.Sprintf("horario-%d", time.Now().UnixNano()), ChatJID: chatJID,
			DesdeMi: true, Momento: time.Now().UTC(), Tipo: "texto", Texto: texto,
			OrigenDatos: "horario",
		}); err != nil {
			slog.Warn("el aviso de horario salió pero no pude guardarlo", "chat", chatJID, "error", err)
		}
	}
}
