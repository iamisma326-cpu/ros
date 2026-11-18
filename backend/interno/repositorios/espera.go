package repositorios

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"ros/backend/interno/modelos"
)

var ErrSinPregunta = errors.New("el hilo no tiene ninguna pregunta esperando")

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

	if _, err := tx.Exec(ctx, `
		update turnos
		set estado = 'cancelled', terminado = now(),
		    error = 'sustituida por otra pregunta'
		where estado = 'esperando'
		  and hilo_id = (select hilo_id from turnos where id = $1)
		  and id <> $1`, turnoID); err != nil {
		return err
	}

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

func (r *RepoAgente) CancelarEspera(ctx context.Context, turnoID int64, motivo string) error {
	_, err := r.pool.Exec(ctx, `
		update turnos
		set estado = 'cancelled', terminado = now(), error = $2,
		    esperando_desde = null
		where id = $1 and estado = 'esperando'`, turnoID, motivo)
	return err
}
