package repositorios

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// El mapa lid -> telefono.
//
// WhatsApp identifica a la gente de dos formas: por telefono (@s.whatsapp.net) y
// por un identificador opaco (@lid) que no dice nada. whatsmeow mantiene la
// tabla `whatsmeow_lid_map` y la llena sola al sincronizar contactos; hasta la
// fase 2 Ros solo escribia ahi (desde el historial) y nunca leia. Leerla es lo
// que convierte un jid en un telefono con el que se puede buscar a la persona.

type RepoLid struct {
	pool *pgxpool.Pool
}

func NuevoRepoLid(pool *pgxpool.Pool) *RepoLid {
	return &RepoLid{pool: pool}
}

func (r *RepoLid) Guardar(ctx context.Context, lid, pn string) error {
	_, err := r.pool.Exec(ctx, `
		insert into whatsmeow_lid_map (lid, pn)
		values ($1, $2)
		on conflict (lid) do update set pn = excluded.pn`,
		soloUsuario(lid), soloUsuario(pn))
	return err
}

func soloUsuario(jid string) string {
	for i := 0; i < len(jid); i++ {
		if jid[i] == '@' {
			return jid[:i]
		}
	}
	return jid
}

// Numero devuelve el telefono E.164 de un jid, o "" si no se puede saber.
//
// No saberlo no es un error: un contacto recien llegado puede no tener el mapeo
// todavia y la ingesta no puede fallar por eso. Por eso devuelve ("", nil).
//
// El servidor del jid manda, no los digitos: un @lid tambien es numerico, y
// tratarlo como telefono inventaria clientes con numeros de 15 cifras que no
// existen. Solo @s.whatsapp.net y @c.us son telefonos de verdad.
func (r *RepoLid) Numero(ctx context.Context, jid string) (string, error) {
	usuario := usuarioDe(jid)
	if usuario == "" {
		return "", nil
	}

	switch servidorDe(jid) {
	case "", "s.whatsapp.net", "c.us":
		if telefono, vale := telefonoE164(usuario); vale {
			return telefono, nil
		}
		return "", nil

	case "lid":
		return r.numeroDeLid(ctx, usuario)

	default:
		// @g.us, @broadcast, @newsletter: no son personas
		return "", nil
	}
}

func (r *RepoLid) numeroDeLid(ctx context.Context, lid string) (string, error) {
	var pn string
	err := r.pool.QueryRow(ctx, `
		select pn from whatsmeow_lid_map where lid = $1`, lid).Scan(&pn)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	telefono, vale := telefonoE164(strings.TrimSpace(pn))
	if !vale {
		return "", nil
	}
	return telefono, nil
}

// usuarioDe saca la parte de persona de un jid: sin servidor y sin dispositivo.
func usuarioDe(jid string) string {
	if i := strings.IndexByte(jid, '@'); i >= 0 {
		jid = jid[:i]
	}
	if i := strings.IndexByte(jid, ':'); i >= 0 {
		jid = jid[:i]
	}
	return strings.TrimSpace(jid)
}

func servidorDe(jid string) string {
	if i := strings.IndexByte(jid, '@'); i >= 0 {
		return strings.ToLower(strings.TrimSpace(jid[i+1:]))
	}
	return ""
}

// telefonoE164 valida el formato del CHECK de la 0027. La misma regla en Go y en
// SQL: el CHECK es la red, no el único guardia.
func telefonoE164(usuario string) (string, bool) {
	if len(usuario) < 8 || len(usuario) > 15 {
		return "", false
	}
	for i := 0; i < len(usuario); i++ {
		if usuario[i] < '0' || usuario[i] > '9' {
			return "", false
		}
	}
	return "+" + usuario, true
}
