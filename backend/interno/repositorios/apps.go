package repositorios

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"ros/backend/interno/modelos"
)

var ErrSinConexion = errors.New("esa app no tiene ninguna cuenta conectada")

var ErrIDNoValido = errors.New("ese identificador de cuenta no es valido")

var ErrStateInvalido = errors.New("el state de oauth no es valido")

func (r *RepoAgente) GuardarEnBoveda(ctx context.Context, ownerID, etiqueta string, blob []byte) (string, error) {
	var id string
	err := r.pool.QueryRow(ctx, `
		insert into boveda_entradas (owner_id, etiqueta, blob)
		values ($1, $2, $3)
		returning id`, ownerID, etiqueta, blob).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("no pude guardar en la boveda: %w", err)
	}
	return id, nil
}

func (r *RepoAgente) LeerBoveda(ctx context.Context, id string) ([]byte, error) {
	var blob []byte
	err := r.pool.QueryRow(ctx, `select blob from boveda_entradas where id = $1`, id).Scan(&blob)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("no existe esa entrada de boveda")
		}
		return nil, err
	}
	return blob, nil
}

func (r *RepoAgente) ActualizarBoveda(ctx context.Context, id string, blob []byte) error {
	tag, err := r.pool.Exec(ctx, `
		update boveda_entradas set blob = $2, actualizada_en = now() where id = $1`,
		id, blob)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("no existe esa entrada de boveda")
	}
	return nil
}

func (r *RepoAgente) BorrarBoveda(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `delete from boveda_entradas where id = $1`, id)
	return err
}

const columnasConexion = `id, owner_id, slug, coalesce(account_id,''),
	coalesce(account_email,''), provider_id, boveda_id, scopes,
	creada_en, revocada_en, coalesce(ultimo_error,''),
	coalesce(endpoint,''), coalesce(auth,'oauth'), coalesce(nombre,'')`

func escanearConexion(fila interface {
	Scan(dest ...any) error
}) (modelos.Conexion, error) {
	var c modelos.Conexion
	err := fila.Scan(&c.ID, &c.OwnerID, &c.Slug, &c.CuentaID, &c.CuentaMail,
		&c.Proveedor, &c.BovedaID, &c.Scopes, &c.Creada, &c.Revocada, &c.UltimoErr,
		&c.Endpoint, &c.Auth, &c.Nombre)
	return c, err
}

func (r *RepoAgente) GuardarConexion(ctx context.Context, c modelos.Conexion) (modelos.Conexion, error) {
	fila := r.pool.QueryRow(ctx, `
		insert into app_connections (owner_id, slug, account_id, account_email,
			provider_id, boveda_id, scopes, endpoint, auth, nombre)
		values ($1, $2, nullif($3,''), nullif($4,''), $5, $6, $7, nullif($8,''),
			coalesce(nullif($9,''), 'oauth'), nullif($10,''))
		on conflict (owner_id, provider_id, account_id) where account_id is not null
		do update set slug = excluded.slug,
		              account_email = excluded.account_email,
		              boveda_id = excluded.boveda_id,
		              scopes = excluded.scopes,
		              endpoint = excluded.endpoint,
		              auth = excluded.auth,
		              nombre = excluded.nombre,
		              revocada_en = null,
		              ultimo_error = null
		returning `+columnasConexion,
		c.OwnerID, c.Slug, c.CuentaID, c.CuentaMail, c.Proveedor, c.BovedaID, c.Scopes,
		c.Endpoint, c.Auth, c.Nombre)
	return escanearConexion(fila)
}

func (r *RepoAgente) GuardarConexionPropia(ctx context.Context, c modelos.Conexion) (modelos.Conexion, error) {
	actualizada, err := escanearConexion(r.pool.QueryRow(ctx, `
		update app_connections
		set slug = $3, nombre = $4, auth = $5, boveda_id = $6,
		    revocada_en = null, ultimo_error = null
		where owner_id = $1 and endpoint = $2 and revocada_en is null
		returning `+columnasConexion,
		c.OwnerID, c.Endpoint, c.Slug, c.Nombre, c.Auth, c.BovedaID))
	if err == nil {
		return actualizada, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return modelos.Conexion{}, err
	}

	return escanearConexion(r.pool.QueryRow(ctx, `
		insert into app_connections (owner_id, slug, provider_id, boveda_id,
			endpoint, auth, nombre)
		values ($1, $2, $3, $4, $5, $6, $7)
		returning `+columnasConexion,
		c.OwnerID, c.Slug, c.Proveedor, c.BovedaID, c.Endpoint, c.Auth, c.Nombre))
}

