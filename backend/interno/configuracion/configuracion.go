package configuracion

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func (c *Configuracion) MetaListo() bool {
	return c.MetaTokenAcceso != "" && c.MetaSecretoApp != "" &&
		c.MetaIDNumero != "" && c.MetaTokenWebhook != ""
}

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

	MetaTokenAcceso  string
	MetaSecretoApp   string
	MetaIDNumero     string
	MetaTokenWebhook string
	MetaVersionGraph string

	AgenteActivo          bool
	LLMClave              string
	LLMBaseURL            string
	LLMModelo             string
	LLMMaxTokens          int
	LLMPrecioEntrada      float64
	LLMPrecioSalida       float64
	AgenteTopeDiario      float64
	AgenteZona            string
	AgenteGrupos          bool
	AgenteAvisoChat       string
	AgenteDueno           string
	AgenteEsperaHoras     int
	DirectorioHabilidades string
	DirectorioFuente      string
	BovedaClave           string
	AppsCallback          string
	CRMSuite              bool

	GroqClave           string
	TranscripcionModelo string
	TranscripcionIdioma string
}

// esFalso permite apagar la bandeja nueva sin tocar el resto de la app.
// Sin variable, CRM_SUITE queda encendido para no cambiar el comportamiento.
func esFalso(valor string) bool {
	switch strings.ToLower(strings.TrimSpace(valor)) {
	case "0", "false", "no", "off":
		return true
	default:
		return false
	}
}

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

		AgenteActivo:          os.Getenv("AGENTE_ACTIVO") == "true",
		LLMClave:              primeraNoVacia("LLM_API_KEY", "OPENAI_API_KEY", "OPENROUTER_API_KEY", "NVIDIA_API_KEY"),
		LLMBaseURL:            baseURLProveedor(),
		LLMModelo:             valorDefecto("LLM_MODELO", modeloDefecto()),
		LLMMaxTokens:          valorEntero("LLM_MAX_TOKENS", 2048),
		LLMPrecioEntrada:      valorDecimal("LLM_PRECIO_ENTRADA", 0.15),
		LLMPrecioSalida:       valorDecimal("LLM_PRECIO_SALIDA", 0.60),
		AgenteTopeDiario:      valorDecimal("AGENTE_TOPE_DIARIO_USD", 2),
		AgenteZona:            valorDefecto("AGENTE_ZONA", "America/Lima"),
		AgenteGrupos:          os.Getenv("AGENTE_GRUPOS") == "true",
		AgenteAvisoChat:       os.Getenv("AGENTE_AVISO_CHAT"),
		AgenteDueno:           valorDefecto("AGENTE_DUENO", "dueno"),
		AgenteEsperaHoras:     valorEntero("AGENTE_ESPERA_HORAS", 12),
		DirectorioHabilidades: valorDefecto("HABILIDADES_DIR", directorioHabilidades()),
		DirectorioFuente:      valorDefecto("FUENTE_DIR", ""),
		BovedaClave:           os.Getenv("BOVEDA_CLAVE"),
		AppsCallback:          valorDefecto("APPS_CALLBACK", ""),
		CRMSuite:              !esFalso(os.Getenv("CRM_SUITE")),

		GroqClave:           os.Getenv("GROQ_API_KEY"),
		TranscripcionModelo: valorDefecto("TRANSCRIPCION_MODELO", "whisper-large-v3-turbo"),
		TranscripcionIdioma: valorDefecto("TRANSCRIPCION_IDIOMA", "es"),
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

	if c.TransporteWA == "meta" {
		// Sin variables de entorno no es un error: las credenciales pueden venir
		// de la interfaz y estar guardadas en la base. Solo se corta si hay una
		// configuracion a medias, que es la que confunde al operador.
		faltan := c.MetaFaltantes()
		if len(faltan) > 0 && len(faltan) < 4 {
			return nil, fmt.Errorf("TRANSPORTE_WA=meta con configuracion incompleta: %v", faltan)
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

func (c *Configuracion) PuertoNumerico() (int, error) {
	return strconv.Atoi(c.Puerto)
}

var proveedores = []struct {
	Variable string
	BaseURL  string
	Modelo   string
}{
	{"OPENROUTER_API_KEY", "https://openrouter.ai/api/v1", "openai/gpt-4o-mini"},
	{"NVIDIA_API_KEY", "https://integrate.api.nvidia.com/v1", "nvidia/llama-3.1-nemotron-70b-instruct"},
}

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

func modeloDefecto() string {
	if strings.TrimSpace(os.Getenv("LLM_MODELO")) != "" {
		return os.Getenv("LLM_MODELO")
	}
	if strings.TrimSpace(os.Getenv("LLM_API_KEY")) != "" {
		return "gpt-4o-mini"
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
