package repositorios

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Canal struct {
	Proveedor       string
	Habilitado      bool
	Modo            string
	EnlaceModo      string
	NumeroPermitido string

	// Credenciales de la api oficial de meta. Los secretos van cifrados con
	// la boveda; el resto son identificadores publicos.
	MetaPhoneNumberID     string
	MetaWABAID            string
	MetaTokenCifrado      []byte
	MetaSecretoAppCifrado []byte
	MetaVerificarCifrado  []byte
	MetaNumero            string
	MetaNombre            string

	// Telegram. El token del bot va cifrado con la boveda; el resto es lo que
	// la interfaz necesita para mostrar la conexión y lo que usa la ingesta.
	TelegramTokenCifrado      []byte
	TelegramBotUsername       string
	TelegramBotName           string
	TelegramAllowedUserID     string
	TelegramAllowedName       string
	TelegramAllowedUsername   string
	TelegramCandidateID       string
	TelegramCandidateName     string
	TelegramCandidateUsername string
	TelegramPairingCode       string
	TelegramPairingExpires    *time.Time
}

type RepoCanales struct{ pool *pgxpool.Pool }

func NuevoRepoCanales(pool *pgxpool.Pool) *RepoCanales { return &RepoCanales{pool: pool} }

func (r *RepoCanales) Obtener(ctx context.Context, proveedor string) (Canal, error) {
	var c Canal
	err := r.pool.QueryRow(ctx, `
		select proveedor, habilitado, modo, coalesce(enlace_modo, ''), coalesce(numero_permitido, ''),
		       coalesce(meta_phone_number_id, ''), coalesce(meta_waba_id, ''),
		       meta_token_cifrado, meta_secreto_app_cifrado, meta_verificar_token_cifrado,
		       coalesce(meta_numero, ''), coalesce(meta_nombre, ''),
		       telegram_token_cifrado, coalesce(telegram_bot_username, ''),
		       coalesce(telegram_bot_name, ''), coalesce(telegram_allowed_user_id, ''),
		       coalesce(telegram_allowed_name, ''), coalesce(telegram_allowed_username, ''),
		       coalesce(telegram_candidate_id, ''), coalesce(telegram_candidate_name, ''),
		       coalesce(telegram_candidate_username, ''), coalesce(telegram_pairing_code, ''),
		       telegram_pairing_expires
		from canales where proveedor = $1`, proveedor).
		Scan(&c.Proveedor, &c.Habilitado, &c.Modo, &c.EnlaceModo, &c.NumeroPermitido,
			&c.MetaPhoneNumberID, &c.MetaWABAID,
			&c.MetaTokenCifrado, &c.MetaSecretoAppCifrado, &c.MetaVerificarCifrado,
			&c.MetaNumero, &c.MetaNombre,
			&c.TelegramTokenCifrado, &c.TelegramBotUsername, &c.TelegramBotName,
			&c.TelegramAllowedUserID, &c.TelegramAllowedName, &c.TelegramAllowedUsername,
			&c.TelegramCandidateID, &c.TelegramCandidateName, &c.TelegramCandidateUsername,
			&c.TelegramPairingCode, &c.TelegramPairingExpires)
	if errors.Is(err, pgx.ErrNoRows) {
		modo := "linked"
		if proveedor == "telegram" {
			modo = "polling"
		}
		return Canal{Proveedor: proveedor, Modo: modo}, nil
	}
	if err != nil {
		return Canal{}, err
	}
	return c, nil
}

func (r *RepoCanales) Guardar(ctx context.Context, c Canal) error {
	_, err := r.pool.Exec(ctx, `
		insert into canales (proveedor, habilitado, modo, enlace_modo, numero_permitido, actualizado)
		values ($1, $2, $3, nullif($4, ''), nullif($5, ''), now())
		on conflict (proveedor) do update set
			habilitado = excluded.habilitado,
			modo = excluded.modo,
			enlace_modo = excluded.enlace_modo,
			numero_permitido = excluded.numero_permitido,
			actualizado = now()`,
		c.Proveedor, c.Habilitado, c.Modo, c.EnlaceModo, c.NumeroPermitido)
	return err
}

