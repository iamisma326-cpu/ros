// llm: el cliente del modelo, detras de una interfaz.
//
// la interfaz existe para poder probar el bucle del agente sin red y sin
// gastar tokens. es la diferencia entre "creo que funciona" y "lo vi pasar".
package servicios

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

// MensajeLLM es un mensaje del historial, en terminos propios.
type MensajeLLM struct {
	Rol       string // system | user | assistant | tool
	Contenido string
	// las llamadas a herramientas que pidio el asistente
	Llamadas []LlamadaHerramienta
	// id de la llamada que este mensaje responde (rol tool)
	LlamadaID string
}

// LlamadaHerramienta es una peticion del modelo para ejecutar algo.
type LlamadaHerramienta struct {
	ID         string
	Nombre     string
	Argumentos string // json en crudo, tal cual lo mando el modelo
}

// RespuestaLLM es lo que devuelve el modelo.
type RespuestaLLM struct {
	Texto         string
	Llamadas      []LlamadaHerramienta
	TokensEntrada int64
	TokensSalida  int64
	// porque paro: "stop", "tool_calls", "length"
	Motivo string
}

// Costeador lo implementa un cliente que sabe lo que cuesta una respuesta.
//
// el tope de gasto (§15.9) depende de esto: si el cliente no lo implementa el
// turno se ejecuta pero el gasto queda en cero y el tope nunca salta.
type Costeador interface {
	Coste(r RespuestaLLM) float64
}

// ClienteLLM es lo que el bucle del agente necesita del modelo.
//
// una sola interfaz cubre openai, openrouter, groq y cualquier pasarela
// compatible, porque todos hablan el mismo dialecto.
type ClienteLLM interface {
	Completar(ctx context.Context, mensajes []MensajeLLM, herramientas []DefinicionHerramienta) (RespuestaLLM, error)
}

// DefinicionHerramienta es lo que el modelo ve de una herramienta.
type DefinicionHerramienta struct {
	Nombre      string
	Descripcion string
	// esquema json de los parametros
	Esquema map[string]any
}

// ConfigLLM es lo necesario para hablar con el modelo.
type ConfigLLM struct {
	Clave     string
	BaseURL   string
	Modelo    string
	MaxTokens int
	// precio por millon de tokens, para registrar el coste (§15.9)
	PrecioEntradaUSD float64
	PrecioSalidaUSD  float64
}

func (c *ClienteOpenAICompatible) espera(intento int) time.Duration {
	if c.esperaDeReintento > 0 {
		return c.esperaDeReintento
	}
	return esperaDeReintento(intento)
}

// ErrSinLLM se devuelve cuando no hay clave configurada.
var ErrSinLLM = errors.New("no hay clave del modelo configurada")

// ClienteOpenAICompatible habla con cualquier API que acepte /chat/completions.
type ClienteOpenAICompatible struct {
	c      *openai.Client
	modelo string
	maximo int
	// esperaDeReintento acorta la espera entre tiradas en pruebas
	esperaDeReintento time.Duration

	PrecioEntradaUSD float64
	PrecioSalidaUSD  float64
}

// NuevoClienteLLM arma el cliente. si no hay clave devuelve nil y el agente
// queda apagado en vez de fallar al arrancar: un CRM sin agente sigue sirviendo.
func NuevoClienteLLM(cfg ConfigLLM) (*ClienteOpenAICompatible, error) {
	if strings.TrimSpace(cfg.Clave) == "" {
		return nil, ErrSinLLM
	}

	conf := openai.DefaultConfig(cfg.Clave)
	if cfg.BaseURL != "" {
		conf.BaseURL = cfg.BaseURL
	}

	maximo := cfg.MaxTokens
	if maximo <= 0 {
		maximo = 2048
	}
	modelo := cfg.Modelo
	if modelo == "" {
		modelo = "gpt-4o-mini"
	}

	return &ClienteOpenAICompatible{
		c:                openai.NewClientWithConfig(conf),
		modelo:           modelo,
		maximo:           maximo,
		PrecioEntradaUSD: cfg.PrecioEntradaUSD,
		PrecioSalidaUSD:  cfg.PrecioSalidaUSD,
	}, nil
}

// codigoDelError saca el status del proveedor del error del cliente, que es
// donde viene escondido.
func codigoDelError(err error) (int, string) {
	var apiErr *openai.APIError
	if errors.As(err, &apiErr) {
		return apiErr.HTTPStatusCode, apiErr.Message
	}
	var reqErr *openai.RequestError
	if errors.As(err, &reqErr) {
		return reqErr.HTTPStatusCode, reqErr.Error()
	}
	return 0, err.Error()
}

