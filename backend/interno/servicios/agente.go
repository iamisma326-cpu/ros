package servicios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

type AlmacenProgramaciones interface {
	CrearProgramacion(ctx context.Context, p modelos.Programacion) (int64, error)
	ProgramacionesDeHilo(ctx context.Context, ownerID string, hiloID int64) ([]modelos.Programacion, error)
	ProgramacionPorID(ctx context.Context, id int64) (modelos.Programacion, error)
	ActualizarProgramacion(ctx context.Context, id, revisionAntigua int64, instruccion, cron, zona string, proxima time.Time) error
	PausarProgramacion(ctx context.Context, id int64, pausar bool) error
}

type AlmacenMemoria interface {
	GuardarMemoria(ctx context.Context, m modelos.Memoria) (int64, error)
	BuscarMemoria(ctx context.Context, ownerID, consulta, area string, limite int) ([]modelos.Memoria, error)
	ArchivarMemoria(ctx context.Context, ownerID, area, slug, motivo, por string) error
	ContarMemoria(ctx context.Context, ownerID string) (map[string]int, error)
}

// AlmacenTareas es lo que el agente usa de sus tareas. Es el servicio, no el
// repositorio: la regla de que una tarea recurrente se ria en vez de cerrarse
// tiene que valer tambien cuando la cierra el agente.
type AlmacenTareas interface {
	Crear(ctx context.Context, entrada NuevaTarea) (modelos.Tarea, error)
	Listar(ctx context.Context, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	DelNegocio(ctx context.Context, negocio string, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	Terminar(ctx context.Context, id int64, autor string) (modelos.Tarea, error)
	Cancelar(ctx context.Context, id int64) (modelos.Tarea, error)
}

type AlmacenObservaciones interface {
	GuardarObservacion(ctx context.Context, o modelos.ObservacionProgramacion) (int64, error)
	UltimaObservacion(ctx context.Context, programacionID int64, clave string) (modelos.ObservacionProgramacion, bool, error)
	ObservacionesDeProgramacion(ctx context.Context, programacionID int64) ([]modelos.ObservacionProgramacion, error)
}

type ContextoHerramientas struct {
	ChatJID          string
	MsgID            string
	Canal            string
	Zona             string
	WA               canal.Transporte
	Respuesta        *string
	Estado           *string
	OwnerID          string
	Memoria          AlmacenMemoria
	Programaciones   AlmacenProgramaciones
	Tareas           AlmacenTareas
	Observaciones    AlmacenObservaciones
	DirectorioFuente string
	// HabilidadesPermitidas, si no está vacío, es lo único que el agente
	// puede leer. nil = todas.
	HabilidadesPermitidas map[string]bool
	Apps                  AlmacenAppsAgente
	AppsConectadas        []modelos.AppDelTurno
	Busqueda              AlmacenBusqueda
	Conversaciones        AlmacenConversaciones
	Ventas                *ServicioVentas
	Contactos             *ServicioContactos
	Reportes              *ServicioReportes
	Secuencias            *ServicioSecuencias
	Campanias             *ServicioCampanias

	// Mensajes y Difusor son lo que hace que una respuesta del agente exista
	// fuera del turno: la fila en la conversacion y el aviso a la interfaz.
	// nil = el agente contesta pero la conversacion no lo guarda.
	Mensajes RegistroDeMensajes
	Difusor  *Difusor

	HiloID          int64
	Pregunta        *modelos.Pregunta
	CorrerSubagente func(ctx context.Context, encargo string) (string, error)
	EsSubagente     bool
}

func (a *Agente) ejecutorDeTurno(wa canal.Transporte, in EntradaAgente, respuesta, estado *string, pregunta *modelos.Pregunta, apps []modelos.AppDelTurno) (EjecutorHerramientas, error) {
	transporte := wa
	if in.Canal == modelos.CanalTelegram && a.Telegram != nil {
		transporte = a.Telegram
	}
	hctx := ContextoHerramientas{
		ChatJID:               in.ChatJID,
		MsgID:                 in.MsgID,
		Canal:                 in.Canal,
		Zona:                  a.Zona,
		WA:                    transporte,
		Respuesta:             respuesta,
		Estado:                estado,
		Pregunta:              pregunta,
		HabilidadesPermitidas: a.habilidadesDelPerfil(),
		OwnerID:               in.OwnerID,
		Memoria:               a.Memoria,
		Programaciones:        a.Programaciones,
		Tareas:                a.Tareas,
		Observaciones:         a.Observaciones,
		DirectorioFuente:      a.DirectorioFuente,
		Apps:                  a.Apps,
		AppsConectadas:        apps,
		Busqueda:              a.Busqueda,
		Conversaciones:        a.Conversaciones,
		Ventas:                a.Ventas,
		Contactos:             a.Contactos,
		Reportes:              a.Reportes,
		Secuencias:            a.Secuencias,
		Campanias:             a.Campanias,
		Mensajes:              a.Mensajes,
		Difusor:               a.Difusor,
		HiloID:                in.HiloID,
		EsSubagente:           in.EsSubagente,
	}
	hctx.CorrerSubagente = func(c context.Context, encargo string) (string, error) {
		return a.correrSubagente(c, wa, in, apps, encargo)
	}
	if a.Registrar != nil {
		return a.Registrar(hctx), nil
	}
	if a.Herramientas == nil {
		return nil, errors.New("no hay herramientas configuradas")
	}
	return a.Herramientas, nil
}

type EjecutorHerramientas interface {
	Definiciones() []DefinicionHerramienta
	Ejecutar(ctx context.Context, nombre string, args json.RawMessage) (string, error)
}

// AlmacenConocimiento es lo que el agente necesita del conocimiento: los
// fragmentos que se parecen a lo que le preguntaron, ya restringidos a lo que
// su versión tiene asignado.
type AlmacenConocimiento interface {
	BuscarEnVersion(ctx context.Context, versionID int64, consulta string, limite int) ([]modelos.FragmentoDeConocimiento, error)
	// Asignar deja qué fuentes conoce una versión. Se llama al guardar la
	// versión, no al publicarla: el conocimiento es parte de la versión.
	Asignar(ctx context.Context, versionID int64, fuenteIDs []int64) error
}

type RepoAgente interface {
	MemoriaParaPrompt(ctx context.Context, ownerID string, limite int) ([]string, error)
	AnotarEvento(ctx context.Context, e modelos.EventoTurno) error
	MensajesDeChat(ctx context.Context, chatJID string, limite int) ([]modelos.Mensaje, error)
	MensajesDelHilo(ctx context.Context, hiloID int64, limite int) ([]repositorios.MensajeDeHilo, error)
}

type AlmacenBusqueda interface {
	BuscarMensajes(ctx context.Context, ownerID, consulta string, limite int) ([]repositorios.ResultadoBusqueda, error)
}

// AlmacenAdjuntos es lo que el agente necesita para mirar una imagen que el
// dueño pegó en el chat. lo cumple el repositorio de adjuntos.
type AlmacenAdjuntos interface {
	Datos(ctx context.Context, ownerID, uuid string) (repositorios.Adjunto, []byte, error)
}

type AlmacenConversaciones interface {
	HilosWeb(ctx context.Context, ownerID string, limite int) ([]repositorios.HiloWeb, error)
	ResumenConversaciones(ctx context.Context, ownerID string, hiloID int64) (int, string, error)
}

type Agente struct {
	LLM                   ClienteLLM
	Repo                  RepoAgente
	Herramientas          EjecutorHerramientas
	DirectorioHabilidades string
	// Conocimiento, si no es nil, es de donde el agente saca las citas.
	Conocimiento     AlmacenConocimiento
	Registrar        func(hctx ContextoHerramientas) EjecutorHerramientas
	Memoria          AlmacenMemoria
	Programaciones   AlmacenProgramaciones
	Tareas           AlmacenTareas
	Observaciones    AlmacenObservaciones
	DirectorioFuente string
	Apps             AlmacenAppsAgente
	Telegram         canal.Transporte
	Busqueda         AlmacenBusqueda
	Conversaciones   AlmacenConversaciones
	Ventas           *ServicioVentas
	Contactos        *ServicioContactos
	Reportes         *ServicioReportes
	Secuencias       *ServicioSecuencias
	Campanias        *ServicioCampanias
	Mensajes         RegistroDeMensajes
	Difusor          *Difusor
	// Adjuntos son los ficheros que mandó el dueño. nil = no puede abrir
	// imágenes: seguirá contestando que no las ve
	Adjuntos       AlmacenAdjuntos
	NombreDueno    string
	Zona           string
	LimiteVueltas  int
	GastoMaximoUSD float64
	// Perfil es la configuración viva del agente que atiende esta
	// conversación: su prompt, su modelo, sus herramientas y su tope de
	// gasto. Nil = el agente del entorno, como siempre.
	Perfil *PerfilAgente
	// HerramientasProhibidas se quedan fuera aunque el perfil las pida. Lo
	// usa el panel de prueba: ahí no se manda nada por WhatsApp.
	HerramientasProhibidas []string
	// ColectorEventos recibe los eventos del turno en vez de guardarlos.
	// El panel de prueba los usa para taught la traza sin ensuciar la base.
	ColectorEventos func(modelos.EventoTurno)
}

// ejecutorFiltrado deja pasar solo las herramientas que el agente tiene
// permitidas. Un agente de soporte no tiene por qué ver la herramienta de
// campañas: si el modelo la pide, se le dice que no.
type ejecutorFiltrado struct {
	base       EjecutorHerramientas
	permitidas map[string]bool
	prohibidas map[string]bool
}

func (e *ejecutorFiltrado) dejaPasar(nombre string) bool {
	if e.prohibidas[nombre] {
		return false
	}
	if e.permitidas == nil {
		return true
	}
	return e.permitidas[nombre]
}

func (e *ejecutorFiltrado) Definiciones() []DefinicionHerramienta {
	todas := e.base.Definiciones()
	salida := make([]DefinicionHerramienta, 0, len(todas))
	for _, d := range todas {
		if e.dejaPasar(d.Nombre) {
			salida = append(salida, d)
		}
	}
	return salida
}

func (e *ejecutorFiltrado) Ejecutar(ctx context.Context, nombre string, args json.RawMessage) (string, error) {
	if !e.dejaPasar(nombre) {
		return "", fmt.Errorf("la herramienta %q no está habilitada para este agente", nombre)
	}
	return e.base.Ejecutar(ctx, nombre, args)
}

// herramientasDelPerfil devuelve el ejecutor con las herramientas del agente.
// Lista vacía = todas las que haya. Las prohibidas se quitan siempre: ganan
// sobre cualquier permiso.
func (a *Agente) herramientasDelPerfil(ejecutor EjecutorHerramientas) EjecutorHerramientas {
	var permitidas map[string]bool
	if a.Perfil != nil && len(a.Perfil.Version.Herramientas) > 0 {
		permitidas = make(map[string]bool, len(a.Perfil.Version.Herramientas))
		for _, nombre := range a.Perfil.Version.Herramientas {
			permitidas[strings.TrimSpace(nombre)] = true
		}
	}
	var prohibidas map[string]bool
	if len(a.HerramientasProhibidas) > 0 {
		prohibidas = make(map[string]bool, len(a.HerramientasProhibidas))
		for _, nombre := range a.HerramientasProhibidas {
			prohibidas[strings.TrimSpace(nombre)] = true
		}
	}
	if permitidas == nil && prohibidas == nil {
		return ejecutor
	}
	return &ejecutorFiltrado{base: ejecutor, permitidas: permitidas, prohibidas: prohibidas}
}

// ConPerfil devuelve una copia del agente con la configuración de un agente
// concreto. Copia y no muta: el agente del entorno lo comparten todos los
// chats y cada uno puede estar hablando con un agente distinto.
func (a *Agente) ConPerfil(perfil *PerfilAgente) *Agente {
	copia := *a
	copia.Perfil = perfil
	return &copia
}

// modeloDelPerfil devuelve el cliente LLM con el modelo del agente, si el
// cliente sabe cambiar de modelo.
func (a *Agente) modeloDelPerfil() ClienteLLM {
	if a.Perfil == nil {
		return a.LLM
	}
	modelo := strings.TrimSpace(a.Perfil.Version.Modelo)
	if modelo == "" {
		return a.LLM
	}
	if conModelo, ok := a.LLM.(ClienteLLMConModelo); ok {
		return conModelo.ConModelo(modelo, a.Perfil.Version.Temperatura)
	}
	return a.LLM
}

type EntradaAgente struct {
	TurnoID     int64
	ChatJID     string
	MsgID       string
	Instruccion string
	OwnerID     string
	HiloID      int64
	Canal       string
	EsSubagente bool
}

type ResultadoAgente struct {
	Respuesta      string
	Estado         string
	TokensEntrada  int64
	TokensSalida   int64
	CosteUSD       float64
	Pregunta       *modelos.Pregunta
	Vueltas        int
	SeQuedoCallado bool
}

func (a *Agente) Ejecutar(ctx context.Context, in EntradaAgente, wa canal.Transporte) (ResultadoAgente, error) {
	res := ResultadoAgente{Respuesta: "", Estado: ""}

	if a.LLM == nil {
		return res, errors.New("no hay modelo configurado")
	}

	limite := a.LimiteVueltas
	if limite <= 0 {
		limite = MaxPasosPorDefecto
	}
	topeGasto := a.GastoMaximoUSD
	llm := a.LLM
	if a.Perfil != nil {
		if a.Perfil.Version.MaxPasos > 0 {
			limite = a.Perfil.Version.MaxPasos
		}
		if a.Perfil.Version.TopeCosto > 0 {
			topeGasto = a.Perfil.Version.TopeCosto
		}
		llm = a.modeloDelPerfil()
	}

	var respuesta, estado string
	var pregunta modelos.Pregunta
	apps := a.appsDelTurno(ctx, in.OwnerID)
	ejecutor, err := a.ejecutorDeTurno(wa, in, &respuesta, &estado, &pregunta, apps)
	if err != nil {
		return res, err
	}
	ejecutor = a.herramientasDelPerfil(ejecutor)

	ctxPrompt := ContextoPrompt{
		NombreDueno: a.NombreDueno,
		Ahora:       time.Now(),
		Zona:        a.Zona,
		Habilidades: a.catalogoDelPerfil(ejecutor),
		Apps:        appsParaElPrompt(apps),
		Canal:       in.Canal,
		EstadoApp:   a.estadoDeLaApp(ctx, in, wa, len(apps)),
	}
	if a.Perfil != nil {
		ctxPrompt.NombreAgente = a.Perfil.Nombre
		ctxPrompt.Instrucciones = strings.TrimSpace(a.Perfil.Version.Prompt)
	}
	if fragmentos := a.buscarConocimiento(ctx, in); len(fragmentos) > 0 {
		ctxPrompt.Conocimiento = fragmentos
	}
	if a.Conversaciones != nil && !in.EsSubagente {
		dueno := in.OwnerID
		if dueno == "" {
			dueno = "dueno"
		}
		if total, titulo, err := a.Conversaciones.ResumenConversaciones(ctx, dueno, in.HiloID); err == nil {
			ctxPrompt.Conversaciones = total
			ctxPrompt.Conversacion = titulo
		}
	}
	if a.Repo != nil {
		dueno := in.OwnerID
		if dueno == "" {
			dueno = "dueno"
		}
		if notas, err := a.Repo.MemoriaParaPrompt(ctx, dueno, 20); err == nil {
			ctxPrompt.Memoria = notas
		}
	}

	mensajes := []MensajeLLM{
		{Rol: "system", Contenido: ArmarSystemPrompt(ctxPrompt)},
	}

	mensajes = append(mensajes, a.historial(ctx, in)...)
	mensajes = append(mensajes, MensajeLLM{Rol: "user", Contenido: in.Instruccion})
	// las imágenes del mensaje que abrió el turno viajan con él. van aquí y no
	// en el historial: repetirlas en cada vuelta multiplicaría el coste
	if imagenes := a.imagenesDelTurno(ctx, in); len(imagenes) > 0 {
		mensajes[len(mensajes)-1].Imagenes = imagenes
	}

	// entrego recuerda si una llamada a send_message salio bien. Es lo que
	// distingue «el agente ya mando su respuesta» de «el modelo escribio un
	// texto que no llego a nadie».
	entrego := false

	for vuelta := 1; vuelta <= limite; vuelta++ {
		res.Vueltas = vuelta

		if err := ctx.Err(); err != nil {
			return res, err
		}

		if topeGasto > 0 && res.CosteUSD >= topeGasto && res.CosteUSD > 0 {
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo: modelos.EventoError,
				Contenido: fmt.Sprintf("turno cortado: gastó %.4f USD, tope %.4f",
					res.CosteUSD, topeGasto),
			})
			return res, nil
		}

		resp, err := llm.Completar(ctx, mensajes, ejecutor.Definiciones())
		if err != nil {
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo: modelos.EventoError, Contenido: err.Error(),
			})
			return res, err
		}

		res.TokensEntrada += resp.TokensEntrada
		res.TokensSalida += resp.TokensSalida
		if co, ok := a.LLM.(Costeador); ok {
			res.CosteUSD += co.Coste(resp)
		}

		if len(resp.Llamadas) == 0 {
			if texto := strings.TrimSpace(resp.Texto); texto != "" {
				a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
					Tipo: modelos.EventoMensaje, Contenido: texto,
				})
				// En WhatsApp y Telegram el texto suelto no lo lee nadie: la
				// unica via es send_message. El modelo a veces contesta
				// directo sin llamarla; entregarlo igual evita que el cliente
				// se quede sin respuesta aunque el turno diga «terminado».
				sinEnviar := respuesta == ""
				if sinEnviar {
					respuesta = texto
				}
				canalTurno := in.Canal
				if canalTurno == "" {
					canalTurno = repositorios.CanalDeJID(in.ChatJID)
				}
				if sinEnviar && !entrego && canalTurno != modelos.CanalWeb {
					args, _ := json.Marshal(map[string]string{"texto": texto})
					if _, errEntrega := ejecutor.Ejecutar(ctx, "send_message", args); errEntrega != nil {
						return res, fmt.Errorf("no pude entregar la respuesta: %w", errEntrega)
					}
				}
				break
			}
			if respuesta != "" {
				break
			}
			if res.SeQuedoCallado {
				return res, fmt.Errorf("el modelo no devolvio texto ni herramienta en la ultima vuelta")
			}
			res.SeQuedoCallado = true
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo:      modelos.EventoError,
				Contenido: "el modelo no dijo nada: se le pide una vuelta mas",
			})
			mensajes = append(mensajes, MensajeLLM{
				Rol: "user",
				Contenido: "No escribiste nada. Si ya tienes el resultado, entrégalo ahora con " +
					"`send_message`. Si te falta un dato, dilo y sigue trabajando en el mismo turno.",
			})
			continue
		}

		if topeGasto > 0 && res.CosteUSD >= topeGasto {
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo: modelos.EventoError,
				Contenido: fmt.Sprintf("turno cortado: gastó %.4f USD, tope %.4f",
					res.CosteUSD, topeGasto),
			})
			return res, nil
		}

		mensajes = append(mensajes, MensajeLLM{
			Rol:       "assistant",
			Contenido: resp.Texto,
			Llamadas:  resp.Llamadas,
		})

		salidas, errores := a.ejecutarLlamadas(ctx, ejecutor, resp.Llamadas, in.TurnoID)
		for i, llamada := range resp.Llamadas {
			if llamada.Nombre == "send_message" && errores[i] == nil {
				entrego = true
			}
			mensajes = append(mensajes, MensajeLLM{
				Rol:       "tool",
				Contenido: salidas[i],
				LlamadaID: llamada.ID,
			})
			if errores[i] != nil {
				slog.Warn("una herramienta fallo", "herramienta", llamada.Nombre, "error", errores[i])
			}
		}

		if pregunta.Texto != "" {
			res.Pregunta = &pregunta
			res.Respuesta = ""
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo:      modelos.EventoMensaje,
				Contenido: "pregunta al cliente: " + pregunta.Texto,
			})
			return res, nil
		}
	}

	res.Respuesta = respuesta
	res.Estado = estado

	if respuesta == "" {
		if texto := a.contestarSinHerramientas(ctx, mensajes, in.TurnoID, &res); texto != "" {
			respuesta = texto
			res.Respuesta = texto
		}
	}

	if respuesta == "" {
		return res, fmt.Errorf("el agente cerro el turno sin decir nada (turno %d)", in.TurnoID)
	}
	return res, nil
}

