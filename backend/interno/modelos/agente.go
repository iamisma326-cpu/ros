// modelo del agente: hilo, turno y memoria. sin base ni LLM.
package modelos

import (
	"time"

	"github.com/google/uuid"
)

// CanalWeb es el canal del chat de la interfaz. es el de por defecto: un
// hilo sin canal no necesita whatsapp para funcionar
const CanalWeb = "web"

// CanalWhatsApp es un chat real de whatsapp vinculado como canal
const CanalWhatsApp = "whatsapp"

// Hilo es una conversacion con el agente.
type Hilo struct {
	ID int64
	// UUID es el id publico del hilo: es el que ve la interfaz y el que
	// usan las rutas, para no exponer el bigint interno
	UUID    uuid.UUID
	OwnerID string
	ChatJID string
	// Canal dice por donde llega y sale esta conversacion: web (la
	// interfaz) o whatsapp. el hilo web no tiene chat real detras
	Canal       string
	Titulo      string
	Pausado     bool
	Creado      time.Time
	Actualizado time.Time
}

// Turno es "el agente piensa y responde una vez".
// Pregunta es lo que el agente le preguntó al cliente con ask_user.
//
// se guarda con el turno y no en memoria, para que el turno que se reanuda
// sepa qué se preguntó aunque el proceso haya reiniciado.
type Pregunta struct {
	Texto    string   `json:"texto"`
	Opciones []string `json:"opciones,omitempty"`
}

type Turno struct {
	ID     int64
	HiloID int64
	Origen string // mensaje | manual | programado
	// Canal dice por donde se entrega la respuesta: web o whatsapp. se
	// copia del hilo al encolar para que un cambio de canal no desvie un
	// turno ya en curso
	Canal string
	// Autor es quien mando el mensaje cuando no es el dueno (whatsapp)
	Autor         string
	SourceID      string
	Instruccion   string
	Estado        string // queued | running | done | failed | cancelled | esperando
	Respuesta     string
	Error         string
	TokensEntrada int64
	TokensSalida  int64
	CosteUSD      float64
	Intentos      int
	Creado        time.Time
	Empezado      *time.Time
	Terminado     *time.Time
	// Pregunta es la que se hizo con ask_user; nil si no pregunto nada
	Pregunta *Pregunta
	// EsperandoDesde marca cuando empezo a esperar la respuesta
	EsperandoDesde *time.Time
}

// Estados de un turno.
const (
	TurnoEnCola    = "queued"
	TurnoCorriendo = "running"
	TurnoHecho     = "done"
	TurnoFallido   = "failed"
	TurnoCancelado = "cancelled"
	// TurnoEsperando es un turno que pregunto algo y aguarda la respuesta.
	// no bloquea el hilo: el siguiente mensaje del cliente lo reanuda
	TurnoEsperando = "esperando"
)

// EventoTurno es una traza de lo que paso dentro de un turno.
type EventoTurno struct {
	ID          int64
	TurnoID     int64
	Tipo        string // mensaje | herramienta | respuesta | error | fin
	Herramienta string
	Contenido   string
	Datos       []byte // json
	Creado      time.Time
}

// Tipos de evento de turno.
const (
	EventoMensaje     = "mensaje"
	EventoHerramienta = "herramienta"
	EventoRespuesta   = "respuesta"
	EventoError       = "error"
	EventoFin         = "fin"
)

// Memoria es una nota del agente en una de las cinco areas.
type Memoria struct {
	ID            int64
	OwnerID       string
	Area          string
	Slug          string
	Texto         string
	Estado        string // stated | observed | tentative
	ArchivadaEn   *time.Time
	ArchivadaPor  string
	MotivoArchivo string
	Creada        time.Time
	Actualizada   time.Time
}

// Areas de memoria. son cinco fijas a proposito (§15.5): una memoria sin
// estructura termina siendo un cajon donde nada se encuentra.
var AreasMemoria = []string{"sobre-mi", "preferencias", "personas", "rutinas", "lecciones"}

// AreaValida dice si el area existe.
func AreaValida(a string) bool {
	for _, v := range AreasMemoria {
		if v == a {
			return true
		}
	}
	return false
}

