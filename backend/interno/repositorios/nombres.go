// nombres: los chats no se llaman por su jid. whatsapp guarda el nombre de un
// grupo en sus servidores (no en la tabla de contactos) y el de una persona en
// whatsmeow_contacts. aqui se resuelven y se copian a contacts para que la
// bandeja no tenga que saber de donde vienen.
package repositorios

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RepoNombres resuelve el nombre visible de un chat.
type RepoNombres struct {
	pool *pgxpool.Pool
}

func NuevoRepoNombres(pool *pgxpool.Pool) *RepoNombres {
	return &RepoNombres{pool: pool}
}

// GuardarNombre escribe el nombre en contacts sin pisar uno que ya hubiera.
// Se llama al descubrir un grupo o al ver un mensaje de alguien conocido.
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

// NombreDeWhatsmeow lee el nombre que whatsmeow ya sincronizo. Es la fuente
// gratis: viene del AppStateSync y cubre personas, no grupos.
func (r *RepoNombres) NombreDeWhatsmeow(ctx context.Context, jid string) string {
	var nombre string
	err := r.pool.QueryRow(ctx, `
		select coalesce(nullif(business_name,''), nullif(full_name,''), nullif(first_name,''), '')
		from whatsmeow_contacts
		where their_jid = $1
		limit 1`, jid).Scan(&nombre)
	if err != nil {
		// sin fila no es un error: el contacto existe pero whatsapp no lo conoce
		return ""
	}
	return nombre
}

// SinNombre devuelve los chats sin nombre que son grupos o canales: esos son
// los que la bandeja pinta con el jid crudo.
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

// NombreGuardado devuelve lo que haya en contacts, que es lo que usa la bandeja.
func (r *RepoNombres) NombreGuardado(ctx context.Context, jid string) string {
	var nombre string
	err := r.pool.QueryRow(ctx,
		`select coalesce(nombre,'') from contacts where jid = $1`, jid).Scan(&nombre)
	if err != nil {
		return ""
	}
	return nombre
}
