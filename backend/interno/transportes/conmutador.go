package transportes

import (
	"context"
	"errors"
	"sync"

	"ros/backend/interno/canal"
)

type TransporteDisponible struct {
	ID         string
	Etiqueta   string
	Disponible bool
	Motivo     string
}

type Conmutador struct {
	mu        sync.RWMutex
	activo    string
	porNombre map[string]canal.Transporte
	salida    chan canal.Evento
	cerrar    sync.Once
}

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
		}
	}
}

func (c *Conmutador) Activo() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.activo
}

func (c *Conmutador) Elegir(nombre string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.porNombre[nombre]; !ok {
		return errors.New("ese transporte no está disponible aquí")
	}
	c.activo = nombre
	return nil
}

// Registrar agrega o reemplaza un transporte en caliente. Es lo que permite
// conectar la api de Meta desde la interfaz sin reiniciar el backend.
func (c *Conmutador) Registrar(nombre string, t canal.Transporte) {
	if t == nil {
		return
	}
	c.mu.Lock()
	anterior := c.porNombre[nombre]
	c.porNombre[nombre] = t
	if _, ok := c.porNombre[c.activo]; !ok {
		c.activo = nombre
	}
	c.mu.Unlock()

	if anterior == t {
		return
	}
	if anterior != nil {
		_ = anterior.Detener(context.Background())
	}
	go c.reenviar(t)
}

// Quitar apaga un transporte y elige otro si era el activo. Se usa al
// desconectar la api de Meta o al reemplazarla por credenciales nuevas.
func (c *Conmutador) Quitar(nombre string) {
	c.mu.Lock()
	anterior, ok := c.porNombre[nombre]
	delete(c.porNombre, nombre)
	if c.activo == nombre {
		c.activo = ""
		if _, hay := c.porNombre["whatsmeow"]; hay {
			c.activo = "whatsmeow"
		} else {
			for otro := range c.porNombre {
				c.activo = otro
				break
			}
		}
	}
	c.mu.Unlock()

	if ok && anterior != nil {
		_ = anterior.Detener(context.Background())
	}
}

func (c *Conmutador) EstadoDe(nombre string) canal.Estado {
	c.mu.RLock()
	t := c.porNombre[nombre]
	c.mu.RUnlock()
	if t == nil {
		return canal.Estado{}
	}
	return t.Estado()
}

// Empujar entrega un evento al transporte indicado. El webhook de Meta no
// puede hablarle al conmutador como si fuera un transporte, asi que esta es
// la puerta para meter sus mensajes en el mismo flujo que whatsmeow.
func (c *Conmutador) Empujar(nombre string, ev canal.Evento) bool {
	c.mu.RLock()
	t := c.porNombre[nombre]
	c.mu.RUnlock()
	if t == nil {
		return false
	}
	empujable, ok := t.(interface{ Empujar(canal.Evento) bool })
	if !ok {
		return false
	}
	return empujable.Empujar(ev)
}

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

func (c *Conmutador) Desvincular(ctx context.Context) error {
	var primero error
	for _, t := range c.todos() {
		d, ok := t.(canal.Desvinculable)
		if !ok {
			continue
		}
		if err := d.Desvincular(ctx); err != nil && primero == nil {
			primero = err
		}
	}
	return primero
}

func (c *Conmutador) DetenerVinculacion() {
	for _, t := range c.todos() {
		if v, ok := t.(canal.Vinculable); ok {
			v.DetenerVinculacion()
		}
	}
}

func (c *Conmutador) todos() []canal.Transporte {
	c.mu.RLock()
	defer c.mu.RUnlock()
	salida := make([]canal.Transporte, 0, len(c.porNombre))
	for _, t := range c.porNombre {
		salida = append(salida, t)
	}
	return salida
}

func (c *Conmutador) EnviarArchivo(ctx context.Context, chatJID, nombre, mime string, datos []byte, pie string) (string, error) {
	e, ok := c.actual().(canal.EnviadorDeArchivos)
	if !ok {
		return "", canal.ErrSinArchivos
	}
	return e.EnviarArchivo(ctx, chatJID, nombre, mime, datos, pie)
}
