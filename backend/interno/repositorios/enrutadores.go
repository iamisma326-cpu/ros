package repositorios

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ros/backend/interno/modelos"
)

// El acceso a los enrutadores: grupos de reglas con un agente de caída.

// ErrEnrutadorNoExiste = el enrutador pedido no está o no es de este dueño.
var ErrEnrutadorNoExiste = errors.New("el enrutador no existe")

// ErrReglaNoExiste = la regla pedida no existe.
var ErrReglaNoExiste = errors.New("la regla no existe")

const columnasEnrutador = `
  e.id, e.owner_id, e.nombre, e.activo, e.fallback_agente_id, e.creado, e.actualizado`

const columnasRegla = `
  r.id, r.enrutador_id, r.prioridad, r.agente_id, r.palabras_clave, r.etiquetas,
  r.desde, r.hasta, r.dias, r.zona, r.pausar`

func leerEnrutador(row pgx.Row) (modelos.Enrutador, error) {
	var e modelos.Enrutador
	err := row.Scan(&e.ID, &e.OwnerID, &e.Nombre, &e.Activo, &e.FallbackAgenteID,
		&e.Creado, &e.Actualizado)
	return e, err
}

func leerRegla(row pgx.Row) (modelos.ReglaDeEnrutador, error) {
	var r modelos.ReglaDeEnrutador
	err := row.Scan(&r.ID, &r.EnrutadorID, &r.Prioridad, &r.AgenteID, &r.PalabrasClave,
		&r.Etiquetas, &r.Desde, &r.Hasta, &r.Dias, &r.Zona, &r.Pausar)
	return r, err
}

// Enrutadores lista los enrutadores del dueño con sus reglas.
func (r *RepoAgentes) Enrutadores(ctx context.Context, ownerID string) ([]modelos.Enrutador, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasEnrutador+`,
		  (select count(*) from enrutador_reglas rg where rg.enrutador_id = e.id)
		from enrutadores e
		where e.owner_id = $1
		order by e.activo desc, e.nombre asc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.Enrutador
	for filas.Next() {
		var e modelos.Enrutador
		if err := filas.Scan(&e.ID, &e.OwnerID, &e.Nombre, &e.Activo, &e.FallbackAgenteID,
			&e.Creado, &e.Actualizado, &e.Reglas); err != nil {
			return nil, err
		}
		lista = append(lista, e)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}

	for i := range lista {
		reglas, err := r.ReglasDe(ctx, lista[i].ID)
		if err != nil {
			return nil, err
		}
		lista[i].Detalle = reglas
	}
	return lista, nil
}

// EnrutadorPorID busca un enrutador del dueño.
func (r *RepoAgentes) EnrutadorPorID(ctx context.Context, ownerID string, id int64) (modelos.Enrutador, error) {
	e, err := leerEnrutador(r.pool.QueryRow(ctx, `
		select `+columnasEnrutador+`
		from enrutadores e where e.id = $1 and e.owner_id = $2`, id, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.Enrutador{}, ErrEnrutadorNoExiste
	}
	return e, err
}

// CrearEnrutador da de alta un enrutador.
func (r *RepoAgentes) CrearEnrutador(ctx context.Context, e modelos.Enrutador) (modelos.Enrutador, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into enrutadores (owner_id, nombre, activo, fallback_agente_id)
		values ($1, $2, $3, $4) returning id`,
		e.OwnerID, e.Nombre, e.Activo, e.FallbackAgenteID).Scan(&id)
	if err != nil {
		return modelos.Enrutador{}, err
	}
	return r.EnrutadorPorID(ctx, e.OwnerID, id)
}

// CambioEnrutador son los campos editables de un enrutador.
type CambioEnrutador struct {
	Nombre           *string
	Activo           *bool
	FallbackAgenteID *int64
	// LimpiarFallback distingue «no lo toques» de «quítalo»: un *int64 en nil
	// no puede decir las dos cosas.
	LimpiarFallback bool
}

// ActualizarEnrutador cambia un enrutador.
func (r *RepoAgentes) ActualizarEnrutador(ctx context.Context, ownerID string, id int64,
	cambio CambioEnrutador) (modelos.Enrutador, error) {

	actual, err := r.EnrutadorPorID(ctx, ownerID, id)
	if err != nil {
		return modelos.Enrutador{}, err
	}
	if cambio.Nombre != nil {
		actual.Nombre = *cambio.Nombre
	}
	if cambio.Activo != nil {
		actual.Activo = *cambio.Activo
	}
	if cambio.FallbackAgenteID != nil {
		actual.FallbackAgenteID = cambio.FallbackAgenteID
	}
	if cambio.LimpiarFallback {
		actual.FallbackAgenteID = nil
	}
	_, err = r.pool.Exec(ctx, `
		update enrutadores set nombre = $2, activo = $3, fallback_agente_id = $4,
		  actualizado = now()
		where id = $1 and owner_id = $5`,
		id, actual.Nombre, actual.Activo, actual.FallbackAgenteID, ownerID)
	if err != nil {
		return modelos.Enrutador{}, err
	}
	return r.EnrutadorPorID(ctx, ownerID, id)
}

