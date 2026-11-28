package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Los agentes de IA.
//
// Un agente es un nombre, un estado y una configuración viva: la versión
// publicada. Editar no reescribe nada: crea una versión nueva. Publicar mueve
// un puntero. Volver atrás es publicar una versión vieja.
//
// No hay usuarios ni roles: todos los agentes son del dueño. Lo que los
// distingue es para quién hablan, con qué prompt, con qué modelo, con qué
// herramientas y hasta cuánto pueden gastar.

// Los valores con los que trabaja un agente cuando nadie los cambia.
//
// Son números internos: el dueño no los ve ni los toca en la pantalla, así que
// tienen que estar puestos siempre en un valor que funcione. Si un día hacen
// falta otros, se cambian aquí y en ningún otro sitio.
const (
	// TemperaturaPorDefecto es cuánto se aventura el agente a la hora de
	// responder. Con 0.7 contesta igual de seguido pero con algo de variedad:
	// con 0 sale siempre igual de mecánico y con 1 se inventa demasiado.
	TemperaturaPorDefecto = 0.7
	// MaxPasosPorDefecto es cuántas acciones puede encadenar en una respuesta
	// (buscar, leer una hoja, escribir, contestarte). Ocho da para un trabajo
	// largo sin que se eternice ni se corte a media respuesta.
	MaxPasosPorDefecto = 8
)

var (
	// ErrNombreAgenteVacio = un agente sin nombre no se puede distinguir de
	// otro en la lista.
	ErrNombreAgenteVacio = errors.New("el agente necesita un nombre")
	// ErrAgenteYaExiste = dos agentes con el mismo nombre se confunden al
	// hablar de «el agente de ventas».
	ErrAgenteYaExiste = errors.New("ya hay un agente con ese nombre")
	// ErrAgenteArchivado = un agente archivado no se edita.
	ErrAgenteArchivado = errors.New("el agente está archivado")
	// ErrNoHayCambioAnterior = no se puede deshacer lo que no se ha hecho.
	ErrNoHayCambioAnterior = errors.New("no hay ningún cambio anterior que deshacer")
	// ErrVersionNoPublicada = el agente todavía no tiene versión publicada.
	ErrVersionNoPublicada = errors.New("el agente todavía no tiene una versión publicada")
	// ErrAgentePrincipal = el agente de por defecto responde a los chats: no
	// se puede archivar ni borrar, porque Rous se quedaría sin quien conteste.
	ErrAgentePrincipal = errors.New("este es el agente de por defecto: pásalo en pausa si no lo quieres usar")
)

// ServicioAgentes es el servicio de los agentes y sus versiones.
type ServicioAgentes struct {
	Repo    *repositorios.RepoAgentes
	OwnerID string
	// Armar construye el agente del entorno: el que hace las llamadas al
	// modelo. El panel de prueba lo usa con la configuración del agente que
	// se está probando.
	Armar func() *Agente
	// Hitos escribe la sugerencia en el hilo del chat, para que su gasto
	// cuente. nil = sin sugerencias.
	Hitos *repositorios.RepoAgente
	// Automatizaciones son las reglas del dueño: etiquetar, pausar, abrir un
	// caso o contestar. nil = ninguna.
	Automatizaciones *ServicioAutomatizaciones
	// Horarios es el horario de atención. nil = siempre abierto.
	Horarios HorarioDeAtencionRepo
	// Conocimiento es de dónde saca las citas el agente. nil = sin
	// conocimiento: el agente contesta con lo que sabe y con sus herramientas.
	Conocimiento AlmacenConocimiento
}

// herramientasQueNoSePrueban son las que tienen efecto en el mundo: mandar
// un WhatsApp, agendar un envío, reaccionar, mandar un correo. En el panel
// de prueba no se enseñan: ahí se prueba la respuesta, no se manda nada.
var herramientasQueNoSePrueban = []string{
	"send_message",
	"enviar_mensaje",
	"schedule_message",
	"schedule_create",
	"react_to_message",
	"enviar_correo",
	"share_file",
}

func NuevoServicioAgentes(repo *repositorios.RepoAgentes, ownerID string) *ServicioAgentes {
	if ownerID == "" {
		ownerID = "dueno"
	}
	return &ServicioAgentes{Repo: repo, OwnerID: ownerID}
}

