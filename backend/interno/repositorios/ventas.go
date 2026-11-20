package repositorios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// el embudo de ventas. ver migracion 0025 para el porque de cada decision.

var (
	ErrEmbudoNoExiste = errors.New("el embudo no existe")
	ErrEtapaNoExiste  = errors.New("la etapa no existe")
)

// MonedaPorDefecto es la del producto hoy: ros es de un solo dueno y opera en
// soles. vive en el embudo para que un dia pueda cambiarse sin tocar codigo.
const MonedaPorDefecto = "PEN"

type Etapa struct {
	ID        int64
	EmbudoID  int64
	Nombre    string
	Posicion  float64
	Tipo      string
	Archivada bool
}

type Embudo struct {
	ID         int64
	Nombre     string
	PorDefecto bool
	Archivado  bool
	Moneda     string
	Ajustes    map[string]any
	Etapas     []Etapa
}

// EtapaDeEntrada es la de menor posicion entre las no archivadas. no hay flag
// "es_entrada": un segundo lugar para la misma verdad es donde nace la
// divergencia, y al reordenar habria que mantenerlo a mano.
func (e Embudo) EtapaDeEntrada() (Etapa, bool) {
	var elegida Etapa
	encontrada := false
	for _, etapa := range e.Etapas {
		if etapa.Archivada {
			continue
		}
		if !encontrada || etapa.Posicion < elegida.Posicion {
			elegida, encontrada = etapa, true
		}
	}
	return elegida, encontrada
}

// EtapaDeCierre devuelve la etapa 'ganado' o 'perdido' del embudo, si existe.
func (e Embudo) EtapaDeCierre(tipo string) (Etapa, bool) {
	for _, etapa := range e.Etapas {
		if !etapa.Archivada && etapa.Tipo == tipo {
			return etapa, true
		}
	}
	return Etapa{}, false
}

type RepoVentas struct{ pool *pgxpool.Pool }

func NuevoRepoVentas(pool *pgxpool.Pool) *RepoVentas { return &RepoVentas{pool: pool} }

