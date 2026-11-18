// las herramientas prioritarias de la fase 6.3.
//
// son las cinco sin las que el agente no puede hacer nada util: hablar,
// preguntar, acusar recibo, mostrar progreso y leer una guia.
package herramientas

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
	"ros/backend/interno/servicios"
)

// Contexto es lo que las herramientas necesitan del mundo.
type Contexto struct {
	// el chat al que pertenece el turno. las herramientas no reciben un jid
	// del modelo: un agente que elige destinatario puede escribirle a quien no
	// debe
	ChatJID string
	// el mensaje que disparo el turno, para reaccionar a el
	MsgID string
	// Canal dice por donde se entrega la respuesta de este turno. web: la
	// interfaz la lee de la base. whatsapp: ademas sale por el transporte
	Canal string
	WA    canal.Transporte

	// Respuesta es donde send_message deja lo que hay que entregar. el bucle
	// lo lee al terminar
	Respuesta *string
	// Estado es el ultimo texto de progreso
	Estado *string
	// Pregunta deja la pregunta que el turno debe esperar. si queda puesta,
	// el turno no cierra: aguarda la respuesta del cliente
	Pregunta *modelos.Pregunta

	// DirectorioHabilidades es donde viven los SKILL.md
	DirectorioHabilidades string

	// OwnerID es de quien es la memoria; vacio = "dueno"
	OwnerID string
	// Memoria es el almacen de notas. nil = turno sin memoria
	Memoria Memoria

	// HiloID es el hilo del turno. 0 = turno sin hilo (no hay a quien
	// programar ni que listar)
	HiloID int64
	// Programaciones es el almacen de programaciones. nil = sin programaciones
	Programaciones Programaciones

	// Tareas es el trabajo pendiente del dueño. nil = el agente no apunta nada
	Tareas Tareas
	// Observaciones guarda lo que vio una programacion. nil = sin vigilancia
	Observaciones Observaciones
	// DirectorioFuente es la raiz del codigo que read_source puede leer.
	// vacio = la herramienta se niega, que es lo correcto en un test
	DirectorioFuente string
	// Apps son las integraciones conectadas (fase 7). nil = ninguna
	Apps Apps
	// AppsConectadas es lo que trajo ListarApps al empezar el turno.
	//
	// se pasa ya resuelto porque el registro de herramientas se arma de forma
	// sincrona: sin esto no se puede exponer una herramienta por accion, que es
	// lo que evita que el modelo adivine los parametros.
	AppsConectadas []modelos.AppDelTurno
	// Busqueda busca en la conversacion pasada. nil = sin historial buscable
	Busqueda Buscador
	// Conversaciones es el indice de conversaciones del dueno. nil = la
	// herramienta conversation_list se niega
	Conversaciones servicios.AlmacenConversaciones

	// CorrerSubagente reparte un encargo. nil = el turno no puede repartir
	CorrerSubagente CorredorSubagente
	// EsSubagente marca el turno de un encargo: no entrega mensajes, no
	// pregunta al dueño y no reparte más encargos. así no hay árbol sin fondo
	EsSubagente bool
}

// RegistrarPrioritarias añade las cinco herramientas de la fase 6.3.
func RegistrarPrioritarias(r *Registro, ctx *Contexto) {
	if !ctx.EsSubagente {
		// un subagente no habla con el dueño ni le pregunta: su respuesta se
		// la queda quien lo encargó
		r.Registrar(herramientaEnviar(ctx))
		r.Registrar(herramientaPreguntar(ctx))
	}
	r.Registrar(herramientaReaccionar(ctx))
	r.Registrar(herramientaEstado(ctx))
	r.Registrar(herramientaHabilidades(ctx))
}

// --- send_message ---