// VersionNueva es la configuración que se guarda en una versión.
type VersionNueva struct {
	Prompt      string
	Proveedor   string
	Modelo      string
	Temperatura float64
	MaxPasos    int
	TopeTokens  int
	TopeCosto   float64
	// Herramientas y habilidades vacías significan «todas las que haya».
	// Con nombre, solo esas: el resto no se le enseña al modelo.
	Herramientas []string
	Habilidades  []string
	Disparadores map[string]any
	Handoff      map[string]any
	// Conocimiento son las fuentes que esta versión puede citar. Vacío =
	// ninguna: un agente sin conocimiento asignado no inventa citas.
	Conocimiento []int64
	// Publicar deja la versión nueva en uso enseguida. El dueño aprieta
	// «Guardar cambios» y lo guardado es lo que responden los chats: no hay
	// un paso de «publicar» que se pueda olvidar.
	Publicar bool
}

// PruebaAgente es el resultado del panel de prueba: una conversación
// simulada que no manda nada por WhatsApp.
type PruebaAgente struct {
	Respuesta     string
	Herramientas  []string
	TokensEntrada int64
	TokensSalida  int64
	CosteUSD      float64
	Vueltas       int
	// TurnoID es la prueba ya guardada. Sirve para abrir su traza y para
	// compararla con la de otra versión del mismo agente.
	TurnoID int64
}

// PerfilAgente es la configuración viva de un agente: lo que el motor necesita
// saber para atender una conversación.
type PerfilAgente struct {
	AgenteID int64
	Nombre   string
	Version  modelos.VersionAgente
	// Detenido está a true cuando el agente está pausado o archivado: el
	// motor no responde con ese agente.
	Detenido bool
}

// Listar devuelve los agentes con su estado y su consumo. Si la cuenta
// todavía no tiene ninguno, se siembra el principal: Rous siempre tiene que
// poder contestar.
func (s *ServicioAgentes) Listar(ctx context.Context) ([]modelos.Agente, error) {
	if s.Repo == nil {
		return nil, errors.New("no hay repositorio de agentes")
	}
	lista, err := s.Repo.Listar(ctx, s.OwnerID)
	if err != nil {
		return nil, err
	}
	if len(lista) > 0 {
		return lista, nil
	}
	if _, err := s.sembrarPrincipal(ctx); err != nil {
		return nil, err
	}
	return s.Repo.Listar(ctx, s.OwnerID)
}

// sembrarPrincipal crea el agente principal de la cuenta.
func (s *ServicioAgentes) sembrarPrincipal(ctx context.Context) (modelos.Agente, error) {
	agente, err := s.Repo.Crear(ctx, modelos.Agente{
		OwnerID:     s.OwnerID,
		Nombre:      "Rous",
		Descripcion: "El agente principal: responde en la bandeja.",
		Estado:      modelos.AgenteActivo,
		EsDefecto:   true,
	})
	if err != nil {
		return modelos.Agente{}, err
	}
	// La primera versión nace con el prompt en blanco: el agente del entorno
	// sigue mandando hasta que se publique uno propio.
	if _, err := s.Repo.CrearVersion(ctx, modelos.VersionAgente{
		AgenteID: agente.ID,
		Estado:   modelos.VersionBorrador,
	}); err != nil {
		return modelos.Agente{}, err
	}
	return agente, nil
}

// Crear da de alta un agente con su primera versión en borrador.
//
// El agente nuevo no es el de por defecto: ese se cambia con «Ponerlo por
// defecto» en la pantalla de El agente.
func (s *ServicioAgentes) Crear(ctx context.Context, nombre, descripcion, color string) (modelos.Agente, error) {
	if s.Repo == nil {
		return modelos.Agente{}, errors.New("no hay repositorio de agentes")
	}
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return modelos.Agente{}, ErrNombreAgenteVacio
	}
	agente, err := s.Repo.Crear(ctx, modelos.Agente{
		OwnerID:     s.OwnerID,
		Nombre:      nombre,
		Descripcion: strings.TrimSpace(descripcion),
		Color:       strings.TrimSpace(color),
		Estado:      modelos.AgenteActivo,
	})
	if err != nil {
		if esViolationDeNombre(err) {
			return modelos.Agente{}, ErrAgenteYaExiste
		}
		return modelos.Agente{}, err
	}
	if _, err := s.Repo.CrearVersion(ctx, modelos.VersionAgente{
		AgenteID: agente.ID,
		Estado:   modelos.VersionBorrador,
	}); err != nil {
		return modelos.Agente{}, err
	}
	return s.Repo.PorID(ctx, s.OwnerID, agente.ID)
}

