// ingesta: consume los eventos del transporte y los guarda.
// es el unico sitio que escribe mensajes en vivo.
package servicios

import (
	"context"
	"log/slog"

	"crm-wa/backend/interno/canal"
	"crm-wa/backend/interno/repositorios"
)

type Ingesta struct {
	WA       canal.Transporte
	Mensajes *repositorios.RepoMensajes
	Difusor  *Difusor
	// Nombres opcional: si viene, cada chat nuevo se intenta nombrar
	Nombres *ServicioNombres
	// Media opcional: si viene, la metadata del adjunto se guarda en wa_media
	Media *ServicioMedia
	// Turnos opcional: si viene, un mensaje entrante encola un turno del
	// agente. nil = agente apagado
	Turnos *ServicioTurnos
}

// Correr consume hasta que se cancele el contexto o se cierre el canal.
func (i *Ingesta) Correr(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return

		case ev, vivo := <-i.WA.Eventos():
			if !vivo {
				slog.Info("canal de eventos cerrado, termino la ingesta")
				return
			}
			i.procesar(ctx, ev)
		}
	}
}

func (i *Ingesta) procesar(ctx context.Context, ev canal.Evento) {
	switch ev.Tipo {
	case canal.EventoConectado:
		slog.Info("whatsapp conectado")
		i.Difusor.Publicar(Difusion{Tipo: "estado", Dato: map[string]any{"conectado": true}})
		return

	case canal.EventoSesionCerrada:
		slog.Warn("sesion de whatsapp cerrada")
		i.Difusor.Publicar(Difusion{Tipo: "estado", Dato: map[string]any{"vinculado": false}})
		return

	case canal.EventoMensaje:
		// sigue abajo

	default:
		return // desconectado y demas no tocan la base
	}

	mensaje, vale := AEntrada(ev)
	if !vale {
		return
	}

	// el contacto y el hilo tienen que existir antes del mensaje: la bandeja
	// los une por jid y sin ellos aparecerian sin nombre
	if err := i.Mensajes.ContactoVisto(ctx, mensaje.AutorJID); err != nil {
		slog.Error("no pude asegurar el contacto", "error", err)
	}
	if err := i.Mensajes.AsegurarConversacion(ctx, mensaje.ChatJID); err != nil {
		slog.Error("no pude asegurar la conversacion", "error", err)
	}

	// el nombre del chat se resuelve aparte y sin bloquear: preguntar a
	// whatsapp por un grupo puede tardar y el mensaje ya esta listo
	if i.Nombres != nil {
		go i.Nombres.Asegurar(context.WithoutCancel(ctx), mensaje.ChatJID)
	}

	id, nuevo, err := i.Mensajes.Guardar(ctx, mensaje)
	if err != nil {
		slog.Error("no pude guardar el mensaje", "error", err)
		return
	}

	// el adjunto se apunta aunque el mensaje ya existiera: si el historial lo
	// guardo sin media, esto completa la referencia sin tocar el mensaje
	if i.Media != nil && ev.TieneMedia() {
		if m, vale := AMedia(ev); vale {
			if err := i.Media.Guardar(ctx, m); err != nil {
				slog.Warn("no pude guardar la metadata del adjunto", "error", err)
			}
		}
	}
	if !nuevo {
		// whatsapp reenvia al reconectar; no avisar dos veces al frontend
		return
	}
	mensaje.ID = id

	slog.Info("mensaje guardado", "chat", mensaje.ChatJID, "de", mensaje.AutorJID)
	i.Difusor.Publicar(Difusion{Tipo: "mensaje", Dato: mensaje})

	// el agente solo responde a lo que llega, no a lo que él mismo envia:
	// si no, se contestaria a si mismo en bucle
	if i.Turnos != nil && !mensaje.DesdeMi && mensaje.Texto != "" {
		nuevo, err := i.Turnos.EncolarMensaje(ctx, mensaje.ChatJID, mensaje.MsgID, mensaje.Texto)
		if err != nil {
			slog.Error("no pude encolar el turno", "error", err)
		} else if nuevo {
			slog.Info("turno encolado", "chat", mensaje.ChatJID)
		}
	}
}