func herramientaEnviar(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "send_message",
		Descripcion: "Entrega un mensaje al dueño. Es la única forma de que te lea: el texto que escribas sin llamar a esta herramienta no lo ve nadie.",
		Esquema: objeto(map[string]any{
			"texto": map[string]any{
				"type":        "string",
				"description": "El mensaje a enviar. Sin markdown ni encabezados.",
			},
		}, "texto"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Texto string `json:"texto"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			if strings.TrimSpace(in.Texto) == "" {
				return "", errors.New("el mensaje esta vacio")
			}
			// la respuesta se guarda siempre: el turno la persiste y la
			// interfaz la lee de la base. enviar por whatsapp es un extra
			// que solo pasa si el turno viene de ese canal
			*ctx.Respuesta = in.Texto

			// un turno encolado antes de que existiera el campo llega con
			// canal vacio: se deduce del chat (los jid de whatsapp llevan @).
			// sin esto el agente intentaba enviar por un whatsapp desconectado
			// y la respuesta no le llegaba a nadie
			canalTurno := ctx.Canal
			if canalTurno == "" {
				canalTurno = repositorios.CanalDeJID(ctx.ChatJID)
			}
			if ctx.WA == nil || canalTurno == modelos.CanalWeb {
				return "entregado (chat web)", nil
			}

			id, err := ctx.WA.Enviar(c, ctx.ChatJID, in.Texto)
			if err != nil {
				return "", fmt.Errorf("no pude enviar: %w", err)
			}

			// devolver el id le dice al modelo que el mensaje salio de verdad,
			// no que se quedo en un buffer
			return fmt.Sprintf("enviado (id %s)", id), nil
		},
	}
}

// --- ask_user ---

func herramientaPreguntar(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "ask_user",
		Descripcion: "Hace una pregunta al dueño con opciones concretas. Úsala cuando dos interpretaciones llevan a resultados distintos, no para confirmar cosas obvias.",
		Esquema: objeto(map[string]any{
			"pregunta": map[string]any{
				"type":        "string",
				"description": "La pregunta, en una frase.",
			},
			"opciones": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "Dos o tres opciones cortas. El dueño responde con una.",
				"minItems":    2,
				"maxItems":    4,
			},
		}, "pregunta"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Pregunta string   `json:"pregunta"`
				Opciones []string `json:"opciones"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			if strings.TrimSpace(in.Pregunta) == "" {
				return "", errors.New("la pregunta esta vacia")
			}
			if len(in.Opciones) < 2 {
				// una pregunta de si/no sin opciones es peor que no preguntar:
				// el dueno no sabe que responder
				return "", errors.New("hacen falta al menos dos opciones")
			}

			// la pregunta se entrega como mensaje, con las opciones numeradas
			var b strings.Builder
			b.WriteString(in.Pregunta)
			for i, o := range in.Opciones {
				fmt.Fprintf(&b, "\n%d. %s", i+1, o)
			}

			// en el chat web la entrega ES la escritura: la interfaz lee la
			// pregunta de la base, asi que se apunta aqui y ya esta vista.
			// en un canal la entrega es el envio, y si no sale no puede
			// quedar esperando una respuesta que nadie ha visto.
			if ctx.WA == nil || ctx.Canal == modelos.CanalWeb {
				apuntarPregunta(ctx, in.Pregunta, in.Opciones)
				return "pregunta enviada; el turno queda esperando la respuesta", nil
			}

			if _, err := enviarConReintento(c, ctx.WA, ctx.ChatJID, b.String()); err != nil {
				return "", fmt.Errorf("no pude preguntar: %w", err)
			}

			apuntarPregunta(ctx, in.Pregunta, in.Opciones)
			return "pregunta enviada; el turno queda esperando la respuesta", nil
		},
	}
}

// --- react_to_message ---

