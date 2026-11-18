// repositorio de las conversaciones web (los hilos del chat de la interfaz).
//
// un hilo web no tiene chat real detras: su direccion es el uuid y su nombre
// es el titulo. el chat_jid nulo es justo lo que lo distingue de un hilo de
// whatsapp, que si tiene un jid unico por dueno.
package repositorios

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"ros/backend/interno/modelos"
)

// HiloWeb es una fila de la lista de conversaciones: lo que la interfaz
// necesita para pintar el indice sin abrir cada hilo.
type HiloWeb struct {
	ID          int64
	UUID        uuid.UUID
	Titulo      string
	Creado      time.Time
	Actualizado time.Time
	// UltimoTexto y UltimoPapel son el ultimo mensaje del hilo, para la
	// segunda linea de la lista. vacios si el hilo aun no tiene mensajes.
	UltimoTexto string
	UltimoPapel string
	Mensajes    int
	// SinLeer son las respuestas del agente posteriores a la ultima visita
	// del dueno. no cuentan los mensajes del propio dueno: lo que el escribio
	// ya lo sabe
	SinLeer int
	// Esperando dice si el agente dejo una pregunta sin responder en este
	// hilo. la lista lo marca: es una conversacion que pide al dueno
	Esperando bool
}

// tituloMaximo es lo que cabe en la lista sin cortar con puntos suspensivos
// dos veces. el titulo se recorta al guardarlo, no al pintarlo
const tituloMaximo = 80

// HilosWeb devuelve las conversaciones web del dueno, la mas reciente primero.
func (r *RepoAgente) HilosWeb(ctx context.Context, ownerID string, limite int) ([]HiloWeb, error) {
	if limite <= 0 || limite > 200 {
		limite = 60
	}
	if ownerID == "" {
		ownerID = "dueno"
	}
	filas, err := r.pool.Query(ctx, `
		select h.id, h.uuid, h.titulo, h.creado, h.actualizado,
		       coalesce(ult.texto, ''), coalesce(ult.papel, ''),
		       coalesce(cuenta.mensajes, 0), coalesce(cuenta.sin_leer, 0),
		       exists (
		           select 1 from turnos t
		           where t.hilo_id = h.id and t.estado = 'esperando'
		       ) as esperando
		from hilos h
		left join lateral (
			select m.texto, m.papel
			from mensajes_hilo m
			where m.hilo_id = h.id
			order by m.creado desc, m.id desc
			limit 1
		) ult on true
		left join lateral (
			select count(*) as mensajes,
			       count(*) filter (
			           where m.papel = 'assistant'
			             and m.creado > coalesce(h.leido_hasta, h.creado)
			       ) as sin_leer
			from mensajes_hilo m
			where m.hilo_id = h.id
		) cuenta on true
		where h.owner_id = $1 and h.canal = 'web'
		order by h.actualizado desc, h.id desc
		limit $2`, ownerID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := make([]HiloWeb, 0, 16)
	for filas.Next() {
		var h HiloWeb
		if err := filas.Scan(&h.ID, &h.UUID, &h.Titulo, &h.Creado, &h.Actualizado,
			&h.UltimoTexto, &h.UltimoPapel, &h.Mensajes, &h.SinLeer, &h.Esperando); err != nil {
			return nil, err
		}
		salida = append(salida, h)
	}
	return salida, filas.Err()
}

// ResumenConversaciones da dos datos que el agente necesita en cada turno:
// cuantas conversaciones web tiene el dueno y como se llama la que esta
// leyendo. van en la misma consulta porque una sin la otra no sirve: «tienes 3»
// sin decir cual es deja al agente sin saber donde esta.
func (r *RepoAgente) ResumenConversaciones(ctx context.Context, ownerID string, hiloID int64) (int, string, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	var total int
	var titulo string
	err := r.pool.QueryRow(ctx, `
		select (select count(*) from hilos where owner_id = $1 and canal = 'web'),
		       coalesce((select titulo from hilos where id = $2 and owner_id = $1), '')`,
		ownerID, hiloID).Scan(&total, &titulo)
	if err != nil {
		return 0, "", err
	}
	return total, titulo, nil
}

// HiloWebReciente devuelve el hilo web mas reciente del dueno, sin crearlo.
func (r *RepoAgente) HiloWebReciente(ctx context.Context, ownerID string) (modelos.Hilo, bool, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	h, err := scanHilo(r.pool.QueryRow(ctx, `
		select id, uuid, owner_id, coalesce(chat_jid, ''), canal, titulo, pausado, creado, actualizado
		from hilos
		where owner_id = $1 and canal = 'web'
		order by actualizado desc, id desc
		limit 1`, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Hilo{}, false, nil
	}
	if err != nil {
		return modelos.Hilo{}, false, err
	}
	return h, true, nil
}

// HiloWebPorUUID resuelve el hilo que pide la interfaz. el uuid es lo unico
// que se expone: el bigint es la clave interna.
func (r *RepoAgente) HiloWebPorUUID(ctx context.Context, ownerID, id string) (modelos.Hilo, bool, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	parseado, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return modelos.Hilo{}, false, nil
	}
	h, err := scanHilo(r.pool.QueryRow(ctx, `
		select id, uuid, owner_id, coalesce(chat_jid, ''), canal, titulo, pausado, creado, actualizado
		from hilos
		where owner_id = $1 and uuid = $2 and canal = 'web'`, ownerID, parseado))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Hilo{}, false, nil
	}
	if err != nil {
		return modelos.Hilo{}, false, err
	}
	return h, true, nil
}

