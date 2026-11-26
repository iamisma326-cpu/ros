package servicios

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

type MensajeLLM struct {
	Rol       string
	Contenido string
	Llamadas  []LlamadaHerramienta
	LlamadaID string
	// Imagenes acompañan al mensaje cuando el dueño adjuntó fotos. solo se
	// rellenan en el mensaje del turno: mandar las imágenes de toda la
	// conversación en cada vuelta multiplicaría el coste sin añadir nada
	Imagenes []ImagenLLM
}

// ImagenLLM es una imagen que viaja dentro de un mensaje, ya en bytes.
type ImagenLLM struct {
	MIME  string
	Datos []byte
}

type LlamadaHerramienta struct {
	ID         string
	Nombre     string
	Argumentos string
}

type RespuestaLLM struct {
	Texto         string
	Llamadas      []LlamadaHerramienta
	TokensEntrada int64
	TokensSalida  int64
	Motivo        string
}

type Costeador interface {
	Coste(r RespuestaLLM) float64
}

type ClienteLLM interface {
	Completar(ctx context.Context, mensajes []MensajeLLM, herramientas []DefinicionHerramienta) (RespuestaLLM, error)
}

// ClienteLLMConModelo es un cliente que sabe hacer una copia suya con otro
// modelo. Lo usan los agentes: cada uno puede hablar con un modelo distinto
// sin que el resto de la app se entere.
type ClienteLLMConModelo interface {
	ConModelo(modelo string, temperatura float64) ClienteLLM
}

type DefinicionHerramienta struct {
	Nombre      string
	Descripcion string
	Esquema     map[string]any
}

type ConfigLLM struct {
	Clave            string
	BaseURL          string
	Modelo           string
	MaxTokens        int
	PrecioEntradaUSD float64
	PrecioSalidaUSD  float64
}

func (c *ClienteOpenAICompatible) espera(intento int) time.Duration {
	if c.esperaDeReintento > 0 {
		return c.esperaDeReintento
	}
	return esperaDeReintento(intento)
}

var ErrSinLLM = errors.New("no hay clave del modelo configurada")

// visionState es lo que se aprende del proveedor: un modelo de texto puro
// devuelve 400 en cuanto ve una imagen, y no tiene sentido gastar esa
// llamada en cada mensaje con foto. Va aparte para que las copias del
// cliente (una por agente) compartan lo aprendido.
type visionState struct {
	mu        sync.Mutex
	sinVision bool
}

type ClienteOpenAICompatible struct {
	c                 *openai.Client
	modelo            string
	vision            *visionState
	maximo            int
	esperaDeReintento time.Duration

	PrecioEntradaUSD float64
	PrecioSalidaUSD  float64

	// temperatura a cero no se manda: el proveedor pone la suya. Solo se
	// manda cuando el agente la fija.
	temperatura *float64
}

// ConModelo devuelve una copia del cliente que habla con otro modelo. Es una
// copia, no un cambio: el cliente original sigue como estaba.
func (c *ClienteOpenAICompatible) ConModelo(modelo string, temperatura float64) ClienteLLM {
	cliente := &ClienteOpenAICompatible{
		c:                 c.c,
		modelo:            c.modelo,
		vision:            c.vision,
		maximo:            c.maximo,
		esperaDeReintento: c.esperaDeReintento,
		PrecioEntradaUSD:  c.PrecioEntradaUSD,
		PrecioSalidaUSD:   c.PrecioSalidaUSD,
	}
	if strings.TrimSpace(modelo) != "" {
		cliente.modelo = modelo
	}
	if temperatura > 0 {
		valor := temperatura
		cliente.temperatura = &valor
	}
	return cliente
}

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
		vision:           &visionState{},
		maximo:           maximo,
		PrecioEntradaUSD: cfg.PrecioEntradaUSD,
		PrecioSalidaUSD:  cfg.PrecioSalidaUSD,
	}, nil
}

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

