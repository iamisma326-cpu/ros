package servicios

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// El recordatorio de tareas vencidas.
//
// Una tarea con fecha que se pasa en silencio no es una tarea: es una nota.
// Esto la convierte en un turno del agente, uno solo por tanda.
//
// Por que NO una fila de `programaciones` por tarea: una programacion es un
// cron con su hilo, su instruccion y su revision; crear una por tarea dejaria
// filas muertas para siempre (la mayoria de las tareas no se repiten) y ademas
// avisaria en el minuto del cron, no cuando la tarea vence. Lo que si se
// reutiliza es la maquinaria: el mismo encolado de turnos, el mismo indice de
// idempotencia `turnos_fuente` y el mismo patron de ticker. El recordatorio es
// un evento, y los eventos no se programan: se comprueban.
//
// Una sola tanda, no una por tarea: veinte tareas vencidas son un mensaje con
// veinte lineas, no veinte mensajes a las tres de la manana.

const (
	// Cada cuanto se mira si hay algo vencido. Cinco minutos porque una tarea
	// no pierde nada por esperar cinco minutos, y mirar mas seguido solo gasta
	// consultas.
	IntervaloRecordatorio = 5 * time.Minute

	// Cuantas tareas se nombran en el aviso. Mas de diez y el mensaje se
	// convierte en un muro que nadie lee; el resto se dice como numero.
	MaximoEnElAviso = 10
)

type RecordadorDeTareas struct {
	Tareas    *ServicioTareas
	Repo      *repositorios.RepoAgente
	Intervalo time.Duration
	Ahora     func() time.Time
	// Chat es el chat del dueno donde vive el hilo del agente. Sin esto no hay
	// donde dejar el aviso y el recordatorio se apaga con un log.
	Chat string
}

func (r *RecordadorDeTareas) ahora() time.Time {
	if r.Ahora != nil {
		return r.Ahora()
	}
	return time.Now()
}

func (r *RecordadorDeTareas) Correr(ctx context.Context) {
	if r == nil || r.Tareas == nil || r.Repo == nil {
		slog.Info("recordatorio de tareas apagado: falta el repositorio")
		return
	}
	if r.Chat == "" {
		slog.Info("recordatorio de tareas apagado: no hay chat del dueno donde avisar")
		return
	}

	intervalo := r.Intervalo
	if intervalo <= 0 {
		intervalo = IntervaloRecordatorio
	}

	tick := time.NewTicker(intervalo)
	defer tick.Stop()

	slog.Info("recordatorio de tareas arrancado", "cada", intervalo.String())

	// una pasada al arrancar: si el proceso estuvo caido el fin de semana, las
	// tareas del viernes no deberian esperar cinco minutos mas
	r.Revisar(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			r.Revisar(ctx)
		}
	}
}

// Revisar avisa las vencidas que todavia no se avisaron. Es publica para poder
// llamarla desde una prueba sin arrancar el bucle.
func (r *RecordadorDeTareas) Revisar(ctx context.Context) {
	if r.Tareas == nil || r.Repo == nil {
		return
	}
	ahora := r.ahora()

	tareas, err := r.Tareas.Repo.TareasPorRecordar(ctx, ahora, 100)
	if err != nil {
		slog.Error("no pude mirar las tareas vencidas", "error", err)
		return
	}
	if len(tareas) == 0 {
		return
	}

	// un solo dueno por tanda: agrupar aunque hoy haya uno solo evita que el
	// dia que existan dos se avise a quien no es
	porDueno := map[string][]modelos.Tarea{}
	for _, t := range tareas {
		porDueno[t.OwnerID] = append(porDueno[t.OwnerID], t)
	}

	for dueno, suyas := range porDueno {
		if err := r.avisar(ctx, dueno, suyas, ahora); err != nil {
			// sin aviso no se marca: se reintenta en la proxima vuelta. Marcarlo
			// con el turno fallido seria perder el aviso para siempre.
			slog.Error("no pude dejar el aviso de tareas vencidas", "dueno", dueno, "error", err)
			continue
		}
		for _, t := range suyas {
			if err := r.Tareas.Repo.MarcarTareaRecordada(ctx, t.ID, ahora); err != nil {
				slog.Error("no pude marcar la tarea como recordada", "id", t.ID, "error", err)
			}
		}
	}
}

func (r *RecordadorDeTareas) avisar(ctx context.Context, dueno string, tareas []modelos.Tarea, ahora time.Time) error {
	hilo, err := r.Repo.HiloDeChat(ctx, dueno, r.Chat)
	if err != nil {
		return fmt.Errorf("no pude abrir el hilo del dueno: %w", err)
	}

	// el source_id lleva la fecha de vencimiento: asi cada vuelta de una tarea
	// recurrente tiene su propio aviso, y el mismo aviso no se repite aunque el
	// proceso se reinicie justo antes de marcar
	sourceID := "tareas:"
	for _, t := range tareas {
		if t.Vence != nil {
			sourceID += fmt.Sprintf("%d@%d|", t.ID, t.Vence.Unix())
		} else {
			sourceID += fmt.Sprintf("%d@0|", t.ID)
		}
	}

	_, nuevo, err := r.Repo.Encolar(ctx, modelos.Turno{
		HiloID:      hilo.ID,
		Origen:      "programado",
		SourceID:    sourceID,
		Instruccion: InstruccionDeVencidas(tareas, ahora, r.Tareas.ubicacion()),
	})
	if err != nil {
		return err
	}
	if nuevo {
		slog.Info("recordatorio de tareas vencidas encolado", "tareas", len(tareas))
	}
	return nil
}

// diasDeCalendario cuenta dias enteros entre dos fechas del mismo huso,
// ignorando la hora. Negativo si desde es futuro.
func diasDeCalendario(desde, hasta time.Time) int {
	d0 := time.Date(desde.Year(), desde.Month(), desde.Day(), 0, 0, 0, 0, desde.Location())
	d1 := time.Date(hasta.Year(), hasta.Month(), hasta.Day(), 0, 0, 0, 0, desde.Location())
	return int(d1.Sub(d0).Hours() / 24)
}

// InstruccionDeVencidas es lo que lee el agente al despertar. Nombra las tareas
// y le dice que tiene permitido; no le pide inventar nada.
func InstruccionDeVencidas(tareas []modelos.Tarea, ahora time.Time, loc *time.Location) string {
	var b strings.Builder
	b.WriteString("Se vencieron tareas del CRM sin hacer. Míralas y avísame en una sola respuesta corta:\n")
	for i, t := range tareas {
		if i == MaximoEnElAviso {
			b.WriteString(fmt.Sprintf("…y %d más.\n", len(tareas)-MaximoEnElAviso))
			break
		}
		vencida := ""
		if t.Vence != nil {
			// dias de calendario, no horas transcurridas: algo que vencio ayer a
			// las 20:00 y se mira hoy a las 9:00 lleva 13 horas, y decir "vencio
			// hoy" seria mentir sobre el dia
			dias := diasDeCalendario(t.Vence.In(loc), ahora.In(loc))
			switch {
			case dias <= 0:
				vencida = " (venció hoy)"
			case dias == 1:
				vencida = " (venció ayer)"
			default:
				vencida = fmt.Sprintf(" (hace %d días)", dias)
			}
		}
		b.WriteString(fmt.Sprintf("- #%d %s%s\n", t.ID, t.Titulo, vencida))
	}
	b.WriteString("\nSi alguna ya no tiene sentido, cancélala con la herramienta task. " +
		"No escribas a ningún cliente por esto: solo infórmame.")
	return b.String()
}
