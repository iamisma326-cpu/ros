package repositorios

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// La analítica: lo que pasó, en cifras, sin pedirle nada al modelo.
//
// Todo sale de tablas que ya existen. Es a propósito: un panel que necesita
// una tabla nueva para contar lo que ya está guardado envejece mal y miente
// en cuanto alguien cambia el flujo.

type DiaDeAnalitica struct {
	Dia       string  `json:"dia"`
	Entrantes int     `json:"entrantes"`
	Salientes int     `json:"salientes"`
	Turnos    int     `json:"turnos"`
	Fallidos  int     `json:"fallidos"`
	Coste     float64 `json:"coste"`
}

type ResumenDeAnalitica struct {
	Dias           []DiaDeAnalitica    `json:"dias"`
	Conversaciones int                 `json:"conversaciones"`
	ConAgente      int                 `json:"conAgente"`
	Pausadas       int                 `json:"pausadas"`
	CasosAbiertos  int                 `json:"casosAbiertos"`
	CasosResueltos int                 `json:"casosResueltos"`
	Turnos         int                 `json:"turnos"`
	TurnosFallidos int                 `json:"turnosFallidos"`
	Coste          float64             `json:"coste"`
	Contactos      int                 `json:"contactos"`
	PorAgente      []AgenteDeAnalitica `json:"porAgente"`
}

type AgenteDeAnalitica struct {
	Nombre   string  `json:"nombre"`
	Turnos   int     `json:"turnos"`
	Fallidos int     `json:"fallidos"`
	Coste    float64 `json:"coste"`
}

type RepoAnalitica struct{ pool *pgxpool.Pool }

func NuevoRepoAnalitica(pool *pgxpool.Pool) *RepoAnalitica { return &RepoAnalitica{pool: pool} }

// Resumen junta, para los últimos `dias` días: la serie diaria de mensajes y
// turnos, el estado actual de la bandeja y el reparto por agente.
func (r *RepoAnalitica) Resumen(ctx context.Context, ownerID, zona string, dias int) (ResumenDeAnalitica, error) {
	if dias <= 0 {
		dias = 14
	}
	if dias > 90 {
		dias = 90
	}
	if zona == "" {
		zona = "America/Lima"
	}
	var resumen ResumenDeAnalitica

	// 1. la serie diaria. Se generan los días primero para que un día sin
	// mensajes aparezca en cero en vez de desaparecer y falsear la gráfica.
	filas, err := r.pool.Query(ctx, `
		with dias as (
			select generate_series(
				(now() at time zone $1)::date - ($2::int - 1),
				(now() at time zone $1)::date,
				'1 day')::date as dia
		)
		select to_char(d.dia, 'YYYY-MM-DD'),
		       coalesce(m.entrantes, 0), coalesce(m.salientes, 0),
		       coalesce(t.turnos, 0), coalesce(t.fallidos, 0), coalesce(t.coste, 0)
		from dias d
		left join (
			select (ts at time zone $1)::date as dia,
			       count(*) filter (where not from_me) as entrantes,
			       count(*) filter (where from_me) as salientes
			from messages
			where ts >= (now() at time zone $1)::date - ($2::int - 1)
			group by 1
		) m on m.dia = d.dia
		left join (
			select (t.creado at time zone $1)::date as dia,
			       count(*) as turnos,
			       count(*) filter (where t.estado = 'failed') as fallidos,
			       coalesce(sum(t.coste_usd), 0) as coste
			from turnos t
			join hilos h on h.id = t.hilo_id
			where h.owner_id = $3 and t.origen <> 'prueba'
			  and t.creado >= (now() at time zone $1)::date - ($2::int - 1)
			group by 1
		) t on t.dia = d.dia
		order by d.dia`, zona, dias, ownerID)
	if err != nil {
		return resumen, err
	}
	defer filas.Close()
	for filas.Next() {
		var dia DiaDeAnalitica
		if err := filas.Scan(&dia.Dia, &dia.Entrantes, &dia.Salientes, &dia.Turnos,
			&dia.Fallidos, &dia.Coste); err != nil {
			return resumen, err
		}
		resumen.Dias = append(resumen.Dias, dia)
		resumen.Turnos += dia.Turnos
		resumen.TurnosFallidos += dia.Fallidos
		resumen.Coste += dia.Coste
	}
	if err := filas.Err(); err != nil {
		return resumen, err
	}

	// 2. el estado de la bandeja, hoy.
	if err := r.pool.QueryRow(ctx, `
		select count(*),
		       count(*) filter (where agente_id is not null),
		       count(*) filter (where pausado)
		from conversations`).Scan(&resumen.Conversaciones, &resumen.ConAgente,
		&resumen.Pausadas); err != nil {
		return resumen, err
	}
	if err := r.pool.QueryRow(ctx, `select count(*) from contacts`).Scan(&resumen.Contactos); err != nil {
		return resumen, err
	}

	// 3. los casos: abiertos y resueltos.
	if err := r.pool.QueryRow(ctx, `
		select count(*) filter (where estado <> 'resuelto'),
		       count(*) filter (where estado = 'resuelto')
		from casos where owner_id = $1`, ownerID).Scan(&resumen.CasosAbiertos,
		&resumen.CasosResueltos); err != nil {
		return resumen, err
	}

	// 4. el reparto por agente, para saber cuál cuesta y cuál falla.
	porAgente, err := r.pool.Query(ctx, `
		select coalesce(a.nombre, 'sin agente'),
		       count(*),
		       count(*) filter (where t.estado = 'failed'),
		       coalesce(sum(t.coste_usd), 0)
		from turnos t
		join hilos h on h.id = t.hilo_id
		left join agentes a on a.id = t.agente_id
		where h.owner_id = $1 and t.origen <> 'prueba'
		  and t.creado >= (now() at time zone $2)::date - ($3::int - 1)
		group by 1
		order by 2 desc`, ownerID, zona, dias)
	if err != nil {
		return resumen, err
	}
	defer porAgente.Close()
	for porAgente.Next() {
		var a AgenteDeAnalitica
		if err := porAgente.Scan(&a.Nombre, &a.Turnos, &a.Fallidos, &a.Coste); err != nil {
			return resumen, err
		}
		resumen.PorAgente = append(resumen.PorAgente, a)
	}
	return resumen, porAgente.Err()
}
