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
)

// Las campanias: un texto que sale a muchos.
//
// Aqui solo se lee y se escribe. Las reglas —quien entra, quien queda fuera y
// por que, cuando se puede arrancar— son del servicio, que es el unico que se
// puede probar sin base ni WhatsApp.

var (
	ErrCampaniaNoExiste     = errors.New("la campania no existe")
	ErrDestinatarioNoExiste = errors.New("ese destinatario no existe")
)

// Estados de una campania. Mismo vocabulario que el check de la 0030.
const (
	CampaniaBorrador   = "borrador"
	CampaniaListo      = "listo"
	CampaniaProgramado = "programado"
	CampaniaEnCurso    = "en_curso"
	CampaniaPausado    = "pausado"
	CampaniaTerminado  = "terminado"
	CampaniaCancelado  = "cancelado"
)

// Estados de un destinatario.
const (
	DestinatarioPendiente = "pendiente"
	DestinatarioEnviado   = "enviado"
	DestinatarioFallido   = "fallido"
	DestinatarioExcluido  = "excluido"
)

// Motivos de exclusion. Lista cerrada, igual que el check: la previa suma por
// motivo, y un motivo mal escrito no da error, solo deja de contarse.
const (
	MotivoBloqueado   = "bloqueado"
	MotivoOptout      = "optout"
	MotivoSinTelefono = "sin_telefono"
	MotivoDuplicado   = "duplicado"
	MotivoGrupo       = "grupo"
	MotivoCancelado   = "cancelado"
)

// FiltrosDeAudiencia es quien entra. Los tres filtros SUMAN: quien elige
// "clientes en Propuesta" y ademas "los que me escribieron esta semana" espera
// ver a los dos grupos, no su interseccion (que suele ser casi nadie, y una
// campania a tres personas por accidente no se nota hasta que sale).
type FiltrosDeAudiencia struct {
	Etapas    []int64  `json:"etapas,omitempty"`
	Dias      int      `json:"dias,omitempty"`
	Contactos []string `json:"contactos,omitempty"`
}

// Vacio dice si no hay ningun criterio. Una campania sin criterio seria "a todo
// el que tenga telefono", que no es una campania: es la forma mas rapida de
// perder el numero.
func (f FiltrosDeAudiencia) Vacio() bool {
	return len(f.Etapas) == 0 && f.Dias <= 0 && len(f.Contactos) == 0
}

func (f FiltrosDeAudiencia) texto() string {
	datos, err := json.Marshal(f)
	if err != nil {
		return "{}"
	}
	return string(datos)
}

func filtrosDesde(texto string) FiltrosDeAudiencia {
	var f FiltrosDeAudiencia
	if texto == "" {
		return f
	}
	// un filtro que no se entiende se lee como "sin filtro", y el servicio
	// rechaza la campania: mejor eso que mandar a quien no tocaba
	_ = json.Unmarshal([]byte(texto), &f)
	return f
}

// ContactoDeCampania es la persona y lo que hace falta para vetarla. Se trae en
// la misma consulta que la audiencia para no preguntar dos veces por fila.
type ContactoDeCampania struct {
	JID       string
	Numero    string
	Nombre    string
	Bloqueado bool
	Recusa    *time.Time
}

// CuentasDeCampania es el resumen que ve la pantalla. Se calcula con filtros de
// postgres y no contando en Go: la tabla puede tener miles de filas y el
// resumen se pide en cada vuelta.
type CuentasDeCampania struct {
	Total      int `json:"total"`
	Pendientes int `json:"pendientes"`
	Enviados   int `json:"enviados"`
	Excluidos  int `json:"excluidos"`
	Fallidos   int `json:"fallidos"`
}

