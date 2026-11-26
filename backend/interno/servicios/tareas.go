package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Las tareas del crm: lo que hay que hacer con un negocio y cuando.
//
// Una tarea es trabajo, no historia. Por eso no escribe en la linea de tiempo
// del negocio: la ficha ya las muestra como lista con su fecha y su estado, y
// repetirlas en la timeline empujaria fuera las notas y los cambios de etapa,
// que es lo que uno viene a leer. Cuando una tarea se termina, queda con su
// fecha de cierre y se ve igual.

var (
	ErrTareaSinTitulo      = errors.New("la tarea necesita un titulo")
	ErrTareaNoExiste       = errors.New("la tarea no existe")
	ErrTareaCerrada        = errors.New("la tarea ya esta cerrada")
	ErrRecurrenciaInvalida = errors.New("la recurrencia tiene que ser ninguna, diaria, semanal o mensual")
	ErrNegocioDeOtroDueno  = errors.New("ese negocio no es de este dueno")
	ErrNegocioInvalido     = errors.New("el negocio no es un negocio")
	ErrTareaContacto       = errors.New("el chat de la tarea no es una conversacion de WhatsApp")
)

// Tareas es lo que el servicio necesita del repositorio. Interface y no el
// puntero concreto para poder probar la regla de recurrencia sin base.
type Tareas interface {
	CrearTarea(ctx context.Context, t modelos.Tarea) (modelos.Tarea, error)
	ListarTareas(ctx context.Context, ownerID, estado string, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	CambiarEstadoTarea(ctx context.Context, ownerID string, id int64, estado string) (modelos.Tarea, error)
	TareaPorID(ctx context.Context, ownerID string, id int64) (modelos.Tarea, error)
	TareasDeNegocio(ctx context.Context, ownerID string, negocioID int64, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	TareasDeContacto(ctx context.Context, ownerID, chatJID string, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	TareasPorRecordar(ctx context.Context, ahora time.Time, limite int) ([]modelos.Tarea, error)
	MarcarTareaRecordada(ctx context.Context, id int64, cuando time.Time) error
	RodarTarea(ctx context.Context, ownerID string, id int64, vence time.Time) (modelos.Tarea, error)
	CambiarTarea(ctx context.Context, ownerID string, id int64, titulo, detalle string, vence *time.Time, recurrencia string) (modelos.Tarea, error)
}

type ServicioTareas struct {
	Repo    Tareas
	Ventas  *ServicioVentas
	OwnerID string
	Zona    string
	Ahora   func() time.Time
}

func NuevoServicioTareas(repo Tareas, ventas *ServicioVentas, ownerID, zona string) *ServicioTareas {
	return &ServicioTareas{Repo: repo, Ventas: ventas, OwnerID: ownerID, Zona: zona}
}

func (s *ServicioTareas) ahora() time.Time {
	if s.Ahora != nil {
		return s.Ahora()
	}
	return time.Now()
}

func (s *ServicioTareas) dueno() string {
	if s.OwnerID == "" {
		return "dueno"
	}
	return s.OwnerID
}

func (s *ServicioTareas) ubicacion() *time.Location {
	loc, err := time.LoadLocation(s.Zona)
	if err != nil {
		return time.UTC
	}
	return loc
}

// NuevaTarea es lo que llega de la pantalla o del agente, sin normalizar.
type NuevaTarea struct {
	Titulo      string
	Detalle     string
	Vence       *time.Time
	Recurrencia string
	NegocioUUID string
	ChatJID     string
	Origen      string
}

func (s *ServicioTareas) Crear(ctx context.Context, entrada NuevaTarea) (modelos.Tarea, error) {
	titulo := strings.TrimSpace(entrada.Titulo)
	if titulo == "" {
		return modelos.Tarea{}, ErrTareaSinTitulo
	}
	recurrencia := strings.TrimSpace(entrada.Recurrencia)
	if recurrencia == "" {
		recurrencia = modelos.RecurrenciaNinguna
	}
	if !modelos.RecurrenciaValida(recurrencia) {
		return modelos.Tarea{}, ErrRecurrenciaInvalida
	}
	// una tarea que se repite sin fecha no se puede repetir: no hay desde donde
	// contar. Se rechaza al crear en vez de guardarla para que falle despues,
	// en silencio, en el momento de terminarla.
	if recurrencia != modelos.RecurrenciaNinguna && entrada.Vence == nil {
		return modelos.Tarea{}, fmt.Errorf("una tarea %s necesita fecha: sin fecha no hay cuando repetirla", recurrencia)
	}

	origen := entrada.Origen
	if origen == "" {
		origen = modelos.TareaManual
	}

	t := modelos.Tarea{
		OwnerID:     s.dueno(),
		Titulo:      titulo,
		Detalle:     strings.TrimSpace(entrada.Detalle),
		Estado:      modelos.TareaPendiente,
		Origen:      origen,
		Vence:       entrada.Vence,
		Recurrencia: recurrencia,
	}

	if referencia := strings.TrimSpace(entrada.NegocioUUID); referencia != "" {
		negocio, err := s.negocio(ctx, referencia)
		if err != nil {
			return modelos.Tarea{}, err
		}
		id := negocio.ID
		t.NegocioID = &id
	}
	if chat := strings.TrimSpace(entrada.ChatJID); chat != "" {
		if !EsChatDePersona(chat) {
			return modelos.Tarea{}, ErrTareaContacto
		}
		t.ChatJID = chat
	}

	return s.Repo.CrearTarea(ctx, t)
}

func (s *ServicioTareas) negocio(ctx context.Context, referencia string) (repositorios.Negocio, error) {
	if s.Ventas == nil {
		return repositorios.Negocio{}, ErrNegocioDeOtroDueno
	}
	id, err := uuid.Parse(referencia)
	if err != nil {
		// un uuid mal escrito es culpa de quien lo manda, no del servidor: se
		// distingue para que la pantalla no lo pinte como una caida
		return repositorios.Negocio{}, ErrNegocioInvalido
	}
	ficha, err := s.Ventas.Ficha(ctx, id)
	if err != nil {
		return repositorios.Negocio{}, err
	}
	// el servicio de ventas que se inyecta puede ser de otro dueno (es un dato,
	// no una garantia). Se comprueba aqui porque colgar una tarea de un negocio
	// ajeno es el tipo de fuga que no da error y se descubre en una demo.
	if ficha.Negocio.OwnerID != s.dueno() {
		return repositorios.Negocio{}, ErrNegocioDeOtroDueno
	}
	return ficha.Negocio, nil
}

// Editar cambia lo que el dueno puede cambiar de una tarea abierta. Los campos
// vacios significan "dejalo como esta", salvo detalle, que se puede borrar.
func (s *ServicioTareas) Editar(ctx context.Context, id int64, cambio CambioTarea) (modelos.Tarea, error) {
	actual, err := s.Repo.TareaPorID(ctx, s.dueno(), id)
	if err != nil {
		return modelos.Tarea{}, noEsTarea(err)
	}
	// una tarea cerrada no se edita. Se dice eso y no "no existe": son dos cosas
	// distintas y la pantalla necesita distinguirlas para no mandar a buscar algo
	// que esta delante.
	if actual.Estado == modelos.TareaHecha || actual.Estado == modelos.TareaCancelada {
		return modelos.Tarea{}, ErrTareaCerrada
	}

	titulo := actual.Titulo
	if cambio.Titulo != nil && strings.TrimSpace(*cambio.Titulo) != "" {
		titulo = strings.TrimSpace(*cambio.Titulo)
	}
	detalle := actual.Detalle
	if cambio.Detalle != nil {
		detalle = strings.TrimSpace(*cambio.Detalle)
	}
	vence := actual.Vence
	if cambio.Vence != nil {
		vence = *cambio.Vence
	}
	recurrencia := actual.Recurrencia
	if cambio.Recurrencia != nil {
		recurrencia = strings.TrimSpace(*cambio.Recurrencia)
	}
	if !modelos.RecurrenciaValida(recurrencia) {
		return modelos.Tarea{}, ErrRecurrenciaInvalida
	}
	if recurrencia != modelos.RecurrenciaNinguna && vence == nil {
		return modelos.Tarea{}, fmt.Errorf("una tarea %s necesita fecha: sin fecha no hay cuando repetirla", recurrencia)
	}

	cambiada, err := s.Repo.CambiarTarea(ctx, s.dueno(), id, titulo, detalle, vence, recurrencia)
	if err != nil {
		return modelos.Tarea{}, noEsTarea(err)
	}
	return cambiada, nil
}

// CambioTarea es un parche: nil = no lo toques.
type CambioTarea struct {
	Titulo      *string
	Detalle     *string
	Vence       **time.Time
	Recurrencia *string
}

// Terminar cierra la tarea, salvo que se repita.
//
// Una tarea que se repite no se termina: se reabre con la fecha siguiente. Si
// en vez de eso se cerrara, la recurrencia no serviria de nada — habria que
// volver a crearla a mano cada vez, que es exactamente lo que se queria evitar.
//
// La fecha nueva se cuenta desde AHORA y no desde la fecha vieja: terminar tres
// semanas tarde una tarea semanal no debe disparar tres recordatorios seguidos
// por las semanas que se saltaron. Se salta a la proxima que todavia no paso.
func (s *ServicioTareas) Terminar(ctx context.Context, id int64, autor string) (modelos.Tarea, error) {
	tarea, err := s.Repo.TareaPorID(ctx, s.dueno(), id)
	if err != nil {
		return modelos.Tarea{}, noEsTarea(err)
	}
	if tarea.Estado == modelos.TareaHecha || tarea.Estado == modelos.TareaCancelada {
		return modelos.Tarea{}, ErrTareaCerrada
	}

	if tarea.Recurrencia == "" || tarea.Recurrencia == modelos.RecurrenciaNinguna {
		cerrada, err := s.Repo.CambiarEstadoTarea(ctx, s.dueno(), id, modelos.TareaHecha)
		if err != nil {
			return modelos.Tarea{}, noEsTarea(err)
		}
		return cerrada, nil
	}

	proxima, err := ProximaRepeticion(tarea.Recurrencia, tarea.Vence, s.ahora(), s.ubicacion())
	if err != nil {
		return modelos.Tarea{}, err
	}
	rodeada, err := s.Repo.RodarTarea(ctx, s.dueno(), id, proxima)
	if err != nil {
		return modelos.Tarea{}, noEsTarea(err)
	}
	slog.Info("tarea recurrente rodada", "id", id, "recurrencia", tarea.Recurrencia,
		"vence", proxima, "autor", autor)
	return rodeada, nil
}

// ProximaRepeticion calcula la siguiente fecha de una tarea recurrente.
//
// Se avanza en dias/semanas/meses desde la fecha original mientras el resultado
// siga en el pasado, y como mucho 400 vueltas: una tarea diaria de hace tres
// anos son mil vueltas, y para entonces lo que quieres es que venza manana, no
// recuperar el calendario perdido.
//
// Mensual no es "30 dias": el 15 de enero mas un mes es el 15 de febrero, no el
// 14. Para eso esta AddDate, que respeta el calendario. Y como enero 31 + 1 mes
// es marzo 3 en Go, se recorta al ultimo dia del mes destino: una factura del 31
// no debe saltar al 3 del mes siguiente.
func ProximaRepeticion(recurrencia string, desde *time.Time, ahora time.Time, loc *time.Location) (time.Time, error) {
	base := ahora.In(loc)
	if desde != nil {
		base = desde.In(loc)
	}
	hoy := ahora.In(loc)
	// El tope es una red, no una regla: una tarea diaria de hace veinte años son
	// siete mil vueltas y cada una es una suma de fecha, asi que llegar aqui
	// significa que algo no avanza. Se devuelve error en vez de una fecha pasada
	// que el llamador guardaria como si fuera futura.
	for vueltas := 0; vueltas < 100000; vueltas++ {
		siguiente, err := sumarUna(recurrencia, base)
		if err != nil {
			return time.Time{}, err
		}
		base = siguiente
		// el dia, no el instante: una tarea semanal que vence hoy a las 23:00 y se
		// termina hoy a las 9:00 tiene que quedar para la semana que viene, no
		// para dentro de catorce horas. Comparar instantes la dejaria venciendo
		// otra vez el mismo dia.
		if diaDe(base, loc).After(diaDe(hoy, loc)) {
			return base, nil
		}
	}
	return time.Time{}, fmt.Errorf("no pude calcular la proxima fecha de una tarea %s", recurrencia)
}

// diaDe lleva un instante a la medianoche de su dia. Sirve para comparar
// fechas sin que la hora decida el resultado.
func diaDe(t time.Time, loc *time.Location) time.Time {
	en := t.In(loc)
	return time.Date(en.Year(), en.Month(), en.Day(), 0, 0, 0, 0, loc)
}

func sumarUna(recurrencia string, base time.Time) (time.Time, error) {
	switch recurrencia {
	case modelos.RecurrenciaDiaria:
		return base.AddDate(0, 0, 1), nil
	case modelos.RecurrenciaSemanal:
		return base.AddDate(0, 0, 7), nil
	case modelos.RecurrenciaMensual:
		return mesSiguiente(base), nil
	default:
		// 'ninguna' no deberia llegar aqui: quien llama ya lo comprobo. Devolver
		// un error es mejor que devolver la misma fecha y crear un bucle.
		return time.Time{}, ErrRecurrenciaInvalida
	}
}

// mesSiguiente suma un mes y recorta al ultimo dia del mes destino.
func mesSiguiente(fecha time.Time) time.Time {
	// el dia 1 del mes siguiente al de la fecha...
	primero := time.Date(fecha.Year(), fecha.Month(), 1, fecha.Hour(), fecha.Minute(),
		fecha.Second(), fecha.Nanosecond(), fecha.Location()).AddDate(0, 1, 0)
	// ...y el ultimo dia de ESE mes es el dia 1 del mes siguiente al suyo, menos
	// un dia. Con AddDate(0,-1,-1) desde `primero` se cae en el mes de la fecha,
	// que es el error que hace que el 31 de enero salte al 3 de marzo.
	ultimoDia := primero.AddDate(0, 1, -1).Day()
	dia := fecha.Day()
	if dia > ultimoDia {
		dia = ultimoDia
	}
	return time.Date(primero.Year(), primero.Month(), dia,
		fecha.Hour(), fecha.Minute(), fecha.Second(), fecha.Nanosecond(), fecha.Location())
}

func (s *ServicioTareas) Cancelar(ctx context.Context, id int64) (modelos.Tarea, error) {
	cancelada, err := s.Repo.CambiarEstadoTarea(ctx, s.dueno(), id, modelos.TareaCancelada)
	if err != nil {
		return modelos.Tarea{}, noEsTarea(err)
	}
	return cancelada, nil
}

func (s *ServicioTareas) Listar(ctx context.Context, soloAbiertas bool, limite int) ([]modelos.Tarea, error) {
	return s.Repo.ListarTareas(ctx, s.dueno(), "", soloAbiertas, limite)
}

// DelNegocio son las tareas de un negocio, para la ficha.
func (s *ServicioTareas) DelNegocio(ctx context.Context, referencia string, soloAbiertas bool, limite int) ([]modelos.Tarea, error) {
	negocio, err := s.negocio(ctx, referencia)
	if err != nil {
		return nil, err
	}
	return s.Repo.TareasDeNegocio(ctx, s.dueno(), negocio.ID, soloAbiertas, limite)
}

// DelContacto son las tareas de una conversacion, para la ficha de la bandeja.
func (s *ServicioTareas) DelContacto(ctx context.Context, chatJID string, soloAbiertas bool, limite int) ([]modelos.Tarea, error) {
	chatJID = strings.TrimSpace(chatJID)
	if !EsChatDePersona(chatJID) {
		return nil, ErrTareaContacto
	}
	return s.Repo.TareasDeContacto(ctx, s.dueno(), chatJID, soloAbiertas, limite)
}

func noEsTarea(err error) error {
	if errors.Is(err, repositorios.ErrTareaNoExiste) {
		return ErrTareaNoExiste
	}
	return err
}
