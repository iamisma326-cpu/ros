package repositorios

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"ros/backend/interno/modelos"
)

var ErrSinModelo = errors.New("ese proveedor de modelo no está conectado")

const columnasModelo = `id, owner_id, provider, method, etiqueta, base_url,
	clave_final, modelos, coalesce(boveda_id::text, ''), ultimo_error, creada_en`

func escanearModelo(fila pgx.Row) (modelos.ConexionDeModelo, error) {
	var c modelos.ConexionDeModelo
	err := fila.Scan(&c.ID, &c.OwnerID, &c.Provider, &c.Method, &c.Etiqueta, &c.BaseURL,
		&c.ClaveFinal, &c.Modelos, &c.BovedaID, &c.UltimoError, &c.Creada)
	return c, err
}

func (r *RepoAgente) ConexionesDeModelo(ctx context.Context, ownerID string) ([]modelos.ConexionDeModelo, error) {
	filas, err := r.pool.Query(ctx, `select `+columnasModelo+`
		from modelo_conexiones
		where owner_id = $1 and revocada_en is null
		order by creada_en desc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var out []modelos.ConexionDeModelo
	for filas.Next() {
		c, err := escanearModelo(filas)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, filas.Err()
}

func (r *RepoAgente) ConexionDeModeloPorID(ctx context.Context, ownerID, id string) (modelos.ConexionDeModelo, error) {
	if _, err := uuid.Parse(id); err != nil {
		return modelos.ConexionDeModelo{}, ErrIDNoValido
	}
	fila := r.pool.QueryRow(ctx, `select `+columnasModelo+`
		from modelo_conexiones
		where id = $1 and owner_id = $2 and revocada_en is null`, id, ownerID)
	c, err := escanearModelo(fila)
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.ConexionDeModelo{}, ErrSinModelo
	}
	return c, err
}

func (r *RepoAgente) GuardarConexionDeModelo(ctx context.Context, c modelos.ConexionDeModelo) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var anterior *string
	if err := tx.QueryRow(ctx, `
		select boveda_id::text from modelo_conexiones
		where owner_id = $1 and provider = $2 and base_url = $3 and revocada_en is null
		for update`, c.OwnerID, c.Provider, c.BaseURL).Scan(&anterior); err != nil &&
		!errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	var id string
	err = tx.QueryRow(ctx, `
		insert into modelo_conexiones
			(owner_id, provider, method, etiqueta, base_url, clave_final, modelos, boveda_id, ultimo_error)
		values ($1, $2, $3, $4, $5, $6, $7, $8, '')
		on conflict (owner_id, provider, base_url) where revocada_en is null
		do update set
			method = excluded.method,
			etiqueta = excluded.etiqueta,
			clave_final = excluded.clave_final,
			modelos = excluded.modelos,
			boveda_id = excluded.boveda_id,
			ultimo_error = ''
		returning id`,
		c.OwnerID, c.Provider, c.Method, c.Etiqueta, c.BaseURL, c.ClaveFinal,
		jsonbDe(c.Modelos), nullableUUID(c.BovedaID)).Scan(&id)
	if err != nil {
		return "", err
	}

	if anterior != nil && *anterior != c.BovedaID {
		if _, err := tx.Exec(ctx, `delete from boveda_entradas where id = $1`, *anterior); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return id, nil
}

func (r *RepoAgente) ActualizarModelosDeConexion(ctx context.Context, ownerID, id string, catalogo []byte) error {
	if _, err := uuid.Parse(id); err != nil {
		return ErrIDNoValido
	}
	etiqueta, err := r.pool.Exec(ctx, `
		update modelo_conexiones
		set modelos = $3, ultimo_error = ''
		where id = $1 and owner_id = $2 and revocada_en is null`,
		id, ownerID, jsonbDe(catalogo))
	if err != nil {
		return err
	}
	if etiqueta.RowsAffected() == 0 {
		return ErrSinModelo
	}
	return nil
}

func (r *RepoAgente) MarcarErrorDeModelo(ctx context.Context, id, motivo string) error {
	_, err := r.pool.Exec(ctx, `update modelo_conexiones set ultimo_error = $2 where id = $1`,
		id, motivo)
	return err
}

func (r *RepoAgente) RevocarConexionDeModelo(ctx context.Context, ownerID, id string) (string, error) {
	if _, err := uuid.Parse(id); err != nil {
		return "", ErrIDNoValido
	}
	var boveda *string
	err := r.pool.QueryRow(ctx, `
		update modelo_conexiones
		set revocada_en = now()
		where id = $1 and owner_id = $2 and revocada_en is null
		returning boveda_id::text`, id, ownerID).Scan(&boveda)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSinModelo
	}
	if err != nil {
		return "", err
	}
	if _, err := r.pool.Exec(ctx, `
		delete from modelo_seleccion where owner_id = $1 and conexion_id = $2`,
		ownerID, id); err != nil {
		return "", err
	}
	if boveda == nil {
		return "", nil
	}
	return *boveda, nil
}

func (r *RepoAgente) SeleccionDeModelo(ctx context.Context, ownerID string) (modelos.SeleccionDeModelo, error) {
	var s modelos.SeleccionDeModelo
	err := r.pool.QueryRow(ctx, `
		select conexion_id::text, modelo_id, esfuerzo
		from modelo_seleccion where owner_id = $1`, ownerID).
		Scan(&s.ConexionID, &s.ModeloID, &s.Esfuerzo)
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.SeleccionDeModelo{}, ErrSinModelo
	}
	return s, err
}

func (r *RepoAgente) GuardarSeleccionDeModelo(ctx context.Context, ownerID string, s modelos.SeleccionDeModelo) error {
	if _, err := uuid.Parse(s.ConexionID); err != nil {
		return ErrIDNoValido
	}
	esfuerzo := s.Esfuerzo
	if esfuerzo == "" {
		esfuerzo = "off"
	}
	_, err := r.pool.Exec(ctx, `
		insert into modelo_seleccion (owner_id, conexion_id, modelo_id, esfuerzo, actualizada_en)
		values ($1, $2, $3, $4, now())
		on conflict (owner_id) do update set
			conexion_id = excluded.conexion_id,
			modelo_id = excluded.modelo_id,
			esfuerzo = excluded.esfuerzo,
			actualizada_en = now()`, ownerID, s.ConexionID, s.ModeloID, esfuerzo)
	return err
}

func (r *RepoAgente) BorrarSeleccionDeModelo(ctx context.Context, ownerID string) error {
	_, err := r.pool.Exec(ctx, `delete from modelo_seleccion where owner_id = $1`, ownerID)
	return err
}

func nullableUUID(valor string) any {
	if valor == "" {
		return nil
	}
	return valor
}

func jsonbDe(datos []byte) string {
	if len(datos) == 0 {
		return "[]"
	}
	return string(datos)
}
