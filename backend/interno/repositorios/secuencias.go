package repositorios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Las secuencias de seguimiento: el plan (secuencia + pasos) y el estado de
// cada negocio caminando ese plan (inscripcion).
//
// Ver la migracion 0029 para el porque de cada columna. Aqui solo se lee y se
// escribe; las reglas —cuando toca el proximo paso, cuando se frena— son del
// servicio, que es el unico que puede probarse sin base.

var (
	ErrSecuenciaNoExiste   = errors.New("la secuencia no existe")
	ErrInscripcionNoExiste = errors.New("la inscripcion no existe")
	ErrYaInscrito          = errors.New("ese negocio ya esta en esta secuencia")
)

// Estados de una inscripcion. Mismo vocabulario que el check de la 0029.
const (
	InscripcionActiva    = "activa"
	InscripcionPausada   = "pausada"
	InscripcionTerminada = "terminada"
	InscripcionCancelada = "cancelada"
)

// Estados que siguen contando como "en curso": los que frenan, los que la ficha
// del negocio pinta y los que impiden inscribir dos veces.
const (
	InscripcionViva = "estado in ('activa', 'pausada')"
)

type Paso struct {
	Orden       int
	EsperaHoras int
	Texto       string
	// Etapas vacias = el paso sale en cualquier etapa abierta.
	Etapas []int64
}

type Secuencia struct {
	ID          int64
	OwnerID     string
	Nombre      string
	EmbudoID    *int64
	Activa      bool
	Huso        string
	Dias        []string
	HoraInicio  string
	HoraFin     string
	Pasos       []Paso
	Creado      time.Time
	Actualizado time.Time
}

// PasosOrdenados devuelve los pasos en su orden, sin confiar en que el SELECT
// los haya traido asi. El motor recorre la lista y un paso fuera de sitio
// mandaria el mensaje equivocado en el momento equivocado.
func (s Secuencia) PasosOrdenados() []Paso {
	salida := append([]Paso(nil), s.Pasos...)
	for i := 1; i < len(salida); i++ {
		for j := i; j > 0 && salida[j].Orden < salida[j-1].Orden; j-- {
			salida[j], salida[j-1] = salida[j-1], salida[j]
		}
	}
	return salida
}

type Inscripcion struct {
	ID           int64
	SecuenciaID  int64
	NegocioID    int64
	ContactoJID  string
	PasoActual   int
	Estado       string
	ProximoEnvio *time.Time
	MotivoFin    string
	Intentos     int
	UltimoError  string
	Creado       time.Time
	Actualizado  time.Time
}

// InscripcionEnCurso es la inscripcion con lo que necesita quien la pinta: el
// nombre de la secuencia, el negocio, la etapa y cuantos pasos hay en total.
// Se trae junto porque la pantalla los lee juntos: pedirlo en tres llamadas
// solo agrega tres formas de que la lista salga a medias.
type InscripcionEnCurso struct {
	Inscripcion
	OwnerID         string
	SecuenciaNombre string
	PasosTotal      int
	NegocioUUID     uuid.UUID
	NegocioTitulo   string
	NegocioEstado   string
	NegocioEtapa    string
	NegocioEtapaID  int64
	ContactoNombre  string
}

// CambioSecuencia es un parche: nil = no lo toques.
type CambioSecuencia struct {
	Nombre     *string
	Activa     *bool
	Huso       *string
	Dias       *[]string
	HoraInicio *string
	HoraFin    *string
	EmbudoID   **int64
}

// CambioInscripcion tambien es un parche, y por eso ProximoEnvio es un puntero
// a puntero: hay que poder decir "ponlo en null" (reclamada) y "no lo toques",
// que son dos cosas distintas.
type CambioInscripcion struct {
	PasoActual   *int
	Estado       *string
	ProximoEnvio **time.Time
	MotivoFin    *string
	Intentos     *int
	UltimoError  *string
}

