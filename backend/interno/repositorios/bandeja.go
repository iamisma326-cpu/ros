package repositorios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotaNoExiste = errors.New("la nota no existe")
)

type FiltroBandeja struct {
	Estado   string
	Busqueda string
	Etiqueta string
	// Atencion filtra por conversaciones con la IA activa ("ia") o pausadas
	// para atenderlas a mano ("humano"). Vacío no filtra.
	Atencion string
	SoloNoLeidos bool
	// Grupos aparta los grupos de WhatsApp del listado: "ocultar" deja solo
	// conversaciones de personas, "solo" trae únicamente los grupos. Vacío
	// trae todo. El agente no responde en grupos y un grupo ruidoso ensucia
	// la lista de clientes reales.
	Grupos string
	Antes        time.Time
	AntesJID     string
	AntesFijada  bool
	Limite       int
}

type FilaConversacion struct {
	ChatJID        string
	Nombre         string
	Numero         string
	Estado         string
	NoLeidos       int
	UltimoTexto    string
	UltimoMomento  time.Time
	UltimoDeMi     bool
	Pausado        bool
	Fijada         bool
	PospuestoHasta *time.Time
	Etiquetas      []string
}

type PaginaConversaciones struct {
	Filas           []FilaConversacion
	HayMas          bool
	SiguienteFecha  *time.Time
	SiguienteJID    string
	SiguienteFijada bool
}

type ResumenBandeja struct {
	Abiertas   int
	Pendientes int
	Cerradas   int
	NoLeidos   int
	Pospuestas int
	// ConversacionesSinLeer cuenta las conversaciones con mensajes sin leer,
	// no los mensajes sueltos: es lo que muestran el filtro y el distintivo.
	ConversacionesSinLeer int
}

type Conversacion struct {
	ChatJID        string
	Nombre         string
	Numero         string
	Alias          string
	NotasContacto  string
	Bloqueado      bool
	Recusa         *time.Time
	Estado         string
	NoLeidos       int
	Pausado        bool
	Fijada         bool
	PausadoMotivo  string
	PospuestoHasta *time.Time
	Etiquetas      []string
	UltimoTexto    string
	UltimoMomento  time.Time
	UltimoDeMi     bool
	Creado         time.Time
	// AgenteID y AgenteNombre dicen qué agente atiende esta conversación.
	// AgenteID en cero = el agente por defecto.
	AgenteID     *int64
	AgenteNombre string
	// UltimoEntrante es el último mensaje que escribió el cliente. Es lo que
	// abre (y cierra) la ventana de 24 horas de WhatsApp.
	UltimoEntrante string
}

type MediaMensaje struct {
	Tipo   string
	MIME   string
	Nombre string
	Tamano int64
}

type MensajeConversacion struct {
	ID        int64
	MsgID     string
	ChatJID   string
	AutorJID  string
	DesdeMi   bool
	Momento   time.Time
	Tipo      string
	Texto     string
	Caption   string
	CitaMsgID string
	Reenviado bool
	Efimero   bool
	Estado    string
	Error     string
	Media     *MediaMensaje
}

type NotaConversacion struct {
	ID     int64
	Texto  string
	Autor  string
	Creado time.Time
}

type EtiquetaUso struct {
	Nombre string
	Total  int
}

type RepoBandeja struct {
	pool *pgxpool.Pool
}

func NuevoRepoBandeja(pool *pgxpool.Pool) *RepoBandeja {
	return &RepoBandeja{pool: pool}
}

const baseConversaciones = `
  from conversations c
  left join contacts ct on ct.jid = c.chat_jid`

const columnasConversacion = `
  c.chat_jid,
  coalesce(nullif(ct.nombre, ''), nullif(ct.alias, ''), nullif(ct.num, ''), c.chat_jid) as nombre,
  case when c.chat_jid like '%@lid' then coalesce(ct.num, '')
       else coalesce(nullif(ct.num, ''), nullif(regexp_replace(split_part(c.chat_jid, '@', 1), '\D', '', 'g'), ''), '')
  end as numero,
  c.estado, c.no_leidos, coalesce(c.ultimo_mensaje_texto, '') as ultimo_texto,
  coalesce(c.ultimo_mensaje_at, c.creado) as ultimo_momento, c.ultimo_mensaje_de_mi as ultimo_de_mi,
  c.pausado, c.fijada, c.pospuesto_hasta, c.etiquetas`