func (a *Agente) contestarSinHerramientas(ctx context.Context, mensajes []MensajeLLM, turnoID int64, res *ResultadoAgente) string {
	cierre := append(append([]MensajeLLM(nil), mensajes...), MensajeLLM{
		Rol: "user",
		Contenido: "Se acabó el presupuesto de herramientas de este turno. Contestá ahora, en texto, " +
			"con el resultado que ya tienes: los datos, nombres y cifras tal como salieron de las " +
			"herramientas. No escribas una lista de lo que falta hacer ni pidas herramientas nuevas. " +
			"Si algo quedó incompleto, entrega lo que sí tienes y dilo en una sola frase al final.",
	})
	resp, err := a.modeloDelPerfil().Completar(ctx, cierre, nil)
	if err != nil {
		a.anotar(ctx, turnoID, modelos.EventoTurno{
			Tipo: modelos.EventoError, Contenido: "no pude cerrar el turno: " + err.Error(),
		})
		return ""
	}
	res.TokensEntrada += resp.TokensEntrada
	res.TokensSalida += resp.TokensSalida
	if co, ok := a.LLM.(Costeador); ok {
		res.CosteUSD += co.Coste(resp)
	}
	texto := strings.TrimSpace(resp.Texto)
	if texto == "" {
		return ""
	}
	a.anotar(ctx, turnoID, modelos.EventoTurno{Tipo: modelos.EventoMensaje, Contenido: texto})
	return texto
}