const columnasDeSecuencia = `id, owner_id, nombre, embudo_id, activa, huso,
	dias, hora_inicio::text, hora_fin::text, creado, actualizado`

func escanearSecuencia(fila interface {
	Scan(dest ...any) error
}) (Secuencia, error) {
	var s Secuencia
	err := fila.Scan(&s.ID, &s.OwnerID, &s.Nombre, &s.EmbudoID, &s.Activa, &s.Huso,
		&s.Dias, &s.HoraInicio, &s.HoraFin, &s.Creado, &s.Actualizado)
	if errors.Is(err, pgx.ErrNoRows) {
		return Secuencia{}, ErrSecuenciaNoExiste
	}
	return s, err
}

func (r *RepoVentas) Secuencias(ctx context.Context, ownerID string) ([]Secuencia, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeSecuencia+`
		from secuencias where owner_id = $1
		order by nombre`, duenoDe(ownerID))
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []Secuencia
	for filas.Next() {
		s, err := escanearSecuencia(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, s)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	if len(salida) == 0 {
		return salida, nil
	}

	// los pasos de todas de una vez: una consulta por secuencia es la forma
	// clasica de que una pantalla con diez secuencias haga once viajes.
	pasos, err := r.pasosDe(ctx, ids(salida))
	if err != nil {
		return nil, err
	}
	for i := range salida {
		salida[i].Pasos = pasos[salida[i].ID]
	}
	return salida, nil
}

func ids(secuencias []Secuencia) []int64 {
	salida := make([]int64, 0, len(secuencias))
	for _, s := range secuencias {
		salida = append(salida, s.ID)
	}
	return salida
}

func (r *RepoVentas) pasosDe(ctx context.Context, secuenciaIDs []int64) (map[int64][]Paso, error) {
	filas, err := r.pool.Query(ctx, `
		select secuencia_id, orden, espera_horas, texto, condicion::text
		from secuencia_pasos
		where secuencia_id = any($1::bigint[])
		order by secuencia_id, orden`, secuenciaIDs)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	salida := map[int64][]Paso{}
	for filas.Next() {
		var secuenciaID int64
		var p Paso
		var condicion string
		if err := filas.Scan(&secuenciaID, &p.Orden, &p.EsperaHoras, &p.Texto, &condicion); err != nil {
			return nil, err
		}
		p.Etapas = etapasDeLaCondicion(condicion)
		salida[secuenciaID] = append(salida[secuenciaID], p)
	}
	return salida, filas.Err()
}

// etapasDeLaCondicion lee {"etapas": [1,2]}. Una condicion que no se entiende
// devuelve lista vacia, que significa "en cualquier etapa": es el lado seguro,
// porque el paso ya paso por la validacion al guardarse y una condicion rota no
// debe dejar el seguimiento mudo para siempre.
func etapasDeLaCondicion(texto string) []int64 {
	var condicion struct {
		Etapas []int64 `json:"etapas"`
	}
	if texto == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(texto), &condicion); err != nil {
		return nil
	}
	return condicion.Etapas
}

func condicionTexto(p Paso) string {
	if len(p.Etapas) == 0 {
		return "{}"
	}
	datos, err := json.Marshal(map[string]any{"etapas": p.Etapas})
	if err != nil {
		return "{}"
	}
	return string(datos)
}

func (r *RepoVentas) SecuenciaPorID(ctx context.Context, ownerID string, id int64) (Secuencia, error) {
	s, err := escanearSecuencia(r.pool.QueryRow(ctx, `
		select `+columnasDeSecuencia+`
		from secuencias where id = $1 and owner_id = $2`, id, duenoDe(ownerID)))
	if err != nil {
		return Secuencia{}, err
	}
	pasos, err := r.pasosDe(ctx, []int64{s.ID})
	if err != nil {
		return Secuencia{}, err
	}
	s.Pasos = pasos[s.ID]
	return s, nil
}

