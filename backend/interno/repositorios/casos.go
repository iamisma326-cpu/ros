package repositorios

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
)

// Los casos: el trabajo que la IA dejó a una persona.

var (
	// ErrCasoNoExiste = el caso pedido no está o no es de este dueño.
	ErrCasoNoExiste = errors.New("el caso no existe")
)

type RepoCasos struct{ pool *pgxpool.Pool }

func NuevoRepoCasos(pool *pgxpool.Pool) *RepoCasos { return &RepoCasos{pool: pool} }

const columnasCaso = `
  c.id, c.owner_id, c.chat_jid, c.agente_id, c.turno_id, c.motivo, c.estado,
  c.resumen, c.resolucion, c.creado, c.actualizado, c.resuelto_en`

// AbrirCaso crea el caso de una conversación. Si el chat ya tiene uno sin
// resolver, devuelve ese: dos personas contestando lo mismo es peor que una
// esperando.
func (r *RepoCasos) AbrirCaso(ctx context.Context, c modelos.Caso) (modelos.Caso, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into casos (owner_id, chat_jid, agente_id, turno_id, motivo, resumen)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (owner_id, chat_jid) where estado <> 'resuelto'
		do update set actualizado = now()
		returning id`,
		c.OwnerID, c.ChatJID, c.AgenteID, c.TurnoID, c.Motivo, c.Resumen).Scan(&id)
	if err != nil {
		return modelos.Caso{}, err
	}
	// el on conflict devuelve la fila que ya existía: se anota el intento para
	// no perder que la IA volvió a pedir una persona.
	if c.Motivo != "" {
		_, _ = r.pool.Exec(ctx, `
			insert into caso_mensajes (caso_id, autor, texto) values ($1, 'sistema', $2)`,
			id, "la IA pasó el chat a una persona ("+c.Motivo+")")
	}
	return r.PorID(ctx, c.OwnerID, id)
}

// PorID busca un caso del dueño.
func (r *RepoCasos) PorID(ctx context.Context, ownerID string, id int64) (modelos.Caso, error) {
	var c modelos.Caso
	err := r.pool.QueryRow(ctx, `
		select `+columnasCaso+`
		from casos c where c.id = $1 and c.owner_id = $2`, id, ownerID).
		Scan(&c.ID, &c.OwnerID, &c.ChatJID, &c.AgenteID, &c.TurnoID, &c.Motivo, &c.Estado,
			&c.Resumen, &c.Resolucion, &c.Creado, &c.Actualizado, &c.ResueltoEn)
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Caso{}, ErrCasoNoExiste
	}
	return c, err
}

// FiltroCasos es lo que la pantalla puede pedir.
type FiltroCasos struct {
	Estado string
	Limite int
}

// Listar devuelve los casos, abiertos primero.
func (r *RepoCasos) Listar(ctx context.Context, ownerID string, f FiltroCasos) ([]modelos.Caso, error) {
	if f.Limite <= 0 || f.Limite > 200 {
		f.Limite = 50
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasCaso+`,
		  coalesce(ct.nombre, ''), coalesce(ct.alias, ''),
		  coalesce(ag.nombre, ''),
		  (select count(*) from caso_mensajes cm where cm.caso_id = c.id),
		  coalesce((select m.texto from messages m
		            where m.chat_jid = c.chat_jid and m.texto is not null
		            order by m.ts desc limit 1), '')
		from casos c
		left join contacts ct on ct.jid = c.chat_jid
		left join agentes ag on ag.id = c.agente_id
		where c.owner_id = $1
		  and ($2::text = '' or c.estado = $2::text)
		order by (c.estado = 'resuelto'), c.creado desc
		limit $3`, ownerID, f.Estado, f.Limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.Caso
	for filas.Next() {
		var c modelos.Caso
		var nombre, alias string
		if err := filas.Scan(&c.ID, &c.OwnerID, &c.ChatJID, &c.AgenteID, &c.TurnoID, &c.Motivo,
			&c.Estado, &c.Resumen, &c.Resolucion, &c.Creado, &c.Actualizado, &c.ResueltoEn,
			&nombre, &alias, &c.AgenteNombre, &c.Mensajes, &c.UltimoTexto); err != nil {
			return nil, err
		}
		c.NombreContacto = nombre
		if c.NombreContacto == "" {
			c.NombreContacto = alias
		}
		lista = append(lista, c)
	}
	return lista, filas.Err()
}

// MensajesDe devuelve el hilo del caso.
func (r *RepoCasos) MensajesDe(ctx context.Context, casoID int64) ([]modelos.CasoMensaje, error) {
	filas, err := r.pool.Query(ctx, `
		select id, caso_id, autor, texto, creado
		from caso_mensajes where caso_id = $1 order by creado asc, id asc`, casoID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.CasoMensaje
	for filas.Next() {
		var m modelos.CasoMensaje
		if err := filas.Scan(&m.ID, &m.CasoID, &m.Autor, &m.Texto, &m.Creado); err != nil {
			return nil, err
		}
		lista = append(lista, m)
	}
	return lista, filas.Err()
}

// Anotar deja un mensaje en el caso.
func (r *RepoCasos) Anotar(ctx context.Context, casoID int64, autor, texto string) error {
	_, err := r.pool.Exec(ctx, `
		insert into caso_mensajes (caso_id, autor, texto) values ($1, $2, $3)`,
		casoID, autor, texto)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `update casos set actualizado = now() where id = $1`, casoID)
	return err
}

// CambiarEstado mueve el caso. Resolver sella la fecha y guarda el cierre.
func (r *RepoCasos) CambiarEstado(ctx context.Context, ownerID string, id int64,
	estado, resolucion string) (modelos.Caso, error) {

	actual, err := r.PorID(ctx, ownerID, id)
	if err != nil {
		return modelos.Caso{}, err
	}
	if actual.Estado == estado && resolucion == "" {
		return actual, nil
	}
	var resuelto *time.Time
	if estado == modelos.CasoResuelto {
		ahora := time.Now()
		resuelto = &ahora
	}
	_, err = r.pool.Exec(ctx, `
		update casos set estado = $2, resolucion = coalesce(nullif($3, ''), resolucion),
		  resuelto_en = $4, actualizado = now()
		where id = $1 and owner_id = $5`,
		id, estado, resolucion, resuelto, ownerID)
	if err != nil {
		return modelos.Caso{}, err
	}
	return r.PorID(ctx, ownerID, id)
}

// Contar devuelve cuántos casos hay por estado, para el contador de la barra.
func (r *RepoCasos) Contar(ctx context.Context, ownerID string) (map[string]int, error) {
	filas, err := r.pool.Query(ctx, `
		select estado, count(*) from casos where owner_id = $1 group by estado`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := map[string]int{modelos.CasoAbierto: 0, modelos.CasoEnCurso: 0, modelos.CasoResuelto: 0}
	for filas.Next() {
		var estado string
		var total int
		if err := filas.Scan(&estado, &total); err != nil {
			return nil, err
		}
		salida[estado] = total
	}
	return salida, filas.Err()
}

// CasoAbiertoDe dice si un chat tiene un caso sin resolver.
func (r *RepoCasos) CasoAbiertoDe(ctx context.Context, chatJID string) (modelos.Caso, bool, error) {
	var c modelos.Caso
	err := r.pool.QueryRow(ctx, `
		select `+columnasCaso+`
		from casos c where c.chat_jid = $1 and c.estado <> 'resuelto'
		order by c.creado desc limit 1`, chatJID).
		Scan(&c.ID, &c.OwnerID, &c.ChatJID, &c.AgenteID, &c.TurnoID, &c.Motivo, &c.Estado,
			&c.Resumen, &c.Resolucion, &c.Creado, &c.Actualizado, &c.ResueltoEn)
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Caso{}, false, nil
	}
	if err != nil {
		return modelos.Caso{}, false, err
	}
	return c, true, nil
}
