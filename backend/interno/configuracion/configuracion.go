// configuracion: lee el entorno una sola vez y valida lo que es obligatorio.
// fallar al arrancar es mejor que fallar al primer mensaje.
package configuracion

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// MetaListo dice si estan las cuatro variables de la cloud api. la pantalla de
// canales usa esto para decir por que el transporte meta no aparece.
func (c *Configuracion) MetaListo() bool {
	return c.MetaTokenAcceso != "" && c.MetaSecretoApp != "" &&
		c.MetaIDNumero != "" && c.MetaTokenWebhook != ""
}

// MetaFaltantes lista lo que falta para poder usar meta, con el nombre real de
// la variable. se dice tal cual en la interfaz: "WHATSAPP_ACCESS_TOKEN" es más
// útil que "faltan credenciales".
func (c *Configuracion) MetaFaltantes() []string {
	faltan := []string{}
	if c.MetaTokenAcceso == "" {
		faltan = append(faltan, "WHATSAPP_ACCESS_TOKEN")
	}
	if c.MetaSecretoApp == "" {
		faltan = append(faltan, "WHATSAPP_APP_SECRET")
	}
	if c.MetaIDNumero == "" {
		faltan = append(faltan, "WHATSAPP_PHONE_NUMBER_ID")
	}
	if c.MetaTokenWebhook == "" {
		faltan = append(faltan, "WHATSAPP_VERIFY_TOKEN")
	}
	return faltan
}

type Configuracion struct {
	URLBaseDatos       string
	TokenCRM           string
	OrigenesPermitidos string
	NivelLog           string
	TransporteWA       string
	NombreSesionWA     string
	NombreDispositivo  string
	Puerto             string

	// meta cloud api. solo se exigen cuando TRANSPORTE_WA=meta: un despliegue
	// con whatsmeow no debe romper por no tener credenciales de meta
	MetaTokenAcceso  string
	MetaSecretoApp   string
	MetaIDNumero     string
	MetaTokenWebhook string
	MetaVersionGraph string

	// el agente es opcional: sin clave del modelo el CRM sigue siendo una
	// bandeja de texto. por eso estas variables no se exigen nunca
	AgenteActivo     bool
	LLMClave         string
	LLMBaseURL       string
	LLMModelo        string
	LLMMaxTokens     int
	LLMPrecioEntrada float64
	LLMPrecioSalida  float64
	AgenteTopeDiario float64
	// AgenteZona es la zona del dueño: decide cuando cambia el dia para el
	// tope de gasto y como se lee la fecha en el prompt
	AgenteZona string
	// AgenteAvisoChat es a donde va el aviso de tope de gasto. vacio = solo log
	AgenteAvisoChat string
	// AgenteDueno es el dueño real. los tests de integracion usan otro para
	// que el servidor en produccion no reclame sus turnos.
	AgenteDueno string
	// AgenteEsperaHoras es cuanto vale una pregunta de ask_user sin respuesta.
	// mas alla se abandona: reanudar un turno viejo con un "ok" confunde
	AgenteEsperaHoras int
	// DirectorioHabilidades es donde viven los SKILL.md
	DirectorioHabilidades string
	// DirectorioFuente es la raiz del codigo que el agente puede leer con
	// read_source. vacio = la herramienta se niega, que es lo correcto cuando
	// el binario va solo en una imagen de produccion
	DirectorioFuente string
	// BovedaClave cifra los tokens de las apps conectadas (base64 de 32
	// bytes). vacia = no se pueden conectar apps, y se dice en vez de
	// fallar a medias. si se pierde, todas las integraciones se reconectan:
	// no hay recuperacion
	BovedaClave string
	// AppsCallback es la url publica a la que vuelve el proveedor tras
	// autorizar. tiene que coincidir con la registrada en el proveedor
	AppsCallback string
}

