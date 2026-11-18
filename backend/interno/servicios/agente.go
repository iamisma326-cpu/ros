// agente: el bucle del turno.
//
// recibe una instruccion, le da contexto al modelo, ejecuta las herramientas
// que pida, y repite hasta que el modelo deja de pedir herramientas. el
// resultado se entrega por whatsapp desde la propia herramienta send_message,
// no desde aqui: asi el agente decide si responde o se calla.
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

// ContextoHerramientas es lo que una herramienta necesita saber del turno.
// AlmacenProgramaciones es lo que el agente necesita para programar.
type AlmacenProgramaciones interface {
	CrearProgramacion(ctx context.Context, p modelos.Programacion) (int64, error)
	ProgramacionesDeHilo(ctx context.Context, ownerID string, hiloID int64) ([]modelos.Programacion, error)
	ProgramacionPorID(ctx context.Context, id int64) (modelos.Programacion, error)
	ActualizarProgramacion(ctx context.Context, id, revisionAntigua int64, instruccion, cron, zona string, proxima time.Time) error
	PausarProgramacion(ctx context.Context, id int64, pausar bool) error
}

// AlmacenMemoria es lo que el agente necesita para recordar. lo cumple
// *repositorios.RepoAgente; la interfaz existe para poder probar sin base.
type AlmacenMemoria interface {
	GuardarMemoria(ctx context.Context, m modelos.Memoria) (int64, error)
	BuscarMemoria(ctx context.Context, ownerID, consulta, area string, limite int) ([]modelos.Memoria, error)
	ArchivarMemoria(ctx context.Context, ownerID, area, slug, motivo, por string) error
	ContarMemoria(ctx context.Context, ownerID string) (map[string]int, error)
}

// AlmacenTareas es lo que el agente necesita para apuntar trabajo pendiente.
//
// lo cumple *repositorios.RepoAgente. la interfaz existe para poder probar el
// turno sin base, igual que AlmacenMemoria.
type AlmacenTareas interface {
	CrearTarea(ctx context.Context, t modelos.Tarea) (modelos.Tarea, error)
	ListarTareas(ctx context.Context, ownerID, estado string, soloAbiertas bool, limite int) ([]modelos.Tarea, error)
	CambiarEstadoTarea(ctx context.Context, ownerID string, id int64, estado string) (modelos.Tarea, error)
	TareaPorID(ctx context.Context, ownerID string, id int64) (modelos.Tarea, error)
}

// AlmacenObservaciones es donde una programacion guarda el valor que vio.
type AlmacenObservaciones interface {
	GuardarObservacion(ctx context.Context, o modelos.ObservacionProgramacion) (int64, error)
	UltimaObservacion(ctx context.Context, programacionID int64, clave string) (modelos.ObservacionProgramacion, bool, error)
	ObservacionesDeProgramacion(ctx context.Context, programacionID int64) ([]modelos.ObservacionProgramacion, error)
}

type ContextoHerramientas struct {
	ChatJID string
	MsgID   string
	// Canal es por donde sale la respuesta: web (la interfaz la lee de la
	// base) o whatsapp (ademas se envia). vacio = web
	Canal     string
	WA        canal.Transporte
	Respuesta *string
	Estado    *string
	// OwnerID es de quien es la memoria
	OwnerID string
	// Memoria es el almacen de notas del agente. nil = sin memoria
	Memoria AlmacenMemoria
	// Programaciones es el almacen de programaciones. nil = sin ellas
	Programaciones AlmacenProgramaciones
	// Tareas es el trabajo pendiente del dueño. nil = el agente no apunta nada
	Tareas AlmacenTareas
	// Observaciones guarda lo que vio una programacion. nil = sin vigilancia
	Observaciones AlmacenObservaciones
	// DirectorioFuente es la raiz del codigo que el agente puede leer
	DirectorioFuente string
	// Apps son las integraciones conectadas (fase 7). nil = ninguna
	Apps AlmacenAppsAgente
	// AppsConectadas es lo que el agente ya pregunto al empezar el turno. va
	// resuelto porque el registro de herramientas se arma sin contexto: es lo
	// que permite exponer una herramienta por accion de cada app.
	AppsConectadas []modelos.AppDelTurno
	// Busqueda busca en la conversacion pasada. nil = sin historial
	Busqueda AlmacenBusqueda
	// Conversaciones es el indice de conversaciones del dueno; lo usa la
	// herramienta `conversation_list`. nil = no puede contarlas
	Conversaciones AlmacenConversaciones
	// HiloID es el hilo del turno
	HiloID int64
	// Pregunta la rellena ask_user. si queda puesta, el bucle no cierra el
	// turno: lo deja esperando la respuesta del cliente
	Pregunta *modelos.Pregunta
	// CorrerSubagente reparte un encargo independiente. lo pone el agente; nil
	// = este turno no puede repartir trabajo
	CorrerSubagente func(ctx context.Context, encargo string) (string, error)
	// EsSubagente marca el turno de un encargo: no entrega mensajes al dueño,
	// no le pregunta y no reparte más encargos
	EsSubagente bool
}