// BorrarEnrutador lo elimina con sus reglas (on delete cascade).
func (r *RepoAgentes) BorrarEnrutador(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx, `delete from enrutadores where id = $1 and owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrEnrutadorNoExiste
	}
	return nil
}

// ReglasDe lista las reglas de un enrutador.
func (r *RepoAgentes) ReglasDe(ctx context.Context, enrutadorID int64) ([]modelos.ReglaDeEnrutador, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasRegla+`
		from enrutador_reglas r
		where r.enrutador_id = $1
		order by r.prioridad desc, r.id asc`, enrutadorID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.ReglaDeEnrutador
	for filas.Next() {
		regla, err := leerRegla(filas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, regla)
	}
	return lista, filas.Err()
}

// ReglasActivas devuelve todas las reglas de los enrutadores activos del
// dueño, ya ordenadas: es lo que se evalúa en cada mensaje que entra.
func (r *RepoAgentes) ReglasActivas(ctx context.Context, ownerID string) ([]modelos.ReglaDeEnrutador, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasRegla+`
		from enrutador_reglas r
		join enrutadores e on e.id = r.enrutador_id
		where e.owner_id = $1 and e.activo
		order by r.prioridad desc, r.id asc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.ReglaDeEnrutador
	for filas.Next() {
		regla, err := leerRegla(filas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, regla)
	}
	return lista, filas.Err()
}

// FallbackDe devuelve el agente de caída del primer enrutador activo que
// tenga uno. Sirve para lo que no encaja en ninguna regla.
func (r *RepoAgentes) FallbackDe(ctx context.Context, ownerID string) (*int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		select fallback_agente_id from enrutadores
		where owner_id = $1 and activo and fallback_agente_id is not null
		order by id asc limit 1`, ownerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// CrearRegla guarda una regla.
func (r *RepoAgentes) CrearRegla(ctx context.Context, regla modelos.ReglaDeEnrutador) (modelos.ReglaDeEnrutador, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into enrutador_reglas (
		  enrutador_id, prioridad, agente_id, palabras_clave, etiquetas,
		  desde, hasta, dias, zona, pausar)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		returning id`,
		regla.EnrutadorID, regla.Prioridad, regla.AgenteID, listaTexto(regla.PalabrasClave),
		listaTexto(regla.Etiquetas), regla.Desde, regla.Hasta, listaEnteros(regla.Dias),
		regla.Zona, regla.Pausar).Scan(&id)
	if err != nil {
		return modelos.ReglaDeEnrutador{}, err
	}
	regla.ID = id
	return regla, nil
}

// ActualizarRegla cambia una regla. La pertenencia al enrutador no se mueve.
func (r *RepoAgentes) ActualizarRegla(ctx context.Context, ownerID string, id int64,
	regla modelos.ReglaDeEnrutador) (modelos.ReglaDeEnrutador, error) {

	res, err := r.pool.Exec(ctx, `
		update enrutador_reglas r set
		  prioridad = $2, agente_id = $3, palabras_clave = $4, etiquetas = $5,
		  desde = $6, hasta = $7, dias = $8, zona = $9, pausar = $10
		from enrutadores e
		where r.id = $1 and e.id = r.enrutador_id and e.owner_id = $11`,
		id, regla.Prioridad, regla.AgenteID, listaTexto(regla.PalabrasClave),
		listaTexto(regla.Etiquetas), regla.Desde, regla.Hasta, listaEnteros(regla.Dias),
		regla.Zona, regla.Pausar, ownerID)
	if err != nil {
		return modelos.ReglaDeEnrutador{}, err
	}
	if res.RowsAffected() == 0 {
		return modelos.ReglaDeEnrutador{}, ErrReglaNoExiste
	}
	regla.ID = id
	return regla, nil
}

// BorrarRegla elimina una regla del dueño.
func (r *RepoAgentes) BorrarRegla(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx, `
		delete from enrutador_reglas r using enrutadores e
		where r.id = $1 and e.id = r.enrutador_id and e.owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrReglaNoExiste
	}
	return nil
}

// listaTexto deja un text[] limpio: sin nulos y sin cadenas vacías, que es lo
// que rompe un `any(...)` en Postgres.
func listaTexto(lista []string) []string {
	salida := make([]string, 0, len(lista))
	for _, s := range lista {
		if s != "" {
			salida = append(salida, s)
		}
	}
	return salida
}

func listaEnteros(lista []int) []int32 {
	salida := make([]int32, 0, len(lista))
	for _, n := range lista {
		salida = append(salida, int32(n))
	}
	return salida
}
