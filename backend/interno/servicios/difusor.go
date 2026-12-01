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
			slog.Warn("cliente SSE lento, lo doy de baja")
		}
	}
}

func conTipo(cuerpo []byte, tipo string) []byte {
	if tipo == "" {
		return cuerpo
	}
	var objeto map[string]json.RawMessage
	if err := json.Unmarshal(cuerpo, &objeto); err != nil {
		return cuerpo
	}
	// un cuerpo nulo (Difusion sin Dato) deja el mapa en nil: sin este
	// recaudo, asignar una llave encima tumba el proceso completo.
	if objeto == nil {
		objeto = map[string]json.RawMessage{}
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

func (d *Difusor) NumeroClientes() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.clientes)
}