// esViolationDeNombre detecta el error de Postgres cuando el nombre del
// agente ya existe: el índice es único por cuenta.
func esViolationDeNombre(err error) bool {
	return err != nil && strings.Contains(err.Error(), "agentes_nombre_unico")
}

// PorID devuelve un agente de la cuenta.
func (s *ServicioAgentes) PorID(ctx context.Context, id int64) (modelos.Agente, error) {
	if s.Repo == nil {
		return modelos.Agente{}, errors.New("no hay repositorio de agentes")
	}
	return s.Repo.PorID(ctx, s.OwnerID, id)
}

// Actualizar cambia los datos del agente (nombre, descripción, color, estado).
func (s *ServicioAgentes) Actualizar(ctx context.Context, id int64, cambio repositorios.CambioAgente) (modelos.Agente, error) {
	if s.Repo == nil {
		return modelos.Agente{}, errors.New("no hay repositorio de agentes")
	}
	actual, err := s.Repo.PorID(ctx, s.OwnerID, id)
	if err != nil {
		return modelos.Agente{}, err
	}
	if actual.Estado == modelos.AgenteArchivado {
		// Un agente archivado solo puede volver a la vida (activo o en
		// pausa). Mientras esté archivado no se edita nada más.
		if cambio.Estado == nil ||
			(*cambio.Estado != modelos.AgenteActivo && *cambio.Estado != modelos.AgentePausado) {
			return modelos.Agente{}, ErrAgenteArchivado
		}
	}
	if cambio.Nombre != nil {
		*cambio.Nombre = strings.TrimSpace(*cambio.Nombre)
		if *cambio.Nombre == "" {
			return modelos.Agente{}, ErrNombreAgenteVacio
		}
	}
	if cambio.Estado != nil {
		estado := strings.TrimSpace(*cambio.Estado)
		if estado != modelos.AgenteActivo && estado != modelos.AgentePausado {
			return modelos.Agente{}, fmt.Errorf("estado de agente desconocido: %q", estado)
		}
		*cambio.Estado = estado
	}
	agente, err := s.Repo.Actualizar(ctx, s.OwnerID, id, cambio)
	if err != nil && esViolationDeNombre(err) {
		return modelos.Agente{}, ErrAgenteYaExiste
	}
	return agente, err
}

// Archivar retira al agente de la operación sin borrar su historial.
//
// El agente de por defecto no se archiva: es el que contesta los chats.
// Para dejar de usarlo está «Pausar».
func (s *ServicioAgentes) Archivar(ctx context.Context, id int64) error {
	if s.Repo == nil {
		return errors.New("no hay repositorio de agentes")
	}
	agente, err := s.Repo.PorID(ctx, s.OwnerID, id)
	if err != nil {
		return err
	}
	if agente.EsDefecto {
		return ErrAgentePrincipal
	}
	return s.Repo.Archivar(ctx, s.OwnerID, id)
}

// Eliminar borra al agente de verdad. Se van sus versiones, sus reglas y la
// memoria que escribió. Las conversaciones y los turnos que atendió se
// quedan, sin agente, para que el historial no desaparezca.
//
// La cuenta nunca se queda sin quien conteste: si se borra el agente que
// estaba por defecto, otro pasa a serlo y, si no queda ninguno, se crea un
// Rous nuevo (vacío). Devuelve true cuando ese Rous nuevo es el que se creó.
func (s *ServicioAgentes) Eliminar(ctx context.Context, id int64) (bool, error) {
	if s.Repo == nil {
		return false, errors.New("no hay repositorio de agentes")
	}
	if _, err := s.Repo.PorID(ctx, s.OwnerID, id); err != nil {
		return false, err
	}
	if err := s.Repo.Eliminar(ctx, s.OwnerID, id); err != nil {
		return false, err
	}
	if _, err := s.Repo.PorDefecto(ctx, s.OwnerID); err == nil {
		return false, nil
	}
	return s.asegurarAgentePorDefecto(ctx)
}

