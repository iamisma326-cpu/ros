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

type Contexto struct {
	ChatJID string
	MsgID   string
	Canal   string
	Zona    string
	WA      canal.Transporte

	// Mensajes guarda lo que el agente manda al cliente. Sin esto la
	// conversacion muestra al cliente hablandole a la pared: sus mensajes y
	// ninguna de las respuestas, y el recibo de entrega no encuentra la fila.
	// nil = se manda y no se guarda (pruebas, modo minimo).
	Mensajes servicios.RegistroDeMensajes
	Difusor  *servicios.Difusor

	Respuesta *string
	Estado    *string
	Pregunta  *modelos.Pregunta

	DirectorioHabilidades string
	// HabilidadesPermitidas, si no está vacío, es lo único que este agente
	// puede leer. nil = todas las del catálogo. Un agente de soporte no tiene
	// por qué ver la guía de campañas.
	HabilidadesPermitidas map[string]bool

	OwnerID string
	Memoria Memoria

	HiloID         int64
	Programaciones Programaciones

	Tareas           Tareas
	Observaciones    Observaciones
	DirectorioFuente string
	Apps             Apps
	AppsConectadas   []modelos.AppDelTurno
	Busqueda         Buscador
	Conversaciones   servicios.AlmacenConversaciones
	Ventas           *servicios.ServicioVentas
	Contactos        *servicios.ServicioContactos
	Reportes         *servicios.ServicioReportes
	Secuencias       *servicios.ServicioSecuencias
	Campanias        *servicios.ServicioCampanias

	CorrerSubagente CorredorSubagente
	EsSubagente     bool
}

func RegistrarPrioritarias(r *Registro, ctx *Contexto) {
	if !ctx.EsSubagente {
		r.Registrar(herramientaEnviar(ctx))
		r.Registrar(herramientaPreguntar(ctx))
	}
	r.Registrar(herramientaReaccionar(ctx))
	r.Registrar(herramientaEstado(ctx))
	r.Registrar(herramientaHabilidades(ctx))
}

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
			*ctx.Respuesta = in.Texto

			canalTurno := ctx.Canal
			if canalTurno == "" {
				canalTurno = repositorios.CanalDeJID(ctx.ChatJID)
			}
			if ctx.WA == nil || canalTurno == modelos.CanalWeb {
				return "entregado (chat web)", nil
			}

			// el veto se consulta justo antes de enviar, no solo al preparar: si
			// el dueño bloqueo al contacto mientras el turno corria, el mensaje
			// no sale. Fingir exito seria peor que negarse.
			if ctx.Contactos != nil {
				if puede, motivo := ctx.Contactos.PuedeEscribir(c, ctx.ChatJID); !puede {
					return "", fmt.Errorf("no se envio: %s", motivo)
				}
			}

			id, err := ctx.WA.Enviar(c, ctx.ChatJID, in.Texto)
			if err != nil {
				return "", fmt.Errorf("no pude enviar: %w", err)
			}

			// el mensaje se guarda como cualquier otro. `Guardar` es idempotente
			// por (msg_id, chat_jid): si WhatsApp ademas devuelve el eco del
			// propio envio, no queda una segunda fila. Un fallo al guardar NO
			// cambia el resultado: el mensaje ya salio, y contestar "no se envio"
			// haria que el modelo lo reenviara y el cliente lo recibiera dos
			// veces.
			if ctx.Mensajes != nil {
				// si el transporte no devolvio id, se guarda con uno propio: la
				// conversacion tiene que quedar completa, y con id vacio la
				// clave (msg_id, chat_jid) haria que el segundo mensaje del dia
				// se tomara por repetido y desapareciera
				guardado2 := id
				if guardado2 == "" {
					guardado2 = fmt.Sprintf("agente-%d", time.Now().UnixNano())
				}
				guardado, _, errGuardar := ctx.Mensajes.Guardar(c, modelos.Mensaje{
					MsgID:       guardado2,
					ChatJID:     ctx.ChatJID,
					DesdeMi:     true,
					Momento:     time.Now().UTC(),
					Tipo:        "texto",
					Texto:       in.Texto,
					OrigenDatos: "agente",
				})
				if errGuardar != nil {
					slog.Warn("no pude guardar el mensaje del agente", "msg", id, "error", errGuardar)
				} else if ctx.Difusor != nil {
					ctx.Difusor.Publicar(servicios.Difusion{Tipo: "mensaje", Dato: map[string]any{
						"ID": guardado, "MsgID": id, "ChatJID": ctx.ChatJID,
						"DesdeMi": true, "Texto": in.Texto, "Tipo": "texto",
					}})
				}
			}

			return fmt.Sprintf("enviado (id %s)", id), nil
		},
	}
}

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
				return "", errors.New("hacen falta al menos dos opciones")
			}

			var b strings.Builder
			b.WriteString(in.Pregunta)
			for i, o := range in.Opciones {
				fmt.Fprintf(&b, "\n%d. %s", i+1, o)
			}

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
			return fmt.Sprintf("estado anotado: %s", texto), nil
		},
	}
}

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
				in.Nombre = ""
			}

			base := ctx.DirectorioHabilidades
			if base == "" {
				return "", errors.New("no hay catalogo de habilidades configurado")
			}

			if strings.TrimSpace(in.Nombre) == "" {
				return listarHabilidades(base, ctx.HabilidadesPermitidas)
			}
			nombre := strings.TrimSpace(in.Nombre)
			if !habilidadPermitida(ctx.HabilidadesPermitidas, nombre) {
				return "", fmt.Errorf("la habilidad %q no está habilitada para este agente", nombre)
			}
			return leerHabilidad(base, nombre)
		},
	}
}