func (a *Agente) appsDelTurno(ctx context.Context, ownerID string) []modelos.AppDelTurno {
	if a.Apps == nil {
		return nil
	}
	if ownerID == "" {
		ownerID = "dueno"
	}
	apps, err := a.Apps.ListarApps(ctx, ownerID)
	if err != nil {
		slog.Warn("no pude leer las aplicaciones conectadas", "error", err)
		return nil
	}
	return apps
}

func appsParaElPrompt(apps []modelos.AppDelTurno) []AppDelPrompt {
	salida := make([]AppDelPrompt, 0, len(apps))
	for _, a := range apps {
		suelta := CabenSueltas(a.Herramientas)
		acciones := make([]string, 0, len(a.Herramientas))
		for i, h := range a.Herramientas {
			if !suelta {
				break
			}
			if i >= maximoAccionesEnElPrompt {
				acciones = append(acciones, fmt.Sprintf("… y %d más", len(a.Herramientas)-maximoAccionesEnElPrompt))
				break
			}
			acciones = append(acciones, NombreDeAccion(a.Slug, h.Nombre))
		}
		salida = append(salida, AppDelPrompt{
			Slug:     a.Slug,
			Nombre:   a.Nombre,
			Cuenta:   a.Cuenta,
			Acciones: acciones,
			Total:    len(a.Herramientas),
			Suelta:   suelta,
		})
	}
	return salida
}