func (r *RepoVentas) Embudos(ctx context.Context, ownerID string) ([]Embudo, error) {
	ownerID = duenoDe(ownerID)
	filas, err := r.pool.Query(ctx, `
		select id, nombre, por_defecto, archivado,
		       coalesce(ajustes->>'moneda', $2), ajustes
		from embudos
		where owner_id = $1
		order by archivado, por_defecto desc, id`, ownerID, MonedaPorDefecto)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []Embudo
	porID := map[int64]int{}
	for filas.Next() {
		var e Embudo
		if err := filas.Scan(&e.ID, &e.Nombre, &e.PorDefecto, &e.Archivado, &e.Moneda, &e.Ajustes); err != nil {
			return nil, err
		}
		porID[e.ID] = len(salida)
		salida = append(salida, e)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	if len(salida) == 0 {
		return salida, nil
	}

	etapas, err := r.etapasDe(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, etapa := range etapas {
		if i, ok := porID[etapa.EmbudoID]; ok {
			salida[i].Etapas = append(salida[i].Etapas, etapa)
		}
	}
	return salida, nil
}

func (r *RepoVentas) etapasDe(ctx context.Context, ownerID string) ([]Etapa, error) {
	filas, err := r.pool.Query(ctx, `
		select e.id, e.embudo_id, e.nombre, e.posicion, e.tipo, e.archivada
		from etapas e
		join embudos em on em.id = e.embudo_id
		where em.owner_id = $1
		order by e.embudo_id, e.posicion, e.id`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []Etapa
	for filas.Next() {
		var e Etapa
		if err := filas.Scan(&e.ID, &e.EmbudoID, &e.Nombre, &e.Posicion, &e.Tipo, &e.Archivada); err != nil {
			return nil, err
		}
		salida = append(salida, e)
	}
	return salida, filas.Err()
}

func (r *RepoVentas) EmbudoPorID(ctx context.Context, ownerID string, id int64) (Embudo, error) {
	ownerID = duenoDe(ownerID)
	var e Embudo
	err := r.pool.QueryRow(ctx, `
		select id, nombre, por_defecto, archivado,
		       coalesce(ajustes->>'moneda', $3), ajustes
		from embudos where id = $1 and owner_id = $2`,
		id, ownerID, MonedaPorDefecto).
		Scan(&e.ID, &e.Nombre, &e.PorDefecto, &e.Archivado, &e.Moneda, &e.Ajustes)
	if errors.Is(err, pgx.ErrNoRows) {
		return Embudo{}, ErrEmbudoNoExiste
	}
	if err != nil {
		return Embudo{}, err
	}
	etapas, err := r.etapasDe(ctx, ownerID)
	if err != nil {
		return Embudo{}, err
	}
	for _, etapa := range etapas {
		if etapa.EmbudoID == e.ID {
			e.Etapas = append(e.Etapas, etapa)
		}
	}
	return e, nil
}

func (r *RepoVentas) EmbudoPorDefecto(ctx context.Context, ownerID string) (Embudo, error) {
	ownerID = duenoDe(ownerID)
	var id int64
	err := r.pool.QueryRow(ctx, `
		select id from embudos
		where owner_id = $1 and por_defecto and not archivado
		limit 1`, ownerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Embudo{}, ErrEmbudoNoExiste
	}
	if err != nil {
		return Embudo{}, err
	}
	return r.EmbudoPorID(ctx, ownerID, id)
}

type CambioEmbudo struct {
	Nombre     *string
	PorDefecto *bool
	Archivado  *bool
	Moneda     *string
	// Ajustes se fusiona con el jsonb que ya hay: la pantalla manda solo lo que
	// cambio y pisar el resto borraria ajustes que nadie toco.
	Ajustes map[string]any
}

func (r *RepoVentas) CrearEmbudo(ctx context.Context, ownerID, nombre, moneda string) (Embudo, error) {
	ownerID = duenoDe(ownerID)
	if nombre == "" {
		nombre = "Ventas"
	}
	if moneda == "" {
		moneda = MonedaPorDefecto
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into embudos (owner_id, nombre, ajustes)
		values ($1, $2, jsonb_build_object('moneda', $3::text))
		returning id`, ownerID, nombre, moneda).Scan(&id)
	if err != nil {
		return Embudo{}, err
	}
	return r.EmbudoPorID(ctx, ownerID, id)
}

func (r *RepoVentas) ActualizarEmbudo(ctx context.Context, ownerID string, id int64, cambio CambioEmbudo) (Embudo, error) {
	ownerID = duenoDe(ownerID)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Embudo{}, err
	}
	defer tx.Rollback(ctx)

	// marcar uno como predeterminado exige soltar el anterior ANTES: el indice
	// unico parcial no admite dos a la vez ni de paso.
	if cambio.PorDefecto != nil && *cambio.PorDefecto {
		if _, err := tx.Exec(ctx, `
			update embudos set por_defecto = false
			where owner_id = $1 and id <> $2 and por_defecto`, ownerID, id); err != nil {
			return Embudo{}, err
		}
	}

	etiquetas := []string{}
	args := []any{id, ownerID}
	poner := func(sql string, valor any) {
		args = append(args, valor)
		etiquetas = append(etiquetas, fmt.Sprintf(sql, len(args)))
	}
	if cambio.Nombre != nil {
		poner("nombre = $%d", *cambio.Nombre)
	}
	if cambio.PorDefecto != nil {
		poner("por_defecto = $%d", *cambio.PorDefecto)
	}
	if cambio.Archivado != nil {
		poner("archivado = $%d", *cambio.Archivado)
	}
	if cambio.Moneda != nil {
		poner(`ajustes = ajustes || jsonb_build_object('moneda', $%d::text)`, *cambio.Moneda)
	}
	if cambio.Ajustes != nil {
		poner("ajustes = ajustes || $%d::jsonb", jsonbTexto(cambio.Ajustes))
	}
	if len(etiquetas) > 0 {
		consulta := "update embudos set " + strings.Join(etiquetas, ", ") +
			" where id = $1 and owner_id = $2"
		orden, err := tx.Exec(ctx, consulta, args...)
		if err != nil {
			return Embudo{}, err
		}
		if orden.RowsAffected() == 0 {
			return Embudo{}, ErrEmbudoNoExiste
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Embudo{}, err
	}
	return r.EmbudoPorID(ctx, ownerID, id)
}

func (r *RepoVentas) CrearEtapa(ctx context.Context, ownerID string, embudoID int64, nombre, tipo string) (Etapa, error) {
	ownerID = duenoDe(ownerID)
	if nombre == "" {
		return Etapa{}, errors.New("la etapa necesita un nombre")
	}
	if tipo == "" {
		tipo = "normal"
	}
	if tipo != "normal" && tipo != "ganado" && tipo != "perdido" {
		return Etapa{}, fmt.Errorf("tipo de etapa invalido: %q", tipo)
	}
	// el embudo se lee con el dueno: crear una etapa en un embudo ajeno es el
	// tipo de agujero que no se nota hasta que ya paso.
	if _, err := r.EmbudoPorID(ctx, ownerID, embudoID); err != nil {
		return Etapa{}, err
	}
	var e Etapa
	err := r.pool.QueryRow(ctx, `
		insert into etapas (embudo_id, nombre, posicion, tipo)
		values ($1, $2,
		        (select coalesce(max(posicion), 0) + 1000 from etapas where embudo_id = $1),
		        $3)
		returning id, embudo_id, nombre, posicion, tipo, archivada`,
		embudoID, nombre, tipo).
		Scan(&e.ID, &e.EmbudoID, &e.Nombre, &e.Posicion, &e.Tipo, &e.Archivada)
	if err != nil {
		return Etapa{}, traducirEtapa(err)
	}
	return e, nil
}

type CambioEtapa struct {
	Nombre    *string
	Posicion  *float64
	Tipo      *string
	Archivada *bool
}

func (r *RepoVentas) ActualizarEtapa(ctx context.Context, ownerID string, id int64, cambio CambioEtapa) (Etapa, error) {
	ownerID = duenoDe(ownerID)
	etiquetas := []string{}
	args := []any{id, ownerID}
	poner := func(sql string, valor any) {
		args = append(args, valor)
		etiquetas = append(etiquetas, fmt.Sprintf(sql, len(args)))
	}
	if cambio.Nombre != nil {
		poner("nombre = $%d", *cambio.Nombre)
	}
	if cambio.Posicion != nil {
		poner("posicion = $%d", *cambio.Posicion)
	}
	if cambio.Tipo != nil {
		if *cambio.Tipo != "normal" && *cambio.Tipo != "ganado" && *cambio.Tipo != "perdido" {
			return Etapa{}, fmt.Errorf("tipo de etapa invalido: %q", *cambio.Tipo)
		}
		poner("tipo = $%d", *cambio.Tipo)
	}
	if cambio.Archivada != nil {
		poner("archivada = $%d", *cambio.Archivada)
	}
	if len(etiquetas) == 0 {
		return r.EtapaPorID(ctx, ownerID, id)
	}
	var e Etapa
	err := r.pool.QueryRow(ctx, `
		update etapas e set `+strings.Join(etiquetas, ", ")+`
		from embudos em
		where em.id = e.embudo_id and em.owner_id = $2 and e.id = $1
		returning e.id, e.embudo_id, e.nombre, e.posicion, e.tipo, e.archivada`,
		args...).
		Scan(&e.ID, &e.EmbudoID, &e.Nombre, &e.Posicion, &e.Tipo, &e.Archivada)
	if errors.Is(err, pgx.ErrNoRows) {
		return Etapa{}, ErrEtapaNoExiste
	}
	if err != nil {
		return Etapa{}, traducirEtapa(err)
	}
	return e, nil
}

func (r *RepoVentas) EtapaPorID(ctx context.Context, ownerID string, id int64) (Etapa, error) {
	ownerID = duenoDe(ownerID)
	var e Etapa
	err := r.pool.QueryRow(ctx, `
		select e.id, e.embudo_id, e.nombre, e.posicion, e.tipo, e.archivada
		from etapas e
		join embudos em on em.id = e.embudo_id
		where e.id = $1 and em.owner_id = $2`, id, ownerID).
		Scan(&e.ID, &e.EmbudoID, &e.Nombre, &e.Posicion, &e.Tipo, &e.Archivada)
	if errors.Is(err, pgx.ErrNoRows) {
		return Etapa{}, ErrEtapaNoExiste
	}
	return e, err
}

// Sembrar deja el embudo inicial la primera vez. devuelve si lo creo, para que
// el arranque pueda dejar constancia sin inventar un aviso cuando ya existia.
func (r *RepoVentas) Sembrar(ctx context.Context, ownerID, moneda string) (bool, error) {
	ownerID = duenoDe(ownerID)
	if moneda == "" {
		moneda = MonedaPorDefecto
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var hay int
	if err := tx.QueryRow(ctx,
		`select count(*) from embudos where owner_id = $1 and not archivado`,
		ownerID).Scan(&hay); err != nil {
		return false, err
	}
	if hay > 0 {
		return false, nil
	}

	var embudoID int64
	if err := tx.QueryRow(ctx, `
		insert into embudos (owner_id, nombre, por_defecto, ajustes)
		values ($1, 'Ventas', true, jsonb_build_object('moneda', $2::text))
		returning id`, ownerID, moneda).Scan(&embudoID); err != nil {
		return false, err
	}

	// la etapa de entrada es la primera por posicion, y 'Nuevo' lo es.
	etapas := []struct {
		nombre string
		tipo   string
	}{
		{"Nuevo", "normal"},
		{"Contactado", "normal"},
		{"Propuesta", "normal"},
		{"Ganado", "ganado"},
		{"Perdido", "perdido"},
	}
	for i, etapa := range etapas {
		if _, err := tx.Exec(ctx, `
			insert into etapas (embudo_id, nombre, posicion, tipo)
			values ($1, $2, $3, $4)`,
			embudoID, etapa.nombre, float64((i+1)*1000), etapa.tipo); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func traducirEtapa(err error) error {
	if err == nil {
		return nil
	}
	// 23505: ya hay un 'ganado' o un 'perdido' en ese embudo
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return errors.New("ya hay una etapa de cierre de ese tipo en el embudo")
	}
	return err
}

func duenoDe(ownerID string) string {
	if ownerID == "" {
		return "dueno"
	}
	return ownerID
}

// jsonbTexto serializa un mapa para un parametro ::jsonb.
//
// No es cosmetico: AbrirPool usa el protocolo simple (para Neon y pgbouncer), y
// ahi pgx no puede adivinar el tipo de un map. Pasar el map directo falla con
// "cannot find encode plan ... unknown type (OID 0)". Se manda texto y el cast
// lo hace el SQL.
func jsonbTexto(valor map[string]any) string {
	if valor == nil {
		return "{}"
	}
	datos, err := json.Marshal(valor)
	if err != nil {
		return "{}"
	}
	return string(datos)
}