func (r *RepoBandeja) Listar(ctx context.Context, f FiltroBandeja) (PaginaConversaciones, error) {
	if f.Limite <= 0 || f.Limite > 100 {
		f.Limite = 40
	}

	condiciones := []string{"true"}
	args := make([]any, 0, 8)
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	switch f.Estado {
	case "abiertas":
		condiciones = append(condiciones, "b.estado in ('abierta', 'pendiente')")
	case "abierta", "pendiente", "cerrada":
		condiciones = append(condiciones, "b.estado = "+arg(f.Estado))
	}
	if f.Busqueda != "" {
		q := "%" + f.Busqueda + "%"
		condiciones = append(condiciones, "(b.nombre ilike "+arg(q)+" or b.numero ilike "+arg(q)+" or b.ultimo_texto ilike "+arg(q)+")")
	}
	if f.Etiqueta != "" {
		condiciones = append(condiciones, arg(f.Etiqueta)+" = any(b.etiquetas)")
	}
	if f.SoloNoLeidos {
		condiciones = append(condiciones, "b.no_leidos > 0")
	}
	switch f.Grupos {
	case "ocultar":
		condiciones = append(condiciones, "(b.chat_jid not like '%@g.us' and b.chat_jid not like '%@broadcast' and b.chat_jid not like '%@newsletter' and b.chat_jid <> 'status@broadcast')")
	case "solo":
		condiciones = append(condiciones, "(b.chat_jid like '%@g.us' or b.chat_jid like '%@broadcast' or b.chat_jid like '%@newsletter' or b.chat_jid = 'status@broadcast')")
	}
	switch f.Atencion {
	case "ia":
		condiciones = append(condiciones, "not b.pausado")
	case "humano":
		condiciones = append(condiciones, "b.pausado")
	}
	if !f.Antes.IsZero() {
		// El orden empieza por `fijada`, asi que el cursor tambien. Si solo
		// compararamos la fecha, una conversacion fijada y vieja volveria a
		// salir en cada pagina.
		condiciones = append(condiciones, "(b.fijada, b.ultimo_momento, b.chat_jid) < ("+arg(f.AntesFijada)+", "+arg(f.Antes)+", "+arg(f.AntesJID)+")")
	}

	where := strings.Join(condiciones, " and ")
	limite := f.Limite + 1
	consulta := `
    select b.chat_jid, b.nombre, b.numero, b.estado, b.no_leidos,
           b.ultimo_texto, b.ultimo_momento, b.ultimo_de_mi, b.pausado,
           b.fijada, b.pospuesto_hasta, b.etiquetas
    from (
      select ` + columnasConversacion + `
      ` + baseConversaciones + `
      where not c.archivada
    ) b
    where ` + where + `
    order by b.fijada desc, b.ultimo_momento desc nulls last, b.chat_jid desc
    limit ` + arg(limite)

	filas, err := r.pool.Query(ctx, consulta, args...)
	if err != nil {
		return PaginaConversaciones{}, err
	}
	defer filas.Close()

	salida := make([]FilaConversacion, 0, f.Limite)
	for filas.Next() {
		var c FilaConversacion
		if err := filas.Scan(&c.ChatJID, &c.Nombre, &c.Numero, &c.Estado, &c.NoLeidos,
			&c.UltimoTexto, &c.UltimoMomento, &c.UltimoDeMi, &c.Pausado,
			&c.Fijada, &c.PospuestoHasta, &c.Etiquetas); err != nil {
			return PaginaConversaciones{}, err
		}
		salida = append(salida, c)
	}
	if err := filas.Err(); err != nil {
		return PaginaConversaciones{}, err
	}

	pagina := PaginaConversaciones{Filas: salida}
	if len(salida) > f.Limite {
		pagina.HayMas = true
		pagina.Filas = salida[:f.Limite]
		ultima := pagina.Filas[len(pagina.Filas)-1]
		fecha := ultima.UltimoMomento
		pagina.SiguienteFecha = &fecha
		pagina.SiguienteJID = ultima.ChatJID
		pagina.SiguienteFijada = ultima.Fijada
	}
	return pagina, nil
}

func (r *RepoBandeja) Resumen(ctx context.Context) (ResumenBandeja, error) {
	var resumen ResumenBandeja
	err := r.pool.QueryRow(ctx, `
    select
      count(*) filter (where estado in ('abierta', 'pendiente'))::int,
      count(*) filter (where estado = 'pendiente')::int,
      count(*) filter (where estado = 'cerrada')::int,
      coalesce(sum(no_leidos), 0)::int,
      count(*) filter (where pospuesto_hasta > now())::int,
      count(*) filter (where no_leidos > 0)::int
    from conversations
    where not archivada`).Scan(&resumen.Abiertas, &resumen.Pendientes, &resumen.Cerradas, &resumen.NoLeidos, &resumen.Pospuestas, &resumen.ConversacionesSinLeer)
	return resumen, err
}