type Campania struct {
	ID             int64              `json:"-"`
	OwnerID        string             `json:"-"`
	UUID           uuid.UUID          `json:"id"`
	Nombre         string             `json:"nombre"`
	Estado         string             `json:"estado"`
	Plantilla      string             `json:"plantilla"`
	Filtros        FiltrosDeAudiencia `json:"filtros"`
	PorMinuto      int                `json:"porMinuto"`
	ProgramadoPara *time.Time         `json:"programadoPara"`
	MotivoPausa    string             `json:"motivoPausa"`
	FallosSeguidos int                `json:"fallosSeguidos"`
	Cuentas        CuentasDeCampania  `json:"cuentas"`
	// PlantillaWA es la plantilla aprobada por Meta, si la campaña usa una.
	// Con plantilla se puede mandar fuera de la ventana de 24 horas; sin ella,
	// solo a quien escribió en las últimas 24 horas.
	PlantillaWAID     *int64    `json:"plantillaWaId"`
	PlantillaWANombre string    `json:"plantillaWaNombre"`
	PlantillaWAIdioma string    `json:"plantillaWaIdioma"`
	VariablesWA       []string  `json:"variablesWa"`
	Creado            time.Time `json:"creado"`
	Actualizado       time.Time `json:"actualizado"`
}

// Destinatario es una fila de la audiencia: a quien, en que quedo y por que.
type Destinatario struct {
	ID              int64      `json:"-"`
	ContactoJID     string     `json:"jid"`
	Nombre          string     `json:"nombre"`
	Estado          string     `json:"estado"`
	MotivoExclusion string     `json:"motivoExclusion"`
	MsgID           string     `json:"msgId"`
	Error           string     `json:"error"`
	EnviadoEn       *time.Time `json:"enviadoEn"`
}

// PendienteDeEnvio es un destinatario que falta, con los datos del contacto,
// para que el motor pueda volver a vetarlo sin una consulta mas por mensaje.
type PendienteDeEnvio struct {
	ID int64
	ContactoDeCampania
}

// CambioCampania: nil = no lo toques.
type CambioCampania struct {
	Nombre         *string
	Plantilla      *string
	Filtros        *FiltrosDeAudiencia
	PorMinuto      *int
	ProgramadoPara **time.Time
	Estado         *string
	MotivoPausa    *string
	FallosSeguidos *int
	// PlantillaWAID nil = no la toques; 0 = quitar la plantilla (volver a
	// texto libre).
	PlantillaWAID *int64
	VariablesWA   *[]string
}

// CambioDestinatario: nil = no lo toques.
type CambioDestinatario struct {
	Estado    *string
	Motivo    *string
	MsgID     *string
	Error     *string
	EnviadoEn *time.Time
}

const columnasDeCampania = `e.id, e.uuid, e.nombre, e.estado, e.plantilla, e.filtros::text,
	e.por_minuto, e.programado_para, coalesce(e.motivo_pausa, ''), e.fallos_seguidos,
	e.plantilla_id, coalesce(p.nombre, ''), coalesce(p.idioma, 'es'),
	coalesce(e.plantilla_variables, '[]'::jsonb)::text, e.creado, e.actualizado`

const cuentasDeCampania = `coalesce(c.total, 0), coalesce(c.pendientes, 0), coalesce(c.enviados, 0),
	coalesce(c.excluidos, 0), coalesce(c.fallidos, 0)`

// El lateral y no cinco subconsultas en el select: se recorre la tabla una vez
// por campania en vez de cinco.
// El nombre y el idioma de la plantilla se leen del catálogo: la campaña
// guarda el id, y copiar el nombre sería tener dos verdades.
const lateralPlantilla = `left join mensaje_plantillas p on p.id = e.plantilla_id`

const lateralCuentas = `left join lateral (
		select count(*) as total,
		       count(*) filter (where d.estado = 'pendiente') as pendientes,
		       count(*) filter (where d.estado in ('enviado', 'entregado', 'leido')) as enviados,
		       count(*) filter (where d.estado = 'excluido') as excluidos,
		       count(*) filter (where d.estado = 'fallido') as fallidos
		from envio_destinatarios d where d.envio_id = e.id
	) c on true`