// ejecutorDeTurno arma las herramientas de este turno concreto.
func (a *Agente) ejecutorDeTurno(wa canal.Transporte, in EntradaAgente, respuesta, estado *string, pregunta *modelos.Pregunta, apps []modelos.AppDelTurno) (EjecutorHerramientas, error) {
	hctx := ContextoHerramientas{
		ChatJID:          in.ChatJID,
		MsgID:            in.MsgID,
		WA:               wa,
		Respuesta:        respuesta,
		Estado:           estado,
		Pregunta:         pregunta,
		OwnerID:          in.OwnerID,
		Memoria:          a.Memoria,
		Programaciones:   a.Programaciones,
		Tareas:           a.Tareas,
		Observaciones:    a.Observaciones,
		DirectorioFuente: a.DirectorioFuente,
		Apps:             a.Apps,
		AppsConectadas:   apps,
		Busqueda:         a.Busqueda,
		Conversaciones:   a.Conversaciones,
		HiloID:           in.HiloID,
		EsSubagente:      in.EsSubagente,
	}
	// el subagente se engancha aquí y no en el constructor: necesita el
	// registro de herramientas de ESTE turno, y ese se arma por turno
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

// EjecutorHerramientas es lo que el agente necesita para usar herramientas.
type EjecutorHerramientas interface {
	Definiciones() []DefinicionHerramienta
	Ejecutar(ctx context.Context, nombre string, args json.RawMessage) (string, error)
}

// RepoAgente es lo que el bucle necesita de la base.
type RepoAgente interface {
	MemoriaParaPrompt(ctx context.Context, ownerID string, limite int) ([]string, error)
	AnotarEvento(ctx context.Context, e modelos.EventoTurno) error
	MensajesDeChat(ctx context.Context, chatJID string, limite int) ([]modelos.Mensaje, error)
	// MensajesDelHilo es la conversacion que ve el agente. tiene que estar
	// aqui y no solo en MensajesDeChat: el chat web guarda en el hilo y no en
	// messages, asi que leer solo messages dejaba al agente sin memoria.
	MensajesDelHilo(ctx context.Context, hiloID int64, limite int) ([]repositorios.MensajeDeHilo, error)
}

// AlmacenBusqueda es lo que history_search necesita. lo cumple RepoAgente.
type AlmacenBusqueda interface {
	BuscarMensajes(ctx context.Context, ownerID, consulta string, limite int) ([]repositorios.ResultadoBusqueda, error)
}

// AlmacenConversaciones es lo que el agente sabe de las conversaciones del
// dueño: el índice para contestar «¿cuántos chats tengo?» y el resumen que
// entra en el prompt de cada turno. lo cumple RepoAgente.
type AlmacenConversaciones interface {
	HilosWeb(ctx context.Context, ownerID string, limite int) ([]repositorios.HiloWeb, error)
	ResumenConversaciones(ctx context.Context, ownerID string, hiloID int64) (int, string, error)
}

// Agente corre un turno completo.
type Agente struct {
	LLM          ClienteLLM
	Repo         RepoAgente
	Herramientas EjecutorHerramientas
	// DirectorioHabilidades es donde vive el catalogo de SKILL.md
	DirectorioHabilidades string
	// Registrar arma el registro de herramientas de un turno. si es nil se
	// usan las que traiga Herramientas tal cual.
	Registrar func(hctx ContextoHerramientas) EjecutorHerramientas
	// NombreDueno y Zona entran en el prompt
	// Memoria es el almacen de notas. nil = el agente no recuerda nada
	Memoria AlmacenMemoria
	// Programaciones es el almacen de programaciones. nil = no puede programar
	Programaciones AlmacenProgramaciones
	// Tareas es donde apunta trabajo en curso. nil = no puede apuntar
	Tareas AlmacenTareas
	// Observaciones es donde una vigilancia guarda lo que vio
	Observaciones AlmacenObservaciones
	// DirectorioFuente es la raiz del codigo que read_source puede leer
	DirectorioFuente string
	// Apps son las integraciones conectadas que el agente puede usar
	Apps AlmacenAppsAgente
	// Busqueda es el historial de conversaciones que history_search puede
	// buscar. nil = sin historial
	Busqueda AlmacenBusqueda
	// Conversaciones es el indice de conversaciones del dueno. nil = el
	// agente no sabe cuantas tiene ni como se llaman
	Conversaciones AlmacenConversaciones
	NombreDueno    string
	Zona           string
	// LimiteVueltas corta un bucle que no termina. sin esto, un modelo que
	// insiste en una herramienta rota consume tokens hasta el infinito.
	LimiteVueltas int
	// GastoMaximoUSD por turno es un segundo cinturon ademas del tope diario
	GastoMaximoUSD float64
}

// EntradaAgente es lo que dispara un turno.
type EntradaAgente struct {
	TurnoID     int64
	ChatJID     string
	MsgID       string
	Instruccion string
	// OwnerID es de quien es la memoria y el tope de gasto
	OwnerID string
	// HiloID es el hilo del turno; sin el no se puede programar
	HiloID int64
	// Canal es por donde se entrega la respuesta: web o whatsapp
	Canal string
	// EsSubagente marca un encargo: su respuesta no se entrega al dueño, se
	// la queda quien lo encargó, y no puede preguntar ni repartir más
	EsSubagente bool
}

// ResultadoAgente es lo que salio del turno.
type ResultadoAgente struct {
	Respuesta     string
	Estado        string
	TokensEntrada int64
	TokensSalida  int64
	CosteUSD      float64
	// Pregunta es la que se hizo con ask_user. si no es nil el turno queda
	// esperando y no se cierra
	Pregunta *modelos.Pregunta
	Vueltas  int
	// SeQuedoCallado marca que ya se le pidio una vuelta mas al modelo por
	// devolver una respuesta vacia. la segunda vez no se insiste: se falla
	SeQuedoCallado bool
}

// Ejecutar corre el turno hasta que el modelo termina.
//
// no devuelve error por un fallo del modelo: devuelve un Resultado con el
// motivo. el turno se cierra igual y el siguiente no se queda colgado esperando.
func (a *Agente) Ejecutar(ctx context.Context, in EntradaAgente, wa canal.Transporte) (ResultadoAgente, error) {
	res := ResultadoAgente{Respuesta: "", Estado: ""}

	if a.LLM == nil {
		return res, errors.New("no hay modelo configurado")
	}

	limite := a.LimiteVueltas
	if limite <= 0 {
		limite = 8
	}

	// el ejecutor de este turno: sabe a que chat escribe y donde deja la
	// respuesta. el agente nunca elige destinatario
	var respuesta, estado string
	// si el modelo pregunta, aqui queda la pregunta y el turno no cierra
	var pregunta modelos.Pregunta
	// las apps conectadas se leen UNA vez, antes de armar las herramientas:
	// el registro necesita sus acciones para exponer una herramienta por
	// accion, y el prompt necesita los nombres para no gastar una vuelta
	// preguntando que hay conectado
	apps := a.appsDelTurno(ctx, in.OwnerID)
	ejecutor, err := a.ejecutorDeTurno(wa, in, &respuesta, &estado, &pregunta, apps)
	if err != nil {
		return res, err
	}

	// el prompt se arma por turno porque la memoria y la hora cambian
	ctxPrompt := ContextoPrompt{
		NombreDueno: a.NombreDueno,
		Ahora:       time.Now(),
		Zona:        a.Zona,
		Habilidades: a.catalogo(ejecutor),
		Apps:        appsParaElPrompt(apps),
		Canal:       in.Canal,
	}
	// cuantas conversaciones hay y en cual esta: sin esto el agente contesta
	// «no tengo acceso a la bandeja» a una pregunta que si puede responder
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
	// la memoria entra en el prompt para que el agente no pregunte lo que ya
	// sabe. si falla, el turno sigue: perder el contexto es malo, no arrancar
	// es peor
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

	// el historial reciente da contexto sin gastar demasiado
	mensajes = append(mensajes, a.historial(ctx, in)...)
	mensajes = append(mensajes, MensajeLLM{Rol: "user", Contenido: in.Instruccion})

	for vuelta := 1; vuelta <= limite; vuelta++ {
		res.Vueltas = vuelta

		if err := ctx.Err(); err != nil {
			return res, err
		}

		// se corta antes de gastar mas: el tope por turno es un cinturon
		// aparte del diario
		if a.GastoMaximoUSD > 0 && res.CosteUSD >= a.GastoMaximoUSD && res.CosteUSD > 0 {
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo: modelos.EventoError,
				Contenido: fmt.Sprintf("turno cortado: gastó %.4f USD, tope %.4f",
					res.CosteUSD, a.GastoMaximoUSD),
			})
			return res, nil
		}

		resp, err := a.LLM.Completar(ctx, mensajes, ejecutor.Definiciones())
		if err != nil {
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo: modelos.EventoError, Contenido: err.Error(),
			})
			return res, err
		}

		res.TokensEntrada += resp.TokensEntrada
		res.TokensSalida += resp.TokensSalida
		// el gasto del turno, sin el cual el tope diario no puede saltar
		if co, ok := a.LLM.(Costeador); ok {
			res.CosteUSD += co.Coste(resp)
		}

		// sin herramientas pedidas, el modelo termino de pensar
		if len(resp.Llamadas) == 0 {
			if texto := strings.TrimSpace(resp.Texto); texto != "" {
				a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
					Tipo: modelos.EventoMensaje, Contenido: texto,
				})
				if respuesta == "" {
					// el modelo contesto sin llamar a send_message: se entrega
					// igual, porque perder la respuesta es peor que entregarla
					respuesta = texto
				}
				break
			}
			// silencio: ni texto ni herramienta. no es una respuesta.
			//
			// en produccion (turnos 125 y 126) el modelo devolvio una vuelta
			// vacia y el turno cerro en blanco: el dueño se quedo mirando una
			// pantalla quieta, sin mensaje y sin poder saber que paso. se le
			// pide una vez mas; si vuelve a callarse, el turno falla con un
			// motivo visible en vez de terminar vacio.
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

		// ya se gasto lo maximo: no se le da otra vuelta al modelo
		if a.GastoMaximoUSD > 0 && res.CosteUSD >= a.GastoMaximoUSD {
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo: modelos.EventoError,
				Contenido: fmt.Sprintf("turno cortado: gastó %.4f USD, tope %.4f",
					res.CosteUSD, a.GastoMaximoUSD),
			})
			return res, nil
		}

		// anotar lo que el modelo quiso hacer, con sus argumentos
		mensajes = append(mensajes, MensajeLLM{
			Rol:       "assistant",
			Contenido: resp.Texto,
			Llamadas:  resp.Llamadas,
		})

		salidas, errores := a.ejecutarLlamadas(ctx, ejecutor, resp.Llamadas, in.TurnoID)
		for i, llamada := range resp.Llamadas {
			mensajes = append(mensajes, MensajeLLM{
				Rol:       "tool",
				Contenido: salidas[i],
				LlamadaID: llamada.ID,
			})
			if errores[i] != nil {
				// el error se le cuenta al modelo, no rompe el turno: puede
				// intentar otra cosa
				slog.Warn("una herramienta fallo", "herramienta", llamada.Nombre, "error", errores[i])
			}
		}

		// pregunto algo: el turno queda esperando la respuesta del cliente.
		// se mira aqui, despues de ejecutar: es ask_user quien rellena la
		// pregunta, no el modelo al responder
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

	// si el modelo pidio la ultima vuelta con una herramienta, el bucle acaba
	// por limite, no por decision del modelo.
	//
	// antes esto cerraba el turno en blanco: en produccion (turno 103) el
	// agente creo la hoja, se equivoco de pestaña, la corrigio... y se quedo
	// sin vueltas justo antes de entregar. el dueño no vio nada y el trabajo
	// estaba hecho. ahora se le da una vuelta mas SIN herramientas: solo puede
	// contestar, asi que el turno siempre termina en una respuesta.
	if respuesta == "" {
		if texto := a.contestarSinHerramientas(ctx, mensajes, in.TurnoID, &res); texto != "" {
			respuesta = texto
			res.Respuesta = texto
		}
	}

	// un turno `done` sin una palabra es peor que un turno fallado: el dueño
	// no ve nada y no puede distinguir "no hizo nada" de "esta roto"
	if respuesta == "" {
		return res, fmt.Errorf("el agente cerro el turno sin decir nada (turno %d)", in.TurnoID)
	}
	return res, nil
}

