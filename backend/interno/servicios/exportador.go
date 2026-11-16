// historial masivo: pide al telefono el pasado de todos los chats, no de uno.
//
// whatsapp solo manda el historial completo al vincular. despues, la unica
// forma de traer el pasado es pedir "dame los anteriores a este mensaje" chat
// por chat, y el telefono contesta cuando quiere (llega por HistorySync).
//
// por eso esto no es una descarga: es una cola de peticiones. se pide el
// bloque mas viejo conocido de cada chat, se espera a que llegue, y en la
// siguiente pasada el ancla es lo que acaba de entrar.
package servicios

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"crm-wa/backend/interno/repositorios"
)

// PedirViejos es la firma del transporte para pedir un bloque anterior.
type PedirViejos func(ctx context.Context, chatJID, msgID string, desdeMi bool, momento time.Time, cuantos int) error

// Exportador lleva la cuenta de que chats faltan y en que va cada uno.
type Exportador struct {
	Mensajes *repositorios.RepoMensajes
	Pedir    PedirViejos

	mu        sync.Mutex
	corriendo bool
	pedidos   int
}

func NuevoExportador(mensajes *repositorios.RepoMensajes, pedir PedirViejos) *Exportador {
	return &Exportador{Mensajes: mensajes, Pedir: pedir}
}

// Progreso dice si hay una exportacion en marcha y cuantas peticiones lleva.
func (e *Exportador) Progreso() (corriendo bool, pedidos int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.corriendo, e.pedidos
}

// UnaPasada pide un bloque viejo por chat. Devuelve cuantas peticiones salieron.
//
// no espera a que el telefono conteste: cada respuesta llega como HistorySync
// por su propio camino y se guarda sola. para ir mas atras hay que volver a
// llamar, porque el ancla cambia cuando entra el bloque nuevo.
func (e *Exportador) UnaPasada(ctx context.Context, cuantos int) (int, error) {
	if e.Pedir == nil {
		return 0, ErrSinTransporte
	}

	e.maracarEnMarcha(true)
	defer e.maracarEnMarcha(false)

	chats, err := e.Mensajes.ChatsParaExportar(ctx)
	if err != nil {
		return 0, err
	}

	pedidos := 0
	for _, c := range chats {
		select {
		case <-ctx.Done():
			return pedidos, ctx.Err()
		default:
		}

		objetivo := cuantos
		if objetivo <= 0 || objetivo > 50 {
			objetivo = 50 // mas de 50 lo rechaza whatsapp
		}

		err := e.Pedir(ctx, c.ChatJID, c.MsgID, c.DesdeMi, c.Momento, objetivo)
		if err != nil {
			// un chat puede rechazar la peticion (grupo viejo, sin permiso);
			// no debe tumbar el resto
			slog.Warn("no pude pedir historial de un chat",
				"chat", c.ChatJID, "error", err)
			continue
		}
		pedidos++
		e.sumarPedido()

		// whatsapp castiga rafagas: sin esta pausa empieza a devolver error
		select {
		case <-ctx.Done():
			return pedidos, ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}

	slog.Info("pasada de exportacion terminada", "chats", len(chats), "pedidos", pedidos)
	return pedidos, nil
}

func (e *Exportador) maracarEnMarcha(v bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.corriendo = v
	if v {
		e.pedidos = 0
	}
}

func (e *Exportador) sumarPedido() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.pedidos++
}
