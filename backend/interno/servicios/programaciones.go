package servicios

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

const (
	AtrasoMaximo = 10 * time.Minute

	SaltosMaximos = 100
)

var parserCron = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

func ValidarCron(expr string) error {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return fmt.Errorf("el cron esta vacio")
	}
	if _, err := parserCron.Parse(expr); err != nil {
		return fmt.Errorf("cron invalido: %w", err)
	}
	return nil
}

func ValidarZona(zona string) error {
	if strings.TrimSpace(zona) == "" {
		return fmt.Errorf("falta la zona horaria (ej: America/Lima)")
	}
	if _, err := time.LoadLocation(zona); err != nil {
		return fmt.Errorf("zona desconocida: %q", zona)
	}
	return nil
}

func ProximaToca(expr string, zona string, desde time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(zona)
	if err != nil {
		return time.Time{}, fmt.Errorf("zona desconocida: %q", zona)
	}
	horario, err := parserCron.Parse(expr)
	if err != nil {
		return time.Time{}, fmt.Errorf("cron invalido: %w", err)
	}
	return horario.Next(desde.In(loc)), nil
}

type ServicioProgramaciones struct {
	Repo      *repositorios.RepoAgente
	Turnos    *ServicioTurnos
	Intervalo time.Duration
	Ahora     func() time.Time
	WA        canal.Transporte
	ChatAviso string

	// Mensajes, Contactos y Difusor solo se usan para los mensajes directos
	// programados. Un plan normal despierta un turno y no los necesita.
	Mensajes  RegistroDeMensajes
	Contactos *ServicioContactos
	Difusor   *Difusor
}

func (s *ServicioProgramaciones) ahora() time.Time {
	if s.Ahora != nil {
		return s.Ahora()
	}
	return time.Now()
}

func (s *ServicioProgramaciones) Correr(ctx context.Context) {
	if s == nil || s.Repo == nil {
		slog.Info("programaciones apagadas: no hay repositorio")
		return
	}

	intervalo := s.Intervalo
	if intervalo <= 0 {
		intervalo = 30 * time.Second
	}

	tick := time.NewTicker(intervalo)
	defer tick.Stop()

	slog.Info("programaciones arrancadas", "cada", intervalo.String())

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.Revisar(ctx)
		}
	}
}

func (s *ServicioProgramaciones) Revisar(ctx context.Context) {
	ahora := s.ahora()

	vencidas, err := s.Repo.Vencidas(ctx, ahora, 50)
	if err != nil {
		slog.Error("no pude mirar las programaciones", "error", err)
		return
	}

	for _, p := range vencidas {
		if err := ctx.Err(); err != nil {
			return
		}
		s.vencida(ctx, p, ahora)
	}
}

func (s *ServicioProgramaciones) avisarFallo(ctx context.Context, p modelos.Programacion, motivo string) {
	if s.WA == nil || s.ChatAviso == "" {
		return
	}

	texto := fmt.Sprintf("⚠️ La programación «%s» no pudo ejecutarse.\n\nMotivo: %s\n\nSigue activa y lo volverá a intentar. Si no lo esperabas, revísala.",
		recortar(p.Nombre, 80), recortar(motivo, 300))
	if _, err := s.WA.Enviar(ctx, s.ChatAviso, texto); err != nil {
		slog.Error("no pude avisar del fallo de la programacion", "id", p.ID, "error", err)
	}
}