// contestarSinHerramientas pide el cierre del turno sin darle herramientas.
//
// devuelve vacio si tampoco asi contesta: es mejor un error que una respuesta
// inventada.
func (a *Agente) contestarSinHerramientas(ctx context.Context, mensajes []MensajeLLM, turnoID int64, res *ResultadoAgente) string {
	// el texto viejo pedia "lo que hiciste y lo que quedo pendiente", y eso es
	// exactamente lo que devolvia: una lista de tareas por hacer en vez del
	// trabajo (turno 126: "Pendiente: separar los estudiantes por carrera").
	// ahora se le pide el resultado, no el parte de guerra.
	cierre := append(append([]MensajeLLM(nil), mensajes...), MensajeLLM{
		Rol: "user",
		Contenido: "Se acabó el presupuesto de herramientas de este turno. Contestá ahora, en texto, " +
			"con el resultado que ya tienes: los datos, nombres y cifras tal como salieron de las " +
			"herramientas. No escribas una lista de lo que falta hacer ni pidas herramientas nuevas. " +
			"Si algo quedó incompleto, entrega lo que sí tienes y dilo en una sola frase al final.",
	})
	resp, err := a.LLM.Completar(ctx, cierre, nil)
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

// appsDelTurno lee las apps conectadas una vez por turno.
//
// best-effort: si la consulta falla, el turno sigue sin apps en el prompt. un
// turno sin integraciones es peor que uno sin esa lista, no peor que ninguno.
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

// appsParaElPrompt resume las apps para el bloque de contexto.
//
// solo nombres de accion: el esquema completo ya viaja en la definicion de
// cada herramienta, y repetirlo en el prompt cuesta tokens dos veces.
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

// ejecutarHerramienta llama al registro y anota el resultado.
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

// anotar guarda la traza sin romper el turno si falla.
func (a *Agente) anotar(ctx context.Context, turnoID int64, e modelos.EventoTurno) {
	// solo se salta si no hay donde escribir. el id 0 es un turno que aun no
	// se guardo: la traza se anota igual, porque perder el rastro justo cuando
	// algo va mal es lo peor que puede pasar al depurar
	if a.Repo == nil {
		return
	}
	e.TurnoID = turnoID
	// el contexto del turno puede estar cancelado; la traza debe quedar igual
	if err := a.Repo.AnotarEvento(context.WithoutCancel(ctx), e); err != nil {
		slog.Warn("no pude anotar el evento del turno", "error", err)
	}
}

// historial trae los ultimos mensajes del chat como contexto.
// historial devuelve la conversacion previa del hilo, sin el mensaje que
// dispara este turno.
//
// sale de mensajes_hilo, que es donde se guarda todo lo que se dice en el chat
// (web y whatsapp). antes leia la tabla `messages`, que solo tiene lo que entra
// por whatsapp: en la web el agente arrancaba sin memoria en cada mensaje, asi
// que repetia preguntas y no seguia el hilo de lo que se estaba hablando.
func (a *Agente) historial(ctx context.Context, in EntradaAgente) []MensajeLLM {
	if a.Repo == nil {
		return nil
	}

	// se pide uno de mas: el ultimo suele ser el mensaje que dispara el turno
	if in.HiloID > 0 {
		if msgs, err := a.Repo.MensajesDelHilo(ctx, in.HiloID, 21); err == nil && len(msgs) > 0 {
			return MensajesParaElModelo(msgs, in.Instruccion)
		}
	}

	// respaldo para chats sin hilo (o hilos viejos sin mensajes): la historia
	// cruda del canal, que es mejor que ninguna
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

// MensajesParaElModelo traduce los globos del hilo a turnos del modelo.
//
// el mensaje que dispara el turno ya esta guardado en el hilo (se guarda al
// recibirlo, para que la interfaz lo pinte), asi que se quita de la historia:
// si no, viajaria dos veces, una como historial y otra como instruccion.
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

// sinElMensajeActual quita el ultimo globo del dueno si es exactamente el
// mensaje que se esta respondiendo ahora.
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

// catalogo lista las habilidades disponibles para el prompt.
//
// lo pregunta al ejecutor del turno y no a un registro fijo: en produccion el
// registro se arma por turno, asi que a.Herramientas es nil y leer el
// catalogo desde ahi devolvia siempre nada. el prompt se quedaba sin
// mencionar ninguna habilidad, que es justo el bug que decia el traspaso.
//
// si el ejecutor no sabe dar el catalogo, se cae al directorio: mejor un
// catalogo leido del disco que ninguno.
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

// leerCatalogo es la version que no depende del ejecutor: lee el disco.
//
// vive en servicios y no en herramientas para no crear un ciclo de import:
// herramientas ya importa servicios.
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

// descripcionDeFrontmatter saca la linea `description:` del frontmatter.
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

// AlmacenAppsAgente es lo que el agente necesita de las apps conectadas.
//
// se declara aqui y no se reutiliza ServicioApps para que el paquete de
// herramientas no dependa de la implementacion de oauth: en un test se puede
// pasar un doble de cuatro lineas.
type AlmacenAppsAgente interface {
	ListarApps(ctx context.Context, ownerID string) ([]modelos.AppDelTurno, error)
	LlamarApp(ctx context.Context, ownerID, slug, herramienta string, argumentos map[string]any) (string, error)
}