func falloPasajero(codigo int) bool {
	switch codigo {
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return codigo == 0
}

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

const intentosDeProveedor = 3

func esperaDeReintento(intento int) time.Duration {
	return time.Duration(intento) * 500 * time.Millisecond
}

func (c *ClienteOpenAICompatible) Completar(ctx context.Context, mensajes []MensajeLLM, herramientas []DefinicionHerramienta) (RespuestaLLM, error) {
	peticion := openai.ChatCompletionRequest{
		Model:     c.modelo,
		MaxTokens: c.maximo,
		Messages:  aMensajesOpenAI(mensajes),
	}
	if c.temperatura != nil {
		peticion.Temperature = float32(*c.temperatura)
	}
	// si ya sabemos que este modelo no ve, ni se intenta: se manda el texto
	if c.noVeImagenes() && peticionTieneImagenes(peticion) {
		peticion.Messages = sinPartesDeImagen(peticion.Messages)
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
	// el modelo elegido puede no ver imágenes: los de texto puro devuelven 400
	// en cuanto llega una parte de imagen. se reintenta sin ellas para que el
	// dueño reciba respuesta (y se entere de que no se la miraron) en vez de
	// un error del proveedor
	if err != nil && peticionTieneImagenes(peticion) && elModeloNoVeImagenes(err) {
		slog.Warn("el modelo rechazó las imágenes: reintento sin ellas", "modelo", c.modelo,
			"error", err.Error())
		c.apuntarSinVision()
		peticion.Messages = sinPartesDeImagen(peticion.Messages)
		resp, err = c.c.CreateChatCompletion(ctx, peticion)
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

func (c *ClienteOpenAICompatible) noVeImagenes() bool {
	if c.vision == nil {
		return false
	}
	c.vision.mu.Lock()
	defer c.vision.mu.Unlock()
	return c.vision.sinVision
}

func (c *ClienteOpenAICompatible) apuntarSinVision() {
	if c.vision == nil {
		return
	}
	c.vision.mu.Lock()
	defer c.vision.mu.Unlock()
	c.vision.sinVision = true
}

func (c *ClienteOpenAICompatible) Coste(r RespuestaLLM) float64 {
	return (float64(r.TokensEntrada)/1_000_000)*c.PrecioEntradaUSD +
		(float64(r.TokensSalida)/1_000_000)*c.PrecioSalidaUSD
}

// peticionTieneImagenes dice si el cuerpo lleva alguna parte de imagen.
func peticionTieneImagenes(peticion openai.ChatCompletionRequest) bool {
	for _, m := range peticion.Messages {
		for _, parte := range m.MultiContent {
			if parte.Type == openai.ChatMessagePartTypeImageURL {
				return true
			}
		}
	}
	return false
}

// elModeloNoVeImagenes reconoce el rechazo por la imagen y no otro 400
// cualquiera: reintentar a ciegas cualquier error solo gasta una llamada.
func elModeloNoVeImagenes(err error) bool {
	codigo, mensaje := codigoDelError(err)
	if codigo != http.StatusBadRequest && codigo != http.StatusUnprocessableEntity {
		return false
	}
	bajo := strings.ToLower(mensaje)
	for _, pista := range []string{"image", "imagen", "vision", "modality", "modalidad",
		"multimodal", "unsupported", "not supported", "no soporta"} {
		if strings.Contains(bajo, pista) {
			return true
		}
	}
	return false
}

// sinPartesDeImagen deja los mensajes en texto: es lo que se manda al
// reintentar con un modelo que no ve.
func sinPartesDeImagen(mensajes []openai.ChatCompletionMessage) []openai.ChatCompletionMessage {
	for i := range mensajes {
		if len(mensajes[i].MultiContent) == 0 {
			continue
		}
		var textos []string
		for _, parte := range mensajes[i].MultiContent {
			if parte.Type == openai.ChatMessagePartTypeText && strings.TrimSpace(parte.Text) != "" {
				textos = append(textos, parte.Text)
			}
		}
		mensajes[i].Content = strings.Join(textos, "\n\n")
		mensajes[i].MultiContent = nil
	}
	return mensajes
}

func aMensajesOpenAI(mensajes []MensajeLLM) []openai.ChatCompletionMessage {
	salida := make([]openai.ChatCompletionMessage, 0, len(mensajes))

	for _, m := range mensajes {
		msg := openai.ChatCompletionMessage{
			Role:       m.Rol,
			Content:    m.Contenido,
			ToolCallID: m.LlamadaID,
		}
		if len(m.Imagenes) > 0 && m.Rol == "user" {
			// el proveedor no admite Content y MultiContent a la vez: el texto
			// pasa a ser la primera parte
			msg.MultiContent = []openai.ChatMessagePart{}
			if texto := strings.TrimSpace(m.Contenido); texto != "" {
				msg.MultiContent = append(msg.MultiContent, openai.ChatMessagePart{
					Type: openai.ChatMessagePartTypeText,
					Text: texto,
				})
			}
			for _, img := range m.Imagenes {
				msg.MultiContent = append(msg.MultiContent, openai.ChatMessagePart{
					Type: openai.ChatMessagePartTypeImageURL,
					ImageURL: &openai.ChatMessageImageURL{
						URL: "data:" + img.MIME + ";base64," + base64.StdEncoding.EncodeToString(img.Datos),
					},
				})
			}
			msg.Content = ""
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