func (a *Agente) estadoDeLaApp(ctx context.Context, in EntradaAgente, wa canal.Transporte, appsConectadas int) *EstadoDeLaApp {
	if in.EsSubagente {
		return nil
	}

	estado := &EstadoDeLaApp{AppsConectadas: appsConectadas}

	web := CanalDeLaApp{Nombre: "Chat web", Estado: "disponible"}
	if in.Canal == modelos.CanalWeb {
		web.Detalle = "es donde el dueño te está leyendo ahora"
	} else {
		web.Detalle = "el dueño puede escribirte ahí desde la interfaz"
	}
	estado.Canales = append(estado.Canales, web)

	whatsapp := CanalDeLaApp{Nombre: "WhatsApp"}
	if wa == nil {
		whatsapp.Estado = "no disponible"
		whatsapp.Detalle = "no hay transporte de WhatsApp configurado"
	} else {
		e := wa.Estado()
		switch {
		case e.Conectado:
			whatsapp.Estado = "conectado"
			if e.Numero != "" {
				whatsapp.Detalle = "número " + e.Numero
			}
		case e.Vinculado:
			whatsapp.Estado = "vinculado, pero desconectado ahora mismo"
			whatsapp.Detalle = "no entran ni salen mensajes hasta que vuelva la conexión"
		default:
			whatsapp.Estado = "no conectado"
			whatsapp.Detalle = "se vincula desde Canales, con el QR o con la API oficial de Meta"
		}
		if e.UltimoError != "" {
			if whatsapp.Detalle != "" {
				whatsapp.Detalle += ". "
			}
			whatsapp.Detalle += "último error: " + e.UltimoError
		}
	}
	estado.Canales = append(estado.Canales, whatsapp)

	telegram := CanalDeLaApp{Nombre: "Telegram", Estado: "no conectado"}
	if est, ok := a.Telegram.(interface {
		EstadoTelegram() (configurado, conectado, emparejado bool, usuario, ultimoError string)
	}); ok {
		configurado, conectado, emparejado, usuario, ultimoError := est.EstadoTelegram()
		switch {
		case !configurado:
			telegram.Detalle = "se conecta en Canales (en la barra lateral), creando un bot con BotFather y pegando su token"
		case !emparejado:
			telegram.Estado = "bot configurado, falta vincular tu cuenta"
			telegram.Detalle = "se termina en Canales: abre el enlace del bot y pulsa Start, y confirma la cuenta"
		case conectado:
			telegram.Estado = "conectado"
			if usuario != "" {
				telegram.Detalle = "cuenta " + usuario
			}
		default:
			telegram.Estado = "configurado, pero desconectado ahora mismo"
			telegram.Detalle = "revisa la conexión en Canales (en la barra lateral)"
		}
		if ultimoError != "" {
			if telegram.Detalle != "" {
				telegram.Detalle += ". "
			}
			telegram.Detalle += "último error: " + ultimoError
		}
	} else {
		telegram.Detalle = "se conecta en Canales (en la barra lateral), creando un bot con BotFather y pegando su token"
	}
	estado.Canales = append(estado.Canales, telegram)

	if a.Tareas != nil {
		tareas, err := a.Tareas.Listar(ctx, true, 5)
		if err == nil {
			estado.TareasAbiertas = len(tareas)
			loc, err := time.LoadLocation(a.Zona)
			if err != nil {
				loc = time.UTC
			}
			for _, t := range tareas {
				titulo := strings.TrimSpace(t.Titulo)
				if titulo == "" {
					continue
				}
				if t.Vence != nil {
					titulo += " (vence " + t.Vence.In(loc).Format("2006-01-02") + ")"
				}
				estado.TareasProximas = append(estado.TareasProximas, titulo)
			}
		}
	}

	return estado
}