// ResumenLimpieza dice cuánto se borró al vaciar la bandeja.
type ResumenLimpieza struct {
	Mensajes       int64
	Conversaciones int64
	Contactos      int64
	Tareas         int64
	Negocios       int64
}

// Vaciar borra todo lo que vive en la bandeja: mensajes, conversaciones,
// notas, media cacheada, casos y las tareas que nacieron de un chat. Con
// conContactos también borra los contactos y sus negocios — salvo los que
// pidieron que no les escribas o están bloqueados: una recusa no se pierde
// por hacer limpieza. Todo en una transacción: o se vacía o no se toca nada.
func (r *RepoBandeja) Vaciar(ctx context.Context, conContactos bool) (ResumenLimpieza, error) {
	var resumen ResumenLimpieza
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return resumen, err
	}
	defer tx.Rollback(ctx)

	borrar := []struct {
		sql   string
		donde *int64
	}{
		{`delete from messages`, &resumen.Mensajes},
		{`delete from conversations`, &resumen.Conversaciones},
		{`delete from notas_conversacion`, nil},
		{`delete from wa_media`, nil},
		{`delete from casos`, nil},
		{`delete from caso_mensajes`, nil},
		{`delete from tareas where chat_jid is not null`, &resumen.Tareas},
	}
	for _, b := range borrar {
		ct, err := tx.Exec(ctx, b.sql)
		if err != nil {
			return resumen, err
		}
		if b.donde != nil {
			*b.donde = ct.RowsAffected()
		}
	}
	if conContactos {
		ct, err := tx.Exec(ctx, `delete from contacts where not coalesce(bloqueado, false) and recusa_marketing is null`)
		if err != nil {
			return resumen, err
		}
		resumen.Contactos = ct.RowsAffected()
		if _, err := tx.Exec(ctx, `delete from negocio_actividades where negocio_id in (select id from negocios where coalesce(contacto_jid, '') <> '')`); err != nil {
			return resumen, err
		}
		ct, err = tx.Exec(ctx, `delete from negocios where coalesce(contacto_jid, '') <> ''`)
		if err != nil {
			return resumen, err
		}
		resumen.Negocios = ct.RowsAffected()
	}
	return resumen, tx.Commit(ctx)
}

func (r *RepoBandeja) Asegurar(ctx context.Context, chatJID string) error {
	if strings.TrimSpace(chatJID) == "" {
		return errors.New("hace falta el chat")
	}
	if _, err := r.pool.Exec(ctx, `insert into contacts (jid) values ($1) on conflict (jid) do nothing`, chatJID); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx, `insert into conversations (chat_jid) values ($1) on conflict (chat_jid) do nothing`, chatJID)
	return err
}

func (r *RepoBandeja) PorJID(ctx context.Context, chatJID string) (Conversacion, error) {
	var c Conversacion
	err := r.pool.QueryRow(ctx, `
    select `+columnasConversacion+`,
           coalesce(ct.alias, ''), coalesce(ct.notas, ''), coalesce(ct.bloqueado, false),
           ct.recusa_marketing, coalesce(c.pausado_motivo, ''), c.creado,
           c.agente_id, coalesce(ag.nombre, ''),
           coalesce((select to_char(max(m.ts) at time zone 'utc', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
                       from messages m
                      where m.chat_jid = c.chat_jid and not m.from_me), '')
    `+baseConversaciones+`
    left join agentes ag on ag.id = c.agente_id
    where c.chat_jid = $1`, chatJID).
		Scan(&c.ChatJID, &c.Nombre, &c.Numero, &c.Estado, &c.NoLeidos,
			&c.UltimoTexto, &c.UltimoMomento, &c.UltimoDeMi, &c.Pausado,
			&c.Fijada, &c.PospuestoHasta, &c.Etiquetas,
			&c.Alias, &c.NotasContacto, &c.Bloqueado, &c.Recusa, &c.PausadoMotivo, &c.Creado,
			&c.AgenteID, &c.AgenteNombre, &c.UltimoEntrante)
	if errors.Is(err, pgx.ErrNoRows) {
		return Conversacion{}, pgx.ErrNoRows
	}
	return c, err
}

