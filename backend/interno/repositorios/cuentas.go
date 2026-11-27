package repositorios

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Las cuentas de canal: por dónde entra y sale cada conversación.

var ErrCuentaNoExiste = errors.New("la cuenta no existe")

type CuentaDeCanal struct {
	ID            int64     `json:"id"`
	OwnerID       string    `json:"-"`
	Proveedor     string    `json:"proveedor"`
	Nombre        string    `json:"nombre"`
	Telefono      string    `json:"telefono"`
	Identificador string    `json:"identificador"`
	Estado        string    `json:"estado"`
	Creado        time.Time `json:"creado"`
	// Conversaciones es cuántos chats tiene: la cifra que dice si una cuenta
	// está viva o es una fila que nadie usa.
	Conversaciones int `json:"conversaciones"`
}

type RepoCuentas struct{ pool *pgxpool.Pool }

func NuevoRepoCuentas(pool *pgxpool.Pool) *RepoCuentas { return &RepoCuentas{pool: pool} }

func (r *RepoCuentas) Listar(ctx context.Context, ownerID string) ([]CuentaDeCanal, error) {
	filas, err := r.pool.Query(ctx, `
		select c.id, c.proveedor, c.nombre, c.telefono, c.identificador, c.estado, c.creado,
		       (select count(*) from conversations v where v.cuenta_id = c.id)
		from canal_cuentas c
		where c.owner_id = $1
		order by c.proveedor, c.creado`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var lista []CuentaDeCanal
	for filas.Next() {
		var c CuentaDeCanal
		if err := filas.Scan(&c.ID, &c.Proveedor, &c.Nombre, &c.Telefono, &c.Identificador,
			&c.Estado, &c.Creado, &c.Conversaciones); err != nil {
			return nil, err
		}
		lista = append(lista, c)
	}
	return lista, filas.Err()
}

func (r *RepoCuentas) Crear(ctx context.Context, c CuentaDeCanal) (CuentaDeCanal, error) {
	if c.Estado == "" {
		c.Estado = "conectada"
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into canal_cuentas (owner_id, proveedor, nombre, telefono, identificador, estado)
		values ($6, $1, $2, $3, $4, $5)
		on conflict (owner_id, proveedor, identificador) do update
		  set nombre = excluded.nombre, telefono = excluded.telefono
		returning id`,
		c.Proveedor, c.Nombre, c.Telefono, c.Identificador, c.Estado, c.OwnerID).Scan(&id)
	if err != nil {
		return CuentaDeCanal{}, err
	}
	return r.PorID(ctx, c.OwnerID, id)
}

func (r *RepoCuentas) PorID(ctx context.Context, ownerID string, id int64) (CuentaDeCanal, error) {
	var c CuentaDeCanal
	err := r.pool.QueryRow(ctx, `
		select c.id, c.proveedor, c.nombre, c.telefono, c.identificador, c.estado, c.creado,
		       (select count(*) from conversations v where v.cuenta_id = c.id)
		from canal_cuentas c where c.id = $1 and c.owner_id = $2`, id, ownerID).
		Scan(&c.ID, &c.Proveedor, &c.Nombre, &c.Telefono, &c.Identificador, &c.Estado,
			&c.Creado, &c.Conversaciones)
	if errors.Is(err, pgx.ErrNoRows) {
		return CuentaDeCanal{}, ErrCuentaNoExiste
	}
	return c, err
}

// PorProveedor devuelve la única cuenta de un proveedor. Con dos cuentas del
// mismo proveedor devuelve la primera: mientras el webhook no diga el
// identificador, no hay forma de distinguirlas, y elegir una es mejor que no
// asignar ninguna.
func (r *RepoCuentas) PorProveedor(ctx context.Context, ownerID, proveedor string) (CuentaDeCanal, error) {
	var c CuentaDeCanal
	err := r.pool.QueryRow(ctx, `
		select c.id, c.proveedor, c.nombre, c.telefono, c.identificador, c.estado, c.creado, 0
		from canal_cuentas c
		where c.owner_id = $1 and c.proveedor = $2
		order by c.creado limit 1`, ownerID, proveedor).
		Scan(&c.ID, &c.Proveedor, &c.Nombre, &c.Telefono, &c.Identificador, &c.Estado, &c.Creado,
			&c.Conversaciones)
	if errors.Is(err, pgx.ErrNoRows) {
		return CuentaDeCanal{}, ErrCuentaNoExiste
	}
	return c, err
}

func (r *RepoCuentas) Borrar(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx, `delete from canal_cuentas where id = $1 and owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrCuentaNoExiste
	}
	return nil
}

// AsignarCuenta deja la conversación ligada a la cuenta por la que entró. No
// se cambia una cuenta ya puesta: si el chat se abrió por un número, sigue
// siendo de ese número.
func (r *RepoCuentas) AsignarCuenta(ctx context.Context, chatJID string, cuentaID int64) error {
	_, err := r.pool.Exec(ctx, `
		update conversations set cuenta_id = $2
		where chat_jid = $1 and cuenta_id is null`, chatJID, cuentaID)
	return err
}