// asegurarAgentePorDefecto deja la cuenta con un agente que conteste los
// chats: otro de los que quedan pasa a ser el de por defecto y, si no queda
// ninguno, se crea un Rous nuevo. Devuelve true si tuvo que crearlo.
func (s *ServicioAgentes) asegurarAgentePorDefecto(ctx context.Context) (bool, error) {
	lista, err := s.Repo.Listar(ctx, s.OwnerID)
	if err != nil {
		return false, err
	}
	for _, a := range lista {
		if a.Estado == modelos.AgenteArchivado {
			continue
		}
		defecto := true
		if _, err := s.Repo.Actualizar(ctx, s.OwnerID, a.ID, repositorios.CambioAgente{
			EsDefecto: &defecto,
		}); err == nil {
			return false, nil
		}
	}
	// No queda ninguno: se crea un Rous nuevo para que los chats sigan
	// contestando. Si el nombre ya está ocupado (un Rous archivado), se
	// deja la cuenta sin agente: el chat sigue contestando con el Rous de
	// siempre, pero sin las instrucciones del dueño.
	if _, err := s.sembrarPrincipal(ctx); err != nil {
		return false, nil
	}
	return true, nil
}

// Versiones devuelve el historial del agente: de la más nueva a la más vieja.
func (s *ServicioAgentes) Versiones(ctx context.Context, id int64) ([]modelos.VersionAgente, error) {
	if s.Repo == nil {
		return nil, errors.New("no hay repositorio de agentes")
	}
	if _, err := s.Repo.PorID(ctx, s.OwnerID, id); err != nil {
		return nil, err
	}
	return s.Repo.Versiones(ctx, id)
}

// GuardarVersion crea una versión nueva. Las versiones no se editan: cada
// guardado es una versión nueva y la anterior queda guardada por si hay que
// volver a ella. Si el dueño lo pide, la versión nueva pasa a estar en uso
// enseguida: lo guardado es lo que responden los chats.
func (s *ServicioAgentes) GuardarVersion(ctx context.Context, agenteID int64, entrada VersionNueva) (modelos.VersionAgente, error) {
	if s.Repo == nil {
		return modelos.VersionAgente{}, errors.New("no hay repositorio de agentes")
	}
	if _, err := s.Repo.PorID(ctx, s.OwnerID, agenteID); err != nil {
		return modelos.VersionAgente{}, err
	}
	fuentes := entrada.Conocimiento
	version := modelos.VersionAgente{
		AgenteID:     agenteID,
		Estado:       modelos.VersionBorrador,
		Prompt:       entrada.Prompt,
		Proveedor:    strings.TrimSpace(entrada.Proveedor),
		Modelo:       strings.TrimSpace(entrada.Modelo),
		Temperatura:  entrada.Temperatura,
		MaxPasos:     entrada.MaxPasos,
		TopeTokens:   entrada.TopeTokens,
		TopeCosto:    entrada.TopeCosto,
		Herramientas: entrada.Herramientas,
		Habilidades:  entrada.Habilidades,
		Disparadores: entrada.Disparadores,
		Handoff:      entrada.Handoff,
	}
	// El dueño no ve estos dos campos en la pantalla, así que si no vienen
	// puestos se rellenan aquí con los valores que ya funcionan.
	if version.Temperatura <= 0 {
		version.Temperatura = TemperaturaPorDefecto
	}
	if version.MaxPasos <= 0 {
		version.MaxPasos = MaxPasosPorDefecto
	}
	creada, err := s.Repo.CrearVersion(ctx, version)
	if err != nil {
		return modelos.VersionAgente{}, err
	}
	// Las fuentes se asignan a la versión recién creada: el conocimiento es
	// de la versión, igual que el prompt, así un turno se puede auditar
	// contra lo que el agente sabía ese día.
	if s.Conocimiento != nil {
		if err := s.Conocimiento.Asignar(ctx, creada.ID, fuentes); err != nil {
			return creada, err
		}
	}
	if !entrada.Publicar {
		return creada, nil
	}
	// Guardar y dejar en uso, todo junto: la versión anterior queda guardada
	// (por si hay que volver a ella), y los borradores sueltos se borran para
	// que no queden medias verdades por ahí.
	if err := s.Repo.BorrarBorradores(ctx, agenteID, creada.ID); err != nil {
		return creada, err
	}
	viva, err := s.Repo.Publicar(ctx, s.OwnerID, agenteID, creada.ID)
	if err != nil {
		return creada, err
	}
	return viva, nil
}