func escanearCampania(fila interface {
	Scan(dest ...any) error
}) (Campania, error) {
	var c Campania
	var filtros, variables string
	err := fila.Scan(&c.ID, &c.UUID, &c.Nombre, &c.Estado, &c.Plantilla, &filtros,
		&c.PorMinuto, &c.ProgramadoPara, &c.MotivoPausa, &c.FallosSeguidos,
		&c.PlantillaWAID, &c.PlantillaWANombre, &c.PlantillaWAIdioma, &variables,
		&c.Creado, &c.Actualizado,
		&c.Cuentas.Total, &c.Cuentas.Pendientes, &c.Cuentas.Enviados,
		&c.Cuentas.Excluidos, &c.Cuentas.Fallidos)
	if errors.Is(err, pgx.ErrNoRows) {
		return Campania{}, ErrCampaniaNoExiste
	}
	if err == nil && variables != "" {
		_ = json.Unmarshal([]byte(variables), &c.VariablesWA)
	}
	if err != nil {
		return Campania{}, err
	}
	c.Filtros = filtrosDesde(filtros)
	return c, nil
}

func (r *RepoVentas) Campanias(ctx context.Context, ownerID string) ([]Campania, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeCampania+`, `+cuentasDeCampania+`
		from envios e
		`+lateralPlantilla+`
		`+lateralCuentas+`
		where e.owner_id = $1
		order by e.creado desc`, duenoDe(ownerID))
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []Campania
	for filas.Next() {
		c, err := escanearCampania(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, c)
	}
	return salida, filas.Err()
}

func (r *RepoVentas) CampaniaPorUUID(ctx context.Context, ownerID string, id uuid.UUID) (Campania, error) {
	return escanearCampania(r.pool.QueryRow(ctx, `
		select `+columnasDeCampania+`, `+cuentasDeCampania+`
		from envios e
		`+lateralPlantilla+`
		`+lateralCuentas+`
		where e.uuid = $1 and e.owner_id = $2`, id, duenoDe(ownerID)))
}

func (r *RepoVentas) CrearCampania(ctx context.Context, c Campania) (Campania, error) {
	// el insert va en un CTE para poder reusar las mismas columnas y el mismo
	// escaner que la lectura: `returning` no admite el alias `e`, y tener dos
	// listas de columnas es tener dos sitios donde desincronizarse
	return escanearCampania(r.pool.QueryRow(ctx, `
		with e as (
			insert into envios (owner_id, nombre, plantilla, filtros, por_minuto, estado,
			                    plantilla_id, plantilla_variables)
			values ($1, $2, $3, $4::jsonb, $5, 'borrador', $6, $7::jsonb)
			returning *
		)
		select `+columnasDeCampania+`, `+cuentasDeCampania+`
		from e
		`+lateralPlantilla+`
		`+lateralCuentas,
		duenoDe(c.OwnerID), c.Nombre, c.Plantilla, c.Filtros.texto(), porMinutoDe(c),
		c.PlantillaWAID, variablesDe(c)))
}

// variablesDe serializa las variables de la plantilla. Nil y vacío son lo
// mismo: una plantilla sin huecos.
func variablesDe(c Campania) string {
	if len(c.VariablesWA) == 0 {
		return "[]"
	}
	datos, err := json.Marshal(c.VariablesWA)
	if err != nil {
		return "[]"
	}
	return string(datos)
}

// porMinutoDe aplica el valor de fabrica. El CHECK de la tabla ya exige 1..20,
// pero crear sin decir nada tiene que dar 6 y no un cero que el check rechaza.
func porMinutoDe(c Campania) int {
	if c.PorMinuto <= 0 {
		return 6
	}
	return c.PorMinuto
}

