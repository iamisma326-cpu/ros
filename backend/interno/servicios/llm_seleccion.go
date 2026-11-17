// el cliente del agente cuando el modelo se elige desde la interfaz.
//
// el agente se arma una vez y vive muchas horas; el modelo, en cambio, puede
// cambiar entre dos mensajes porque el dueno abrio ajustes y eligio otro. por
// eso la resolucion va DENTRO de la llamada y no en el arranque: si se fijara al
// arrancar, cambiar de modelo exigiria reiniciar el servidor.
package servicios

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

// ResolutorDeModelo dice con que clave, url y modelo se habla ahora.
type ResolutorDeModelo interface {
	Config(ctx context.Context) (ConfigLLM, error)
}

// ClienteConSeleccion resuelve el modelo en cada llamada.
//
// guarda un solo cliente montado: rehacerlo en cada mensaje tiraria las
// conexiones keep-alive de http y haria mas lenta cada respuesta.
type ClienteConSeleccion struct {
	Ruta ResolutorDeModelo
	// Fijo es el modelo del entorno. se usa si no hay nada elegido
	Fijo ClienteLLM

	mu        sync.Mutex
	huella    string
	cliente   ClienteLLM
	ultima    ConfigLLM
	falloFijo bool
}

// Completar habla con el modelo elegido, o con el del entorno si no hay nada.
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

// Coste lo calcula el cliente que atendio la ultima llamada, que es el unico
// que sabe con que precios se compro.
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

// config devuelve la seleccion vigente, cayendo al entorno.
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

// para devuelve el cliente de esa configuracion, montandolo si cambio.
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

// huellaDe resume lo que hace distinto a un cliente: la url, el modelo y la
// clave. se hashea para no dejar la clave en una cadena que acabe en un log.
func huellaDe(config ConfigLLM) string {
	suma := sha256.Sum256([]byte(config.BaseURL + "\x00" + config.Modelo + "\x00" + config.Clave))
	return hex.EncodeToString(suma[:16])
}