func (a *Agente) ejecutarHerramienta(ctx context.Context, ejecutor EjecutorHerramientas, llamada LlamadaHerramienta, turnoID int64) (string, error) {
	if ejecutor == nil {
		return "error: no hay herramientas disponibles", errors.New("sin herramientas")
	}

	resultado, err := ejecutor.Ejecutar(ctx, llamada.Nombre, json.RawMessage(llamada.Argumentos))
	if err != nil {
		mensaje := fmt.Sprintf("error: %v", err)
		a.anotar(ctx, turnoID, modelos.EventoTurno{
			Tipo:        modelos.EventoHerramienta,
			Herramienta: llamada.Nombre,
			Contenido:   mensaje,
		})
		return mensaje, err
	}

	a.anotar(ctx, turnoID, modelos.EventoTurno{
		Tipo:        modelos.EventoHerramienta,
		Herramienta: llamada.Nombre,
		Contenido:   resultado,
	})
	return resultado, nil
}

func (a *Agente) anotar(ctx context.Context, turnoID int64, e modelos.EventoTurno) {
	e.TurnoID = turnoID
	if a.ColectorEventos != nil {
		a.ColectorEventos(e)
		return
	}
	if a.Repo == nil {
		return
	}
	if err := a.Repo.AnotarEvento(context.WithoutCancel(ctx), e); err != nil {
		slog.Warn("no pude anotar el evento del turno", "error", err)
	}
}