func leerMensaje(filas pgx.Rows) (MensajeConversacion, error) {
	var m MensajeConversacion
	var mediaTipo, mediaMIME, mediaNombre string
	var mediaTamano int64
	if err := filas.Scan(&m.ID, &m.MsgID, &m.ChatJID, &m.AutorJID, &m.DesdeMi, &m.Momento,
		&m.Tipo, &m.Texto, &m.Caption, &m.CitaMsgID, &m.Reenviado, &m.Efimero,
		&m.Estado, &m.Error, &mediaTipo, &mediaMIME, &mediaNombre, &mediaTamano); err != nil {
		return MensajeConversacion{}, err
	}
	if mediaTipo != "" {
		m.Media = &MediaMensaje{Tipo: mediaTipo, MIME: mediaMIME, Nombre: mediaNombre, Tamano: mediaTamano}
	}
	return m, nil
}

func (r *RepoBandeja) MensajesTodos(ctx context.Context, chatJID string) ([]MensajeConversacion, error) {
	filas, err := r.pool.Query(ctx, `
    select m.id, m.msg_id, m.chat_jid, m.sender_jid, m.from_me, m.ts, m.kind,
           coalesce(m.texto, ''), coalesce(m.caption, ''), coalesce(m.quoted_msg_id, ''),
           m.reenviado, m.efimero, coalesce(m.estado, ''), coalesce(m.error, ''),
           coalesce(wm.kind, ''), coalesce(wm.mime, ''), coalesce(wm.nombre, ''), coalesce(wm.tamano, 0)
    from messages m
    left join wa_media wm on wm.chat_jid = m.chat_jid and wm.msg_id = m.msg_id
    where m.chat_jid = $1
    order by m.ts asc, m.id asc`, chatJID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]MensajeConversacion, 0, 128)
	for filas.Next() {
		m, err := leerMensaje(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, m)
	}
	return salida, filas.Err()
}

func (r *RepoBandeja) Mensajes(ctx context.Context, chatJID string, limite int, antesID int64) ([]MensajeConversacion, bool, error) {
	if limite <= 0 || limite > 200 {
		limite = 80
	}
	filas, err := r.pool.Query(ctx, `
    select m.id, m.msg_id, m.chat_jid, m.sender_jid, m.from_me, m.ts, m.kind,
           coalesce(m.texto, ''), coalesce(m.caption, ''), coalesce(m.quoted_msg_id, ''),
           m.reenviado, m.efimero, coalesce(m.estado, ''), coalesce(m.error, ''),
           coalesce(wm.kind, ''), coalesce(wm.mime, ''), coalesce(wm.nombre, ''), coalesce(wm.tamano, 0)
    from messages m
    left join wa_media wm on wm.chat_jid = m.chat_jid and wm.msg_id = m.msg_id
    where m.chat_jid = $1
      and ($2 = 0 or (m.ts, m.id) < ((select ts from messages where id = $2 and chat_jid = $1), $2))
    order by m.ts desc, m.id desc
    limit $3`, chatJID, antesID, limite+1)
	if err != nil {
		return nil, false, err
	}
	defer filas.Close()

	salida := make([]MensajeConversacion, 0, limite)
	for filas.Next() {
		m, err := leerMensaje(filas)
		if err != nil {
			return nil, false, err
		}
		salida = append(salida, m)
	}
	if err := filas.Err(); err != nil {
		return nil, false, err
	}

	hayMas := len(salida) > limite
	if hayMas {
		salida = salida[:limite]
	}
	for i, j := 0, len(salida)-1; i < j; i, j = i+1, j-1 {
		salida[i], salida[j] = salida[j], salida[i]
	}
	return salida, hayMas, nil
}

