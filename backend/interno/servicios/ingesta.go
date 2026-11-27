package servicios

import (
	"context"
	"log/slog"
	"strings"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

type Ingesta struct {
	WA       canal.Transporte
	Mensajes *repositorios.RepoMensajes
	Difusor  *Difusor
	Nombres  *ServicioNombres
	Media    *ServicioMedia
	Turnos   *ServicioTurnos

	// fase 2: la higiene del dato. Contactos rellena el telefono y guarda la
	// recusa; Alta decide si el mensaje abre un negocio. Los dos son opcionales
	// para que la ingesta siga funcionando en pruebas y en modo minimo.
	Contactos *repositorios.RepoContactos
	Lid       *repositorios.RepoLid
	Alta      *ServicioAlta

	// fase 5: si el contacto contesta, el seguimiento se frena. Va aqui y no en
	// el agente porque es una regla, no una decision: el que responde ya dijo
	// todo lo que el seguimiento queria averiguar.
	Secuencias *ServicioSecuencias

	// Webhooks avisa a otros sistemas de lo que llega. nil = sin webhooks.
	Webhooks *ServicioWebhooks

	// Cuentas liga el chat a la cuenta por la que entró. nil = sin registro de
	// cuentas.
	Cuentas *ServicioCuentas

	// ResponderGrupos apaga el agente en los grupos por defecto. Los mensajes
	// se siguen guardando y se ven en la bandeja; lo que no ocurre es el turno
	// del agente, que en un grupo puede contestar en nombre del dueno a gente
	// que no le hablo.
	ResponderGrupos bool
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

	case canal.EventoEstado:
		i.procesarEstado(ctx, ev)
		return

	case canal.EventoMensaje:

	default:
		return
	}

	mensaje, vale := AEntrada(ev)
	if !vale {
		return
	}

	// En una conversacion 1:1 el contacto es el chat: asi el telefono, el nombre
	// y el negocio caen todos en la misma fila. En un grupo el que escribe es el
	// remitente, que no es el chat.
	contactoJID := mensaje.ChatJID
	if !EsChatDePersona(mensaje.ChatJID) {
		contactoJID = mensaje.AutorJID
	}
	if err := i.Mensajes.ContactoVisto(ctx, contactoJID); err != nil {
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

	if i.Cuentas != nil {
		if err := i.Cuentas.Asignar(ctx, mensaje.ChatJID); err != nil {
			slog.Warn("no pude asignar la cuenta del chat", "chat", mensaje.ChatJID, "error", err)
		}
	}

	// el webhook se publica aquí y no después del turno: el dueño quiere
	// enterarse de que el cliente escribió, no de que el agente contestó bien.
	if i.Webhooks != nil {
		evento := "mensaje.entrante"
		if mensaje.DesdeMi {
			evento = "mensaje.saliente"
		}
		i.Webhooks.Publicar(ctx, evento, map[string]any{
			"chatJid": mensaje.ChatJID,
			"msgId":   mensaje.MsgID,
			"texto":   mensaje.Texto,
			"tipo":    mensaje.Tipo,
		})
	}

	if !mensaje.DesdeMi {
		i.revisarContacto(ctx, mensaje, contactoJID)
	}

	if i.Turnos != nil && !mensaje.DesdeMi && mensaje.Texto != "" {
		if !i.ResponderGrupos && EsGrupoDeWhatsApp(mensaje.ChatJID) {
			slog.Info("mensaje de grupo guardado sin despertar al agente", "chat", mensaje.ChatJID)
			return
		}
		nuevo, err := i.Turnos.EncolarMensaje(ctx, mensaje.ChatJID, mensaje.MsgID, mensaje.Texto)
		if err != nil {
			slog.Error("no pude encolar el turno", "error", err)
		} else if nuevo {
			slog.Info("turno encolado", "chat", mensaje.ChatJID)
		}
	}
}

// procesarEstado guarda el avance de entrega de un mensaje que salio de aqui.
// Los recibos llegan tarde y repetidos: el repositorio decide si el estado
// avanza, aqui solo se registra.
func (i *Ingesta) procesarEstado(ctx context.Context, ev canal.Evento) {
	if i.Mensajes == nil || ev.MensajeID == "" || ev.Estado == "" {
		return
	}
	filas, err := i.Mensajes.ActualizarEstado(ctx, ev.MensajeID, ev.ChatJID, ev.Estado, ev.EstadoError)
	if err != nil {
		slog.Warn("no pude guardar el estado del mensaje", "msg", ev.MensajeID, "error", err)
		return
	}
	// 0 filas es lo normal: el recibo puede ser de un mensaje anterior a Ros, o
	// de un chat que ya no esta. No es un error y no se grita.
	if filas > 0 {
		slog.Debug("estado de mensaje actualizado", "msg", ev.MensajeID, "estado", ev.Estado)
	}
}

// revisarContacto mantiene la ficha al dia con lo que llega: telefono, recusa y
// el negocio del primer mensaje. Se llama en cada mensaje entrante porque cada
// paso es idempotente, y así un fallo de red en el primero no deja el contacto
// sin telefono para siempre.
func (i *Ingesta) revisarContacto(ctx context.Context, m modelos.Mensaje, contactoJID string) {
	if i.Contactos != nil && contactoJID != "" {
		if _, err := i.Contactos.Asegurar(ctx, contactoJID); err != nil {
			slog.Warn("no pude asegurar la ficha del contacto", "contacto", contactoJID, "error", err)
		} else if i.Lid != nil && !strings.HasPrefix(contactoJID, "telegram:") {
			i.completarTelefono(ctx, contactoJID)
		}
	}

	// La recusa solo tiene sentido en un 1:1: "baja" dicho en un grupo no da de
	// baja a nadie del grupo, lo dice una persona.
	unoAUno := EsChatDePersona(m.ChatJID)
	recusa := unoAUno && EsRecusa(m.Texto)

	if i.Contactos != nil && recusa {
		nuevo, err := i.Contactos.Recusar(ctx, contactoJID)
		if err != nil {
			slog.Warn("no pude registrar la recusa", "contacto", contactoJID, "error", err)
		} else if nuevo {
			slog.Info("el contacto pidio no recibir mas mensajes", "contacto", contactoJID)
		}
	}

	// El freno del seguimiento: si contesto, el seguimiento ya logro lo que
	// buscaba. Se frena tambien si pidio la baja (con su motivo) y tambien en
	// grupos: un mensaje del contacto en un grupo no es una respuesta al
	// seguimiento privado, pero si el contacto esta escribiendo, escribirle
	// encima tres dias despues es peor que parar.
	if i.Secuencias != nil && unoAUno {
		motivo := "respondio"
		if recusa {
			motivo = "optout"
		}
		if cuantos, err := i.Secuencias.FrenarPorContacto(ctx, contactoJID, motivo); err != nil {
			slog.Warn("no pude frenar el seguimiento del contacto", "contacto", contactoJID, "error", err)
		} else if cuantos > 0 {
			slog.Info("seguimiento frenado porque el contacto escribio",
				"contacto", contactoJID, "cuantos", cuantos, "motivo", motivo)
		}
	}

	if i.Alta != nil {
		decision, err := i.Alta.Ocuparse(ctx, m.ChatJID)
		if err != nil {
			slog.Error("no pude aplicar la regla de conversacion a negocio", "chat", m.ChatJID, "error", err)
			return
		}
		if decision.Crear {
			slog.Info("negocio abierto desde whatsapp", "chat", m.ChatJID)
		} else {
			slog.Info("sin negocio nuevo", "chat", m.ChatJID, "motivo", decision.Motivo)
		}
	}
}

func (i *Ingesta) completarTelefono(ctx context.Context, contactoJID string) {
	numero, err := i.Lid.Numero(ctx, contactoJID)
	if err != nil {
		slog.Warn("no pude traducir el jid a telefono", "contacto", contactoJID, "error", err)
		return
	}
	if numero == "" {
		return
	}
	puesto, err := i.Contactos.FijarTelefono(ctx, contactoJID, numero)
	if err != nil {
		slog.Warn("no pude guardar el telefono", "contacto", contactoJID, "error", err)
		return
	}
	if puesto {
		slog.Info("telefono del contacto guardado", "contacto", contactoJID)
	}
}
