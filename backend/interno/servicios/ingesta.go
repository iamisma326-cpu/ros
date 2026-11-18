package servicios

import (
	"context"
	"log/slog"

	"ros/backend/interno/canal"
	"ros/backend/interno/repositorios"
)

type Ingesta struct {
	WA       canal.Transporte
	Mensajes *repositorios.RepoMensajes
	Difusor  *Difusor
	Nombres  *ServicioNombres
	Media    *ServicioMedia
	Turnos   *ServicioTurnos
}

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

	default:
		return
	}

	mensaje, vale := AEntrada(ev)
	if !vale {
		return
	}

	if err := i.Mensajes.ContactoVisto(ctx, mensaje.AutorJID); err != nil {
		slog.Error("no pude asegurar el contacto", "error", err)
	}
	if err := i.Mensajes.AsegurarConversacion(ctx, mensaje.ChatJID); err != nil {
		slog.Error("no pude asegurar la conversacion", "error", err)
	}

	if i.Nombres != nil {
		go i.Nombres.Asegurar(context.WithoutCancel(ctx), mensaje.ChatJID)
	}

	id, nuevo, err := i.Mensajes.Guardar(ctx, mensaje)
	if err != nil {
		slog.Error("no pude guardar el mensaje", "error", err)
		return
	}

	if i.Media != nil && ev.TieneMedia() {
		if m, vale := AMedia(ev); vale {
			if err := i.Media.Guardar(ctx, m); err != nil {
				slog.Warn("no pude guardar la metadata del adjunto", "error", err)
			}
		}
	}
	if !nuevo {
		return
	}
	mensaje.ID = id

	slog.Info("mensaje guardado", "chat", mensaje.ChatJID, "de", mensaje.AutorJID)
	i.Difusor.Publicar(Difusion{Tipo: "mensaje", Dato: mensaje})

	if i.Turnos != nil && !mensaje.DesdeMi && mensaje.Texto != "" {
		nuevo, err := i.Turnos.EncolarMensaje(ctx, mensaje.ChatJID, mensaje.MsgID, mensaje.Texto)
		if err != nil {
			slog.Error("no pude encolar el turno", "error", err)
		} else if nuevo {
			slog.Info("turno encolado", "chat", mensaje.ChatJID)
		}
	}
}
