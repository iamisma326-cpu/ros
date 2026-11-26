package modelos

import (
	"time"

	"github.com/google/uuid"
)

const CanalWeb = "web"

const CanalWhatsApp = "whatsapp"

const CanalTelegram = "telegram"

type Hilo struct {
	ID          int64
	UUID        uuid.UUID
	OwnerID     string
	ChatJID     string
	Canal       string
	Titulo      string
	Pausado     bool
	Creado      time.Time
	Actualizado time.Time
}

type Pregunta struct {
	Texto    string   `json:"texto"`
	Opciones []string `json:"opciones,omitempty"`
}

type Turno struct {
	ID             int64
	HiloID         int64
	Origen         string
	Canal          string
	Autor          string
	SourceID       string
	Instruccion    string
	Estado         string
	Respuesta      string
	Error          string
	TokensEntrada  int64
	TokensSalida   int64
	CosteUSD       float64
	Intentos       int
	Creado         time.Time
	Empezado       *time.Time
	Terminado      *time.Time
	Pregunta       *Pregunta
	EsperandoDesde *time.Time
}

const (
	TurnoEnCola    = "queued"
	TurnoCorriendo = "running"
	TurnoHecho     = "done"
	TurnoFallido   = "failed"
	TurnoCancelado = "cancelled"
	TurnoEsperando = "esperando"
)

type EventoTurno struct {
	ID          int64
	TurnoID     int64
	Tipo        string
	Herramienta string
	Contenido   string
	Datos       []byte
	Creado      time.Time
}

const (
	EventoMensaje     = "mensaje"
	EventoHerramienta = "herramienta"
	EventoRespuesta   = "respuesta"
	EventoError       = "error"
	EventoFin         = "fin"
)

type Memoria struct {
	ID            int64
	OwnerID       string
	Area          string
	Slug          string
	Texto         string
	Estado        string
	ArchivadaEn   *time.Time
	ArchivadaPor  string
	MotivoArchivo string
	Creada        time.Time
	Actualizada   time.Time
}

var AreasMemoria = []string{"sobre-mi", "preferencias", "personas", "rutinas", "lecciones"}

func AreaValida(a string) bool {
	for _, v := range AreasMemoria {
		if v == a {
			return true
		}
	}
	return false
}

const (
	MemoriaDicha     = "stated"
	MemoriaObservada = "observed"
	MemoriaTentativa = "tentative"
)

var EstadosMemoria = []string{MemoriaDicha, MemoriaObservada, MemoriaTentativa}

func EstadoMemoriaValido(e string) bool {
	for _, v := range EstadosMemoria {
		if v == e {
			return true
		}
	}
	return false
}

type Tarea struct {
	ID          int64
	OwnerID     string
	Titulo      string
	Detalle     string
	Estado      string
	Origen      string
	Vence       *time.Time
	Cerrada     *time.Time
	Creada      time.Time
	Actualizada time.Time
	// NegocioID es el negocio del crm al que pertenece la tarea, si es que
	// pertenece a alguno. null es "no es de ningun negocio", no "no se sabe".
	NegocioID *int64
	// Recordada es cuando se aviso que estaba vencida. null = sin avisar.
	Recordada *time.Time
	// Recurrencia es 'ninguna', 'diaria', 'semanal' o 'mensual'.
	Recurrencia string
	// ChatJID ata la tarea a una conversacion de WhatsApp. Vacío = tarea suelta.
	ChatJID string
}

// Las recurrencias que existen. Una sola lista, la misma que usa el check de la
// base y la que valida el servicio: tres listas separadas se desincronizan el
// dia que alguien agregue la cuarta.
const (
	RecurrenciaNinguna = "ninguna"
	RecurrenciaDiaria  = "diaria"
	RecurrenciaSemanal = "semanal"
	RecurrenciaMensual = "mensual"
)

var Recurrencias = []string{RecurrenciaNinguna, RecurrenciaDiaria, RecurrenciaSemanal, RecurrenciaMensual}

func RecurrenciaValida(r string) bool {
	for _, v := range Recurrencias {
		if v == r {
			return true
		}
	}
	return false
}

const (
	TareaManual     = "manual"
	TareaProactiva  = "proactivo"
	TareaProgramada = "programacion"
)

const (
	TareaPendiente = "pendiente"
	TareaEnCurso   = "en-curso"
	TareaHecha     = "hecha"
	TareaCancelada = "cancelada"
)

func OrigenTareaValido(o string) bool {
	switch o {
	case TareaManual, TareaProactiva, TareaProgramada:
		return true
	}
	return false
}

func EstadoTareaValido(e string) bool {
	switch e {
	case TareaPendiente, TareaEnCurso, TareaHecha, TareaCancelada:
		return true
	}
	return false
}

type ObservacionProgramacion struct {
	ID             int64
	ProgramacionID int64
	Clave          string
	Valor          string
	Nota           string
	Observada      time.Time
	Creada         time.Time
}

const (
	ProgramacionActiva    = "activa"
	ProgramacionPausada   = "pausada"
	ProgramacionTerminada = "terminada"
)

const (
	TipoUnaVez   = "una-vez"
	TipoRepetida = "repetida"
)

const (
	EjecucionProgramada = "programada"
	EjecucionEnviada    = "enviada"
	EjecucionSaltada    = "saltada"
	EjecucionFallida    = "fallida"
)

type Programacion struct {
	ID      int64
	OwnerID string
	HiloID  int64
	// ChatJID vacio = programacion normal: despierta un turno del agente.
	// Con valor = mensaje de WhatsApp programado: se envia directo, sin modelo.
	ChatJID         string
	Nombre          string
	Instruccion     string
	Cron            string
	Zona            string
	Tipo            string
	Estado          string
	RunAt           *time.Time
	Proxima         time.Time
	Revision        int64
	Saltos          int
	UltimaEjecucion *time.Time
	Creada          time.Time
	Actualizada     time.Time
}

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