func (r *RepoVentas) CrearSecuencia(ctx context.Context, s Secuencia) (Secuencia, error) {
	huso := s.Huso
	if huso == "" {
		huso = "UTC"
	}
	dias := s.Dias
	if len(dias) == 0 {
		dias = []string{"lun", "mar", "mie", "jue", "vie"}
	}
	inicio, fin := s.HoraInicio, s.HoraFin
	if inicio == "" {
		inicio = "09:00"
	}
	if fin == "" {
		fin = "18:00"
	}
	creada, err := escanearSecuencia(r.pool.QueryRow(ctx, `
		insert into secuencias (owner_id, nombre, embudo_id, activa, huso, dias, hora_inicio, hora_fin)
		values ($1, $2, $3, $4, $5, $6::text[], $7::time, $8::time)
		returning `+columnasDeSecuencia,
		duenoDe(s.OwnerID), s.Nombre, s.EmbudoID, s.Activa, huso, dias, inicio, fin))
	if err != nil {
		return Secuencia{}, err
	}
	return creada, nil
}

func (r *RepoVentas) CambiarSecuencia(ctx context.Context, ownerID string, id int64, c CambioSecuencia) (Secuencia, error) {
	var etiquetas []string
	var args []any
	poner := func(expresion string, valor any) {
		args = append(args, valor)
		etiquetas = append(etiquetas, fmt.Sprintf(expresion, len(args)))
	}

	if c.Nombre != nil {
		poner("nombre = $%d", *c.Nombre)
	}
	if c.Activa != nil {
		poner("activa = $%d", *c.Activa)
	}
	if c.Huso != nil {
		poner("huso = $%d", *c.Huso)
	}
	if c.Dias != nil {
		poner("dias = $%d::text[]", *c.Dias)
	}
	if c.HoraInicio != nil {
		poner("hora_inicio = $%d::time", *c.HoraInicio)
	}
	if c.HoraFin != nil {
		poner("hora_fin = $%d::time", *c.HoraFin)
	}
	if c.EmbudoID != nil {
		poner("embudo_id = $%d", *c.EmbudoID)
	}

	if len(etiquetas) == 0 {
		return r.SecuenciaPorID(ctx, ownerID, id)
	}
	etiquetas = append(etiquetas, "actualizado = now()")

	args = append(args, id)
	idArg := len(args)
	args = append(args, duenoDe(ownerID))
	duenoArg := len(args)

	_, err := r.pool.Exec(ctx, fmt.Sprintf(`
		update secuencias set %s where id = $%d and owner_id = $%d`,
		strings.Join(etiquetas, ", "), idArg, duenoArg), args...)
	if err != nil {
		return Secuencia{}, err
	}
	// se relee siempre: si el where no encontro fila hay que decirlo, y una fila
	// que no estaba no se distingue de una que se actualizo sin cambiar nada
	return r.SecuenciaPorID(ctx, ownerID, id)
}

