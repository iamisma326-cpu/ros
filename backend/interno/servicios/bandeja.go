// bandeja: "quien me escribio hoy". es la pantalla principal del CRM.
package servicios

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type FilaBandeja struct {
	JID         string `json:"jid"`
	Nombre      string `json:"nombre"`
	Cantidad    int    `json:"cantidad"`
	UltimoTexto string `json:"ultimoTexto"`
	UltimaFecha string `json:"ultimaFecha"`
}

type ServicioBandeja struct {
	pool *pgxpool.Pool
}

func NuevoServicioBandeja(pool *pgxpool.Pool) *ServicioBandeja {
	return &ServicioBandeja{pool: pool}
}

// DelDia agrupa por contacto los mensajes recibidos hoy.
// la zona viene de la base, no de la URL: un JID ahi hace abortar a Postgres
func (s *ServicioBandeja) DelDia(ctx context.Context, zona string) ([]FilaBandeja, error) {
	if zona == "" {
		zona = "UTC"
	}

	// los chats pueden venir con LID; el mapa del sqlstore da el numero real.
	// el orden del coalesce importa: contacts.nombre manda porque es donde se
	// cachea lo resuelto (grupos incluidos); despues el nombre que whatsapp ya
	// sincronizo en whatsmeow_contacts; despues el numero; y el jid al final.
	filas, err := s.pool.Query(ctx, `
		select m.chat_jid,
		       coalesce(
		         nullif(c.nombre, ''),
		         nullif(wc.business_name, ''),
		         nullif(wc.full_name, ''),
		         nullif(wc.first_name, ''),
		         l.pn,
		         c.alias,
		         m.chat_jid
		       ) as nombre,
		       count(*)::int as cantidad,
		       (array_agg(coalesce(m.texto, m.caption, '')))[1] as ultimo_texto,
		       max(m.ts)::text as ultima_fecha
		from messages m
		left join contacts c on c.jid = m.chat_jid
		left join whatsmeow_contacts wc on wc.their_jid = m.chat_jid
		left join whatsmeow_lid_map l on l.lid = split_part(m.chat_jid, '@', 1)
		where not m.from_me
		  and m.ts >= date_trunc('day', now() at time zone $1) at time zone $1
		group by m.chat_jid, c.nombre, c.alias, l.pn,
		         wc.business_name, wc.full_name, wc.first_name
		order by max(m.ts) desc
		limit 200`, zona)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]FilaBandeja, 0, 16)
	for filas.Next() {
		var f FilaBandeja
		if err := filas.Scan(&f.JID, &f.Nombre, &f.Cantidad, &f.UltimoTexto, &f.UltimaFecha); err != nil {
			return nil, err
		}
		salida = append(salida, f)
	}
	return salida, filas.Err()
}