// Cargar lee el entorno. Devuelve error en vez de entrar en panico para que
// el arranque pueda imprimir que falta exactamente.
func Cargar() (*Configuracion, error) {
	c := &Configuracion{
		URLBaseDatos:       os.Getenv("DATABASE_URL"),
		TokenCRM:           os.Getenv("TOKEN_CRM"),
		OrigenesPermitidos: os.Getenv("ORIGENES_PERMITIDOS"),
		NivelLog:           valorDefecto("NIVEL_LOG", "info"),
		TransporteWA:       valorDefecto("TRANSPORTE_WA", "whatsmeow"),
		NombreSesionWA:     valorDefecto("SESION_WA_NOMBRE", "whatsmeow"),
		NombreDispositivo:  valorDefecto("NOMBRE_DISPOSITIVO", "ros"),
		Puerto:             valorDefecto("PORT", "8080"),

		MetaTokenAcceso:  os.Getenv("WHATSAPP_ACCESS_TOKEN"),
		MetaSecretoApp:   os.Getenv("WHATSAPP_APP_SECRET"),
		MetaIDNumero:     os.Getenv("WHATSAPP_PHONE_NUMBER_ID"),
		MetaTokenWebhook: os.Getenv("WHATSAPP_VERIFY_TOKEN"),
		MetaVersionGraph: valorDefecto("WHATSAPP_GRAPH_VERSION", "v21.0"),

		// el agente. AGENTE_ACTIVO apagado por defecto: encender un agente que
		// responde solo por whatsapp debe ser una decision, no un efecto de
		// desplegar
		AgenteActivo:     os.Getenv("AGENTE_ACTIVO") == "true",
		LLMClave:         primeraNoVacia("LLM_API_KEY", "OPENAI_API_KEY", "OPENROUTER_API_KEY", "NVIDIA_API_KEY"),
		LLMBaseURL:       baseURLProveedor(),
		LLMModelo:        valorDefecto("LLM_MODELO", modeloDefecto()),
		LLMMaxTokens:     valorEntero("LLM_MAX_TOKENS", 2048),
		LLMPrecioEntrada: valorDecimal("LLM_PRECIO_ENTRADA", 0.15),
		LLMPrecioSalida:  valorDecimal("LLM_PRECIO_SALIDA", 0.60),
		AgenteTopeDiario: valorDecimal("AGENTE_TOPE_DIARIO_USD", 2),
		AgenteZona:       valorDefecto("AGENTE_ZONA", "America/Lima"),
		AgenteAvisoChat:  os.Getenv("AGENTE_AVISO_CHAT"),
		// AGENTE_DUENO separa al dueño real de los dueños de prueba. sin
		// esto, el servidor en produccion y los tests de integracion comparten
		// el mismo "dueno" y se roban los turnos: el servidor ejecuta los
		// turnos de los tests y les pisa el coste.
		AgenteDueno:           valorDefecto("AGENTE_DUENO", "dueno"),
		AgenteEsperaHoras:     valorEntero("AGENTE_ESPERA_HORAS", 12),
		DirectorioHabilidades: valorDefecto("HABILIDADES_DIR", directorioHabilidades()),
		DirectorioFuente:      valorDefecto("FUENTE_DIR", ""),
		BovedaClave:           os.Getenv("BOVEDA_CLAVE"),
		AppsCallback:          valorDefecto("APPS_CALLBACK", ""),
	}

	if c.URLBaseDatos == "" {
		return nil, fmt.Errorf("falta DATABASE_URL")
	}
	if c.TokenCRM == "" {
		return nil, fmt.Errorf("falta TOKEN_CRM")
	}

	switch c.TransporteWA {
	case "whatsmeow", "meta":
	default:
		return nil, fmt.Errorf("TRANSPORTE_WA invalido: %q (whatsmeow|meta)", c.TransporteWA)
	}

	// solo se valida meta cuando se va a usar. asi el despliegue actual, que
	// va con whatsmeow, sigue arrancando sin ninguna credencial de meta
	if c.TransporteWA == "meta" {
		faltan := []string{}
		if c.MetaTokenAcceso == "" {
			faltan = append(faltan, "WHATSAPP_ACCESS_TOKEN")
		}
		if c.MetaSecretoApp == "" {
			faltan = append(faltan, "WHATSAPP_APP_SECRET")
		}
		if c.MetaIDNumero == "" {
			faltan = append(faltan, "WHATSAPP_PHONE_NUMBER_ID")
		}
		if c.MetaTokenWebhook == "" {
			faltan = append(faltan, "WHATSAPP_VERIFY_TOKEN")
		}
		if len(faltan) > 0 {
			return nil, fmt.Errorf("TRANSPORTE_WA=meta sin estas variables: %v", faltan)
		}
	}

	return c, nil
}

