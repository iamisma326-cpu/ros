// enrutador: chi + middleware. las rutas van en español (§0).
package controladores

import (
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NuevoEnrutador arma el arbol de rutas. Se le pasan los controladores ya
// construidos para que este fichero no sepa de base de datos ni de whatsapp.
type Dependencias struct {
	Salud       *ControladorSalud
	Vinculacion *ControladorVinculacion
	Mensajes    *ControladorMensajes
	Bandeja     *ControladorBandeja
	Eventos     *ControladorEventos
	Historial   *ControladorHistorial
	Media       *ControladorMedia
	Agente      *ControladorAgente
	Apps        *ControladorApps
	// Interfaz sirve el chat web que habla el react portado de nod
	Interfaz *ControladorInterfaz
	// Lateral sirve las pantallas de la barra lateral: memoria, tareas y
	// programaciones
	Lateral *ControladorLateral
	// Canales traduce whatsapp al contrato de la pantalla de canales
	Canales *ControladorCanales
	// Preferencias son los ajustes del dueno (zona horaria, reglas, silencio)
	Preferencias *ControladorPreferencias
	// Habilidades es el catalogo de SKILL.md, de solo lectura
	Habilidades *ControladorHabilidades
	// Boveda son las credenciales del dueno (logins y tarjetas)
	Boveda *ControladorBoveda
	// Voz dice si hay transcripcion y sintesis, y guarda la voz elegida
	Voz *ControladorVoz
	// Adjuntos guarda y sirve los archivos que el dueno sube al chat
	Adjuntos *ControladorAdjuntos
	// Menores son las rutas sueltas que ninguna pantalla propia cubre
	Menores *ControladorMenores
	// Comentarios guarda el feedback en la instalacion del dueno
	Comentarios *ControladorComentarios
	// WebhookMeta solo se monta con TRANSPORTE_WA=meta. va fuera del candado
	// del token porque quien llama es meta, que no lo tiene
	WebhookMeta *ControladorWebhookMeta
	Token       string
}

func NuevoEnrutador(d Dependencias, origenes []string) chi.Router {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer) // un panico en un handler no debe tumbar el proceso
	r.Use(cors(origenes))

	// /api/salud va fuera del candado: railway lo llama para el healthcheck
	// y no puede llevar el token
	if d.Salud != nil {
		d.Salud.Rutas(r)
	}

	// el webhook de meta tambien va fuera: lo llama meta, no el navegador.
	// lo que lo protege es la firma hmac del cuerpo (§5.5), no un bearer
	if d.WebhookMeta != nil {
		d.WebhookMeta.Rutas(r)
	}

	// el callback de oauth va fuera por la misma razon: quien lo llama es el
	// proveedor, no el navegador. lo que lo protege es el `state` (un solo uso,
	// 15 minutos), no el token
	if d.Interfaz != nil {
		d.Interfaz.RutasPublicas(r)
		// el aviso de privacidad se lee antes de entrar, igual que /api/access
		r.Get("/api/privacy", d.Interfaz.Privacidad)
	}

	if d.Apps != nil {
		d.Apps.RutasPublicas(r)
	} else {
		// sin configurar: el callback tiene que decirlo, no dar 401 (el
		// proveedor no manda token, nunca lo haria)
		RutasApagadasPublicas(r)
	}

	// (a) peticiones cortas: con token y con timeout
	r.Group(func(corta chi.Router) {
		corta.Use(Autorizador(d.Token))
		corta.Use(middleware.Timeout(30 * time.Second))

		if d.Salud != nil {
			d.Salud.RutasProtegidas(corta)
		}
		if d.Vinculacion != nil {
			d.Vinculacion.Rutas(corta)
		}
		if d.Mensajes != nil {
			d.Mensajes.Rutas(corta)
		}
		if d.Bandeja != nil {
			d.Bandeja.Rutas(corta)
		}
		if d.Historial != nil {
			d.Historial.Rutas(corta)
		}
		if d.Media != nil {
			d.Media.Rutas(corta)
		}
		if d.Agente != nil {
			d.Agente.Rutas(corta)
		}
		if d.Apps != nil {
			d.Apps.Rutas(corta)
		} else {
			RutasApagadas(corta)
		}
		if d.Interfaz != nil {
			d.Interfaz.Rutas(corta)
			d.Interfaz.RegistrarAjustes(corta)
		}
		if d.Voz != nil {
			d.Voz.Rutas(corta)
		}
		if d.Adjuntos != nil {
			d.Adjuntos.Rutas(corta)
		}
		if d.Menores != nil {
			d.Menores.Rutas(corta)
		}
		if d.Comentarios != nil {
			d.Comentarios.Rutas(corta)
		}
		if d.Lateral != nil {
			d.Lateral.Rutas(corta)
		}
		if d.Canales != nil {
			d.Canales.Rutas(corta)
		}
		if d.Preferencias != nil {
			d.Preferencias.Rutas(corta)
		}
		if d.Habilidades != nil {
			d.Habilidades.Rutas(corta)
		}
		if d.Boveda != nil {
			d.Boveda.Rutas(corta)
		}
	})

	// (b) SSE aparte: token si, timeout no. el timeout del grupo (a) habria
	// cortado la conexion a los 30 s y el frontend se quedaria mudo sin error
	r.Group(func(stream chi.Router) {
		stream.Use(Autorizador(d.Token))

		if d.Eventos != nil {
			d.Eventos.Rutas(stream)
		}
		if d.Interfaz != nil {
			d.Interfaz.RutasStream(stream)
		}
	})

	return r
}
