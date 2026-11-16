// conmutador: elige en caliente por cuál de los dos transportes de whatsapp
// habla ros.
//
// hay dos formas de estar en whatsapp y no son intercambiables a mitad de un
// mensaje: whatsmeow (el teléfono vinculado por QR) y la cloud api de meta
// (número propio con webhook). hasta ahora la elección se hacía con
// TRANSPORTE_WA al arrancar y no se podía cambiar sin redesplegar.
//
// el conmutador guarda los dos transportes que arrancaron y delega en el
// elegido. los eventos entrantes de ambos se juntan en un solo canal: un
// mensaje que llega por meta no se pierde porque el dueño esté mirando el qr.
package transportes

import (
	"context"
	"errors"
	"sync"

	"ros/backend/interno/canal"
)

// TransporteDisponible dice qué transporte se puede usar y, si no se puede,
// por qué. la pantalla de canales lo pinta tal cual.
type TransporteDisponible struct {
	ID         string
	Etiqueta   string
	Disponible bool
	Motivo     string
}

// Conmutador es un canal.Transporte que delega en el transporte elegido.
type Conmutador struct {
	mu        sync.RWMutex
	activo    string
	porNombre map[string]canal.Transporte
	salida    chan canal.Evento
	cerrar    sync.Once
}

// NuevoConmutador arma el conmutador con los transportes ya arrancados.
// `activo` es el de TRANSPORTE_WA; si no está en el mapa se usa el primero.
func NuevoConmutador(activo string, transportes map[string]canal.Transporte) *Conmutador {
	c := &Conmutador{
		porNombre: map[string]canal.Transporte{},
		salida:    make(chan canal.Evento, 64),
	}
	for nombre, t := range transportes {
		c.porNombre[nombre] = t
	}
	if _, ok := c.porNombre[activo]; !ok {
		for nombre := range c.porNombre {
			activo = nombre
			break
		}
	}
	c.activo = activo

	// un solo canal de salida: el resto del backend no sabe cuántos
	// transportes hay debajo
	for _, t := range c.porNombre {
		go c.reenviar(t)
	}
	return c
}

func (c *Conmutador) reenviar(t canal.Transporte) {
	for evento := range t.Eventos() {
		select {
		case c.salida <- evento:
		default:
			// el consumidor va lento: se descarta antes que bloquear el
			// socket de whatsapp, que es lo que haría perder mensajes
		}
	}
}

// Activo es el nombre del transporte en uso.
func (c *Conmutador) Activo() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.activo
}

// Elegir cambia de transporte. Devuelve error si no está arrancado.
func (c *Conmutador) Elegir(nombre string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.porNombre[nombre]; !ok {
		return errors.New("ese transporte no está disponible en este servidor")
	}
	c.activo = nombre
	return nil
}

// Disponibles lista lo que hay, en orden estable.
func (c *Conmutador) Disponibles() []TransporteDisponible {
	c.mu.RLock()
	defer c.mu.RUnlock()
	salida := make([]TransporteDisponible, 0, 2)
	for _, nombre := range []string{"whatsmeow", "meta"} {
		if _, ok := c.porNombre[nombre]; !ok {
			continue
		}
		salida = append(salida, TransporteDisponible{ID: nombre, Etiqueta: etiquetaDeTransporte(nombre), Disponible: true})
	}
	return salida
}

func etiquetaDeTransporte(nombre string) string {
	switch nombre {
	case "whatsmeow":
		return "Teléfono vinculado (QR)"
	case "meta":
		return "API de WhatsApp (Meta)"
	}
	return nombre
}

// actual devuelve el transporte elegido.
func (c *Conmutador) actual() canal.Transporte {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.porNombre[c.activo]
}

func (c *Conmutador) Arrancar(ctx context.Context) error {
	for _, t := range c.porNombre {
		if err := t.Arrancar(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (c *Conmutador) Detener(ctx context.Context) error {
	var err error
	for _, t := range c.porNombre {
		if e := t.Detener(ctx); e != nil {
			err = e
		}
	}
	return err
}

func (c *Conmutador) Eventos() <-chan canal.Evento { return c.salida }

func (c *Conmutador) Enviar(ctx context.Context, chatJID, texto string) (string, error) {
	return c.actual().Enviar(ctx, chatJID, texto)
}

// Estado junta lo de los dos: si cualquiera está vinculado, el canal está
// vinculado, porque el dueño puede recibir por cualquiera de los dos.
func (c *Conmutador) Estado() canal.Estado {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var salida canal.Estado
	for _, t := range c.porNombre {
		e := t.Estado()
		if e.Vinculado {
			salida.Vinculado = true
			if salida.Numero == "" {
				salida.Numero = e.Numero
			}
		}
		if e.Conectado {
			salida.Conectado = true
		}
		if salida.UltimoError == "" {
			salida.UltimoError = e.UltimoError
		}
	}
	return salida
}

func (c *Conmutador) NombreChat(ctx context.Context, jid string) (string, error) {
	return c.actual().NombreChat(ctx, jid)
}

func (c *Conmutador) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	return c.actual().Reaccionar(ctx, chatJID, msgID, emoji)
}

func (c *Conmutador) DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error) {
	return c.actual().DescargarMedia(ctx, chatJID, msgID)
}

// Desvincular cierra la sesión del transporte que la tenga. la cloud api de
// meta no tiene sesión: solo whatsmeow puede.
func (c *Conmutador) Desvincular(ctx context.Context) error {
	d, ok := c.actual().(canal.Desvinculable)
	if !ok {
		return errors.New("este transporte no tiene sesión que cerrar")
	}
	return d.Desvincular(ctx)
}

// EnviarArchivo delega en el transporte activo si sabe mandar archivos.
func (c *Conmutador) EnviarArchivo(ctx context.Context, chatJID, nombre, mime string, datos []byte, pie string) (string, error) {
	e, ok := c.actual().(canal.EnviadorDeArchivos)
	if !ok {
		return "", canal.ErrSinArchivos
	}
	return e.EnviarArchivo(ctx, chatJID, nombre, mime, datos, pie)
}
