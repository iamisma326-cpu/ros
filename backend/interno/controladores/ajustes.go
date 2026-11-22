package controladores

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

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

func (c *ControladorInterfaz) Privacidad(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=300")
	contenido := avisoPrivacidad
	if c.Transcripcion != nil && c.Transcripcion.Disponible() {
		contenido = strings.Replace(contenido,
			"- Son las dos únicas salidas fuera de tu infraestructura.",
			"- **Groq** recibe las notas de voz para convertirlas en texto con Whisper. Groq no las\n"+
				"  usa para entrenar modelos.\n"+
				"- Son las únicas salidas fuera de tu infraestructura.", 1)
	}
	escribirJSON(w, http.StatusOK, map[string]any{"content": contenido})
}

func (c *ControladorInterfaz) Configuracion(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, c.configuracionUI(r.Context()))
}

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

func (c *ControladorInterfaz) SugerenciasDeOnboarding(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"suggestions": []string{}})
}

func (c *ControladorInterfaz) CorreoDeOnboarding(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"subscribed": false})
}

func (c *ControladorInterfaz) RegistrarAjustes(r chi.Router) {
	r.Get("/api/configuration", c.Configuracion)
	r.Get("/api/account", c.Cuenta)
	r.Patch("/api/account", c.Cuenta)
	r.Post("/api/onboarding/profile", c.PerfilDeOnboarding)
	r.Post("/api/onboarding/suggestions", c.SugerenciasDeOnboarding)
	r.Post("/api/onboarding/updates-email", c.CorreoDeOnboarding)
}

// idDeFila es la clave de mensajes_hilo de un mensaje de la interfaz. los
// mensajes armados a mano (tests, respuestas sueltas) no la traen: en ese caso
// se acepta el id publico si resulta ser numerico
func idDeFila(m mensajeUI) int64 {
	if m.idInterno > 0 {
		return m.idInterno
	}
	n, err := strconv.ParseInt(m.ID, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func (c *ControladorInterfaz) ponerAdjuntos(ctx context.Context, mensajes []mensajeUI) {
	if c.Adjuntos == nil || len(mensajes) == 0 {
		return
	}
	// se busca por la clave de la fila, no por el id publico: en el chat web
	// el id publico es un uuid y parsearlo como numero fallaba siempre, asi
	// que los adjuntos se guardaban pero no volvian nunca a la interfaz. el
	// archivo aparecia un segundo (la burbuja optimista) y desaparecia al
	// refrescar
	ids := make([]int64, 0, len(mensajes))
	for _, m := range mensajes {
		if n := idDeFila(m); n > 0 {
			ids = append(ids, n)
		}
	}
	porMensaje, err := c.Adjuntos.DeMensajes(ctx, c.dueno(), ids)
	if err != nil {
		return
	}
	for i := range mensajes {
		n := idDeFila(mensajes[i])
		if n <= 0 {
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