func (r *RepoVentas) CambiarCampania(ctx context.Context, ownerID string, id uuid.UUID, c CambioCampania) (Campania, error) {
	var etiquetas []string
	var args []any
	poner := func(expresion string, valor any) {
		args = append(args, valor)
		etiquetas = append(etiquetas, fmt.Sprintf(expresion, len(args)))
	}

	if c.Nombre != nil {
		poner("nombre = $%d", *c.Nombre)
	}
	if c.Plantilla != nil {
		poner("plantilla = $%d", *c.Plantilla)
	}
	if c.Filtros != nil {
		poner("filtros = $%d::jsonb", c.Filtros.texto())
	}
	if c.PorMinuto != nil {
		poner("por_minuto = $%d", *c.PorMinuto)
	}
	if c.ProgramadoPara != nil {
		poner("programado_para = $%d", *c.ProgramadoPara)
	}
	if c.Estado != nil {
		poner("estado = $%d", *c.Estado)
	}
	if c.MotivoPausa != nil {
		poner("motivo_pausa = nullif($%d, '')", *c.MotivoPausa)
	}
	if c.FallosSeguidos != nil {
		poner("fallos_seguidos = $%d", *c.FallosSeguidos)
	}
	if c.PlantillaWAID != nil {
		if *c.PlantillaWAID == 0 {
			// sin argumento: null no necesita un hueco en la consulta
			etiquetas = append(etiquetas, "plantilla_id = null")
		} else {
			poner("plantilla_id = $%d", *c.PlantillaWAID)
		}
	}
	if c.VariablesWA != nil {
		datos, err := json.Marshal(*c.VariablesWA)
		if err != nil {
			return Campania{}, err
		}
		poner("plantilla_variables = $%d::jsonb", string(datos))
	}

	if len(etiquetas) == 0 {
		return r.CampaniaPorUUID(ctx, ownerID, id)
	}
	etiquetas = append(etiquetas, "actualizado = now()")

	args = append(args, id)
	idArg := len(args)
	args = append(args, duenoDe(ownerID))
	duenoArg := len(args)

	if _, err := r.pool.Exec(ctx, fmt.Sprintf(`
		update envios set %s where uuid = $%d and owner_id = $%d`,
		strings.Join(etiquetas, ", "), idArg, duenoArg), args...); err != nil {
		return Campania{}, err
	}
	// se relee siempre: un where que no encuentra fila y un update que no cambia
	// nada son indistinguibles desde el Exec, y hay que poder decir "no existe"
	return r.CampaniaPorUUID(ctx, ownerID, id)
}

