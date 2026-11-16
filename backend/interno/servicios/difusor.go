// difusor: reparte eventos a los clientes SSE conectados.
// el envio nunca bloquea: si un cliente no lee, se le cierra.
package servicios

import (
	"encoding/json"
	"log/slog"
	"sync"
)

type Difusion struct {
	Tipo string `json:"tipo"`
	Dato any    `json:"dato"`
}

type clienteSSE struct {
	enviar chan []byte
}

type Difusor struct {
	mu       sync.RWMutex
	clientes map[*clienteSSE]struct{}
}

func NuevoDifusor() *Difusor {
	return &Difusor{clientes: make(map[*clienteSSE]struct{})}
}

// Suscribir devuelve el canal por el que llegaran los eventos ya serializados.
func (d *Difusor) Suscribir() (<-chan []byte, func()) {
	c := &clienteSSE{enviar: make(chan []byte, 32)}

	d.mu.Lock()
	d.clientes[c] = struct{}{}
	d.mu.Unlock()

	baja := func() {
		d.mu.Lock()
		if _, vivo := d.clientes[c]; vivo {
			delete(d.clientes, c)
			close(c.enviar)
		}
		d.mu.Unlock()
	}
	return c.enviar, baja
}

// Publicar reparte un evento a los clientes SSE conectados.
//
// el cuerpo va plano, sin el sobre {tipo, dato}: el React portado escucha
// `data.type`, y envolverlo dejaba el mensaje sin `type` en el nivel de
// arriba, asi que ningun handler respondia y la conversacion no se refrescaba
// hasta recargar. si el dato no trae `type`, se le pone el del sobre para no
// perder el discriminador de los eventos que no son de la interfaz.
func (d *Difusor) Publicar(dif Difusion) {
	cuerpo, err := json.Marshal(dif.Dato)
	if err != nil {
		slog.Error("no pude serializar la difusion", "error", err)
		return
	}
	cuerpo = conTipo(cuerpo, dif.Tipo)

	d.mu.RLock()
	destinatarios := make([]*clienteSSE, 0, len(d.clientes))
	for c := range d.clientes {
		destinatarios = append(destinatarios, c)
	}
	d.mu.RUnlock()

	for _, c := range destinatarios {
		select {
		case c.enviar <- cuerpo:
		default:
			// cliente lento: mejor cortarlo que frenar a whatsapp
			slog.Warn("cliente SSE lento, lo doy de baja")
		}
	}
}

// conTipo deja el cuerpo con un `type` de primer nivel si no lo trae.
func conTipo(cuerpo []byte, tipo string) []byte {
	if tipo == "" {
		return cuerpo
	}
	var objeto map[string]json.RawMessage
	if json.Unmarshal(cuerpo, &objeto) != nil {
		return cuerpo
	}
	if _, hay := objeto["type"]; hay {
		return cuerpo
	}
	valor, err := json.Marshal(tipo)
	if err != nil {
		return cuerpo
	}
	objeto["type"] = valor
	conTipoJSON, err := json.Marshal(objeto)
	if err != nil {
		return cuerpo
	}
	return conTipoJSON
}

// NumeroClientes sirve para /api/estado
func (d *Difusor) NumeroClientes() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.clientes)
}