// AsegurarHiloWeb devuelve el hilo web mas reciente y, si no hay ninguno, lo
// crea. es el punto de entrada de todo lo que no sabe de que conversacion
// habla: la primera peticion del dia no puede quedarse sin hilo.
func (r *RepoAgente) AsegurarHiloWeb(ctx context.Context, ownerID string) (modelos.Hilo, error) {
	h, ok, err := r.HiloWebReciente(ctx, ownerID)
	if err != nil {
		return modelos.Hilo{}, err
	}
	if ok {
		return h, nil
	}
	return r.CrearHiloWeb(ctx, ownerID, "")
}

// CrearHiloWeb abre una conversacion nueva. nace sin titulo: lo pone el primer
// mensaje del dueno, porque un "Conversacion 3" no dice nada en la lista.
func (r *RepoAgente) CrearHiloWeb(ctx context.Context, ownerID, titulo string) (modelos.Hilo, error) {
	if ownerID == "" {
		ownerID = "dueno"
	}
	return scanHilo(r.pool.QueryRow(ctx, `
		insert into hilos (owner_id, canal, titulo)
		values ($1, 'web', $2)
		returning id, uuid, owner_id, coalesce(chat_jid, ''), canal, titulo, pausado, creado, actualizado`,
		ownerID, recortarTitulo(titulo)))
}

// TitularSiFalta pone el nombre de la conversacion a partir del primer mensaje
// del dueno. si ya tiene titulo no lo pisa: renombrar a mano manda.
func (r *RepoAgente) TitularSiFalta(ctx context.Context, hiloID int64, texto string) error {
	titulo := recortarTitulo(texto)
	if titulo == "" {
		return nil
	}
	_, err := r.pool.Exec(ctx, `
		update hilos set titulo = $2, actualizado = now()
		where id = $1 and btrim(titulo) = ''`, hiloID, titulo)
	return err
}

// TocarHilo sube el hilo al principio de la lista. se llama al escribir y al
// responder: la lista ordena por lo ultimo que paso, no por lo ultimo que
// escribio el dueno.
func (r *RepoAgente) TocarHilo(ctx context.Context, hiloID int64) error {
	_, err := r.pool.Exec(ctx, `update hilos set actualizado = now() where id = $1`, hiloID)
	return err
}

// RenombrarHilo cambia el nombre de una conversacion. vacio no vale: una
// conversacion sin nombre no se puede encontrar en la lista.
func (r *RepoAgente) RenombrarHilo(ctx context.Context, ownerID, id, titulo string) (bool, error) {
	titulo = recortarTitulo(titulo)
	if titulo == "" {
		return false, nil
	}
	parseado, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return false, nil
	}
	etiqueta, err := r.pool.Exec(ctx, `
		update hilos set titulo = $3
		where owner_id = $1 and uuid = $2 and canal = 'web'`, duenoO(ownerID), parseado, titulo)
	if err != nil {
		return false, err
	}
	return etiqueta.RowsAffected() > 0, nil
}

// MarcarHiloLeido pone el cursor de lectura en ahora. lo que llegue despues
// sera lo que la lista marque como sin leer.
func (r *RepoAgente) MarcarHiloLeido(ctx context.Context, ownerID, id string) (bool, error) {
	parseado, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return false, nil
	}
	etiqueta, err := r.pool.Exec(ctx, `
		update hilos set leido_hasta = now()
		where owner_id = $1 and uuid = $2 and canal = 'web'`, duenoO(ownerID), parseado)
	if err != nil {
		return false, err
	}
	return etiqueta.RowsAffected() > 0, nil
}

// BorrarHilo elimina una conversacion y todo lo que cuelga de ella.
//
// primero se cancelan los turnos pendientes: si se borra el hilo con un turno
// en cola, el drenaje se queda con un turno huerfano. cancelar es lo honesto,
// no dejar que el agente conteste a una conversacion que ya no existe.
func (r *RepoAgente) BorrarHilo(ctx context.Context, ownerID, id string) (bool, error) {
	hilo, ok, err := r.HiloWebPorUUID(ctx, ownerID, id)
	if err != nil || !ok {
		return false, err
	}
	if err := r.CancelarPendientes(ctx, hilo.ID); err != nil {
		return false, err
	}
	etiqueta, err := r.pool.Exec(ctx, `
		delete from hilos
		where owner_id = $1 and uuid = $2 and canal = 'web'`, duenoO(ownerID), hilo.UUID)
	if err != nil {
		return false, err
	}
	return etiqueta.RowsAffected() > 0, nil
}

// scanHilo lee una fila de hilos en el modelo. el chat_jid va con coalesce en
// las consultas: un hilo web lo tiene nulo y escanear null en un string rompe.
func scanHilo(fila pgx.Row) (modelos.Hilo, error) {
	var h modelos.Hilo
	err := fila.Scan(&h.ID, &h.UUID, &h.OwnerID, &h.ChatJID, &h.Canal,
		&h.Titulo, &h.Pausado, &h.Creado, &h.Actualizado)
	return h, err
}

// recortarTitulo deja el titulo en una linea: la lista no puede tener saltos
// de linea ni un nombre de tres pantallas.
func recortarTitulo(texto string) string {
	linea := strings.Join(strings.Fields(texto), " ")
	if len(linea) <= tituloMaximo {
		return linea
	}
	corte := tituloMaximo
	// no cortar una palabra por la mitad si hay un espacio cerca
	if i := strings.LastIndex(linea[:corte], " "); i > corte-20 {
		corte = i
	}
	return strings.TrimSpace(linea[:corte]) + "…"
}

func duenoO(ownerID string) string {
	if ownerID == "" {
		return "dueno"
	}
	return ownerID
}