// ReemplazarPasos cambia la lista entera de pasos en una transaccion.
//
// Se reemplaza y no se parchea paso a paso porque una secuencia es una lista
// ordenada: borrar el 2 y renumerar el 3 es la operacion real, y hacerla con
// updates sueltos deja huecos en el `orden` que rompen unique(secuencia, orden).
// Quien decide si se puede tocar (hay inscripciones vivas?) es el servicio.
func (r *RepoVentas) ReemplazarPasos(ctx context.Context, secuenciaID int64, pasos []Paso) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`delete from secuencia_pasos where secuencia_id = $1`, secuenciaID); err != nil {
		return err
	}
	for _, p := range pasos {
		if _, err := tx.Exec(ctx, `
			insert into secuencia_pasos (secuencia_id, orden, espera_horas, texto, condicion)
			values ($1, $2, $3, $4, $5::jsonb)`,
			secuenciaID, p.Orden, p.EsperaHoras, p.Texto, condicionTexto(p)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Inscribir mete un negocio en una secuencia. El indice unico parcial impide el
// doble alta viva; se traduce a un error propio para que la pantalla diga "ya
// esta" y no "algo fallo".
func (r *RepoVentas) Inscribir(ctx context.Context, i Inscripcion) (Inscripcion, error) {
	var salida Inscripcion
	err := r.pool.QueryRow(ctx, `
		insert into secuencia_inscripciones
			(secuencia_id, negocio_id, contacto_jid, paso_actual, estado, proximo_envio)
		values ($1, $2, $3, 0, 'activa', $4)
		returning id, secuencia_id, negocio_id, contacto_jid, paso_actual, estado,
		          proximo_envio, coalesce(motivo_fin, ''), intentos,
		          coalesce(ultimo_error, ''), creado, actualizado`,
		i.SecuenciaID, i.NegocioID, i.ContactoJID, i.ProximoEnvio).
		Scan(&salida.ID, &salida.SecuenciaID, &salida.NegocioID, &salida.ContactoJID,
			&salida.PasoActual, &salida.Estado, &salida.ProximoEnvio, &salida.MotivoFin,
			&salida.Intentos, &salida.UltimoError, &salida.Creado, &salida.Actualizado)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Inscripcion{}, ErrYaInscrito
	}
	return salida, err
}

const columnasDeInscripcion = `i.id, i.secuencia_id, i.negocio_id, i.contacto_jid,
	i.paso_actual, i.estado, i.proximo_envio, coalesce(i.motivo_fin, ''), i.intentos,
	coalesce(i.ultimo_error, ''), i.creado, i.actualizado, s.owner_id, s.nombre, n.uuid, n.titulo, n.estado,
	n.etapa_id, coalesce(e.nombre, ''), coalesce(c.nombre, ''), coalesce(c.alias, ''),
	(select count(*) from secuencia_pasos p where p.secuencia_id = i.secuencia_id)`

const desdeDeInscripcion = `from secuencia_inscripciones i
	join secuencias s on s.id = i.secuencia_id
	join negocios n on n.id = i.negocio_id
	left join etapas e on e.id = n.etapa_id
	left join contacts c on c.jid = i.contacto_jid`

func escanearInscripcion(fila interface {
	Scan(dest ...any) error
}) (InscripcionEnCurso, error) {
	var i InscripcionEnCurso
	var alias string
	err := fila.Scan(&i.ID, &i.SecuenciaID, &i.NegocioID, &i.ContactoJID,
		&i.PasoActual, &i.Estado, &i.ProximoEnvio, &i.MotivoFin, &i.Intentos, &i.UltimoError,
		&i.Creado, &i.Actualizado, &i.OwnerID, &i.SecuenciaNombre, &i.NegocioUUID, &i.NegocioTitulo,
		&i.NegocioEstado, &i.NegocioEtapaID, &i.NegocioEtapa, &i.ContactoNombre, &alias, &i.PasosTotal)
	if errors.Is(err, pgx.ErrNoRows) {
		return InscripcionEnCurso{}, ErrInscripcionNoExiste
	}
	if i.ContactoNombre == "" {
		i.ContactoNombre = alias
	}
	return i, err
}

// Inscripciones lista las de un dueno. secuenciaID 0 = todas; estado "" = las
// vivas (activas y pausadas), que es lo que la pantalla muestra por defecto.
func (r *RepoVentas) Inscripciones(ctx context.Context, ownerID string, secuenciaID int64, estado string, limite int) ([]InscripcionEnCurso, error) {
	if limite <= 0 || limite > 200 {
		limite = 100
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeInscripcion+`
		`+desdeDeInscripcion+`
		where s.owner_id = $1
		  and ($2 = 0 or i.secuencia_id = $2)
		  and case when $3 = '' then i.estado in ('activa', 'pausada') else i.estado = $3 end
		order by i.proximo_envio nulls last, i.id desc
		limit $4`,
		duenoDe(ownerID), secuenciaID, estado, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []InscripcionEnCurso
	for filas.Next() {
		i, err := escanearInscripcion(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, i)
	}
	return salida, filas.Err()
}

func (r *RepoVentas) InscripcionPorID(ctx context.Context, ownerID string, id int64) (InscripcionEnCurso, error) {
	return escanearInscripcion(r.pool.QueryRow(ctx, `
		select `+columnasDeInscripcion+`
		`+desdeDeInscripcion+`
		where i.id = $1 and s.owner_id = $2`, id, duenoDe(ownerID)))
}

// DelNegocio son las inscripciones vivas de un negocio, para la ficha. La
// pantalla muestra una a la vez; devolver la lista deja ver el dia que haya dos
// en vez de esconderlo.
func (r *RepoVentas) InscripcionesDelNegocio(ctx context.Context, negocioID int64) ([]InscripcionEnCurso, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeInscripcion+`
		`+desdeDeInscripcion+`
		where i.negocio_id = $1 and i.estado in ('activa', 'pausada')
		order by i.id desc`, negocioID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []InscripcionEnCurso
	for filas.Next() {
		i, err := escanearInscripcion(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, i)
	}
	return salida, filas.Err()
}

// InscripcionesVencidas es lo que mira el motor: las activas cuyo proximo paso
// ya toca. `proximo_envio is not null` porque una fila reclamada (null) esta
// siendo enviada por otro proceso ahora mismo.
func (r *RepoVentas) InscripcionesVencidas(ctx context.Context, ahora time.Time, limite int) ([]InscripcionEnCurso, error) {
	if limite <= 0 || limite > 200 {
		limite = 100
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeInscripcion+`
		`+desdeDeInscripcion+`
		where i.estado = 'activa'
		  and i.proximo_envio is not null
		  and i.proximo_envio <= $1
		order by i.proximo_envio
		limit $2`, ahora, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []InscripcionEnCurso
	for filas.Next() {
		i, err := escanearInscripcion(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, i)
	}
	return salida, filas.Err()
}

// TomarInscripcion reclama la fila para enviarla: la deja sin proximo_envio.
//
// El where repite `proximo_envio` a proposito: es un compare-and-set. Si dos
// tickers (o dos procesos, el dia que haya dos) miran la misma fila, solo uno
// gana el update y el otro se va sin mandar. Sin esto, un reinicio en el momento
// justo manda el mismo paso dos veces, y eso el cliente lo ve.
func (r *RepoVentas) TomarInscripcion(ctx context.Context, id int64, cuando time.Time) (bool, error) {
	etiqueta, err := r.pool.Exec(ctx, `
		update secuencia_inscripciones
		set proximo_envio = null, actualizado = now()
		where id = $1 and estado = 'activa' and proximo_envio = $2`, id, cuando)
	if err != nil {
		return false, err
	}
	return etiqueta.RowsAffected() == 1, nil
}

func (r *RepoVentas) GuardarInscripcion(ctx context.Context, id int64, c CambioInscripcion) (Inscripcion, error) {
	var etiquetas []string
	var args []any
	poner := func(expresion string, valor any) {
		args = append(args, valor)
		etiquetas = append(etiquetas, fmt.Sprintf(expresion, len(args)))
	}

	if c.PasoActual != nil {
		poner("paso_actual = $%d", *c.PasoActual)
	}
	if c.Estado != nil {
		poner("estado = $%d", *c.Estado)
	}
	if c.ProximoEnvio != nil {
		poner("proximo_envio = $%d", *c.ProximoEnvio)
	}
	if c.MotivoFin != nil {
		poner("motivo_fin = nullif($%d, '')", *c.MotivoFin)
	}
	if c.Intentos != nil {
		poner("intentos = $%d", *c.Intentos)
	}
	if c.UltimoError != nil {
		poner("ultimo_error = nullif($%d, '')", *c.UltimoError)
	}

	if len(etiquetas) == 0 {
		return Inscripcion{}, errors.New("no hay nada que guardar en la inscripcion")
	}
	etiquetas = append(etiquetas, "actualizado = now()")

	args = append(args, id)
	var salida Inscripcion
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		update secuencia_inscripciones set %s where id = $%d
		returning id, secuencia_id, negocio_id, contacto_jid, paso_actual, estado,
		          proximo_envio, coalesce(motivo_fin, ''), intentos,
		          coalesce(ultimo_error, ''), creado, actualizado`,
		strings.Join(etiquetas, ", "), len(args)), args...).
		Scan(&salida.ID, &salida.SecuenciaID, &salida.NegocioID, &salida.ContactoJID,
			&salida.PasoActual, &salida.Estado, &salida.ProximoEnvio, &salida.MotivoFin,
			&salida.Intentos, &salida.UltimoError, &salida.Creado, &salida.Actualizado)
	if errors.Is(err, pgx.ErrNoRows) {
		return Inscripcion{}, ErrInscripcionNoExiste
	}
	return salida, err
}

// FrenarPorContacto termina las inscripciones vivas de un contacto y devuelve
// las que freno, para que el llamador anote la actividad en cada negocio.
//
// Se frenan tambien las pausadas: si alguien pauso el seguimiento y el cliente
// contesto, reanudarlo despues seria escribirle a quien ya respondio.
func (r *RepoVentas) FrenarPorContacto(ctx context.Context, contactoJID, motivo string) ([]InscripcionEnCurso, error) {
	filas, err := r.pool.Query(ctx, `
		with frenadas as (
			update secuencia_inscripciones
			set estado = 'terminada',
			    motivo_fin = $2,
			    proximo_envio = null,
			    actualizado = now()
			where contacto_jid = $1 and estado in ('activa', 'pausada')
			returning *
		)
		select `+columnasDeInscripcion+`
		from frenadas i
		join secuencias s on s.id = i.secuencia_id
		join negocios n on n.id = i.negocio_id
		left join etapas e on e.id = n.etapa_id
		left join contacts c on c.jid = i.contacto_jid`, contactoJID, motivo)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []InscripcionEnCurso
	for filas.Next() {
		i, err := escanearInscripcion(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, i)
	}
	return salida, filas.Err()
}

// RecuperarReclamadas devuelve al ruedo las inscripciones que quedaron
// reclamadas sin enviarse.
//
// Una reclamada tiene proximo_envio en null: la esta enviando el motor ahora
// mismo. Si el proceso se cae justo entre reclamar y guardar, esa fila se queda
// en null para siempre y la consulta del motor -que exige proximo_envio no
// nulo- no la vuelve a mirar nunca. Diez minutos despues nadie la esta
// enviando, asi que se le devuelve la fecha que tenia (actualizado) y sale en
// la proxima vuelta.
func (r *RepoVentas) RecuperarReclamadas(ctx context.Context, antes time.Time) (int64, error) {
	etiqueta, err := r.pool.Exec(ctx, `
		update secuencia_inscripciones
		set proximo_envio = actualizado
		where estado = 'activa' and proximo_envio is null and actualizado < $1`, antes)
	if err != nil {
		return 0, err
	}
	return etiqueta.RowsAffected(), nil
}

// ContarInscripcionesVivas sirve al servicio para decidir si se pueden cambiar
// los pasos de una secuencia que ya esta caminando.
func (r *RepoVentas) ContarInscripcionesVivas(ctx context.Context, secuenciaID int64) (int, error) {
	var cuantas int
	err := r.pool.QueryRow(ctx, `
		select count(*) from secuencia_inscripciones
		where secuencia_id = $1 and estado in ('activa', 'pausada')`, secuenciaID).Scan(&cuantas)
	return cuantas, err
}
