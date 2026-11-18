// ajustes: cuenta, privacidad y configuración.
//
// son las tres pantallas que la interfaz pide fuera del chat y que hasta ahora
// devolvían 404. no hay cuentas en ros (§0): "la cuenta" es el dueño, y lo
// único guardable son tres ajustes. el aviso de privacidad describe lo que ros
// hace de verdad, no una plantilla.
package controladores

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

// avisoPrivacidad es el texto real de lo que ros guarda. se sirve en markdown
// porque la pantalla lo pinta tal cual.
const avisoPrivacidad = `Rous ✨ es un asistente personal de un solo dueño. No hay registro, no hay
publicidad y no hay rastreadores.

## Qué se guarda

- **Conversaciones.** Cada mensaje que escribes, y cada respuesta, en la base de datos de tu
  proyecto (Postgres en Neon). Se guardan también las herramientas que Rous ✨ usó y su resultado.
- **Memoria.** Las notas que Rous ✨ decide recordar y las que tú le pidas que olvide.
- **Accesos de apps.** El token de cada app que conectes se guarda cifrado con AES-256-GCM y solo
  se descifra cuando Rous ✨ tiene que usarlo. No hay una pantalla para verlos.
- **Preferencias.** Zona horaria, idioma y horario de silencio.
- **WhatsApp.** Si vinculas un número, los mensajes de ese chat se guardan igual que los de la web.

Dónde: la base de datos está en Neon, región us-east-1 de AWS (Estados Unidos), y el servidor
que hace las llamadas corre en Railway.

## Quién puede leerlo

Solo tú. La API se protege con un token que vive en una cookie HttpOnly, y todas las consultas
filtran por dueño: pedir el mensaje de otra persona devuelve 404, no el mensaje.

## Con quién se comparte

- **El proveedor del modelo** recibe el texto de la conversación para poder responder.
- **WhatsApp** recibe los mensajes que decidas enviar por ahí.
- Son las dos únicas salidas fuera de tu infraestructura. No hay analítica, ni píxeles, ni
  rastreadores, y las conversaciones no se envían a ningún servicio de "mejora".

## Cuánto tiempo

Hasta que lo borres. Al reiniciar la conversación, la anterior se archiva y deja de aparecer, pero
sigue siendo buscable y se puede borrar.

## Tus decisiones

Puedes exportar la memoria desde /api/memory/export y olvidar el archivo desde
/api/memory/archive/forget. Si quieres que no se guarde nada, no uses el asistente: no hay modo
sin historial.
`

// Privacidad sirve GET /api/privacy. va sin token a propósito: la pantalla de
// privacidad se lee antes de entrar.
func (c *ControladorInterfaz) Privacidad(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=300")
	escribirJSON(w, http.StatusOK, map[string]any{"content": avisoPrivacidad})
}

// Configuracion sirve GET /api/configuration. el asistente de primera vez la
// pide para saber si el modelo está listo antes de dejar escribir.
func (c *ControladorInterfaz) Configuracion(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, c.configuracionUI(r.Context()))
}

// Cuenta sirve GET y PATCH /api/account.
//
// get devuelve lo mismo que /api/session (es el mismo contrato) y patch
// guarda los tres ajustes que la pantalla puede tocar. lo que no se reconoce
// se ignora en vez de romper: el cliente portado manda el objeto entero.
func (c *ControladorInterfaz) Cuenta(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPatch {
		c.guardarCuenta(w, r)
		return
	}
	c.Sesion(w, r)
}