func herramientaReaccionar(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "react_to_message",
		Descripcion: "Pone una reacción a un mensaje del chat. Sirve para acusar recibo sin escribir.",
		Esquema: objeto(map[string]any{
			"emoji": map[string]any{
				"type":        "string",
				"description": "El emoji de la reacción. Vacío quita la reacción.",
			},
		}, "emoji"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Emoji string `json:"emoji"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			if ctx.MsgID == "" {
				return "", errors.New("este turno no viene de un mensaje concreto")
			}
			if ctx.WA == nil || ctx.Canal == modelos.CanalWeb {
				return "", errors.New("reaccionar solo funciona en un canal: el chat web no tiene mensajes nativos")
			}
			if err := ctx.WA.Reaccionar(c, ctx.ChatJID, ctx.MsgID, in.Emoji); err != nil {
				return "", fmt.Errorf("no pude reaccionar: %w", err)
			}
			return "reaccion puesta", nil
		},
	}
}

// --- set_status ---

func herramientaEstado(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "set_status",
		Descripcion: "Muestra al dueño en qué vas durante un trabajo largo. No lo uses para conversar.",
		Esquema: objeto(map[string]any{
			"texto": map[string]any{
				"type":        "string",
				"description": "Una frase corta de progreso.",
			},
		}, "texto"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Texto string `json:"texto"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			texto := strings.TrimSpace(in.Texto)
			if texto == "" {
				return "", errors.New("el estado esta vacio")
			}

			*ctx.Estado = texto
			// el estado se publica por el difusor del turno, no por whatsapp:
			// un mensaje de progreso por cada paso llenaria el chat
			return fmt.Sprintf("estado anotado: %s", texto), nil
		},
	}
}

// --- skills ---

