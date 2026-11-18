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