func (r *RepoAgente) RevocarConexionPorID(ctx context.Context, ownerID, id string) (string, error) {
	if _, err := uuid.Parse(id); err != nil {
		return "", ErrIDNoValido
	}
	var bovedaID *string
	err := r.pool.QueryRow(ctx, `
		update app_connections set revocada_en = now()
		where owner_id = $1 and id = $2::uuid and revocada_en is null
		returning boveda_id`, ownerID, id).Scan(&bovedaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrSinConexion
		}
		return "", err
	}
	if bovedaID == nil {
		return "", nil
	}
	return *bovedaID, nil
}

func (r *RepoAgente) ConexionesDe(ctx context.Context, ownerID, slug string) ([]modelos.Conexion, error) {
	consulta := `select ` + columnasConexion + `
		from app_connections
		where owner_id = $1 and revocada_en is null`
	args := []any{ownerID}
	if slug != "" {
		consulta += ` and slug = $2`
		args = append(args, slug)
	}
	consulta += ` order by creada_en desc`

	filas, err := r.pool.Query(ctx, consulta, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var out []modelos.Conexion
	for filas.Next() {
		c, err := escanearConexion(filas)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, filas.Err()
}

func (r *RepoAgente) ConexionDeUno(ctx context.Context, ownerID, slug string) (modelos.Conexion, error) {
	filas, err := r.ConexionesDe(ctx, ownerID, slug)
	if err != nil {
		return modelos.Conexion{}, err
	}
	if len(filas) == 0 {
		return modelos.Conexion{}, ErrSinConexion
	}
	return filas[0], nil
}

func (r *RepoAgente) MarcarError(ctx context.Context, id, motivo string) error {
	_, err := r.pool.Exec(ctx,
		`update app_connections set ultimo_error = $2 where id = $1`, id, motivo)
	return err
}

func (r *RepoAgente) RevocarConexion(ctx context.Context, ownerID, slug string) (string, error) {
	var bovedaID *string
	err := r.pool.QueryRow(ctx, `
		update app_connections set revocada_en = now()
		where owner_id = $1 and slug = $2 and revocada_en is null
		returning boveda_id`, ownerID, slug).Scan(&bovedaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrSinConexion
		}
		return "", err
	}
	if bovedaID == nil {
		return "", nil
	}
	return *bovedaID, nil
}

func (r *RepoAgente) CrearEstado(ctx context.Context, e modelos.EstadoOAuth) error {
	_, err := r.pool.Exec(ctx, `
		insert into app_oauth_estados (state, owner_id, slug, redirect_uri, verificador, expira_en)
		values ($1, $2, $3, $4, $5, now() + $6::interval)`,
		e.State, e.OwnerID, e.Slug, e.RedirectURI, e.Verificador,
		fmt.Sprintf("%d seconds", int(time.Until(e.ExpiraEn).Seconds())))
	return err
}

func (r *RepoAgente) ConsumirEstado(ctx context.Context, state string) (modelos.EstadoOAuth, error) {
	var e modelos.EstadoOAuth
	err := r.pool.QueryRow(ctx, `
		update app_oauth_estados
		set usado_en = now()
		where state = $1 and usado_en is null and expira_en > now()
		returning state, owner_id, slug, redirect_uri,
		          coalesce(verificador,''), creado_en, expira_en, usado_en`,
		state).Scan(&e.State, &e.OwnerID, &e.Slug, &e.RedirectURI,
		&e.Verificador, &e.Creado, &e.ExpiraEn, &e.Usado)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return modelos.EstadoOAuth{}, ErrStateInvalido
		}
		return modelos.EstadoOAuth{}, err
	}
	return e, nil
}

