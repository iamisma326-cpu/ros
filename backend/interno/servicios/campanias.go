package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
)

// Las campanias: un texto que sale a muchos.
//
// Es la unica parte de Ros que puede perder el numero, y por eso esta escrito
// al reves que el resto: primero se calcula la audiencia y se muestra quien
// entra y quien queda fuera (con su motivo), y solo despues alguien aprieta
// "iniciar". Nada sale por el hecho de crear una campania.
//
// Las tres decisiones que sostienen todo lo demas:
//
//   - La audiencia se CONGELA en filas al preparar. Recalcularla en cada envio
//     haria que dos personas con el mismo filtro recibieran cosas distintas
//     segun el dia, y que "cuantos se enviaron" no cuadre con nada.
//   - El veto se mira DOS veces: al preparar (para poder decir por que se
//     excluye a alguien) y otra vez justo antes de cada mensaje, porque entre
//     las dos cosas puede pasar una semana y una recusa.
//   - Los estados son una lista cerrada y las transiciones una matriz. Una
//     campania terminada no vuelve a correr: reenviar una campania entera a la
//     misma lista es como se pierde un numero de WhatsApp en una tarde.

var (
	ErrCampaniaSinNombre        = errors.New("la campania necesita un nombre")
	ErrCampaniaSinPlantilla     = errors.New("la campania necesita un texto")
	ErrPlantillaInvalida        = errors.New("la plantilla usa un marcador que no existe")
	ErrRitmoInvalido            = errors.New("el ritmo tiene que ser entre 1 y 20 mensajes por minuto")
	ErrSinAudiencia             = errors.New("los filtros no dejan entrar a nadie: revisalos")
	ErrAudienciaDemasiadoGrande = errors.New("la audiencia es demasiado grande: afina los filtros")
	ErrCampaniaNoExiste         = errors.New("la campania no existe")
	ErrCampaniaCerrada          = errors.New("esa campania ya termino: no se puede volver a correr")
	ErrCampaniaEnMarcha         = errors.New("esa campania esta en marcha: no se puede editar")
	ErrCampaniaSinPreparar      = errors.New("prepara la campania antes de iniciarla")
	ErrCampaniaPausada          = errors.New("esa campania esta en pausa: reanudala antes")
	ErrCampaniaYaEnCurso        = errors.New("esa campania ya esta en curso")
	ErrTransicionInvalida       = errors.New("esa campania no puede pasar a ese estado")
	ErrProgramacionInvalida     = errors.New("la campania tiene que estar lista para programarse")
)

// Ventana de filtros y ritmo.
const (
	// Tope de destinatarios de UNA campania. No es una limitacion tecnica: es
	// que 500 mensajes al mismo numero el mismo dia es la definicion de spam, y
	// una campania de 5000 no es una campania, son tres campanias mal pensadas.
	MaximoDestinatarios = 500

	// Cuantos fallos seguidos pausan la campania. Cinco no son cinco clientes
	// con un problema: es la linea caida.
	MaximoFallosSeguidos = 5
)

// RepositorioCampanias es lo que el servicio necesita del repositorio.
type RepositorioCampanias interface {
	Campanias(ctx context.Context, ownerID string) ([]repositorios.Campania, error)
	CampaniaPorUUID(ctx context.Context, ownerID string, id uuid.UUID) (repositorios.Campania, error)
	CrearCampania(ctx context.Context, c repositorios.Campania) (repositorios.Campania, error)
	CambiarCampania(ctx context.Context, ownerID string, id uuid.UUID, c repositorios.CambioCampania) (repositorios.Campania, error)
	Candidatos(ctx context.Context, f repositorios.FiltrosDeAudiencia, limite int) ([]repositorios.ContactoDeCampania, error)
	ReemplazarDestinatarios(ctx context.Context, envioID int64, filas []repositorios.Destinatario) error
	Destinatarios(ctx context.Context, envioID int64, estado string, limite int) ([]repositorios.Destinatario, error)
	PendientesEntrega(ctx context.Context, envioID int64, cuantos int) ([]repositorios.PendienteDeEnvio, error)
	MarcarDestinatario(ctx context.Context, id int64, c repositorios.CambioDestinatario) error
	EnviadosEnElUltimoMinuto(ctx context.Context, envioID int64, ahora time.Time) (int, error)
	CuentasDe(ctx context.Context, envioID int64) (repositorios.CuentasDeCampania, error)
	CampaniasProgramadas(ctx context.Context, ahora time.Time, limite int) ([]repositorios.Campania, error)
	CampaniasEnCurso(ctx context.Context) ([]repositorios.Campania, error)
	CerrarCanceladas(ctx context.Context, envioID int64) (int64, error)
}