// Candidatos devuelve quien cumple los filtros, con el veto incluido para que
// el servicio pueda decir POR QUE cada uno queda fuera.
//
// Los vetados se traen en vez de filtrarlos en SQL a proposito: una previa que
// dice "entran 12" y no dice "y 8 quedaron fuera" esconde justo el dato que el
// dueno necesita para saber que su lista estaba sucia.
func (r *RepoVentas) Candidatos(ctx context.Context, f FiltrosDeAudiencia, limite int) ([]ContactoDeCampania, error) {
	if limite <= 0 || limite > 5000 {
		limite = 1000
	}
	filas, err := r.pool.Query(ctx, `
		select c.jid, coalesce(c.num, ''),
		       coalesce(nullif(trim(c.nombre), ''), nullif(trim(c.alias), ''), ''),
		       c.bloqueado, c.recusa_marketing
		from contacts c
		where (
			(coalesce(cardinality($1::bigint[]), 0) > 0 and exists (
				select 1 from negocios n
				where n.contacto_jid = c.jid
				  and n.estado = 'abierto'
				  and n.etapa_id = any($1::bigint[])))
		 or ($2 > 0 and exists (
				select 1 from messages m
				where m.chat_jid = c.jid
				  and not m.from_me
				  and m.ts > now() - make_interval(days => $2)))
		 or (coalesce(cardinality($3::text[]), 0) > 0 and c.jid = any($3::text[]))
		)
		order by c.jid
		limit $4`,
		f.Etapas, f.Dias, f.Contactos, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []ContactoDeCampania
	for filas.Next() {
		var c ContactoDeCampania
		if err := filas.Scan(&c.JID, &c.Numero, &c.Nombre, &c.Bloqueado, &c.Recusa); err != nil {
			return nil, err
		}
		salida = append(salida, c)
	}
	return salida, filas.Err()
}

// ReemplazarDestinatarios congela la audiencia: borra la anterior y escribe la
// nueva en una transaccion.
//
// Preparar dos veces tiene que dejar la campania como estaba, no sumarle filas:
// reemplazar es la operacion real y ademas conserva el `unique (envio, jid)`.
func (r *RepoVentas) ReemplazarDestinatarios(ctx context.Context, envioID int64, filas []Destinatario) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`delete from envio_destinatarios where envio_id = $1`, envioID); err != nil {
		return err
	}
	for _, d := range filas {
		if _, err := tx.Exec(ctx, `
			insert into envio_destinatarios (envio_id, contacto_jid, estado, motivo_exclusion)
			values ($1, $2, $3, nullif($4, ''))`,
			envioID, d.ContactoJID, d.Estado, d.MotivoExclusion); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Destinatarios lista la audiencia de una campania. estado "" = todos.
func (r *RepoVentas) Destinatarios(ctx context.Context, envioID int64, estado string, limite int) ([]Destinatario, error) {
	if limite <= 0 || limite > 1000 {
		limite = 500
	}
	filas, err := r.pool.Query(ctx, `
		select d.id, d.contacto_jid,
		       coalesce(nullif(trim(c.nombre), ''), nullif(trim(c.alias), ''), ''),
		       d.estado, coalesce(d.motivo_exclusion, ''), coalesce(d.msg_id, ''),
		       coalesce(d.error, ''), d.enviado_en
		from envio_destinatarios d
		left join contacts c on c.jid = d.contacto_jid
		where d.envio_id = $1
		  and ($2 = '' or d.estado = $2)
		order by d.id
		limit $3`, envioID, estado, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []Destinatario
	for filas.Next() {
		var d Destinatario
		if err := filas.Scan(&d.ID, &d.ContactoJID, &d.Nombre, &d.Estado,
			&d.MotivoExclusion, &d.MsgID, &d.Error, &d.EnviadoEn); err != nil {
			return nil, err
		}
		salida = append(salida, d)
	}
	return salida, filas.Err()
}

// PendientesEntrega son los que faltan, en orden de alta, con el contacto al
// lado para poder vetarlos otra vez sin una consulta por mensaje.
func (r *RepoVentas) PendientesEntrega(ctx context.Context, envioID int64, cuantos int) ([]PendienteDeEnvio, error) {
	if cuantos <= 0 {
		return nil, nil
	}
	filas, err := r.pool.Query(ctx, `
		select d.id, d.contacto_jid, coalesce(c.num, ''),
		       coalesce(nullif(trim(c.nombre), ''), nullif(trim(c.alias), ''), ''),
		       coalesce(c.bloqueado, false), c.recusa_marketing
		from envio_destinatarios d
		left join contacts c on c.jid = d.contacto_jid
		where d.envio_id = $1 and d.estado = 'pendiente'
		order by d.id
		limit $2`, envioID, cuantos)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []PendienteDeEnvio
	for filas.Next() {
		var d PendienteDeEnvio
		if err := filas.Scan(&d.ID, &d.JID, &d.Numero, &d.Nombre,
			&d.Bloqueado, &d.Recusa); err != nil {
			return nil, err
		}
		salida = append(salida, d)
	}
	return salida, filas.Err()
}

func (r *RepoVentas) MarcarDestinatario(ctx context.Context, id int64, c CambioDestinatario) error {
	var etiquetas []string
	var args []any
	poner := func(expresion string, valor any) {
		args = append(args, valor)
		etiquetas = append(etiquetas, fmt.Sprintf(expresion, len(args)))
	}

	if c.Estado != nil {
		poner("estado = $%d", *c.Estado)
	}
	if c.Motivo != nil {
		poner("motivo_exclusion = nullif($%d, '')", *c.Motivo)
	}
	if c.MsgID != nil {
		poner("msg_id = nullif($%d, '')", *c.MsgID)
	}
	if c.Error != nil {
		poner("error = nullif($%d, '')", *c.Error)
	}
	if c.EnviadoEn != nil {
		poner("enviado_en = $%d", *c.EnviadoEn)
	}
	if len(etiquetas) == 0 {
		return nil
	}

	args = append(args, id)
	_, err := r.pool.Exec(ctx, fmt.Sprintf(
		`update envio_destinatarios set %s where id = $%d`,
		strings.Join(etiquetas, ", "), len(args)), args...)
	return err
}

// EnviadosEnLaUltimaHora cuenta los que salieron en el ultimo minuto, que es lo
// que el ritmo limita.
//
// Se cuenta en vez de llevar un contador porque un contador en la cabecera hay
// que reiniciarlo (al pausar, al reanudar, al cambiar el ritmo) y cada reinicio
// es una forma de mandar cincuenta mensajes de golpe.
func (r *RepoVentas) EnviadosEnElUltimoMinuto(ctx context.Context, envioID int64, ahora time.Time) (int, error) {
	var cuantos int
	err := r.pool.QueryRow(ctx, `
		select count(*) from envio_destinatarios
		where envio_id = $1 and enviado_en is not null and enviado_en > $2`,
		envioID, ahora.Add(-time.Minute)).Scan(&cuantos)
	return cuantos, err
}

func (r *RepoVentas) CuentasDe(ctx context.Context, envioID int64) (CuentasDeCampania, error) {
	var c CuentasDeCampania
	err := r.pool.QueryRow(ctx, `
		select count(*) as total,
		       count(*) filter (where estado = 'pendiente') as pendientes,
		       count(*) filter (where estado in ('enviado', 'entregado', 'leido')) as enviados,
		       count(*) filter (where estado = 'excluido') as excluidos,
		       count(*) filter (where estado = 'fallido') as fallidos
		from envio_destinatarios where envio_id = $1`, envioID).
		Scan(&c.Total, &c.Pendientes, &c.Enviados, &c.Excluidos, &c.Fallidos)
	return c, err
}

// CampaniasProgramadas son las que ya les toca arrancar.
func (r *RepoVentas) CampaniasProgramadas(ctx context.Context, ahora time.Time, limite int) ([]Campania, error) {
	if limite <= 0 {
		limite = 20
	}
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeCampania+`, `+cuentasDeCampania+`
		from envios e
		`+lateralPlantilla+`
		`+lateralCuentas+`
		where e.estado = 'programado' and e.programado_para is not null and e.programado_para <= $1
		order by e.programado_para
		limit $2`, ahora, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []Campania
	for filas.Next() {
		c, err := escanearCampania(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, c)
	}
	return salida, filas.Err()
}

// CampaniasEnCurso son las que estan mandando ahora.
func (r *RepoVentas) CampaniasEnCurso(ctx context.Context) ([]Campania, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasDeCampania+`, `+cuentasDeCampania+`
		from envios e
		`+lateralPlantilla+`
		`+lateralCuentas+`
		where e.estado = 'en_curso'
		order by e.id`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []Campania
	for filas.Next() {
		c, err := escanearCampania(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, c)
	}
	return salida, filas.Err()
}

// CerrarCanceladas marca como excluidos los que quedaron pendientes al cancelar.
//
// Sin esto, una campania cancelada con 400 pendientes no se distingue de una a
// medio enviar, y "cuanta gente se quedo sin recibir" solo se puede adivinar.
func (r *RepoVentas) CerrarCanceladas(ctx context.Context, envioID int64) (int64, error) {
	etiqueta, err := r.pool.Exec(ctx, `
		update envio_destinatarios
		set estado = 'excluido', motivo_exclusion = 'cancelado'
		where envio_id = $1 and estado = 'pendiente'`, envioID)
	if err != nil {
		return 0, err
	}
	return etiqueta.RowsAffected(), nil
}