// falloPasajero dice si merece la pena volver a preguntar: el proveedor esta
// caido un momento o nos esta frenando, y la peticion no llego a ejecutarse.
//
// el 503 de nvidia («content safety screening is temporarily unavailable») es
// el caso tipico: su filtro de seguridad se cae un rato y contesta el chat con
// un 503. al dueno le salia «algo se rompio al ejecutar tu encargo» por un fallo
// de dos segundos de nvidia.
func falloPasajero(codigo int) bool {
	switch codigo {
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	// sin codigo: se corto la conexion
	return codigo == 0
}

// traducirErrorDelProveedor convierte el status del proveedor en algo que se
// pueda leer y accionar.
//
// el error crudo llega en ingles y con jerga ("error, status code: 402,
// status: 402 Payment Required, message: This request would exceed your
// available credits"). el dueno no tiene por que saber que 402 es saldo: se le
// dice lo que puede hacer.
func traducirErrorDelProveedor(err error) error {
	codigo, mensaje := codigoDelError(err)

	switch codigo {
	case http.StatusPaymentRequired:
		return fmt.Errorf("el proveedor no tiene saldo para esta llamada: añade crédito "+
			"o elige un modelo más barato (%s)", mensaje)
	case http.StatusUnauthorized:
		return fmt.Errorf("el proveedor rechazó la clave: vuelve a conectarlo en "+
			"Ajustes → Módulos (%s)", mensaje)
	case http.StatusTooManyRequests:
		return fmt.Errorf("el proveedor está limitando las peticiones: espera un momento "+
			"o prueba otro modelo (%s)", mensaje)
	case http.StatusNotFound:
		return fmt.Errorf("ese modelo ya no existe en el proveedor: elige otro (%s)", mensaje)
	case http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return fmt.Errorf("el proveedor está teniendo un fallo pasajero (%d: %s). "+
			"Lo reintenté y siguió igual: espera un minuto y vuelve a pedírmelo",
			codigo, recortarTexto(mensaje, 160))
	case http.StatusBadRequest:
		return fmt.Errorf("el proveedor rechazó la petición: %s", recortarTexto(mensaje, 200))
	}
	return fmt.Errorf("el modelo no contestó: %w", err)
}

// intentosDeProveedor: tres tiradas ante un fallo pasajero. la primera es la
// normal; las otras dos cubren el rato que el proveedor tarda en recuperarse.
const intentosDeProveedor = 3

// esperaDeReintento es lo que se espera entre tiradas: medio segundo y luego
// segundo y medio. suficiente para un 503 de dos segundos, corto para no dejar
// la pantalla parada.
func esperaDeReintento(intento int) time.Duration {
	return time.Duration(intento) * 500 * time.Millisecond
}

// Completar hace una llamada al modelo y traduce la respuesta.
func (c *ClienteOpenAICompatible) Completar(ctx context.Context, mensajes []MensajeLLM, herramientas []DefinicionHerramienta) (RespuestaLLM, error) {
	peticion := openai.ChatCompletionRequest{
		Model:     c.modelo,
		MaxTokens: c.maximo,
		Messages:  aMensajesOpenAI(mensajes),
	}
	if len(herramientas) > 0 {
		peticion.Tools = aHerramientasOpenAI(herramientas)
	}

	var resp openai.ChatCompletionResponse
	var err error
	for intento := 1; intento <= intentosDeProveedor; intento++ {
		resp, err = c.c.CreateChatCompletion(ctx, peticion)
		if err == nil {
			break
		}
		codigo, _ := codigoDelError(err)
		if !falloPasajero(codigo) || intento == intentosDeProveedor {
			break
		}
		select {
		case <-ctx.Done():
			return RespuestaLLM{}, traducirErrorDelProveedor(err)
		case <-time.After(c.espera(intento)):
		}
	}
	if err != nil {
		return RespuestaLLM{}, traducirErrorDelProveedor(err)
	}
	if len(resp.Choices) == 0 {
		return RespuestaLLM{}, errors.New("el modelo devolvio una respuesta vacia")
	}

	eleccion := resp.Choices[0]
	salida := RespuestaLLM{
		Texto:         eleccion.Message.Content,
		Motivo:        string(eleccion.FinishReason),
		TokensEntrada: int64(resp.Usage.PromptTokens),
		TokensSalida:  int64(resp.Usage.CompletionTokens),
	}
	for _, l := range eleccion.Message.ToolCalls {
		salida.Llamadas = append(salida.Llamadas, LlamadaHerramienta{
			ID:         l.ID,
			Nombre:     l.Function.Name,
			Argumentos: l.Function.Arguments,
		})
	}
	return salida, nil
}

// Coste calcula lo que costo una respuesta, en dolares.
func (c *ClienteOpenAICompatible) Coste(r RespuestaLLM) float64 {
	return (float64(r.TokensEntrada)/1_000_000)*c.PrecioEntradaUSD +
		(float64(r.TokensSalida)/1_000_000)*c.PrecioSalidaUSD
}

// aMensajesOpenAI traduce el historial propio al formato del sdk.
func aMensajesOpenAI(mensajes []MensajeLLM) []openai.ChatCompletionMessage {
	salida := make([]openai.ChatCompletionMessage, 0, len(mensajes))

	for _, m := range mensajes {
		msg := openai.ChatCompletionMessage{
			Role:       m.Rol,
			Content:    m.Contenido,
			ToolCallID: m.LlamadaID,
		}
		for _, l := range m.Llamadas {
			msg.ToolCalls = append(msg.ToolCalls, openai.ToolCall{
				ID:   l.ID,
				Type: openai.ToolTypeFunction,
				Function: openai.FunctionCall{
					Name:      l.Nombre,
					Arguments: l.Argumentos,
				},
			})
		}
		salida = append(salida, msg)
	}
	return salida
}

// aHerramientasOpenAI traduce las definiciones.
func aHerramientasOpenAI(herramientas []DefinicionHerramienta) []openai.Tool {
	salida := make([]openai.Tool, 0, len(herramientas))
	for _, h := range herramientas {
		salida = append(salida, openai.Tool{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        h.Nombre,
				Description: h.Descripcion,
				Parameters:  h.Esquema,
			},
		})
	}
	return salida
}
