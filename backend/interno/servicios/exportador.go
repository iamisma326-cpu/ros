package servicios

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"ros/backend/interno/repositorios"
)

type PedirViejos func(ctx context.Context, chatJID, msgID string, desdeMi bool, momento time.Time, cuantos int) error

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

func (e *Exportador) Progreso() (corriendo bool, pedidos int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.corriendo, e.pedidos
}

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
			objetivo = 50
		}

		err := e.Pedir(ctx, c.ChatJID, c.MsgID, c.DesdeMi, c.Momento, objetivo)
		if err != nil {
			slog.Warn("no pude pedir historial de un chat",
				"chat", c.ChatJID, "error", err)
			continue
		}
		pedidos++
		e.sumarPedido()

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