// ServicioCampanias no lleva el servicio de contactos: el veto se decide con
// los datos que ya vienen en la fila de la audiencia (telefono, bloqueado,
// recusa). Pedirle la ficha a cada contacto seria una consulta por destinatario
// para decidir algo que la previa ya tiene en la mano.
type ServicioCampanias struct {
	// Plantillas es el catálogo de plantillas de Meta: una campaña con
	// plantilla se valida contra él antes de salir.
	Plantillas *ServicioPlantillas
	Repo       RepositorioCampanias
	OwnerID    string
	Zona       string
	Ahora      func() time.Time
}

func NuevoServicioCampanias(repo RepositorioCampanias, ownerID, zona string) *ServicioCampanias {
	return &ServicioCampanias{Repo: repo, OwnerID: ownerID, Zona: zona}
}

// Ubicacion es el huso del dueno, para mostrarle las fechas en SU hora y no en
// UTC. Una campania programada para las 10:00 que se pinta como "15:00" es una
// campania que sale a la hora equivocada.
func (s *ServicioCampanias) Ubicacion() *time.Location {
	if s == nil || s.Zona == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(s.Zona)
	if err != nil {
		return time.UTC
	}
	return loc
}

func (s *ServicioCampanias) dueno() string {
	if s == nil || s.OwnerID == "" {
		return "dueno"
	}
	return s.OwnerID
}

// ---------------------------------------------------------------------------
// Lo que se puede decidir sin base: plantilla, audiencia y estados

// NormalizarContactoDeCampania acepta un jid o un telefono suelto y devuelve
// siempre un jid.
//
// Un telefono no es un jid: "+51999888777" no es "51999888777@s.whatsapp.net", y
// buscar el primero en `contacts` no encuentra nada. Como el dueno va a pegar
// numeros (es lo que tiene a mano), la conversion se hace aqui y no en cada
// pantalla; si ya viene un jid se respeta tal cual.
func NormalizarContactoDeCampania(valor string) string {
	valor = strings.TrimSpace(valor)
	if valor == "" {
		return ""
	}
	if strings.Contains(valor, "@") {
		return valor
	}
	numero := strings.NewReplacer("+", "", " ", "", "-", "", "(", "", ")", "", ".", "").Replace(valor)
	if numero == "" {
		return ""
	}
	return numero + "@s.whatsapp.net"
}

// NormalizarContactosDeCampania normaliza una lista y quita vacios y repetidos.
func NormalizarContactosDeCampania(valores []string) []string {
	salida := make([]string, 0, len(valores))
	vistos := map[string]bool{}
	for _, valor := range valores {
		jid := NormalizarContactoDeCampania(valor)
		if jid == "" || vistos[jid] {
			continue
		}
		vistos[jid] = true
		salida = append(salida, jid)
	}
	return salida
}

// conContactosNormalizados devuelve los filtros como se Guardan y como se
// consultan: los jids ya armados. Sin esto, la lista a mano del dueno no
// encuentra a nadie y la previa dice "no entra nadie" sin explicar que el
// problema era el formato.
func conContactosNormalizados(f repositorios.FiltrosDeAudiencia) repositorios.FiltrosDeAudiencia {
	if len(f.Contactos) == 0 {
		return f
	}
	f.Contactos = NormalizarContactosDeCampania(f.Contactos)
	return f
}

// marcadoresDePlantilla es la lista cerrada de lo que se reemplaza. Cualquier
// otro `{{algo}}` se rechaza al guardar: una plantilla con `{{empresa}}` que
// nadie rellena le manda las llaves al cliente, y eso no se ve hasta que salio a
// doscientos.
var marcadoresDePlantilla = []string{"nombre"}