// enviarMensajeProgramado manda un mensaje directo sin despertar al modelo.
//
// La ejecucion se reserva ANTES de enviar: el indice unico (programacion_id,
// toca) es lo que impide que dos instancias manden el mismo mensaje dos veces.
// Si el envio falla, la reserva se corrige a "fallida"; si sale, a "enviada".
func (s *ServicioProgramaciones) enviarMensajeProgramado(ctx context.Context,
	p modelos.Programacion, proxima time.Time) {

	if s.WA == nil {
		slog.Warn("mensaje programado sin transporte; se reintentara", "id", p.ID)
		return
	}
	// Si WhatsApp esta desconectado, no se consume la programacion: se
	// reintenta en la proxima vuelta hasta que pase el atraso maximo.
	if conectable, ok := s.WA.(interface{ Estado() canal.Estado }); ok {
		if estado := conectable.Estado(); !estado.Conectado {
			slog.Warn("mensaje programado esperando WhatsApp", "id", p.ID,
				"detalle", estado.UltimoError)
			return
		}
	}

	if s.Contactos != nil {
		if puede, motivo := s.Contactos.PuedeEscribir(ctx, p.ChatJID); !puede {
			s.registrarFalloDeEnvio(ctx, p, proxima, "no se envio: "+motivo)
			return
		}
	}

	apuntada, err := s.Repo.RegistrarEjecucion(ctx, modelos.EjecucionProgramacion{
		ProgramacionID: p.ID,
		Resultado:      modelos.EjecucionProgramada,
		Motivo:         "mensaje programado",
		Toca:           p.Proxima,
	}, proxima)
	if err != nil {
		slog.Error("no pude reservar el mensaje programado", "id", p.ID, "error", err)
		return
	}
	if !apuntada {
		return
	}

	id, err := s.WA.Enviar(ctx, p.ChatJID, p.Instruccion)
	if err != nil {
		s.registrarFalloDeEnvio(ctx, p, proxima, err.Error())
		return
	}

	if s.Mensajes != nil {
		guardado := id
		if guardado == "" {
			guardado = fmt.Sprintf("programado-%d", time.Now().UnixNano())
		}
		fila, _, errGuardar := s.Mensajes.Guardar(ctx, modelos.Mensaje{
			MsgID:       guardado,
			ChatJID:     p.ChatJID,
			DesdeMi:     true,
			Momento:     time.Now().UTC(),
			Tipo:        "texto",
			Texto:       p.Instruccion,
			OrigenDatos: "programado",
		})
		if errGuardar != nil {
			slog.Warn("no pude guardar el mensaje programado", "id", p.ID, "error", errGuardar)
		} else if s.Difusor != nil {
			s.Difusor.Publicar(Difusion{Tipo: "mensaje", Dato: map[string]any{
				"ID": fila, "MsgID": id, "ChatJID": p.ChatJID,
				"DesdeMi": true, "Texto": p.Instruccion, "Tipo": "texto",
			}})
		}
	}

	if err := s.Repo.ActualizarResultadoEjecucion(ctx, p.ID, p.Proxima,
		modelos.EjecucionEnviada, ""); err != nil {
		slog.Warn("el mensaje salio pero no pude apuntarlo", "id", p.ID, "error", err)
	}
	slog.Info("mensaje programado enviado", "id", p.ID, "chat", p.ChatJID, "msg", id)
}

func (s *ServicioProgramaciones) registrarFalloDeEnvio(ctx context.Context,
	p modelos.Programacion, proxima time.Time, motivo string) {
	motivo = recortar(motivo, 300)
	apuntada, err := s.Repo.RegistrarEjecucion(ctx, modelos.EjecucionProgramacion{
		ProgramacionID: p.ID,
		Resultado:      modelos.EjecucionFallida,
		Motivo:         motivo,
		Toca:           p.Proxima,
	}, proxima)
	if err != nil {
		slog.Error("no pude apuntar el fallo del mensaje programado", "id", p.ID, "error", err)
	} else if !apuntada {
		// ya estaba reservada antes de enviar: hay que corregir esa fila.
		if err := s.Repo.ActualizarResultadoEjecucion(ctx, p.ID, p.Proxima,
			modelos.EjecucionFallida, motivo); err != nil {
			slog.Error("no pude corregir el fallo del mensaje programado", "id", p.ID, "error", err)
		}
	}
	s.avisarFalloDeEnvio(ctx, p, motivo)
}

