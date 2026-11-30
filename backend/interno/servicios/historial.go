package servicios

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

type GuardaHistorial struct {
	Mensajes *repositorios.RepoMensajes
	LidMapa  *repositorios.RepoLid

	Importados atomic.Int64
	Duplicados atomic.Int64
	Errores    atomic.Int64
}

func (g *GuardaHistorial) Procesar(ctx context.Context, bloque canal.BloqueHistorial) {
	slog.Info("historial recibido",
		"tipo", bloque.Tipo,
		"conversaciones", len(bloque.Conversaciones),
		"progreso", bloque.Progreso,
	)

	for _, m := range bloque.MapeosLid {
		if err := g.LidMapa.Guardar(ctx, m.Lid, m.Pn); err != nil {
			slog.Warn("no pude guardar el mapeo lid", "error", err)
		}
	}

	for _, conv := range bloque.Conversaciones {
		g.procesarConversacion(ctx, conv)
	}

	slog.Info("historial procesado",
		"importados", g.Importados.Load(),
		"duplicados", g.Duplicados.Load(),
		"errores", g.Errores.Load(),
	)
}

func (g *GuardaHistorial) procesarConversacion(ctx context.Context, conv canal.ConversacionHistorial) {
	if conv.LidJID != "" && conv.PnJID != "" {
		if err := g.LidMapa.Guardar(ctx, conv.LidJID, conv.PnJID); err != nil {
			slog.Warn("no pude guardar el mapeo de la conversacion", "error", err)
		}
	}

	// Sin mensajes no se importa. El teléfono trae TODOS sus chats — gente
	// guardada que nunca escribió, conversaciones vacías — y ninguno de
	// esos tiene nada que hacer en la bandeja. Que aparezcan cuando haya
	// actividad de verdad: si alguien escribe.
	if len(conv.Mensajes) == 0 {
		return
	}

	if err := g.Mensajes.AsegurarConversacion(ctx, conv.ChatJID); err != nil {
		g.Errores.Add(1)
	}

	for _, m := range conv.Mensajes {
		g.procesarMensaje(ctx, conv.ChatJID, m)
	}
}

func (g *GuardaHistorial) procesarMensaje(ctx context.Context, chatJID string, m canal.MensajeHistorial) {
	mensaje := modelos.Mensaje{
		MsgID:       m.MsgID,
		ChatJID:     chatJID,
		AutorJID:    m.AutorJID,
		DesdeMi:     m.DesdeMi,
		Momento:     m.Momento,
		Tipo:        "texto",
		Texto:       m.Texto,
		OrigenDatos: "historial",
	}

	if m.AutorJID != "" {
		if err := g.Mensajes.ContactoVisto(ctx, m.AutorJID); err != nil {
			slog.Warn("no pude asegurar el contacto del historial", "error", err)
		}
	}

	_, nuevo, err := g.Mensajes.Guardar(ctx, mensaje)
	if err != nil {
		g.Errores.Add(1)
		slog.Warn("no pude guardar un mensaje del historial", "error", err)
		return
	}
	if nuevo {
		g.Importados.Add(1)
	} else {
		g.Duplicados.Add(1)
	}
}

func NuevoGuardaHistorial(pool *pgxpool.Pool) *GuardaHistorial {
	return &GuardaHistorial{
		Mensajes: repositorios.NuevoRepoMensajes(pool),
		LidMapa:  repositorios.NuevoRepoLid(pool),
	}
}
