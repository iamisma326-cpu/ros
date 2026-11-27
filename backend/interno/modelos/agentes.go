package modelos

import (
	"time"

	"github.com/google/uuid"
)

// Los agentes de IA: varios, cada uno con su prompt, su modelo, sus
// herramientas y su presupuesto. Rous tenía uno solo, fijo en el entorno.
//
// Las versiones son inmutables: editar crea una versión nueva y publicar
// mueve un puntero. Así se puedeComparer lo que se cambió y volver atrás.

const (
	AgenteActivo    = "activo"
	AgentePausado   = "pausado"
	AgenteArchivado = "archivado"

	VersionBorrador  = "borrador"
	VersionPublicada = "publicada"
	VersionArchivada = "archivada"
)

// Agente es un agente de IA con su estado y su consumo.
type Agente struct {
	ID          int64
	UUID        uuid.UUID
	OwnerID     string
	Nombre      string
	Descripcion string
	Color       string
	Estado      string
	EsDefecto   bool
	// Prioridad desempata cuando dos agentes se activan con el mismo
	// disparador. Número más alto gana. 0 = el orden de siempre.
	Prioridad   int
	PublicadoID *int64
	Creado      time.Time
	Actualizado time.Time

	// Datos que no están en la tabla pero que la lista necesita:
	// cuántas conversaciones atiende, cuánto gastó y qué versión está viva.
	Versiones        int
	Asignadas        int
	Turnos           int
	CosteUSD         float64
	CosteMesUSD      float64
	UltimoUso        *time.Time
	VersionPublicada *VersionAgente
}

// VersionAgente es una versión inmutable de la configuración de un agente.
type VersionAgente struct {
	ID          int64
	AgenteID    int64
	Numero      int
	Estado      string
	Prompt      string
	Proveedor   string
	Modelo      string
	Temperatura float64
	MaxPasos    int
	TopeTokens  int
	TopeCosto   float64
	// Herramientas y habilidades son listas de nombres. Vacío = todas las
	// disponibles: es lo que quiere la mayoría de las veces.
	Herramientas []string
	Habilidades  []string
	// Disparadores dice cuándo entra este agente: por palabra clave, por
	// etiqueta, por horario... Handoff dice a quién se le pasa el chat.
	Disparadores map[string]any
	Handoff      map[string]any
	Creado       time.Time
	Publicado    time.Time
}

// TurnoDePrueba es la ejecución del panel de prueba, ya terminada. Se guarda
// como cualquier turno para poder comparar dos versiones del mismo agente,
// pero con origen «prueba» para que no cuente como gasto real.
type TurnoDePrueba struct {
	AgenteID      int64
	VersionID     int64
	VersionNumero int
	Instruccion   string
	Respuesta     string
	Error         string
	TokensEntrada int64
	TokensSalida  int64
	CosteUSD      float64
	LatenciaMs    int
	Herramientas  []string
	Eventos       []EventoTurno
}

// ConsumoAgente es lo que un agente gastó en una ventana de tiempo.
type ConsumoAgente struct {
	Turnos         int
	Tokens         int64
	CosteUSD       float64
	TurnosFallidos int
	LatenciaMs     int64
	Desde          time.Time
	Hasta          time.Time
}

// Enrutador agrupa reglas y un agente de caída. Las reglas de todos los
// enrutadores activos se evalúan juntas por prioridad.
type Enrutador struct {
	ID               int64
	OwnerID          string
	Nombre           string
	Activo           bool
	FallbackAgenteID *int64
	Creado           time.Time
	Actualizado      time.Time

	// Datos que la lista necesita sin consultar otra vez.
	Reglas  int
	Detalle []ReglaDeEnrutador
}

// ReglaDeEnrutador es una condición con su destino: un agente o la bandeja
// de una persona.
type ReglaDeEnrutador struct {
	ID            int64
	EnrutadorID   int64
	Prioridad     int
	AgenteID      *int64
	PalabrasClave []string
	Etiquetas     []string
	// Desde y Hasta en 'HH:MM'. Vacías = a cualquier hora. Una ventana que
	// cruza la medianoche (22:00 a 06:00) se entiende como tal.
	Desde  string
	Hasta  string
	Dias   []int
	Zona   string
	Pausar bool
}

// Un caso es una conversación que la IA dejó de atender y necesita a una
// persona. La bandeja es el chat; el caso es el trabajo pendiente.
const (
	CasoAbierto  = "abierto"
	CasoEnCurso  = "en_curso"
	CasoResuelto = "resuelto"

	// Los motivos con los que nace un caso. Se guardan como texto para no
	// tener que migrar la tabla cuando aparezca uno nuevo.
	MotivoPidioPersona = "pidio_persona"
	MotivoRegla        = "regla"
	MotivoError        = "error"
)

type Caso struct {
	ID          int64
	OwnerID     string
	ChatJID     string
	AgenteID    *int64
	TurnoID     *int64
	Motivo      string
	Estado      string
	Resumen     string
	Resolucion  string
	Creado      time.Time
	Actualizado time.Time
	ResueltoEn  *time.Time

	// Datos que la lista necesita sin abrir el caso.
	NombreContacto string
	UltimoTexto    string
	Mensajes       int
	AgenteNombre   string
}

type CasoMensaje struct {
	ID     int64
	CasoID int64
	Autor  string
	Texto  string
	Creado time.Time
}

// Una fuente de conocimiento del agente: el material que puede citar.
const (
	FuentePendiente = "pendiente"
	FuenteIndexada  = "indexado"
	FuenteConError  = "error"
)

type FuenteDeConocimiento struct {
	ID          int64
	OwnerID     string
	Nombre      string
	Tipo        string
	URL         string
	Contenido   string
	Estado      string
	Motivo      string
	Creado      time.Time
	Actualizado time.Time

	// Datos que la lista necesita sin abrir la fuente.
	Documentos int
	Fragmentos int
}

// FragmentoDeConocimiento es un trozo citable de una fuente. La fuente y el
// ordinal son lo que convierte un texto en una cita: «Manual de envíos, §3».
type FragmentoDeConocimiento struct {
	ID       int64
	FuenteID int64
	Fuente   string
	Ordinal  int
	Texto    string
	Ranking  float64
}

// Una plantilla de WhatsApp aprobada por Meta. Es lo único que se puede
// enviar pasadas 24 horas desde el último mensaje del cliente.
type PlantillaWhatsApp struct {
	ID          int64
	OwnerID     string
	Nombre      string
	Idioma      string
	Categoria   string
	Cuerpo      string
	Variables   int
	Estado      string
	MetaID      string
	Creado      time.Time
	Actualizado time.Time
}

// HorarioDeAtencion es cuándo el negocio atiende. Fuera de la franja el agente
// manda el mensaje de fuera de horario y el chat espera a una persona.
type HorarioDeAtencion struct {
	OwnerID string
	Activo  bool
	Zona    string
	Dias    []int // 0 = domingo … 6 = sábado
	Desde   string
	Hasta   string
	Mensaje string
}
