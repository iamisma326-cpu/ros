package repositorios

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type RepoNombres struct {
	pool *pgxpool.Pool
}

func NuevoRepoNombres(pool *pgxpool.Pool) *RepoNombres {
	return &RepoNombres{pool: pool}
}

func (r *RepoNombres) GuardarNombre(ctx context.Context, jid, nombre string) error {
	if nombre == "" {
		return nil
	}
	_, err := r.pool.Exec(ctx, `
		insert into contacts (jid, nombre) values ($1, $2)
		on conflict (jid) do update
		  set nombre = coalesce(nullif(contacts.nombre, ''), excluded.nombre)`,
		jid, nombre)
	return err
}

func (r *RepoNombres) NombreDeWhatsmeow(ctx context.Context, jid string) string {
	var nombre string
	err := r.pool.QueryRow(ctx, `
		select coalesce(nullif(business_name,''), nullif(full_name,''), nullif(first_name,''), '')
		from whatsmeow_contacts
		where their_jid = $1
		limit 1`, jid).Scan(&nombre)
	if err != nil {
		return ""
	}
	return nombre
}

func (r *RepoNombres) SinNombre(ctx context.Context, limite int) ([]string, error) {
	if limite <= 0 || limite > 500 {
		limite = 100
	}
	filas, err := r.pool.Query(ctx, `
		select distinct m.chat_jid
		from messages m
		left join contacts c on c.jid = m.chat_jid
		where (c.nombre is null or c.nombre = '')
		  and (m.chat_jid like '%@g.us' or m.chat_jid like '%@newsletter')
		limit $1`, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]string, 0, 8)
	for filas.Next() {
		var jid string
		if err := filas.Scan(&jid); err != nil {
			return nil, err
		}
		salida = append(salida, jid)
	}
	return salida, filas.Err()
}

func (r *RepoNombres) NombreGuardado(ctx context.Context, jid string) string {
	var nombre string
	err := r.pool.QueryRow(ctx,
		`select coalesce(nombre,'') from contacts where jid = $1`, jid).Scan(&nombre)
	if err != nil {
		return ""
	}
	return nombre
}