func (a *Agente) historial(ctx context.Context, in EntradaAgente) []MensajeLLM {
	if a.Repo == nil {
		return nil
	}

	if in.HiloID > 0 {
		if msgs, err := a.Repo.MensajesDelHilo(ctx, in.HiloID, 21); err == nil && len(msgs) > 0 {
			return MensajesParaElModelo(msgs, in.Instruccion)
		}
	}

	if in.ChatJID == "" {
		return nil
	}
	msgs, err := a.Repo.MensajesDeChat(ctx, in.ChatJID, 20)
	if err != nil {
		return nil
	}

	salida := make([]MensajeLLM, 0, len(msgs))
	for _, m := range msgs {
		texto := m.Texto
		if texto == "" {
			texto = m.Caption
		}
		if texto == "" {
			texto = "(" + m.Tipo + ")"
		}
		rol := "user"
		if m.DesdeMi {
			rol = "assistant"
		}
		salida = append(salida, MensajeLLM{Rol: rol, Contenido: texto})
	}
	return sinElMensajeActual(salida, in.Instruccion)
}

// topeImagenesPorTurno y topePesoImagen acotan lo que se manda al modelo: una
// foto de móvil pesa 3 MB y los proveedores cortan en 20 MB por petición
const (
	topeImagenesPorTurno = 4
	topePesoImagen       = 4 << 20
)