// Deshacer vuelve al cambio anterior. Es el «deshacer» de un editor de texto:
// el dueño guardó algo sin querer y quiere volver atrás sin buscar nada.
func (s *ServicioAgentes) Deshacer(ctx context.Context, agenteID int64) (modelos.VersionAgente, error) {
	if s.Repo == nil {
		return modelos.VersionAgente{}, errors.New("no hay repositorio de agentes")
	}
	anterior, err := s.Repo.VersionPublicadaAnterior(ctx, agenteID)
	if err != nil {
		if errors.Is(err, repositorios.ErrVersionNoExiste) {
			return modelos.VersionAgente{}, ErrNoHayCambioAnterior
		}
		return modelos.VersionAgente{}, err
	}
	return s.Repo.Publicar(ctx, s.OwnerID, agenteID, anterior.ID)
}

// Runs lista las últimas ejecuciones del agente con su traza.
func (s *ServicioAgentes) Runs(ctx context.Context, agenteID int64, limite int) ([]repositorios.TurnoAgente, error) {
	if s.Repo == nil {
		return nil, errors.New("no hay repositorio de agentes")
	}
	if _, err := s.Repo.PorID(ctx, s.OwnerID, agenteID); err != nil {
		return nil, err
	}
	return s.Repo.Runs(ctx, agenteID, limite)
}

// Consumo cuenta lo que el agente gastó. Sin fechas, el mes en curso.
func (s *ServicioAgentes) Consumo(ctx context.Context, agenteID int64, desde, hasta time.Time) (modelos.ConsumoAgente, error) {
	if s.Repo == nil {
		return modelos.ConsumoAgente{}, errors.New("no hay repositorio de agentes")
	}
	if _, err := s.Repo.PorID(ctx, s.OwnerID, agenteID); err != nil {
		return modelos.ConsumoAgente{}, err
	}
	if hasta.IsZero() {
		hasta = time.Now()
	}
	if desde.IsZero() {
		desde = time.Date(hasta.Year(), hasta.Month(), 1, 0, 0, 0, 0, hasta.Location())
	}
	return s.Repo.Consumo(ctx, agenteID, desde, hasta)
}

// Asignar deja que un agente atienda una conversación.
func (s *ServicioAgentes) Asignar(ctx context.Context, chatJID string, agenteID int64) error {
	if s.Repo == nil {
		return errors.New("no hay repositorio de agentes")
	}
	return s.Repo.Asignar(ctx, s.OwnerID, chatJID, agenteID)
}

// PerfilDeConversacion resuelve qué agente atiende una conversación y con
// qué versión. Si no hay ninguno con versión publicada, devuelve nil: el
// motor sigue con el agente del entorno, como hasta ahora.
func (s *ServicioAgentes) PerfilDeConversacion(ctx context.Context, chatJID string) (*PerfilAgente, error) {
	if s.Repo == nil {
		return nil, nil
	}
	agente, err := s.Repo.AgenteDeConversacion(ctx, s.OwnerID, chatJID)
	if err != nil {
		if errors.Is(err, repositorios.ErrAgenteNoExiste) {
			return nil, nil
		}
		return nil, err
	}
	perfil := &PerfilAgente{AgenteID: agente.ID, Nombre: agente.Nombre}
	if agente.Estado == modelos.AgenteArchivado || agente.Estado == modelos.AgentePausado {
		perfil.Detenido = true
		return perfil, nil
	}
	version, err := s.Repo.VersionPublicada(ctx, agente.ID)
	if err != nil {
		if errors.Is(err, repositorios.ErrVersionNoExiste) {
			return nil, nil
		}
		return nil, err
	}
	perfil.Version = version
	return perfil, nil
}