func (r *RepoBandeja) Notas(ctx context.Context, chatJID string) ([]NotaConversacion, error) {
	filas, err := r.pool.Query(ctx, `
    select id, texto, autor, creado from notas_conversacion
    where chat_jid = $1 order by creado desc, id desc`, chatJID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	salida := make([]NotaConversacion, 0, 8)
	for filas.Next() {
		var n NotaConversacion
		if err := filas.Scan(&n.ID, &n.Texto, &n.Autor, &n.Creado); err != nil {
			return nil, err
		}
		salida = append(salida, n)
	}
	return salida, filas.Err()
}

func (r *RepoBandeja) AgregarNota(ctx context.Context, chatJID, texto, autor string) (NotaConversacion, error) {
	var n NotaConversacion
	err := r.pool.QueryRow(ctx, `
    insert into notas_conversacion (chat_jid, texto, autor)
    values ($1, $2, $3)
    returning id, texto, autor, creado`, chatJID, texto, autor).
		Scan(&n.ID, &n.Texto, &n.Autor, &n.Creado)
	return n, err
}

func (r *RepoBandeja) BorrarNota(ctx context.Context, chatJID string, id int64) error {
	etiqueta, err := r.pool.Exec(ctx, `delete from notas_conversacion where id = $1 and chat_jid = $2`, id, chatJID)
	if err != nil {
		return err
	}
	if etiqueta.RowsAffected() == 0 {
		return ErrNotaNoExiste
	}
	return nil
}

func (r *RepoBandeja) MarcarLeido(ctx context.Context, chatJID string) error {
	_, err := r.pool.Exec(ctx, `
    update conversations set no_leidos = 0, leido_hasta = now(), actualizado = now()
    where chat_jid = $1`, chatJID)
	return err
}

func (r *RepoBandeja) CambiarEstado(ctx context.Context, chatJID, estado string) error {
	_, err := r.pool.Exec(ctx, `
    update conversations
    set estado = $2,
        pospuesto_hasta = case when $2 = 'cerrada' then null else pospuesto_hasta end,
        actualizado = now()
    where chat_jid = $1`, chatJID, estado)
	return err
}

func (r *RepoBandeja) Fijar(ctx context.Context, chatJID string, fijada bool) error {
	_, err := r.pool.Exec(ctx, `
    update conversations set fijada = $2, actualizado = now()
    where chat_jid = $1`, chatJID, fijada)
	return err
}

func (r *RepoBandeja) Posponer(ctx context.Context, chatJID string, hasta *time.Time) error {
	_, err := r.pool.Exec(ctx, `
    update conversations set pospuesto_hasta = $2, actualizado = now()
    where chat_jid = $1`, chatJID, hasta)
	return err
}

func (r *RepoBandeja) GuardarEtiquetas(ctx context.Context, chatJID string, etiquetas []string) error {
	_, err := r.pool.Exec(ctx, `
    update conversations set etiquetas = $2, actualizado = now()
    where chat_jid = $1`, chatJID, etiquetas)
	return err
}

func (r *RepoBandeja) Etiquetas(ctx context.Context) ([]EtiquetaUso, error) {
	filas, err := r.pool.Query(ctx, `
    select etiqueta, count(*)::int
    from conversations c cross join lateral unnest(c.etiquetas) as etiqueta
    where not c.archivada and etiqueta <> ''
    group by etiqueta order by count(*) desc, etiqueta asc`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	salida := make([]EtiquetaUso, 0, 8)
	for filas.Next() {
		var e EtiquetaUso
		if err := filas.Scan(&e.Nombre, &e.Total); err != nil {
			return nil, err
		}
		salida = append(salida, e)
	}
	return salida, filas.Err()
}

func (r *RepoBandeja) Pausar(ctx context.Context, chatJID, ownerID string, pausado bool, motivo string) error {
	if strings.TrimSpace(ownerID) == "" {
		ownerID = "dueno"
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
    update conversations set pausado = $2, pausado_motivo = $3, actualizado = now()
    where chat_jid = $1`, chatJID, pausado, motivo); err != nil {
		return err
	}

	var hiloID int64
	if err := tx.QueryRow(ctx, `
    insert into hilos (owner_id, chat_jid, canal, pausado)
    values ($1, $2, 'whatsapp', $3)
    on conflict (owner_id, chat_jid) do update set pausado = excluded.pausado, actualizado = now()
    returning id`, ownerID, chatJID, pausado).Scan(&hiloID); err != nil {
		return err
	}
	if pausado {
		if _, err := tx.Exec(ctx, `
      update turnos set estado = 'cancelled', terminado = now()
      where hilo_id = $1 and estado = 'queued'`, hiloID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// EtiquetasDe lee las etiquetas de un chat. Lo usa el etiquetado en lote, que
// suma en vez de reemplazar.
func (r *RepoBandeja) EtiquetasDe(ctx context.Context, chatJID string) ([]string, error) {
	var etiquetas []string
	err := r.pool.QueryRow(ctx,
		`select coalesce(etiquetas, '{}') from conversations where chat_jid = $1`,
		chatJID).Scan(&etiquetas)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return etiquetas, err
}