func herramientaHabilidades(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "skills",
		Descripcion: "Lee el catálogo de habilidades disponibles, o el texto completo de una. Si existe una guía para la tarea, léela antes de improvisar.",
		Esquema: objeto(map[string]any{
			"nombre": map[string]any{
				"type":        "string",
				"description": "Nombre de la habilidad a leer. Vacío lista el catálogo.",
			},
		}, "nombre"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Nombre string `json:"nombre"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				// el argumento es opcional: un json vacio es valido
				in.Nombre = ""
			}

			base := ctx.DirectorioHabilidades
			if base == "" {
				return "", errors.New("no hay catalogo de habilidades configurado")
			}

			if strings.TrimSpace(in.Nombre) == "" {
				return listarHabilidades(base)
			}
			return leerHabilidad(base, in.Nombre)
		},
	}
}

// listarHabilidades enumera las carpetas con SKILL.md.
func listarHabilidades(base string) (string, error) {
	entradas, err := os.ReadDir(base)
	if err != nil {
		return "", fmt.Errorf("no pude leer el catalogo: %w", err)
	}

	var b strings.Builder
	b.WriteString("Habilidades disponibles:\n")
	hay := false
	for _, e := range entradas {
		if !e.IsDir() {
			continue
		}
		// solo cuenta si tiene SKILL.md: una carpeta vacia no es una guia
		if _, err := os.Stat(filepath.Join(base, e.Name(), "SKILL.md")); err != nil {
			continue
		}
		fmt.Fprintf(&b, "- %s\n", e.Name())
		hay = true
	}
	if !hay {
		return "no hay habilidades cargadas", nil
	}
	return b.String(), nil
}

// leerHabilidad devuelve el SKILL.md de una habilidad concreta.
func leerHabilidad(base, nombre string) (string, error) {
	// el nombre viene del modelo: no puede escapar del directorio
	limpio := filepath.Base(strings.TrimSpace(nombre))
	if limpio == "." || limpio == ".." || strings.ContainsAny(limpio, `/\`) {
		return "", fmt.Errorf("%q no es un nombre de habilidad valido", nombre)
	}

	ruta := filepath.Join(base, limpio, "SKILL.md")
	datos, err := os.ReadFile(ruta)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("no existe la habilidad %q", limpio)
		}
		return "", fmt.Errorf("no pude leer %q: %w", limpio, err)
	}
	return string(datos), nil
}

// enviarConReintento manda un mensaje y, si falla, lo intenta una vez mas.
//
// un corte de red de un segundo no deberia costar la pregunta entera: el
// dueno se queda sin nada que responder y el turno muere. solo se reintenta
// una vez y solo ante un error del transporte: si la primera entrega si
// salio y el fallo fue al confirmar, el segundo intento manda lo mismo otra
// vez, que es preferible a perder la pregunta.
func enviarConReintento(c context.Context, wa canal.Transporte, chatJID, texto string) (string, error) {
	id, err := wa.Enviar(c, chatJID, texto)
	if err == nil {
		return id, nil
	}

	slog.Warn("envio fallido, reintento una vez", "error", err)

	// espaciar poco: en whatsapp, medio segundo basta para un corte pasajero
	select {
	case <-c.Done():
		return "", fmt.Errorf("sin tiempo para reintentar: %w", err)
	case <-time.After(500 * time.Millisecond):
	}

	id, err2 := wa.Enviar(c, chatJID, texto)
	if err2 != nil {
		return "", fmt.Errorf("%w (reintento: %v)", err, err2)
	}
	return id, nil
}

// texto arma una propiedad de tipo string.
func texto(descripcion string) map[string]any {
	return map[string]any{"type": "string", "description": descripcion}
}

// booleano arma una propiedad de tipo booleano.
func booleano(descripcion string) map[string]any {
	return map[string]any{"type": "boolean", "description": descripcion}
}

// entero arma una propiedad de tipo entero.
func entero(descripcion string) map[string]any {
	return map[string]any{"type": "integer", "description": descripcion}
}

// numero es un entero que tambien acepta texto.
//
// los modelos menores mandan "7" donde el esquema pide 7. declararlo como
// string y convertirlo aqui evita que una herramienta entera falle por eso.
func numero(descripcion string) map[string]any {
	return map[string]any{
		"type":        []any{"integer", "string"},
		"description": descripcion,
	}
}

// parsearFecha acepta AAAA-MM-DD y devuelve la medianoche de ese dia.
func parsearFecha(v string) (*time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(v))
	if err != nil {
		return nil, fmt.Errorf("fecha invalida %q: usa AAAA-MM-DD", v)
	}
	return &t, nil
}

// enum arma una propiedad de tipo string limitada a unos valores.
func enum(valores []string, descripcion string) map[string]any {
	v := make([]any, 0, len(valores))
	for _, x := range valores {
		v = append(v, x)
	}
	return map[string]any{"type": "string", "enum": v, "description": descripcion}
}

// objeto arma un esquema json-schema de tipo objeto.
func objeto(propiedades map[string]any, requeridos ...string) map[string]any {
	req := make([]any, 0, len(requeridos))
	for _, r := range requeridos {
		req = append(req, r)
	}
	return map[string]any{
		"type":       "object",
		"properties": propiedades,
		"required":   req,
	}
}

// Catalogo lista las habilidades disponibles, para el prompt.
//
// cada una lleva su descripcion: es lo que dice cuando usar esa guia. sin
// ella el agente ve una lista de nombres y no sabe por que leerlos.
func (r *Registro) Catalogo() []servicios.Habilidad {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.dirHabilidades == "" {
		return nil
	}
	entradas, err := os.ReadDir(r.dirHabilidades)
	if err != nil {
		return nil
	}
	var salida []servicios.Habilidad
	for _, e := range entradas {
		if !e.IsDir() {
			continue
		}
		ruta := filepath.Join(r.dirHabilidades, e.Name(), "SKILL.md")
		if _, err := os.Stat(ruta); err != nil {
			continue
		}
		salida = append(salida, servicios.Habilidad{
			Nombre:      e.Name(),
			Descripcion: descripcionDeHabilidad(ruta),
		})
	}
	return salida
}

// descripcionDeHabilidad saca la linea `description:` del frontmatter.
//
// el frontmatter es yaml plano: solo se lee la clave que se busca, sin
// meter un parser de yaml entero por una linea.
func descripcionDeHabilidad(ruta string) string {
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return ""
	}
	texto := string(datos)
	// el frontmatter solo vale si empieza por ---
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
		valor = strings.Trim(valor, `"'`)
		return valor
	}
	return ""
}