// ValidarPlantilla comprueba dos cosas: que el texto no este vacio y que no use
// marcadores que no existen.
func ValidarPlantilla(plantilla string) error {
	if strings.TrimSpace(plantilla) == "" {
		return ErrCampaniaSinPlantilla
	}
	for {
		inicio := strings.Index(plantilla, "{{")
		if inicio < 0 {
			return nil
		}
		resto := plantilla[inicio+2:]
		fin := strings.Index(resto, "}}")
		if fin < 0 {
			return fmt.Errorf("%w: hay un {{ sin cerrar", ErrPlantillaInvalida)
		}
		marcador := strings.TrimSpace(resto[:fin])
		if !contieneTexto(marcadoresDePlantilla, marcador) {
			return fmt.Errorf("%w: {{%s}}. Solo existe {{nombre}}", ErrPlantillaInvalida, marcador)
		}
		plantilla = resto[fin+2:]
	}
}

// Rellenar cambia los marcadores por los datos del contacto.
//
// Si el contacto no tiene nombre, el marcador se va y se limpia el hueco: "Hola
// {{nombre}}, te escribo" queda "Hola, te escribo", que se lee bien. La
// alternativa —dejar "Hola , te escribo"— es la clase de detalle que hace que
// una campania parezca un programa mandando correos.
func Rellenar(plantilla, nombre string) string {
	texto := strings.ReplaceAll(plantilla, "{{nombre}}", strings.TrimSpace(nombre))
	if strings.TrimSpace(nombre) == "" {
		texto = limpiarHueco(texto)
	}
	return texto
}

// limpiarHueco quita el espacio que queda antes de una coma o un punto y junta
// los espacios dobles que deja un marcador vacio.
func limpiarHueco(texto string) string {
	for _, signo := range []string{",", ".", "!", "?", ";", ":"} {
		texto = strings.ReplaceAll(texto, " "+signo, signo)
	}
	return strings.Join(strings.Fields(texto), " ")
}

// Previa es lo que se ve antes de mandar nada: cuantos entran, cuantos quedan
// fuera y por que. Es la respuesta de la previa y tambien el resultado de
// preparar, porque son la misma cuenta: una se guarda y la otra no.
type Previa struct {
	Entran    int                 `json:"entran"`
	Excluidos int                 `json:"excluidos"`
	PorMotivo map[string]int      `json:"porMotivo"`
	Muestra   []MuestraDeExcluido `json:"muestra"`
	Faltantes []string            `json:"faltantes"`
	Minutos   int                 `json:"minutos"`
	Truncado  bool                `json:"truncado"`
}

// MuestraDeExcluido es un excluido con nombre, para que la previa diga "Luis
// Paredes: pidio no recibir mensajes" y no solo un numero suelto.
type MuestraDeExcluido struct {
	Nombre string `json:"nombre"`
	JID    string `json:"jid"`
	Motivo string `json:"motivo"`
}

const maximoEnLaMuestra = 10

// ClasificarAudiencia decide, para cada candidato, si entra o por que no.
//
// Es pura y por eso se prueba sin base: la lista de motivos es el corazon de la
// previa, y una previa que cuenta mal es peor que no tener previa.
//
// Devuelve TODAS las filas (las que entran como `pendiente` y las que no como
// `excluido`) para poder guardarlas juntas: la campania tiene que poder
// contestar despues "a esta persona por que no le llego".
func ClasificarAudiencia(candidatos []repositorios.ContactoDeCampania) []repositorios.Destinatario {
	salida := make([]repositorios.Destinatario, 0, len(candidatos))
	// un telefono puede estar en dos contactos (dos jid, un numero): mandarle
	// dos veces el mismo texto al mismo telefono es spam y ademas quema el
	// numero, asi que solo entra el primero
	vistos := map[string]bool{}

	for _, c := range candidatos {
		fila := repositorios.Destinatario{
			ContactoJID: c.JID,
			Nombre:      c.Nombre,
			Estado:      repositorios.DestinatarioPendiente,
		}
		if motivo := MotivoDeVetoParaCampania(ContactoParaDecidir{
			JID: c.JID, Telefono: c.Numero, Bloqueado: c.Bloqueado, Recusa: c.Recusa,
		}); motivo != "" {
			fila.Estado = repositorios.DestinatarioExcluido
			fila.MotivoExclusion = motivo
		} else if vistos[c.Numero] {
			fila.Estado = repositorios.DestinatarioExcluido
			fila.MotivoExclusion = repositorios.MotivoDuplicado
		} else {
			vistos[c.Numero] = true
		}
		salida = append(salida, fila)
	}
	return salida
}