// GuardarMeta deja la fila en modo webhook y conserva la configuracion del QR
// (habilitado, enlace_modo, numero_permitido) por si el dueno vuelve a
// whatsmeow. Los secretos llegan ya cifrados.
func (r *RepoCanales) GuardarMeta(ctx context.Context, c Canal) error {
	_, err := r.pool.Exec(ctx, `
		insert into canales (proveedor, habilitado, modo, meta_phone_number_id, meta_waba_id,
		                     meta_token_cifrado, meta_secreto_app_cifrado, meta_verificar_token_cifrado,
		                     meta_numero, meta_nombre, actualizado)
		values ($1, false, 'webhook', $2, $3, $4, $5, $6, nullif($7, ''), nullif($8, ''), now())
		on conflict (proveedor) do update set
			modo = 'webhook',
			meta_phone_number_id = excluded.meta_phone_number_id,
			meta_waba_id = excluded.meta_waba_id,
			meta_token_cifrado = excluded.meta_token_cifrado,
			meta_secreto_app_cifrado = excluded.meta_secreto_app_cifrado,
			meta_verificar_token_cifrado = excluded.meta_verificar_token_cifrado,
			meta_numero = excluded.meta_numero,
			meta_nombre = excluded.meta_nombre,
			actualizado = now()`,
		c.Proveedor, c.MetaPhoneNumberID, c.MetaWABAID,
		c.MetaTokenCifrado, c.MetaSecretoAppCifrado, c.MetaVerificarCifrado,
		c.MetaNumero, c.MetaNombre)
	return err
}

// BorrarMeta apaga la conexion oficial y deja la fila lista para volver a
// whatsmeow. No borra la configuracion del QR.
func (r *RepoCanales) BorrarMeta(ctx context.Context, proveedor string) error {
	_, err := r.pool.Exec(ctx, `
		update canales set
			modo = 'linked',
			meta_phone_number_id = null,
			meta_waba_id = null,
			meta_token_cifrado = null,
			meta_secreto_app_cifrado = null,
			meta_verificar_token_cifrado = null,
			meta_numero = null,
			meta_nombre = null,
			actualizado = now()
		where proveedor = $1`, proveedor)
	return err
}

// GuardarTelegram deja la fila de telegram con su token cifrado y el estado de
// vinculación. No toca las columnas de whatsapp. La fila de whatsapp no existe
// aquí: son dos proveedores distintos en la misma tabla.
func (r *RepoCanales) GuardarTelegram(ctx context.Context, c Canal) error {
	_, err := r.pool.Exec(ctx, `
		insert into canales (proveedor, habilitado, modo,
		                     telegram_token_cifrado, telegram_bot_username, telegram_bot_name,
		                     telegram_allowed_user_id, telegram_allowed_name, telegram_allowed_username,
		                     telegram_candidate_id, telegram_candidate_name, telegram_candidate_username,
		                     telegram_pairing_code, telegram_pairing_expires, actualizado)
		values ('telegram', $1, 'polling', $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, now())
		on conflict (proveedor) do update set
			habilitado = excluded.habilitado,
			modo = 'polling',
			telegram_token_cifrado = excluded.telegram_token_cifrado,
			telegram_bot_username = excluded.telegram_bot_username,
			telegram_bot_name = excluded.telegram_bot_name,
			telegram_allowed_user_id = excluded.telegram_allowed_user_id,
			telegram_allowed_name = excluded.telegram_allowed_name,
			telegram_allowed_username = excluded.telegram_allowed_username,
			telegram_candidate_id = excluded.telegram_candidate_id,
			telegram_candidate_name = excluded.telegram_candidate_name,
			telegram_candidate_username = excluded.telegram_candidate_username,
			telegram_pairing_code = excluded.telegram_pairing_code,
			telegram_pairing_expires = excluded.telegram_pairing_expires,
			actualizado = now()`,
		c.Habilitado, c.TelegramTokenCifrado, c.TelegramBotUsername, c.TelegramBotName,
		nullSiVacio(c.TelegramAllowedUserID), nullSiVacio(c.TelegramAllowedName),
		nullSiVacio(c.TelegramAllowedUsername),
		nullSiVacio(c.TelegramCandidateID), nullSiVacio(c.TelegramCandidateName),
		nullSiVacio(c.TelegramCandidateUsername),
		nullSiVacio(c.TelegramPairingCode), c.TelegramPairingExpires)
	return err
}

func (r *RepoCanales) CambiarModo(ctx context.Context, proveedor, modo string) error {
	_, err := r.pool.Exec(ctx, `
		insert into canales (proveedor, modo, actualizado)
		values ($1, $2, now())
		on conflict (proveedor) do update set
			modo = excluded.modo,
			actualizado = now()`,
		proveedor, modo)
	return err
}

func (r *RepoCanales) Borrar(ctx context.Context, proveedor string) error {
	_, err := r.pool.Exec(ctx, `delete from canales where proveedor = $1`, proveedor)
	return err
}