func (s *ServicioProgramaciones) avisarFalloDeEnvio(ctx context.Context,
	p modelos.Programacion, motivo string) {
	if s.WA == nil || s.ChatAviso == "" {
		return
	}
	texto := fmt.Sprintf("⚠️ No pude enviar el mensaje programado «%s» a %s.\n\nMotivo: %s\n\nPuedes revisarlo en Programaciones.",
		recortar(p.Nombre, 80), recortar(p.ChatJID, 80), recortar(motivo, 300))
	if _, err := s.WA.Enviar(ctx, s.ChatAviso, texto); err != nil {
		slog.Error("no pude avisar del fallo del mensaje programado", "id", p.ID, "error", err)
	}
}

func (s *ServicioProgramaciones) vencida(ctx context.Context, p modelos.Programacion, ahora time.Time) {
	siUnaVez := p.Tipo == modelos.TipoUnaVez

	proxima := p.Proxima
	if !siUnaVez {
		calculada, err := ProximaToca(p.Cron, p.Zona, ahora)
		if err != nil {
			slog.Error("cron roto en la base", "id", p.ID, "error", err)
			_, _ = s.Repo.RegistrarEjecucion(ctx, modelos.EjecucionProgramacion{
				ProgramacionID: p.ID, Resultado: modelos.EjecucionFallida,
				Motivo: "cron invalido: " + err.Error(), Toca: p.Proxima,
			}, ahora.Add(24*time.Hour))
			s.avisarFallo(ctx, p, "su cron no es válido ("+err.Error()+")")
			return
		}
		proxima = calculada
	}

	if ahora.Sub(p.Proxima) > AtrasoMaximo {
		slog.Info("programacion saltada por llegar tarde",
			"id", p.ID, "toca", p.Proxima, "atraso", ahora.Sub(p.Proxima).String())

		_, err := s.Repo.RegistrarEjecucion(ctx, modelos.EjecucionProgramacion{
			ProgramacionID: p.ID, Resultado: modelos.EjecucionSaltada,
			Motivo: fmt.Sprintf("llegó %s tarde", ahora.Sub(p.Proxima).Round(time.Minute)),
			Toca:   p.Proxima,
		}, proxima)
		if err != nil {
			slog.Error("no pude apuntar el salto", "id", p.ID, "error", err)
		}
		return
	}

	if p.ChatJID != "" {
		s.enviarMensajeProgramado(ctx, p, proxima)
		return
	}

	sourceID := fmt.Sprintf("cron:%d:%d", p.ID, p.Proxima.Unix())
	var turnoID *int64
	if s.Turnos != nil {
		id, nuevo, err := s.Repo.Encolar(ctx, modelos.Turno{
			HiloID:      p.HiloID,
			Origen:      "programado",
			SourceID:    sourceID,
			Instruccion: p.Instruccion,
		})
		if err != nil {
			slog.Error("no pude encolar el turno de la programacion", "id", p.ID, "error", err)
			_, _ = s.Repo.RegistrarEjecucion(ctx, modelos.EjecucionProgramacion{
				ProgramacionID: p.ID, Resultado: modelos.EjecucionFallida,
				Motivo: err.Error(), Toca: p.Proxima,
			}, proxima)
			s.avisarFallo(ctx, p, "no pude encender su turno ("+err.Error()+")")
			return
		}
		turnoID = &id
		if !nuevo {
			return
		}
	}

	apuntada, err := s.Repo.RegistrarEjecucion(ctx, modelos.EjecucionProgramacion{
		ProgramacionID: p.ID, TurnoID: turnoID,
		Resultado: modelos.EjecucionProgramada, Toca: p.Proxima,
	}, proxima)
	if err != nil {
		slog.Error("no pude apuntar la ejecucion", "id", p.ID, "error", err)
		return
	}
	if apuntada {
		slog.Info("programacion despertó un turno", "id", p.ID, "nombre", p.Nombre)
	}
}