func (c *ControladorInterfaz) guardarCuenta(w http.ResponseWriter, r *http.Request) {
	var cambio struct {
		Theme     *string `json:"theme"`
		UsageData *bool   `json:"usageData"`
		Traces    *bool   `json:"traces"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&cambio); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	valores := map[string]any{}
	if cambio.Theme != nil {
		tema := strings.TrimSpace(*cambio.Theme)
		if tema != "system" && tema != "light" && tema != "dark" {
			escribirError(w, http.StatusBadRequest, "tema invalido")
			return
		}
		valores["theme"] = tema
	}
	if cambio.UsageData != nil {
		valores["usageData"] = *cambio.UsageData
	}
	if cambio.Traces != nil {
		valores["traces"] = *cambio.Traces
	}
	if len(valores) == 0 {
		c.Sesion(w, r)
		return
	}
	if c.Prefs == nil {
		escribirError(w, http.StatusServiceUnavailable, "las preferencias no estan configuradas")
		return
	}
	if _, err := c.Prefs.Actualizar(r.Context(), valores); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar: "+err.Error())
		return
	}
	c.Sesion(w, r)
}

// PerfilDeOnboarding sirve POST /api/onboarding/profile. guarda el nombre y el
// "para qué lo vas a usar" que la primera pantalla pregunta.
func (c *ControladorInterfaz) PerfilDeOnboarding(w http.ResponseWriter, r *http.Request) {
	var cuerpo struct {
		Name    string   `json:"name"`
		Role    string   `json:"role"`
		Uses    []string `json:"uses"`
		About   string   `json:"about"`
		Sharing string   `json:"sharing"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&cuerpo)
	if c.Prefs == nil {
		escribirJSON(w, http.StatusOK, map[string]any{"shared": false})
		return
	}
	valores := map[string]any{}
	if nombre := strings.TrimSpace(cuerpo.Name); nombre != "" {
		valores["onboardingName"] = nombre
	}
	if rol := strings.TrimSpace(cuerpo.Role); rol != "" {
		valores["onboardingRole"] = rol
	}
	if len(cuerpo.Uses) > 0 {
		valores["onboardingUses"] = cuerpo.Uses
	}
	if len(valores) > 0 {
		if _, err := c.Prefs.Actualizar(r.Context(), valores); err != nil {
			escribirError(w, http.StatusInternalServerError, "no pude guardar el perfil: "+err.Error())
			return
		}
	}
	escribirJSON(w, http.StatusOK, map[string]any{"shared": false})
}

// SugerenciasDeOnboarding sirve POST /api/onboarding/suggestions. en nod
// generaba preguntas con el modelo; aquí el hilo ya arranca con la bienvenida,
// así que solo confirma que hay de dónde tirar.
func (c *ControladorInterfaz) SugerenciasDeOnboarding(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"suggestions": []string{}})
}

// CorreoDeOnboarding sirve POST /api/onboarding/updates-email. no hay envío de
// correo en ros, así que se acepta y se dice que no quedó suscrito en vez de
// fingir que sí.
func (c *ControladorInterfaz) CorreoDeOnboarding(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"subscribed": false})
}

// RegistrarAjustes monta estas rutas en el candado del token.
func (c *ControladorInterfaz) RegistrarAjustes(r chi.Router) {
	r.Get("/api/configuration", c.Configuracion)
	r.Get("/api/account", c.Cuenta)
	r.Patch("/api/account", c.Cuenta)
	r.Post("/api/onboarding/profile", c.PerfilDeOnboarding)
	r.Post("/api/onboarding/suggestions", c.SugerenciasDeOnboarding)
	r.Post("/api/onboarding/updates-email", c.CorreoDeOnboarding)
}

// ponerAdjuntos rellena el campo Attachments de los mensajes en una sola
// consulta: una por globo serían decenas de viajes por cada carga del chat.
func (c *ControladorInterfaz) ponerAdjuntos(ctx context.Context, mensajes []mensajeUI) {
	if c.Adjuntos == nil || len(mensajes) == 0 {
		return
	}
	ids := make([]int64, 0, len(mensajes))
	for _, m := range mensajes {
		if n, err := strconv.ParseInt(m.ID, 10, 64); err == nil {
			ids = append(ids, n)
		}
	}
	porMensaje, err := c.Adjuntos.DeMensajes(ctx, c.dueno(), ids)
	if err != nil {
		return
	}
	for i := range mensajes {
		n, err := strconv.ParseInt(mensajes[i].ID, 10, 64)
		if err != nil {
			continue
		}
		lista := porMensaje[n]
		if len(lista) == 0 {
			continue
		}
		salida := make([]any, 0, len(lista))
		for _, a := range lista {
			salida = append(salida, artefactoUI(a))
		}
		mensajes[i].Attachments = salida
	}
}