// resumirDeAudiencia cuenta las filas ya clasificadas.
func resumirDeAudiencia(filas []repositorios.Destinatario, porMinuto int) Previa {
	p := Previa{PorMotivo: map[string]int{}, Muestra: []MuestraDeExcluido{}}
	for _, f := range filas {
		if f.Estado == repositorios.DestinatarioPendiente {
			p.Entran++
			continue
		}
		p.Excluidos++
		p.PorMotivo[f.MotivoExclusion]++
		if len(p.Muestra) < maximoEnLaMuestra {
			p.Muestra = append(p.Muestra, MuestraDeExcluido{
				Nombre: f.Nombre, JID: f.ContactoJID, Motivo: f.MotivoExclusion,
			})
		}
	}
	if porMinuto > 0 {
		// se redondea hacia arriba: "0 minutos" para 6 personas a 6 por minuto
		// seria mentir sobre lo que tarda
		p.Minutos = (p.Entran + porMinuto - 1) / porMinuto
	}
	return p
}

// transiciones es la matriz explicita: de cada estado, a cuales se puede ir.
// Tenerla escrita (y probada contra todos los pares) es lo que impide que un
// camino nuevo se cuele sin pensar, por ejemplo "terminado → en_curso".
var transiciones = map[string][]string{
	repositorios.CampaniaBorrador: {repositorios.CampaniaListo, repositorios.CampaniaCancelado},
	// listo → listo es volver a preparar: reemplaza la audiencia congelada
	repositorios.CampaniaListo: {repositorios.CampaniaListo, repositorios.CampaniaEnCurso,
		repositorios.CampaniaProgramado, repositorios.CampaniaCancelado},
	repositorios.CampaniaProgramado: {repositorios.CampaniaEnCurso, repositorios.CampaniaListo,
		repositorios.CampaniaCancelado},
	repositorios.CampaniaEnCurso: {repositorios.CampaniaPausado, repositorios.CampaniaTerminado,
		repositorios.CampaniaCancelado},
	repositorios.CampaniaPausado: {repositorios.CampaniaEnCurso, repositorios.CampaniaCancelado},
	// terminado y cancelado no van a ningun lado, y esa lista vacia es el punto
	repositorios.CampaniaTerminado: {},
	repositorios.CampaniaCancelado: {},
}

// PuedePasar dice si una campania puede pasar de un estado a otro.
func PuedePasar(de, a string) bool {
	return contieneTexto(transiciones[de], a)
}

func (s *ServicioCampanias) mover(ctx context.Context, c repositorios.Campania, a string,
	cambio repositorios.CambioCampania) (repositorios.Campania, error) {
	if !PuedePasar(c.Estado, a) {
		if c.Estado == repositorios.CampaniaTerminado || c.Estado == repositorios.CampaniaCancelado {
			return repositorios.Campania{}, fmt.Errorf("%w (esta %s)", ErrCampaniaCerrada, c.Estado)
		}
		if c.Estado == repositorios.CampaniaEnCurso && a == repositorios.CampaniaEnCurso {
			return repositorios.Campania{}, ErrCampaniaYaEnCurso
		}
		if c.Estado == repositorios.CampaniaPausado {
			return repositorios.Campania{}, fmt.Errorf("%w (desde %s)", ErrTransicionInvalida, c.Estado)
		}
		return repositorios.Campania{}, fmt.Errorf("%w (de %s a %s)", ErrTransicionInvalida, c.Estado, a)
	}
	estado := a
	cambio.Estado = &estado
	return s.Repo.CambiarCampania(ctx, s.dueno(), c.UUID, cambio)
}

// ---------------------------------------------------------------------------
// Lectura

func (s *ServicioCampanias) Listar(ctx context.Context) ([]repositorios.Campania, error) {
	return s.Repo.Campanias(ctx, s.dueno())
}

func (s *ServicioCampanias) PorID(ctx context.Context, id uuid.UUID) (repositorios.Campania, error) {
	c, err := s.Repo.CampaniaPorUUID(ctx, s.dueno(), id)
	if errors.Is(err, repositorios.ErrCampaniaNoExiste) {
		return repositorios.Campania{}, ErrCampaniaNoExiste
	}
	return c, err
}

