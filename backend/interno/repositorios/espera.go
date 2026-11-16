// la espera de ask_user: dejar un turno esperando y reanudarlo con la respuesta.
//
// el estado vive en la base, no en la memoria del proceso: un reinicio de
// railway no pierde la pregunta, y el hilo queda libre mientras el cliente
// piensa (a diferencia de bloquear el turno en 'running').
package repositorios

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"crm-wa/backend/interno/modelos"
)

// ErrSinPregunta se devuelve cuando el hilo no tiene ninguna pregunta viva.
var ErrSinPregunta = errors.New("el hilo no tiene ninguna pregunta esperando")

// DejarEsperando marca el turno como esperando la respuesta del cliente.
//
// guarda la pregunta para que el turno reanudado sepa que se pregunto. el
// indice unico parcial `turnos_un_esperando_por_hilo` garantiza que no queden
// dos preguntas vivas en el mismo hilo: si habia otra, se cancela antes.
func (r *RepoAgente) DejarEsperando(ctx context.Context, turnoID int64, p modelos.Pregunta) error {
	datos, err := json.Marshal(p)
	if err != nil {
		return err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// la anterior se cancela: una pregunta sustituida ya no tiene sentido
	// responderla, y dejarla viva romperia el indice unico
	if _, err := tx.Exec(ctx, `
		update turnos
		set estado = 'cancelled', terminado = now(),
		    error = 'sustituida por otra pregunta'
		where estado = 'esperando'
		  and hilo_id = (select hilo_id from turnos where id = $1)
		  and id <> $1`, turnoID); err != nil {
		return err
	}

	// el turno pasa de running a esperando. no lleva `terminado`: sigue vivo
	tag, err := tx.Exec(ctx, `
		update turnos
		set estado = 'esperando', pregunta = $2, esperando_desde = now()
		where id = $1 and estado = 'running'`, turnoID, datos)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("el turno ya no esta corriendo")
	}

	return tx.Commit(ctx)
}

// PreguntaViva devuelve la pregunta que el hilo esta esperando, si hay.
//
// es la consulta del camino caliente: se llama por cada mensaje entrante.
func (r *RepoAgente) PreguntaViva(ctx context.Context, hiloID int64) (modelos.Turno, bool, error) {
	var t modelos.Turno
	var datos []byte

	err := r.pool.QueryRow(ctx, `
		select id, hilo_id, instruccion, pregunta, esperando_desde
		from turnos
		where hilo_id = $1 and estado = 'esperando'
		order by esperando_desde desc
		limit 1`, hiloID).Scan(&t.ID, &t.HiloID, &t.Instruccion, &datos, &t.EsperandoDesde)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return t, false, nil
		}
		return t, false, err
	}

	if len(datos) > 0 {
		var p modelos.Pregunta
		if err := json.Unmarshal(datos, &p); err == nil {
			t.Pregunta = &p
		}
	}
	t.Estado = modelos.TurnoEsperando
	return t, true, nil
}

// Reanudar vuelve a poner el turno en marcha con la respuesta del cliente.
//
// la instruccion nueva se añade, no reemplaza: el turno tiene que seguir
// sabiendo que estaba haciendo cuando pregunto.
func (r *RepoAgente) Reanudar(ctx context.Context, turnoID int64, respuesta string) error {
	tag, err := r.pool.Exec(ctx, `
		update turnos
		set estado = 'running',
		    instruccion = instruccion || E'\n\n[respuesta del cliente] ' || $2,
		    esperando_desde = null
		where id = $1 and estado = 'esperando'`, turnoID, respuesta)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrSinPregunta
	}
	return nil
}

// CancelarEspera abandona la pregunta sin reanudar.
//
// se usa cuando la pregunta caduco: reanudar un turno de hace dos dias con un
// "ok" suelto confunde mas que ayudar.
func (r *RepoAgente) CancelarEspera(ctx context.Context, turnoID int64, motivo string) error {
	_, err := r.pool.Exec(ctx, `
		update turnos
		set estado = 'cancelled', terminado = now(), error = $2,
		    esperando_desde = null
		where id = $1 and estado = 'esperando'`, turnoID, motivo)
	return err
}
