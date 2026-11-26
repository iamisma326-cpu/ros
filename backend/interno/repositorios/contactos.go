package repositorios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// La ficha del contacto: quien es, como se le escribe y si se le puede escribir.
//
// Hasta la fase 2 los contactos eran una fila que solo guardaba el nombre. Aqui
// pasan a ser el lugar donde vive el veto: `bloqueado` y `recusa_marketing` no
// son etiquetas decorativas, son las dos columnas que impiden que una campania
// le escriba a quien pidio que no le escriban.

var ErrContactoNoExiste = errors.New("el contacto no existe")

type Contacto struct {
	JID       string
	EmpresaID *string // A que empresa pertenece, si alguna.
	Numero    string  // E.164 con '+' y sin separadores. "" = no se sabe todavia.
	Nombre    string
	Alias     string
	Notas     string
	Bloqueado bool
	Recusa    *time.Time
	Campos    map[string]any
	Creado    time.Time

	Actualizado time.Time
}

// CambioContacto: nil = no tocar. Es la unica forma de distinguir "no lo mandes"
// de "mandalo vacio", que en una ficha con notas es la diferencia entre no
// editar y borrar.
type CambioContacto struct {
	Numero    *string
	Nombre    *string
	Alias     *string
	Notas     *string
	Bloqueado *bool
	// Recusa enciende o apaga la recusa de marketing. Se guarda como fecha
	// porque "desde cuando" es el dato que se necesita si algun dia se discute.
	Recusa *bool
	Campos map[string]any
}

type RepoContactos struct {
	pool *pgxpool.Pool
}

func NuevoRepoContactos(pool *pgxpool.Pool) *RepoContactos {
	return &RepoContactos{pool: pool}
}

const columnasDeContacto = `jid, coalesce(num, ''), coalesce(nombre, ''), coalesce(alias, ''),
	coalesce(notas, ''), bloqueado, recusa_marketing, campos, creado, actualizado, empresa_id`

func leerContacto(fila pgx.Row) (Contacto, error) {
	var c Contacto
	err := fila.Scan(&c.JID, &c.Numero, &c.Nombre, &c.Alias, &c.Notas,
		&c.Bloqueado, &c.Recusa, &c.Campos, &c.Creado, &c.Actualizado, &c.EmpresaID)
	return c, err
}

// Asegurar crea la fila si no existe. Devuelve la ficha completa para no tener
// que volver a preguntar: la ingesta la necesita en el mismo paso.
func (r *RepoContactos) Asegurar(ctx context.Context, jid string) (Contacto, error) {
	if strings.TrimSpace(jid) == "" {
		return Contacto{}, ErrContactoNoExiste
	}
	_, err := r.pool.Exec(ctx, `
		insert into contacts (jid) values ($1)
		on conflict (jid) do nothing`, jid)
	if err != nil {
		return Contacto{}, err
	}
	return r.PorJID(ctx, jid)
}

func (r *RepoContactos) PorJID(ctx context.Context, jid string) (Contacto, error) {
	c, err := leerContacto(r.pool.QueryRow(ctx, `
		select `+columnasDeContacto+` from contacts where jid = $1`, jid))
	if errors.Is(err, pgx.ErrNoRows) {
		return Contacto{}, ErrContactoNoExiste
	}
	return c, err
}

// PorTelefono busca por numero exacto: es lo que evita dar de alta dos veces al
// mismo cliente que escribe desde otro dispositivo.
func (r *RepoContactos) PorTelefono(ctx context.Context, numero string) (Contacto, bool, error) {
	c, err := leerContacto(r.pool.QueryRow(ctx, `
		select `+columnasDeContacto+` from contacts where num = $1`, numero))
	if errors.Is(err, pgx.ErrNoRows) {
		return Contacto{}, false, nil
	}
	if err != nil {
		return Contacto{}, false, err
	}
	return c, true, nil
}

// FijarTelefono rellena `num` solo si esta vacio y si nadie mas lo tiene.
//
// Es a proposito un `update ... where` y no un upsert: el numero se escribe una
// vez y no se pisa. Dos jids del mismo telefono (uno @lid y otro @s.whatsapp.net)
// son el mismo cliente; el segundo se queda sin numero en lugar de reventar la
// ingesta contra el indice unico y dejar el mensaje sin guardar.
func (r *RepoContactos) FijarTelefono(ctx context.Context, jid, numero string) (bool, error) {
	if jid == "" || numero == "" {
		return false, nil
	}
	etiqueta, err := r.pool.Exec(ctx, `
		update contacts set num = $2, actualizado = now()
		where jid = $1
		  and num is null
		  and not exists (select 1 from contacts otros where otros.num = $2)`,
		jid, numero)
	if err != nil {
		return false, err
	}
	return etiqueta.RowsAffected() > 0, nil
}

func (r *RepoContactos) Actualizar(ctx context.Context, jid string, cambio CambioContacto) (Contacto, error) {
	etiquetas := []string{"actualizado = now()"}
	args := []any{jid}
	poner := func(sql string, valor any) {
		args = append(args, valor)
		etiquetas = append(etiquetas, fmt.Sprintf(sql, len(args)))
	}
	if cambio.Numero != nil {
		poner("num = nullif($%d, '')", *cambio.Numero)
	}
	if cambio.Nombre != nil {
		poner("nombre = nullif($%d, '')", *cambio.Nombre)
	}
	if cambio.Alias != nil {
		poner("alias = nullif($%d, '')", *cambio.Alias)
	}
	if cambio.Notas != nil {
		poner("notas = $%d", *cambio.Notas)
	}
	if cambio.Bloqueado != nil {
		poner("bloqueado = $%d", *cambio.Bloqueado)
	}
	if cambio.Recusa != nil {
		if *cambio.Recusa {
			etiquetas = append(etiquetas, "recusa_marketing = now()")
		} else {
			etiquetas = append(etiquetas, "recusa_marketing = null")
		}
	}
	if cambio.Campos != nil {
		poner("campos = campos || $%d::jsonb", jsonbTexto(cambio.Campos))
	}

	c, err := leerContacto(r.pool.QueryRow(ctx, `
		update contacts set `+strings.Join(etiquetas, ", ")+`
		where jid = $1
		returning `+columnasDeContacto, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Contacto{}, ErrContactoNoExiste
	}
	if err != nil {
		// el indice unico del telefono: alguien mas ya tiene ese numero
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Contacto{}, ErrTelefonoDeOtro
		}
		return Contacto{}, err
	}
	return c, nil
}

var ErrTelefonoDeOtro = errors.New("ese telefono ya esta en otra ficha")

// Recusar apaga el marketing para ese jid y deja constancia de cuando. Es
// idempotente: si ya estaba recusado no cambia la fecha original.
func (r *RepoContactos) Recusar(ctx context.Context, jid string) (bool, error) {
	etiqueta, err := r.pool.Exec(ctx, `
		update contacts set recusa_marketing = now(), actualizado = now()
		where jid = $1 and recusa_marketing is null`, jid)
	if err != nil {
		return false, err
	}
	return etiqueta.RowsAffected() > 0, nil
}