// Probar corre una conversación simulada con la configuración del agente:
// es el panel de prueba. No manda nada por WhatsApp ni agenda nada, y la
// traza se queda en memoria en vez de ensuciar la base.
//
// Se puede probar una versión que no está publicada (un borrador) o la que
// está viva (versionID en cero).
// Probar ensaya el agente sin mandar nada por WhatsApp. El prompt que se
// pasa es el que se está escribiendo ahora mismo: si viene vacío se prueba la
// versión que está en uso.
func (s *ServicioAgentes) Probar(ctx context.Context, agenteID, versionID int64, prompt, mensaje string) (PruebaAgente, error) {
	if s.Repo == nil {
		return PruebaAgente{}, errors.New("no hay repositorio de agentes")
	}
	if s.Armar == nil {
		return PruebaAgente{}, errors.New("no hay modelo configurado")
	}
	agente, err := s.Repo.PorID(ctx, s.OwnerID, agenteID)
	if err != nil {
		return PruebaAgente{}, err
	}
	var version modelos.VersionAgente
	if versionID > 0 {
		version, err = s.Repo.VersionPorID(ctx, agenteID, versionID)
		if err != nil {
			return PruebaAgente{}, err
		}
	} else {
		version, err = s.Repo.VersionPublicada(ctx, agenteID)
		if err != nil {
			if !errors.Is(err, repositorios.ErrVersionNoExiste) {
				return PruebaAgente{}, err
			}
			// Todavía no hay nada en uso (un agente recién creado): se
			// prueba con lo que haya escrito el dueño.
			version = modelos.VersionAgente{AgenteID: agenteID}
		}
	}
	// Lo que el dueño tiene escrito ahora manda sobre lo guardado: así se
	// puede probar antes de guardar.
	if strings.TrimSpace(prompt) != "" {
		version.Prompt = prompt
	}

	base := s.Armar()
	if base == nil {
		return PruebaAgente{}, errors.New("no hay modelo configurado")
	}
	perfil := &PerfilAgente{AgenteID: agente.ID, Nombre: agente.Nombre, Version: version}
	simulado := base.ConPerfil(perfil)
	simulado.HerramientasProhibidas = herramientasQueNoSePrueban

	var herramientas []string
	var eventos []modelos.EventoTurno
	simulado.ColectorEventos = func(e modelos.EventoTurno) {
		eventos = append(eventos, e)
		if e.Herramienta != "" {
			herramientas = append(herramientas, e.Herramienta)
		}
	}

	empezado := time.Now()
	res, err := simulado.Ejecutar(ctx, EntradaAgente{
		Instruccion: mensaje,
		OwnerID:     s.OwnerID,
		Canal:       modelos.CanalWeb,
	}, canal.NuevoTransporteSimulado())
	if err != nil {
		return PruebaAgente{}, err
	}

	prueba := PruebaAgente{
		Respuesta:     res.Respuesta,
		Herramientas:  herramientas,
		TokensEntrada: res.TokensEntrada,
		TokensSalida:  res.TokensSalida,
		CosteUSD:      res.CosteUSD,
		Vueltas:       res.Vueltas,
	}

	// La prueba se guarda como un turno más para poder comparar dos versiones
	// y justificar por qué se publicó una. El origen «prueba» es lo que impide
	// que cuente como gasto: no la pidió ningún cliente.
	hilo, err := s.Repo.HiloDePrueba(ctx, s.OwnerID, agente.ID)
	if err != nil {
		slog.Warn("no pude guardar la prueba del agente", "agente", agente.ID, "error", err)
		return prueba, nil
	}
	id, err := s.Repo.GuardarTurnoDePrueba(ctx, s.OwnerID, hilo.ID, modelos.TurnoDePrueba{
		AgenteID:      agente.ID,
		VersionID:     version.ID,
		VersionNumero: version.Numero,
		Instruccion:   mensaje,
		Respuesta:     prueba.Respuesta,
		TokensEntrada: prueba.TokensEntrada,
		TokensSalida:  prueba.TokensSalida,
		CosteUSD:      prueba.CosteUSD,
		LatenciaMs:    int(time.Since(empezado).Milliseconds()),
		Herramientas:  herramientas,
		Eventos:       eventos,
	})
	if err != nil {
		// La respuesta ya existe: perderla porque no se pudo archivar sería
		// quitarle al dueño lo que acaba de pedir.
		slog.Warn("no pude archivar la prueba del agente", "agente", agente.ID, "error", err)
		return prueba, nil
	}
	prueba.TurnoID = id
	return prueba, nil
}

// AnotarAgenteEnTurno deja en el turno qué agente y qué versión lo
// atendieron. Sin esto el consumo de los agentes no se puede atribuir.
func (s *ServicioAgentes) AnotarAgenteEnTurno(ctx context.Context, turnoID, agenteID, versionID int64, versionNumero int) error {
	if s.Repo == nil {
		return errors.New("no hay repositorio de agentes")
	}
	return s.Repo.AsignarTurno(ctx, turnoID, agenteID, versionID, versionNumero)
}

// AgenteDeConversacion dice qué agente atiende una conversación, para
// mostrarlo en la bandeja.
func (s *ServicioAgentes) AgenteDeConversacion(ctx context.Context, chatJID string) (modelos.Agente, error) {
	if s.Repo == nil {
		return modelos.Agente{}, repositorios.ErrAgenteNoExiste
	}
	return s.Repo.AgenteDeConversacion(ctx, s.OwnerID, chatJID)
}
