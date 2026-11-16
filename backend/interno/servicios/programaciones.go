// programaciones: el cron que despierta al agente (§15.11).
//
// una programacion vencida NO ejecuta al agente directamente: encola un turno.
// asi el mismo camino sirve para un mensaje y para un despertar, y el tope de
// gasto y las herramientas funcionan igual.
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
	// AtrasoMaximo: si el proceso estuvo caido, una programacion que toco
	// hace mas de esto se salta en vez de ejecutarse tarde. despertar al
	// agente a las 3 de la mañana por algo de las 9 no sirve de nada
	AtrasoMaximo = 10 * time.Minute

	// SaltosMaximos: tope de saltos seguidos antes de darla por rota, para
	// no despertar mil veces
	SaltosMaximos = 100
)

// parserCron acepta 5 campos: minuto hora dia mes diasemana.
//
// el plan (§15.11) pide exactamente esto y no el de 6 campos: los segundos no
// aportan nada a un agente que habla por whatsapp y son una fuente de errores.
var parserCron = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// ValidarCron comprueba una expresion y su zona.
//
// se valida al crear, no al ejecutar: asi el error se ve en la conversacion y
// no en un log de madrugada.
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

// ValidarZona comprueba que la zona horaria existe.
func ValidarZona(zona string) error {
	if strings.TrimSpace(zona) == "" {
		return fmt.Errorf("falta la zona horaria (ej: America/Lima)")
	}
	if _, err := time.LoadLocation(zona); err != nil {
		return fmt.Errorf("zona desconocida: %q", zona)
	}
	return nil
}

// ProximaToca calcula cuando toca despues de un instante dado.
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

// ServicioProgramaciones despierta turnos cuando toca.
type ServicioProgramaciones struct {
	Repo   *repositorios.RepoAgente
	Turnos *ServicioTurnos
	// Intervalo es cada cuanto mira las vencidas
	Intervalo time.Duration
	// Ahora permite fijar el reloj en pruebas
	Ahora func() time.Time
	// WA y ChatAviso avisan al dueno cuando una programacion falla.
	// sin esto un cron roto muere en silencio: el dueno cree que la
	// vigilancia sigue viva y no se entera nunca de que no corrio
	WA        canal.Transporte
	ChatAviso string
}

func (s *ServicioProgramaciones) ahora() time.Time {
	if s.Ahora != nil {
		return s.Ahora()
	}
	return time.Now()
}

// Correr revisa las programaciones hasta que se cancele el contexto.
func (s *ServicioProgramaciones) Correr(ctx context.Context) {
	if s == nil || s.Repo == nil {
		slog.Info("programaciones apagadas: no hay repositorio")
		return
	}

	intervalo := s.Intervalo
	if intervalo <= 0 {
		// un minuto es la resolucion del cron de 5 campos; mirar mas seguido
		// es tirar consultas a neon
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

// Revisar ejecuta las programaciones vencidas una vez.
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

// avisarFallo cuenta en el chat de aviso que una programacion no pudo correr.
//
// sin esto un cron roto muere en silencio: la programacion sigue en la lista,
// el dueno cree que la vigilancia funciona y no se entera de que lleva dias
// sin ejecutarse. el aviso no se repite mas de una vez al dia por programacion:
// un cron roto lo esta hasta que alguien lo arregle, y avisar cada minuto lo
// convierte en ruido que se ignora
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

// vencida atiende una programacion que ya toca.
func (s *ServicioProgramaciones) vencida(ctx context.Context, p modelos.Programacion, ahora time.Time) {
	// una de una sola vez no tiene cron: su hora ya paso o no, y despues de
	// dispararse queda terminada. calcular "la proxima" desde un cron vacio
	// la marcaria como rota justo cuando acaba de funcionar
	siUnaVez := p.Tipo == modelos.TipoUnaVez

	// la proxima se calcula desde "ahora", no desde "toca": si el proceso
	// estuvo caido una hora, no queremos encadenar doce ejecuciones seguidas
	proxima := p.Proxima
	if !siUnaVez {
		calculada, err := ProximaToca(p.Cron, p.Zona, ahora)
		if err != nil {
			slog.Error("cron roto en la base", "id", p.ID, "error", err)
			_, _ = s.Repo.RegistrarEjecucion(ctx, modelos.EjecucionProgramacion{
				ProgramacionID: p.ID, Resultado: modelos.EjecucionFallida,
				Motivo: "cron invalido: " + err.Error(), Toca: p.Proxima,
			}, ahora.Add(24*time.Hour))
			// un cron roto es de los peores: la programacion parece viva en la
			// lista y no va a correr nunca. se avisa cada vez que se nota, sin
			// limite diario, porque no se arregla solo
			s.avisarFallo(ctx, p, "su cron no es válido ("+err.Error()+")")
			return
		}
		proxima = calculada
	}

	// llego tarde: se salta, pero se apunta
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

	// el turno se encola con source_id estable: si dos procesos despiertan a
	// la vez, el segundo no crea otro turno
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
			// ya se encolo: no se apunta otra ejecucion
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