// habilidadPermitida dice si el agente puede leer una guía. Lista vacía =
// todas: es lo que quiere la mayoría de las veces.
func habilidadPermitida(permitidas map[string]bool, nombre string) bool {
	if len(permitidas) == 0 {
		return true
	}
	return permitidas[strings.TrimSpace(nombre)]
}

func listarHabilidades(base string, permitidas map[string]bool) (string, error) {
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
		if _, err := os.Stat(filepath.Join(base, e.Name(), "SKILL.md")); err != nil {
			continue
		}
		if !habilidadPermitida(permitidas, e.Name()) {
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

func leerHabilidad(base, nombre string) (string, error) {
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

func enviarConReintento(c context.Context, wa canal.Transporte, chatJID, texto string) (string, error) {
	id, err := wa.Enviar(c, chatJID, texto)
	if err == nil {
		return id, nil
	}

	slog.Warn("envio fallido, reintento una vez", "error", err)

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

func texto(descripcion string) map[string]any {
	return map[string]any{"type": "string", "description": descripcion}
}

func booleano(descripcion string) map[string]any {
	return map[string]any{"type": "boolean", "description": descripcion}
}

func entero(descripcion string) map[string]any {
	return map[string]any{"type": "integer", "description": descripcion}
}

func numero(descripcion string) map[string]any {
	return map[string]any{
		"type":        []any{"integer", "string"},
		"description": descripcion,
	}
}

func parsearFecha(v string) (*time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(v))
	if err != nil {
		return nil, fmt.Errorf("fecha invalida %q: usa AAAA-MM-DD", v)
	}
	return &t, nil
}

func enum(valores []string, descripcion string) map[string]any {
	v := make([]any, 0, len(valores))
	for _, x := range valores {
		v = append(v, x)
	}
	return map[string]any{"type": "string", "enum": v, "description": descripcion}
}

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

func descripcionDeHabilidad(ruta string) string {
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return ""
	}
	texto := string(datos)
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

// CatalogoDeHerramientas devuelve el catalogo de herramientas que puede usar
// un agente, con su nombre y su descripcion. Lo usa el editor de agentes para
// que se elijan a mano. No necesita una conexion viva: solo registra las
// herramientas, no las ejecuta.
func CatalogoDeHerramientas(directorio string) []CatalogoHerramienta {
	registrar := RegistrarParaTurno(directorio)
	ejecutor := registrar(servicios.ContextoHerramientas{})
	salida := make([]CatalogoHerramienta, 0)
	for _, d := range ejecutor.Definiciones() {
		salida = append(salida, CatalogoHerramienta{Nombre: d.Nombre, Descripcion: d.Descripcion})
	}
	return salida
}

// CatalogoHerramienta es una herramienta del catalogo.
type CatalogoHerramienta struct {
	Nombre      string `json:"nombre"`
	Descripcion string `json:"descripcion"`
}

func RegistrarParaTurno(directorio string) func(servicios.ContextoHerramientas) servicios.EjecutorHerramientas {
	return func(ch servicios.ContextoHerramientas) servicios.EjecutorHerramientas {
		r := NuevoRegistro().ConCatalogo(directorio)

		ctx := &Contexto{
			ChatJID:               ch.ChatJID,
			MsgID:                 ch.MsgID,
			Canal:                 ch.Canal,
			Zona:                  ch.Zona,
			WA:                    ch.WA,
			Respuesta:             ch.Respuesta,
			Estado:                ch.Estado,
			DirectorioHabilidades: directorio,
			HabilidadesPermitidas: ch.HabilidadesPermitidas,
			OwnerID:               ch.OwnerID,
			Memoria:               ch.Memoria,
			Programaciones:        ch.Programaciones,
			HiloID:                ch.HiloID,
			Tareas:                ch.Tareas,
			Observaciones:         ch.Observaciones,
			DirectorioFuente:      ch.DirectorioFuente,
			Apps:                  ch.Apps,
			AppsConectadas:        ch.AppsConectadas,
			CorrerSubagente:       ch.CorrerSubagente,
			EsSubagente:           ch.EsSubagente,
			Busqueda:              ch.Busqueda,
			Conversaciones:        ch.Conversaciones,
			Ventas:                ch.Ventas,
			Contactos:             ch.Contactos,
			Reportes:              ch.Reportes,
			Secuencias:            ch.Secuencias,
			Campanias:             ch.Campanias,
			Mensajes:              ch.Mensajes,
			Difusor:               ch.Difusor,
			Pregunta:              ch.Pregunta,
		}

		RegistrarPrioritarias(r, ctx)
		RegistrarMemoria(r, ctx)
		RegistrarProgramaciones(r, ctx)
		RegistrarProactivas(r, ctx)
		RegistrarApps(r, ctx)
		RegistrarBuscarHerramientas(r, ctx)
		RegistrarSubagente(r, ctx)
		RegistrarBusqueda(r, ctx)
		RegistrarConversaciones(r, ctx)
		RegistrarVentas(r, ctx)
		RegistrarContactos(r, ctx)
		RegistrarCodemode(r, ctx)
		RegistrarArchivos(r, ctx)
		if clave := ClaveWebSearch(); clave != "" {
			RegistrarWebSearch(r, NuevoTavily(clave))
		}
		return r
	}
}

func apuntarPregunta(ctx *Contexto, texto string, opciones []string) {
	if ctx.Pregunta == nil {
		return
	}
	*ctx.Pregunta = modelos.Pregunta{Texto: texto, Opciones: opciones}
}