// imagenesDelTurno son las imágenes del último mensaje del dueño en el hilo.
//
// es lo que hacía que Rous contestara «no puedo ver la imagen»: el archivo
// estaba guardado y enlazado al mensaje, pero nadie lo metía en la petición al
// modelo.
func (a *Agente) imagenesDelTurno(ctx context.Context, in EntradaAgente) []ImagenLLM {
	if a.Adjuntos == nil || a.Repo == nil || in.HiloID <= 0 || in.EsSubagente {
		return nil
	}
	// tres mensajes bastan para encontrar el del dueño: el turno se encola
	// justo después de guardarlo
	msgs, err := a.Repo.MensajesDelHilo(ctx, in.HiloID, 3)
	if err != nil {
		return nil
	}
	var ultimo *repositorios.MensajeDeHilo
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Papel == "user" {
			ultimo = &msgs[i]
			break
		}
	}
	if ultimo == nil || len(ultimo.Adjuntos) == 0 {
		return nil
	}

	dueno := in.OwnerID
	if dueno == "" {
		dueno = "dueno"
	}
	salida := make([]ImagenLLM, 0, len(ultimo.Adjuntos))
	for _, ref := range ultimo.Adjuntos {
		if len(salida) >= topeImagenesPorTurno {
			break
		}
		adjunto, datos, err := a.Adjuntos.Datos(ctx, dueno, ref.String())
		if err != nil || len(datos) == 0 {
			slog.Warn("no pude leer un adjunto del mensaje", "adjunto", ref, "error", err)
			continue
		}
		if !mimeDeImagenQueSePuedeMirar(adjunto.MIME) || len(datos) > topePesoImagen {
			continue
		}
		salida = append(salida, ImagenLLM{MIME: adjunto.MIME, Datos: datos})
	}
	return salida
}

// mimeDeImagenQueSePuedeMirar son los formatos que aceptan los proveedores.
// un svg o un heic se guardan igual, pero no se mandan como imagen
func mimeDeImagenQueSePuedeMirar(mime string) bool {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0])) {
	case "image/png", "image/jpeg", "image/jpg", "image/webp", "image/gif":
		return true
	}
	return false
}

func MensajesParaElModelo(msgs []repositorios.MensajeDeHilo, instruccion string) []MensajeLLM {
	salida := make([]MensajeLLM, 0, len(msgs))
	for _, m := range msgs {
		rol := "user"
		if m.Papel == "assistant" {
			rol = "assistant"
		}
		salida = append(salida, MensajeLLM{Rol: rol, Contenido: m.Texto})
	}
	return sinElMensajeActual(salida, instruccion)
}

