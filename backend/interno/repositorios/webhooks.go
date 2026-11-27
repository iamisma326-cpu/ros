package repositorios

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Los webhooks de salida: a quién avisar y qué se intentó mandar.

var ErrWebhookNoExiste = errors.New("el webhook no existe")

type Webhook struct {
	ID      int64
	OwnerID string
	Nombre  string
	URL     string
	// Secreto es con qué se firma el cuerpo. No se devuelve nunca entero por
	// la API: se manda solo para saber que hay uno.
	Secreto string
	Eventos []string
	Activo  bool
	Creado  time.Time
}

type EntregaDeWebhook struct {
	ID        int64
	WebhookID int64
	Evento    string
	Cuerpo    json.RawMessage
	Estado    string
	Intentos  int
	Error     string
	Creado    time.Time
}

type RepoWebhooks struct{ pool *pgxpool.Pool }

func NuevoRepoWebhooks(pool *pgxpool.Pool) *RepoWebhooks { return &RepoWebhooks{pool: pool} }

func (r *RepoWebhooks) Listar(ctx context.Context, ownerID string) ([]Webhook, error) {
	filas, err := r.pool.Query(ctx, `
		select id, owner_id, nombre, url, secreto, eventos, activo, creado
		from webhooks where owner_id = $1 order by creado desc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var lista []Webhook
	for filas.Next() {
		var w Webhook
		if err := filas.Scan(&w.ID, &w.OwnerID, &w.Nombre, &w.URL, &w.Secreto,
			&w.Eventos, &w.Activo, &w.Creado); err != nil {
			return nil, err
		}
		lista = append(lista, w)
	}
	return lista, filas.Err()
}

func (r *RepoWebhooks) Crear(ctx context.Context, w Webhook) (Webhook, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into webhooks (owner_id, nombre, url, secreto, eventos, activo)
		values ($1, $2, $3, $4, $5, $6) returning id`,
		w.OwnerID, w.Nombre, w.URL, w.Secreto, w.Eventos, w.Activo).Scan(&id)
	if err != nil {
		return Webhook{}, err
	}
	return r.PorID(ctx, w.OwnerID, id)
}

func (r *RepoWebhooks) PorID(ctx context.Context, ownerID string, id int64) (Webhook, error) {
	var w Webhook
	err := r.pool.QueryRow(ctx, `
		select id, owner_id, nombre, url, secreto, eventos, activo, creado
		from webhooks where id = $1 and owner_id = $2`, id, ownerID).
		Scan(&w.ID, &w.OwnerID, &w.Nombre, &w.URL, &w.Secreto, &w.Eventos, &w.Activo, &w.Creado)
	if errors.Is(err, pgx.ErrNoRows) {
		return Webhook{}, ErrWebhookNoExiste
	}
	return w, err
}

func (r *RepoWebhooks) Borrar(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx, `delete from webhooks where id = $1 and owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrWebhookNoExiste
	}
	return nil
}

func (r *RepoWebhooks) CambiarActivo(ctx context.Context, ownerID string, id int64, activo bool) error {
	res, err := r.pool.Exec(ctx,
		`update webhooks set activo = $3, actualizado = now() where id = $1 and owner_id = $2`,
		id, ownerID, activo)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrWebhookNoExiste
	}
	return nil
}

// AnotarEntrega deja un envío pendiente por cada webhook que escuche el evento.
func (r *RepoWebhooks) AnotarEntrega(ctx context.Context, ownerID, evento string,
	cuerpo []byte) (int, error) {

	res, err := r.pool.Exec(ctx, `
		insert into webhook_entregas (webhook_id, evento, cuerpo)
		select w.id, $2, $3::jsonb from webhooks w
		where w.owner_id = $1 and w.activo
		  and (cardinality(w.eventos) = 0 or $2 = any(w.eventos))`,
		ownerID, evento, string(cuerpo))
	if err != nil {
		return 0, err
	}
	return int(res.RowsAffected()), nil
}

// Pendientes lista las entregas que toca intentar ahora.
func (r *RepoWebhooks) Pendientes(ctx context.Context, limite int) ([]EntregaDeWebhook, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	filas, err := r.pool.Query(ctx, `
		select id, webhook_id, evento, cuerpo::text, estado, intentos, ultimo_error, creado
		from webhook_entregas
		where estado = 'pendiente' and proximo_intento <= now()
		order by proximo_intento asc limit $1`, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var lista []EntregaDeWebhook
	for filas.Next() {
		var e EntregaDeWebhook
		var cuerpo string
		if err := filas.Scan(&e.ID, &e.WebhookID, &e.Evento, &cuerpo, &e.Estado,
			&e.Intentos, &e.Error, &e.Creado); err != nil {
			return nil, err
		}
		e.Cuerpo = json.RawMessage(cuerpo)
		lista = append(lista, e)
	}
	return lista, filas.Err()
}

// MarcarEntrega anota el resultado y cuándo reintentar.
//
// El retraso crece con cada intento: si el receptor está caído, martillear cada
// segundo lo mantiene caído y llena la tabla de fallos iguales.
func (r *RepoWebhooks) MarcarEntrega(ctx context.Context, id int64, entregado bool,
	motivo string, proximo time.Time) error {

	if entregado {
		_, err := r.pool.Exec(ctx, `
			update webhook_entregas set estado = 'entregado', intentos = intentos + 1,
			  entregado_en = now(), ultimo_error = ''
			where id = $1`, id)
		return err
	}
	_, err := r.pool.Exec(ctx, `
		update webhook_entregas set intentos = intentos + 1, ultimo_error = $2,
		  estado = case when intentos + 1 >= 6 then 'fallido' else 'pendiente' end,
		  proximo_intento = $3
		where id = $1`, id, motivo, proximo)
	return err
}

// Entregas de un webhook, para la pantalla: qué se mandó y qué dijo el receptor.
func (r *RepoWebhooks) Entregas(ctx context.Context, webhookID int64, limite int) ([]EntregaDeWebhook, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	filas, err := r.pool.Query(ctx, `
		select id, webhook_id, evento, '{}'::jsonb::text, estado, intentos, ultimo_error, creado
		from webhook_entregas where webhook_id = $1 order by creado desc limit $2`,
		webhookID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var lista []EntregaDeWebhook
	for filas.Next() {
		var e EntregaDeWebhook
		var cuerpo string
		if err := filas.Scan(&e.ID, &e.WebhookID, &e.Evento, &cuerpo, &e.Estado,
			&e.Intentos, &e.Error, &e.Creado); err != nil {
			return nil, err
		}
		lista = append(lista, e)
	}
	return lista, filas.Err()
}