func valorDefecto(clave, defecto string) string {
	if v := os.Getenv(clave); v != "" {
		return v
	}
	return defecto
}

// PuertoNumerico es lo que necesita http.Server.
func (c *Configuracion) PuertoNumerico() (int, error) {
	return strconv.Atoi(c.Puerto)
}

// primeraNoVacia devuelve la primera variable de entorno con contenido. el
// agente habla el dialecto de openai, asi que acepta las claves con los
// nombres que la gente ya tiene puestas.
// proveedores con los que se puede hablar. todos entienden /chat/completions,
// asi que lo unico que cambia es la url base y el modelo.
//
// se deduce de la clave presente, para que pegar `NVIDIA_API_KEY` en railway
// baste sin recordar ademas poner LLM_BASE_URL.
var proveedores = []struct {
	Variable string
	BaseURL  string
	Modelo   string
}{
	// openrouter va antes que nvidia a proposito: una clave de nvidia puede
	// estar puesta y aun asi dar 403 por un permiso que solo ellos dan. si
	// hay una clave que si funciona, debe ganar
	{"OPENROUTER_API_KEY", "https://openrouter.ai/api/v1", "openai/gpt-4o-mini"},
	{"NVIDIA_API_KEY", "https://integrate.api.nvidia.com/v1", "nvidia/llama-3.1-nemotron-70b-instruct"},
}

// baseURLProveedor respeta LLM_BASE_URL si esta puesto; si no, la deduce.
func baseURLProveedor() string {
	if url := strings.TrimSpace(os.Getenv("LLM_BASE_URL")); url != "" {
		return url
	}
	for _, p := range proveedores {
		if strings.TrimSpace(os.Getenv(p.Variable)) != "" {
			return p.BaseURL
		}
	}
	return ""
}

// modeloDefecto deduce el modelo del proveedor si no se fijo LLM_MODELO.
func modeloDefecto() string {
	if strings.TrimSpace(os.Getenv("LLM_MODELO")) != "" {
		return os.Getenv("LLM_MODELO")
	}
	if strings.TrimSpace(os.Getenv("LLM_API_KEY")) != "" {
		return "gpt-4o-mini" // clave generica: se asume openai
	}
	for _, p := range proveedores {
		if strings.TrimSpace(os.Getenv(p.Variable)) != "" {
			return p.Modelo
		}
	}
	return "gpt-4o-mini"
}

func primeraNoVacia(nombres ...string) string {
	for _, n := range nombres {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

// valorEntero lee un entero del entorno, con defecto si no es valido.
func valorEntero(nombre string, defecto int) int {
	v := os.Getenv(nombre)
	if v == "" {
		return defecto
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return defecto
	}
	return n
}

// valorDecimal lee un decimal del entorno, con defecto si no es valido.
func valorDecimal(nombre string, defecto float64) float64 {
	v := os.Getenv(nombre)
	if v == "" {
		return defecto
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return defecto
	}
	return f
}

// directorioHabilidades busca las habilidades donde pueden estar: junto al
// binario en el contenedor, o en el arbol del repo en desarrollo.
func directorioHabilidades() string {
	candidatos := []string{
		os.Getenv("HABILIDADES_DIR"),
		"/habilidades",
		"habilidades",
	}
	for _, c := range candidatos {
		if c == "" {
			continue
		}
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	return "habilidades"
}