// Estados de una nota de memoria. el estado dice cuanto fiarse de ella:
// dicha = el dueno lo dijo; observada = el agente lo dedujo; tentativa =
// hipotesis sin confirmar, se pregunta antes de actuar.
const (
	MemoriaDicha     = "stated"
	MemoriaObservada = "observed"
	MemoriaTentativa = "tentative"
)

// EstadosMemoria lista los valores aceptados, para validar sin repetir.
var EstadosMemoria = []string{MemoriaDicha, MemoriaObservada, MemoriaTentativa}

// EstadoMemoriaValido dice si el estado existe.
func EstadoMemoriaValido(e string) bool {
	for _, v := range EstadosMemoria {
		if v == e {
			return true
		}
	}
	return false
}

// Tarea es algo que el agente decidio hacer.
//
// Origen distingue lo que pidio el dueno de lo que el agente abrio por su
// cuenta: sin esa distincion, una lista de tareas donde el agente se apunta
// cosas solo deja de ser una lista de encargos.
type Tarea struct {
	ID          int64
	OwnerID     string
	Titulo      string
	Detalle     string
	Estado      string
	Origen      string // manual | proactivo | programacion
	Vence       *time.Time
	Cerrada     *time.Time
	Creada      time.Time
	Actualizada time.Time
}

// Origenes de una tarea.
const (
	TareaManual     = "manual"
	TareaProactiva  = "proactivo"
	TareaProgramada = "programacion"
)

// Estados de una tarea. son los del check de la tabla.
const (
	TareaPendiente = "pendiente"
	TareaEnCurso   = "en-curso"
	TareaHecha     = "hecha"
	TareaCancelada = "cancelada"
)

// OrigenTareaValido dice si el origen existe.
func OrigenTareaValido(o string) bool {
	switch o {
	case TareaManual, TareaProactiva, TareaProgramada:
		return true
	}
	return false
}

// EstadoTareaValido dice si el estado existe.
func EstadoTareaValido(e string) bool {
	switch e {
	case TareaPendiente, TareaEnCurso, TareaHecha, TareaCancelada:
		return true
	}
	return false
}

// ObservacionProgramacion es el valor que una programacion vio la ultima vez
// en una clave concreta.
//
// es lo que hace posible una vigilancia: sin el valor anterior no hay con que
// comparar, y el agente no puede distinguir "cambio" de "nunca lo mire".
type ObservacionProgramacion struct {
	ID             int64
	ProgramacionID int64
	Clave          string
	Valor          string
	Nota           string
	Observada      time.Time
	Creada         time.Time
}

// Estados de una programacion.
const (
	ProgramacionActiva    = "activa"
	ProgramacionPausada   = "pausada"
	ProgramacionTerminada = "terminada"
)

// Tipos de programacion: una vez o repetida.
const (
	TipoUnaVez   = "una-vez"
	TipoRepetida = "repetida"
)

// Resultados de una ejecucion.
const (
	EjecucionProgramada = "programada"
	EjecucionSaltada    = "saltada"
	EjecucionFallida    = "fallida"
)

// Programacion es una instruccion que el agente recibe cada cierto tiempo.
type Programacion struct {
	ID          int64
	OwnerID     string
	HiloID      int64
	Nombre      string
	Instruccion string
	Cron        string
	Zona        string
	Tipo        string
	Estado      string
	// RunAt es la fecha exacta de una programacion de una sola vez. Nil en
	// las repetidas, que se guian por cron.
	RunAt           *time.Time
	Proxima         time.Time
	Revision        int64
	Saltos          int
	UltimaEjecucion *time.Time
	Creada          time.Time
	Actualizada     time.Time
}

// EjecucionProgramacion es el registro de un despertar.
// EjecucionProgramacion es una vez que una programacion desperto (o se lanzo a
// mano). EstadoTurno no se guarda aqui: se rellena al leer, con el estado del
// turno, para que la pantalla no diga "en cola" de algo que ya termino.
type EjecucionProgramacion struct {
	EstadoTurno    string
	ID             int64
	ProgramacionID int64
	TurnoID        *int64
	Resultado      string
	Motivo         string
	Toca           time.Time
	Creada         time.Time
}