func (r *RepoAgente) LimpiarEstados(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		delete from app_oauth_estados
		where expira_en < now() - interval '1 hour'
		   or usado_en < now() - interval '1 hour'`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *RepoAgente) GuardarHerramientas(ctx context.Context, redirectURI string, hs []modelos.HerramientaDescubierta) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `delete from app_tools where redirect_uri = $1`, redirectURI); err != nil {
		return err
	}
	for _, h := range hs {
		esquema := string(h.Esquema)
		if esquema == "" {
			esquema = `{"type":"object","properties":{}}`
		}
		anotaciones := string(h.Anotaciones)
		if anotaciones == "" {
			anotaciones = `null`
		}
		if _, err := tx.Exec(ctx, `
			insert into app_tools (redirect_uri, nombre, descripcion, esquema, anotaciones)
			values ($1, $2, $3, $4::jsonb, $5::jsonb)`,
			redirectURI, h.Nombre, h.Descripcion, esquema, anotaciones); err != nil {
			return fmt.Errorf("no pude guardar la herramienta %q: %w", h.Nombre, err)
		}
	}
	return tx.Commit(ctx)
}

func (r *RepoAgente) HerramientasDe(ctx context.Context, redirectURI string) ([]modelos.HerramientaDescubierta, error) {
	filas, err := r.pool.Query(ctx, `
		select redirect_uri, nombre, coalesce(descripcion,''), esquema,
		       coalesce(anotaciones, 'null'::jsonb), actualizada_en
		from app_tools where redirect_uri = $1 order by nombre`, redirectURI)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var out []modelos.HerramientaDescubierta
	for filas.Next() {
		var h modelos.HerramientaDescubierta
		if err := filas.Scan(&h.RedirectURI, &h.Nombre, &h.Descripcion,
			&h.Esquema, &h.Anotaciones, &h.Actualizada); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, filas.Err()
}

func (r *RepoAgente) GuardarEvento(ctx context.Context, e modelos.EventoApp) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		insert into app_eventos (id, owner_id, slug, account_id, resumen, estado, datos)
		values ($1, $2, $3, nullif($4,''), $5, 'pendiente', $6)
		on conflict (id) do nothing`,
		e.ID, e.OwnerID, e.Slug, e.CuentaID, e.Resumen, e.Datos)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *RepoAgente) EventosPendientes(ctx context.Context, ownerID string, limite int) ([]modelos.EventoApp, error) {
	if limite <= 0 {
		limite = 20
	}
	filas, err := r.pool.Query(ctx, `
		select id, owner_id, slug, coalesce(account_id,''), resumen, estado,
		       coalesce(datos, 'null'::jsonb), creado_en, tomado_en
		from app_eventos
		where owner_id = $1 and estado = 'pendiente'
		order by creado_en limit $2`, ownerID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var out []modelos.EventoApp
	for filas.Next() {
		var e modelos.EventoApp
		if err := filas.Scan(&e.ID, &e.OwnerID, &e.Slug, &e.CuentaID, &e.Resumen,
			&e.Estado, &e.Datos, &e.Creado, &e.Tomado); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, filas.Err()
}

func (r *RepoAgente) TomarEvento(ctx context.Context, id string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		update app_eventos set estado = 'tomado', tomado_en = now()
		where id = $1 and estado = 'pendiente'`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *RepoAgente) GuardarMetadataOAuth(ctx context.Context, endpoint string, m modelos.MetadataOAuth) error {
	_, err := r.pool.Exec(ctx, `
		insert into app_oauth_meta (endpoint, autorizar, token, scopes, cliente_id, cliente_secreto, descubierto_en, actualizado_en)
		values ($1, $2, $3, $4, $5, $6, now(), now())
		on conflict (endpoint) do update set
			autorizar = excluded.autorizar,
			token = excluded.token,
			scopes = excluded.scopes,
			cliente_id = case
				when excluded.cliente_id = '' then app_oauth_meta.cliente_id
				else excluded.cliente_id
			end,
			cliente_secreto = case
				when excluded.cliente_id = '' then app_oauth_meta.cliente_secreto
				else excluded.cliente_secreto
			end,
			actualizado_en = now()`,
		endpoint, m.AuthorizationEndpoint, m.TokenEndpoint, m.ScopesSupported,
		m.ClientID, m.ClientSecret)
	return err
}

func (r *RepoAgente) MetadataOAuthDe(ctx context.Context, endpoint string) (modelos.MetadataOAuth, error) {
	var m modelos.MetadataOAuth
	err := r.pool.QueryRow(ctx, `
		select autorizar, token, scopes, coalesce(cliente_id,''), coalesce(cliente_secreto,'')
		from app_oauth_meta where endpoint = $1`,
		endpoint).Scan(&m.AuthorizationEndpoint, &m.TokenEndpoint, &m.ScopesSupported,
		&m.ClientID, &m.ClientSecret)
	if err != nil {
		return modelos.MetadataOAuth{}, ErrSinConexion
	}
	return m, nil
}
