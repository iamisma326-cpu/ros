package servicios

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

type ResolutorDeModelo interface {
	Config(ctx context.Context) (ConfigLLM, error)
}

type ClienteConSeleccion struct {
	Ruta ResolutorDeModelo
	Fijo ClienteLLM

	mu        sync.Mutex
	huella    string
	cliente   ClienteLLM
	ultima    ConfigLLM
	falloFijo bool
}

func (c *ClienteConSeleccion) Completar(ctx context.Context, mensajes []MensajeLLM,
	herramientas []DefinicionHerramienta) (RespuestaLLM, error) {

	config, err := c.config(ctx)
	if err != nil {
		if c.Fijo == nil {
			return RespuestaLLM{}, err
		}
		return c.Fijo.Completar(ctx, mensajes, herramientas)
	}

	cliente, err := c.para(config)
	if err != nil {
		if c.Fijo == nil {
			return RespuestaLLM{}, err
		}
		return c.Fijo.Completar(ctx, mensajes, herramientas)
	}
	return cliente.Completar(ctx, mensajes, herramientas)
}

// ConModelo devuelve un cliente que fuerza un modelo, sin tocar la
// seleccion automatica: el agente que lo pide manda sobre el catálogo.
func (c *ClienteConSeleccion) ConModelo(modelo string, temperatura float64) ClienteLLM {
	return &clienteModeloForzado{seleccion: c, modelo: modelo, temperatura: temperatura}
}

// clienteModeloForzado usa la configuracion que se resuelve (clave, base URL)
// pero con otro modelo.
type clienteModeloForzado struct {
	seleccion   *ClienteConSeleccion
	modelo      string
	temperatura float64
}

func (c *clienteModeloForzado) Completar(ctx context.Context, mensajes []MensajeLLM,
	herramientas []DefinicionHerramienta) (RespuestaLLM, error) {
	config, err := c.seleccion.config(ctx)
	if err != nil {
		return c.seleccion.Completar(ctx, mensajes, herramientas)
	}
	config.Modelo = c.modelo
	cliente, err := c.seleccion.para(config)
	if err != nil {
		return c.seleccion.Completar(ctx, mensajes, herramientas)
	}
	if conModelo, ok := cliente.(ClienteLLMConModelo); ok {
		cliente = conModelo.ConModelo(c.modelo, c.temperatura)
	}
	return cliente.Completar(ctx, mensajes, herramientas)
}

func (c *ClienteConSeleccion) Coste(r RespuestaLLM) float64 {
	c.mu.Lock()
	cliente := c.cliente
	c.mu.Unlock()
	if costeador, ok := cliente.(Costeador); ok {
		return costeador.Coste(r)
	}
	if costeador, ok := c.Fijo.(Costeador); ok {
		return costeador.Coste(r)
	}
	return 0
}

func (c *ClienteConSeleccion) config(ctx context.Context) (ConfigLLM, error) {
	config, err := c.Ruta.Config(ctx)
	if err != nil {
		return ConfigLLM{}, err
	}
	if config.Clave == "" {
		return ConfigLLM{}, ErrSinLLM
	}
	return config, nil
}

func (c *ClienteConSeleccion) para(config ConfigLLM) (ClienteLLM, error) {
	huella := huellaDe(config)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cliente != nil && c.huella == huella {
		return c.cliente, nil
	}

	cliente, err := NuevoClienteLLM(config)
	if err != nil {
		return nil, err
	}
	c.cliente = cliente
	c.huella = huella
	c.ultima = config
	return cliente, nil
}

func huellaDe(config ConfigLLM) string {
	suma := sha256.Sum256([]byte(config.BaseURL + "\x00" + config.Modelo + "\x00" + config.Clave))
	return hex.EncodeToString(suma[:16])
}
