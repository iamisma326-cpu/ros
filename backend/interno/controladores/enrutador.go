package controladores

import (
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Dependencias struct {
	Salud            *ControladorSalud
	Vinculacion      *ControladorVinculacion
	Mensajes         *ControladorMensajes
	Bandeja          *ControladorBandeja
	Eventos          *ControladorEventos
	Historial        *ControladorHistorial
	Media            *ControladorMedia
	Agente           *ControladorAgente
	Apps             *ControladorApps
	Interfaz         *ControladorInterfaz
	Lateral          *ControladorLateral
	Canales          *ControladorCanales
	Preferencias     *ControladorPreferencias
	Habilidades      *ControladorHabilidades
	Voz              *ControladorVoz
	Adjuntos         *ControladorAdjuntos
	Menores          *ControladorMenores
	Comentarios      *ControladorComentarios
	WebhookMeta      *ControladorWebhookMeta
	Ventas           *ControladorVentas
	Contactos        *ControladorContactos
	CRM              *ControladorCRM
	Agentes          *ControladorAgentes
	Enrutadores      *ControladorEnrutadores
	Casos            *ControladorCasos
	Conocimiento     *ControladorConocimiento
	Plantillas       *ControladorPlantillas
	Horario          *ControladorHorario
	Analitica        *ControladorAnalitica
	Webhooks         *ControladorWebhooks
	Automatizaciones *ControladorAutomatizaciones
	Cuentas          *ControladorCuentas
	Tareas           *ControladorTareas
	Secuencias       *ControladorSecuencias
	Campanias        *ControladorCampanias
	Token            string
}

func NuevoEnrutador(d Dependencias, origenes []string) chi.Router {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(cors(origenes))

	if d.Salud != nil {
		d.Salud.Rutas(r)
	}

	if d.WebhookMeta != nil {
		d.WebhookMeta.Rutas(r)
	}

	if d.Interfaz != nil {
		d.Interfaz.RutasPublicas(r)
		r.Get("/api/privacy", d.Interfaz.Privacidad)
	}

	if d.Apps != nil {
		d.Apps.RutasPublicas(r)
	} else {
		RutasApagadasPublicas(r)
	}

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
		if d.Agentes != nil {
			d.Agentes.Rutas(corta)
		}
		if d.Enrutadores != nil {
			d.Enrutadores.Rutas(corta)
		}
		if d.Casos != nil {
			d.Casos.Rutas(corta)
		}
		if d.Plantillas != nil {
			d.Plantillas.Rutas(corta)
		}
		if d.Horario != nil {
			d.Horario.Rutas(corta)
		}
		if d.Analitica != nil {
			d.Analitica.Rutas(corta)
		}
		if d.Webhooks != nil {
			d.Webhooks.Rutas(corta)
		}
		if d.Automatizaciones != nil {
			d.Automatizaciones.Rutas(corta)
		}
		if d.Cuentas != nil {
			d.Cuentas.Rutas(corta)
		}
		if d.Conocimiento != nil {
			d.Conocimiento.Rutas(corta)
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
		if d.Contactos != nil {
			d.Contactos.Rutas(corta)
		}
		if d.CRM != nil {
			d.CRM.Rutas(corta)
		}
		if d.Ventas != nil {
			d.Ventas.Rutas(corta)
		}
		if d.Secuencias != nil {
			d.Secuencias.Rutas(corta)
		}
		if d.Tareas != nil {
			d.Tareas.Rutas(corta)
		}
		if d.Campanias != nil {
			d.Campanias.Rutas(corta)
		}
	})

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