func sinElMensajeActual(msgs []MensajeLLM, instruccion string) []MensajeLLM {
	if len(msgs) == 0 {
		return msgs
	}
	ultimo := msgs[len(msgs)-1]
	if ultimo.Rol == "user" && strings.TrimSpace(ultimo.Contenido) == strings.TrimSpace(instruccion) {
		return msgs[:len(msgs)-1]
	}
	return msgs
}

// buscarConocimiento trae los fragmentos que se parecen a la instrucción y
// deja en la traza cuáles fueron: sin eso no se puede contestar «¿por qué
// respondió esto?».
func (a *Agente) buscarConocimiento(ctx context.Context, in EntradaAgente) []modelos.FragmentoDeConocimiento {
	if a.Conocimiento == nil || a.Perfil == nil || a.Perfil.Version.ID == 0 {
		return nil
	}
	if strings.TrimSpace(in.Instruccion) == "" {
		return nil
	}
	fragmentos, err := a.Conocimiento.BuscarEnVersion(ctx, a.Perfil.Version.ID, in.Instruccion, 5)
	if err != nil {
		slog.Warn("no pude buscar en el conocimiento", "error", err)
		return nil
	}
	if len(fragmentos) == 0 {
		return nil
	}
	var resumen strings.Builder
	for i, f := range fragmentos {
		fmt.Fprintf(&resumen, "[K%d] %s §%d\n", i+1, f.Fuente, f.Ordinal+1)
	}
	a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
		Tipo:      "conocimiento",
		Contenido: strings.TrimSpace(resumen.String()),
	})
	return fragmentos
}

// catalogoDelPerfil es el catálogo que ve este agente: todo, o solo sus
// habilidades cuando la versión eligió algunas. Sin esto, restringir las
// habilidades por agente sería decorativo: el prompt se las seguía enseñando
// todas.
func (a *Agente) catalogoDelPerfil(ejecutor EjecutorHerramientas) []Habilidad {
	todas := a.catalogo(ejecutor)
	if a.Perfil == nil || len(a.Perfil.Version.Habilidades) == 0 {
		return todas
	}
	permitidas := a.habilidadesDelPerfil()
	if permitidas == nil {
		// una lista con solo espacios significa «todas», no «ninguna»
		return todas
	}
	salida := make([]Habilidad, 0, len(permitidas))
	for _, h := range todas {
		if permitidas[h.Nombre] {
			salida = append(salida, h)
		}
	}
	return salida
}

// habilidadesDelPerfil devuelve la lista blanca de habilidades del agente.
func (a *Agente) habilidadesDelPerfil() map[string]bool {
	if a.Perfil == nil || len(a.Perfil.Version.Habilidades) == 0 {
		return nil
	}
	permitidas := make(map[string]bool, len(a.Perfil.Version.Habilidades))
	for _, nombre := range a.Perfil.Version.Habilidades {
		if nombre = strings.TrimSpace(nombre); nombre != "" {
			permitidas[nombre] = true
		}
	}
	if len(permitidas) == 0 {
		return nil
	}
	return permitidas
}

func (a *Agente) catalogo(ejecutor EjecutorHerramientas) []Habilidad {
	type conCatalogo interface{ Catalogo() []Habilidad }
	if c, ok := ejecutor.(conCatalogo); ok {
		if hab := c.Catalogo(); len(hab) > 0 {
			return hab
		}
	}
	if a.DirectorioHabilidades == "" {
		return nil
	}
	return leerCatalogo(a.DirectorioHabilidades)
}

func leerCatalogo(dir string) []Habilidad {
	entradas, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var salida []Habilidad
	for _, e := range entradas {
		if !e.IsDir() {
			continue
		}
		ruta := filepath.Join(dir, e.Name(), "SKILL.md")
		datos, err := os.ReadFile(ruta)
		if err != nil {
			continue
		}
		salida = append(salida, Habilidad{
			Nombre:      e.Name(),
			Descripcion: descripcionDeFrontmatter(string(datos)),
		})
	}
	return salida
}

func descripcionDeFrontmatter(texto string) string {
	if !strings.HasPrefix(texto, "---\n") {
		return ""
	}
	resto := texto[len("---\n"):]
	fin := strings.Index(resto, "\n---")
	if fin < 0 {
		return ""
	}
	for _, cruda := range strings.Split(resto[:fin], "\n") {
		linia := strings.TrimSpace(cruda)
		if !strings.HasPrefix(linia, "description:") {
			continue
		}
		valor := strings.TrimSpace(strings.TrimPrefix(linia, "description:"))
		return strings.Trim(valor, `"'`)
	}
	return ""
}

type AlmacenAppsAgente interface {
	ListarApps(ctx context.Context, ownerID string) ([]modelos.AppDelTurno, error)
	LlamarApp(ctx context.Context, ownerID, slug, herramienta string, argumentos map[string]any) (string, error)
}