// RegistrarParaTurno arma el registro completo de un turno: las cinco
// prioritarias, con el chat y la respuesta del turno enlazados.
//
// el bucle del agente llama esto por turno; asi dos turnos simultaneos no
// comparten el puntero de respuesta.
// no se copian herramientas de un registro previo: cada una lleva enlazado
// el chat y los punteros de respuesta del turno que la creo, y reutilizarlas
// haria que un turno escribiera en el chat de otro.
func RegistrarParaTurno(directorio string) func(servicios.ContextoHerramientas) servicios.EjecutorHerramientas {
	return func(ch servicios.ContextoHerramientas) servicios.EjecutorHerramientas {
		r := NuevoRegistro().ConCatalogo(directorio)

		ctx := &Contexto{
			ChatJID:               ch.ChatJID,
			MsgID:                 ch.MsgID,
			Canal:                 ch.Canal,
			WA:                    ch.WA,
			Respuesta:             ch.Respuesta,
			Estado:                ch.Estado,
			DirectorioHabilidades: directorio,
			OwnerID:               ch.OwnerID,
			Memoria:               ch.Memoria,
			// estos dos se olvidaron al principio y dejaban las cuatro
			// herramientas de programacion muertas en produccion: el turno
			// llegaba con hilo 0 y sin almacen, y las herramientas se
			// negaban con "no hay programaciones configuradas". ningun test
			// lo vio porque armaban el Contexto a mano
			Programaciones:   ch.Programaciones,
			HiloID:           ch.HiloID,
			Tareas:           ch.Tareas,
			Observaciones:    ch.Observaciones,
			DirectorioFuente: ch.DirectorioFuente,
			Apps:             ch.Apps,
			AppsConectadas:   ch.AppsConectadas,
			CorrerSubagente:  ch.CorrerSubagente,
			EsSubagente:      ch.EsSubagente,
			Busqueda:         ch.Busqueda,
			Conversaciones:   ch.Conversaciones,
			// se olvido igual que las programaciones: sin esto ask_user
			// manda la pregunta pero el turno NO queda esperando, asi que
			// el dueno contesta y su respuesta abre un turno nuevo sin
			// contexto. la pregunta llega, la conversacion no
			Pregunta: ch.Pregunta,
		}

		RegistrarPrioritarias(r, ctx)
		RegistrarMemoria(r, ctx)
		RegistrarProgramaciones(r, ctx)
		RegistrarProactivas(r, ctx)
		RegistrarApps(r, ctx)
		// va después de las apps: busca también las acciones que no caben en la
		// lista del turno (slack, gmail), con su esquema real
		RegistrarBuscarHerramientas(r, ctx)
		RegistrarSubagente(r, ctx)
		RegistrarBusqueda(r, ctx)
		RegistrarConversaciones(r, ctx)
		RegistrarCodemode(r, ctx)
		RegistrarArchivos(r, ctx)
		// web_search solo si hay clave. se lee del entorno en cada turno:
		// agregarla en railway surte efecto sin redesplegar
		if clave := ClaveWebSearch(); clave != "" {
			RegistrarWebSearch(r, NuevoTavily(clave))
		}
		return r
	}
}

// apuntarPregunta deja la pregunta donde el servicio la lee para dejar el
// turno esperando. se hace despues de entregar, porque una pregunta que no
// llego no debe abrir una espera.
func apuntarPregunta(ctx *Contexto, texto string, opciones []string) {
	if ctx.Pregunta == nil {
		return
	}
	*ctx.Pregunta = modelos.Pregunta{Texto: texto, Opciones: opciones}
}