func (s *ServicioCampanias) Destinatarios(ctx context.Context, id uuid.UUID, estado string) ([]repositorios.Destinatario, error) {
	c, err := s.PorID(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.Repo.Destinatarios(ctx, c.ID, estado, 500)
}

// ---------------------------------------------------------------------------
// Alta y edicion

type NuevaCampania struct {
	Nombre    string
	Plantilla string
	Filtros   repositorios.FiltrosDeAudiencia
	PorMinuto int
	// PlantillaWAID es la plantilla aprobada por Meta. 0 = campaña de texto
	// libre, que solo llega a quien escribió en las últimas 24 horas.
	PlantillaWAID int64
	VariablesWA   []string
}

func (s *ServicioCampanias) Crear(ctx context.Context, entrada NuevaCampania) (repositorios.Campania, error) {
	nombre := strings.TrimSpace(entrada.Nombre)
	if nombre == "" {
		return repositorios.Campania{}, ErrCampaniaSinNombre
	}
	if err := ValidarPlantilla(entrada.Plantilla); err != nil {
		return repositorios.Campania{}, err
	}
	if entrada.PorMinuto < 0 || entrada.PorMinuto > 20 {
		return repositorios.Campania{}, ErrRitmoInvalido
	}
	var plantillaID *int64
	if entrada.PlantillaWAID > 0 {
		if err := s.validarPlantillaWA(ctx, entrada.PlantillaWAID, entrada.VariablesWA); err != nil {
			return repositorios.Campania{}, err
		}
		plantillaID = &entrada.PlantillaWAID
	}
	return s.Repo.CrearCampania(ctx, repositorios.Campania{
		OwnerID:       s.dueno(),
		Nombre:        nombre,
		Plantilla:     strings.TrimSpace(entrada.Plantilla),
		Filtros:       conContactosNormalizados(entrada.Filtros),
		PorMinuto:     entrada.PorMinuto,
		PlantillaWAID: plantillaID,
		VariablesWA:   entrada.VariablesWA,
	})
}

type CambioCampaniaEntrada struct {
	Nombre    *string
	Plantilla *string
	Filtros   *repositorios.FiltrosDeAudiencia
	PorMinuto *int
	// PlantillaWAID 0 = quitar la plantilla y volver a texto libre.
	PlantillaWAID *int64
	VariablesWA   *[]string
}

// Editar solo deja tocar una campania que no salio a la calle.
//
// Cambiarle el texto a una campania en curso no es editar: es que la primera
// mitad de la lista reciba una cosa y la segunda otra, con el mismo nombre. Si
// hay que corregir algo a mitad, se pausa y se cancela, y se hace una nueva.
func (s *ServicioCampanias) Editar(ctx context.Context, id uuid.UUID, entrada CambioCampaniaEntrada) (repositorios.Campania, error) {
	actual, err := s.PorID(ctx, id)
	if err != nil {
		return repositorios.Campania{}, err
	}
	if actual.Estado != repositorios.CampaniaBorrador && actual.Estado != repositorios.CampaniaListo {
		if actual.Estado == repositorios.CampaniaTerminado || actual.Estado == repositorios.CampaniaCancelado {
			return repositorios.Campania{}, fmt.Errorf("%w (esta %s)", ErrCampaniaCerrada, actual.Estado)
		}
		return repositorios.Campania{}, ErrCampaniaEnMarcha
	}
	if entrada.Nombre != nil && strings.TrimSpace(*entrada.Nombre) == "" {
		return repositorios.Campania{}, ErrCampaniaSinNombre
	}
	if entrada.Plantilla != nil {
		if err := ValidarPlantilla(*entrada.Plantilla); err != nil {
			return repositorios.Campania{}, err
		}
		limpia := strings.TrimSpace(*entrada.Plantilla)
		entrada.Plantilla = &limpia
	}
	if entrada.PorMinuto != nil && (*entrada.PorMinuto < 1 || *entrada.PorMinuto > 20) {
		return repositorios.Campania{}, ErrRitmoInvalido
	}
	if entrada.PlantillaWAID != nil && *entrada.PlantillaWAID > 0 {
		variables := []string{}
		if entrada.VariablesWA != nil {
			variables = *entrada.VariablesWA
		}
		if err := s.validarPlantillaWA(ctx, *entrada.PlantillaWAID, variables); err != nil {
			return repositorios.Campania{}, err
		}
	}
	if entrada.Filtros != nil {
		normalizados := conContactosNormalizados(*entrada.Filtros)
		entrada.Filtros = &normalizados
	}

	cambio := repositorios.CambioCampania{
		Nombre: entrada.Nombre, Plantilla: entrada.Plantilla,
		Filtros: entrada.Filtros, PorMinuto: entrada.PorMinuto,
	}
	// los filtros cambiaron: la audiencia congelada ya no es la que dicen los
	// filtros, asi que vuelve a borrador y hay que prepararla otra vez
	if entrada.Filtros != nil && actual.Estado == repositorios.CampaniaListo {
		borrador := repositorios.CampaniaBorrador
		cambio.Estado = &borrador
	}
	return s.Repo.CambiarCampania(ctx, s.dueno(), id, cambio)
}

// ---------------------------------------------------------------------------
// La previa y la preparacion

// Previa calcula la audiencia SIN guardar nada. Es lo que usa la herramienta
// del agente y el boton "ver a quien le llega" del editor.
func (s *ServicioCampanias) Previa(ctx context.Context, filtros repositorios.FiltrosDeAudiencia, porMinuto int) (Previa, error) {
	filas, err := s.audiencia(ctx, filtros)
	if err != nil {
		return Previa{}, err
	}
	if porMinuto <= 0 {
		porMinuto = 6
	}
	previa := resumirDeAudiencia(filas, porMinuto)
	previa.Faltantes = faltantes(filtros, filas)
	return previa, nil
}

// audiencia trae los candidatos y los clasifica. Un filtro vacio no es "todos":
// es un error. "Mandale a todo el que tenga telefono" es exactamente la accion
// que pierde un numero, y no deberia alcanzar con no escribir nada.
func (s *ServicioCampanias) audiencia(ctx context.Context, filtros repositorios.FiltrosDeAudiencia) ([]repositorios.Destinatario, error) {
	filtros = conContactosNormalizados(filtros)
	if filtros.Vacio() {
		return nil, ErrSinAudiencia
	}
	// se pide uno mas del tope para saber si la lista se corto, en vez de
	// suponerlo
	candidatos, err := s.Repo.Candidatos(ctx, filtros, MaximoDestinatarios+1)
	if err != nil {
		return nil, err
	}
	filas := ClasificarAudiencia(candidatos)

	entran := 0
	for _, f := range filas {
		if f.Estado == repositorios.DestinatarioPendiente {
			entran++
		}
	}
	if entran > MaximoDestinatarios {
		return nil, fmt.Errorf("%w: %d personas, el tope es %d. Afina los filtros o parte la campania",
			ErrAudienciaDemasiadoGrande, entran, MaximoDestinatarios)
	}
	if entran == 0 {
		// decir "0 destinatarios" y dejar seguir es peor: el dueno cree que
		// salio y no salio nada
		return nil, ErrSinAudiencia
	}
	return filas, nil
}

// faltantes son los jids que el dueno escribio a mano y no existen como
// contacto. Se declaran en vez de ignorarlos: si pego cinco numeros y dos no
// estan, tiene que saberlo antes de apretar iniciar, no despues.
func faltantes(filtros repositorios.FiltrosDeAudiencia, filas []repositorios.Destinatario) []string {
	if len(filtros.Contactos) == 0 {
		return []string{}
	}
	hay := map[string]bool{}
	for _, f := range filas {
		hay[f.ContactoJID] = true
	}
	salida := []string{}
	for _, escrito := range filtros.Contactos {
		// se compara el jid normalizado: el dueno escribe "+51999888777" y la
		// fila trae "51999888777@s.whatsapp.net", y sin normalizar aqui la previa
		// dice que entran 2 y que los 4 que pego no existen
		jid := NormalizarContactoDeCampania(escrito)
		if jid == "" || hay[jid] {
			continue
		}
		salida = append(salida, escrito)
	}
	return salida
}

// Preparar congela la audiencia en filas y deja la campania lista.
func (s *ServicioCampanias) Preparar(ctx context.Context, id uuid.UUID) (repositorios.Campania, Previa, error) {
	actual, err := s.PorID(ctx, id)
	if err != nil {
		return repositorios.Campania{}, Previa{}, err
	}
	if actual.Estado != repositorios.CampaniaBorrador && actual.Estado != repositorios.CampaniaListo {
		if actual.Estado == repositorios.CampaniaTerminado || actual.Estado == repositorios.CampaniaCancelado {
			return repositorios.Campania{}, Previa{}, fmt.Errorf("%w (esta %s)", ErrCampaniaCerrada, actual.Estado)
		}
		return repositorios.Campania{}, Previa{}, ErrCampaniaEnMarcha
	}

	filas, err := s.audiencia(ctx, actual.Filtros)
	if err != nil {
		return repositorios.Campania{}, Previa{}, err
	}
	if err := s.Repo.ReemplazarDestinatarios(ctx, actual.ID, filas); err != nil {
		return repositorios.Campania{}, Previa{}, err
	}

	previa := resumirDeAudiencia(filas, actual.PorMinuto)
	previa.Faltantes = faltantes(actual.Filtros, filas)

	lista, err := s.mover(ctx, actual, repositorios.CampaniaListo, repositorios.CambioCampania{})
	if err != nil {
		return repositorios.Campania{}, previa, err
	}
	return lista, previa, nil
}

// ---------------------------------------------------------------------------
// Arrancar, parar, reanudar, cancelar

func (s *ServicioCampanias) Iniciar(ctx context.Context, id uuid.UUID) (repositorios.Campania, error) {
	actual, err := s.PorID(ctx, id)
	if err != nil {
		return repositorios.Campania{}, err
	}
	// el estado manda antes que los pendientes: una campania cancelada sin
	// pendientes tiene que contestar "ya termino", no "no puede pasar a
	// terminado", que es lo que confunde al dueno
	if actual.Estado == repositorios.CampaniaTerminado || actual.Estado == repositorios.CampaniaCancelado {
		return repositorios.Campania{}, fmt.Errorf("%w (esta %s)", ErrCampaniaCerrada, actual.Estado)
	}
	if actual.Estado == repositorios.CampaniaBorrador {
		return repositorios.Campania{}, ErrCampaniaSinPreparar
	}
	if actual.Estado == repositorios.CampaniaEnCurso {
		return repositorios.Campania{}, ErrCampaniaYaEnCurso
	}
	if actual.Cuentas.Pendientes == 0 {
		// todo enviado o excluido: no hay nada que arrancar. Se cierra para que
		// no quede para siempre en "listo" esperando a nadie.
		return s.cerrarSiNoQuedaNadie(ctx, actual)
	}

	cero := 0
	vacio := ""
	salida, err := s.mover(ctx, actual, repositorios.CampaniaEnCurso, repositorios.CambioCampania{
		FallosSeguidos: &cero,
		MotivoPausa:    &vacio,
	})
	if err != nil {
		return repositorios.Campania{}, err
	}
	slog.Info("campania iniciada", "campania", salida.Nombre, "pendientes", actual.Cuentas.Pendientes)
	return salida, nil
}

// Pausar admite un motivo: el dueno pausa y no dice nada, el motor pausa y dice
// por que (cinco fallos seguidos). La pantalla lo muestra tal cual.
func (s *ServicioCampanias) Pausar(ctx context.Context, id uuid.UUID, motivo string) (repositorios.Campania, error) {
	actual, err := s.PorID(ctx, id)
	if err != nil {
		return repositorios.Campania{}, err
	}
	if actual.Estado == repositorios.CampaniaPausado {
		return repositorios.Campania{}, ErrCampaniaPausada
	}
	return s.mover(ctx, actual, repositorios.CampaniaPausado, repositorios.CambioCampania{
		MotivoPausa: &motivo,
	})
}

func (s *ServicioCampanias) Reanudar(ctx context.Context, id uuid.UUID) (repositorios.Campania, error) {
	actual, err := s.PorID(ctx, id)
	if err != nil {
		return repositorios.Campania{}, err
	}
	if actual.Estado != repositorios.CampaniaPausado {
		return repositorios.Campania{}, fmt.Errorf("%w (esta %s)", ErrTransicionInvalida, actual.Estado)
	}
	cero := 0
	vacio := ""
	return s.mover(ctx, actual, repositorios.CampaniaEnCurso, repositorios.CambioCampania{
		FallosSeguidos: &cero,
		MotivoPausa:    &vacio,
	})
}

// Cancelar corta la campania y deja escrito que los pendientes no salieron.
func (s *ServicioCampanias) Cancelar(ctx context.Context, id uuid.UUID) (repositorios.Campania, error) {
	actual, err := s.PorID(ctx, id)
	if err != nil {
		return repositorios.Campania{}, err
	}
	// el motivo de pausa se limpia: "se pauso sola" en una campania cancelada es
	// una pista falsa, ya no hay nada que reanudar
	vacio := ""
	cerrada, err := s.mover(ctx, actual, repositorios.CampaniaCancelado,
		repositorios.CambioCampania{MotivoPausa: &vacio})
	if err != nil {
		return repositorios.Campania{}, err
	}
	// marcar los pendientes como excluidos por 'cancelado' es lo que permite
	// contestar despues "a cuanta gente no le llego y por que"
	if _, err := s.Repo.CerrarCanceladas(ctx, actual.ID); err != nil {
		slog.Warn("no pude marcar los pendientes de la campania cancelada",
			"campania", actual.Nombre, "error", err)
		return cerrada, nil
	}
	// se relee: el estado ya dice cancelada, pero los contadores que devuelve
	// este metodo son los de antes de marcar a los pendientes, y la pantalla los
	// pinta tal cual
	fresca, err := s.PorID(ctx, id)
	if err != nil {
		return cerrada, nil
	}
	return fresca, nil
}

// Programar deja la campania lista para que el motor la arranque a esa hora.
func (s *ServicioCampanias) Programar(ctx context.Context, id uuid.UUID, cuando time.Time) (repositorios.Campania, error) {
	actual, err := s.PorID(ctx, id)
	if err != nil {
		return repositorios.Campania{}, err
	}
	if actual.Estado != repositorios.CampaniaListo && actual.Estado != repositorios.CampaniaProgramado {
		return repositorios.Campania{}, ErrProgramacionInvalida
	}
	if actual.Cuentas.Pendientes == 0 {
		return repositorios.Campania{}, ErrCampaniaSinPreparar
	}
	cuando = cuando.UTC()
	// CambioCampania.ProgramadoPara es un puntero a puntero: hace falta poder
	// decir "ponlo en null" (quitar la programacion) y "no lo toques", que son
	// dos cosas distintas.
	fecha := cuando
	apuntaAFecha := &fecha
	cambio := repositorios.CambioCampania{ProgramadoPara: &apuntaAFecha}
	if actual.Estado == repositorios.CampaniaProgramado {
		// ya estaba programada: solo se mueve la hora
		return s.Repo.CambiarCampania(ctx, s.dueno(), id, cambio)
	}
	return s.mover(ctx, actual, repositorios.CampaniaProgramado, cambio)
}

// cerrarSiNoQuedaNadie termina una campania que ya no tiene a quien escribir.
func (s *ServicioCampanias) cerrarSiNoQuedaNadie(ctx context.Context, c repositorios.Campania) (repositorios.Campania, error) {
	if c.Estado == repositorios.CampaniaTerminado {
		return c, nil
	}
	if !PuedePasar(c.Estado, repositorios.CampaniaTerminado) {
		return repositorios.Campania{}, fmt.Errorf("%w (de %s a terminado)", ErrTransicionInvalida, c.Estado)
	}
	return s.mover(ctx, c, repositorios.CampaniaTerminado, repositorios.CambioCampania{})
}

// validarPlantillaWA comprueba que la plantilla existe, que Meta la aprobó y
// que se rellenan todos sus huecos.
//
// Se valida al crear y no al enviar porque una campaña con la plantilla mal es
// una campaña que falla en el mensaje 300 de 400, con la mitad de los clientes
// ya atendidos.
func (s *ServicioCampanias) validarPlantillaWA(ctx context.Context, id int64,
	variables []string) error {

	if s.Plantillas == nil {
		return errors.New("las plantillas no están disponibles")
	}
	plantilla, err := s.Plantillas.PorID(ctx, id)
	if err != nil {
		return errors.New("esa plantilla no existe")
	}
	if plantilla.Estado == "rechazada" {
		return errors.New("esa plantilla fue rechazada por Meta")
	}
	if _, err := Render(plantilla.Cuerpo, variables); err != nil {
		return fmt.Errorf("la plantilla pide más variables: %w", err)
	}
	return nil
}
