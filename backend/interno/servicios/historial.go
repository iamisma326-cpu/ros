// historial: guarda los bloques que el telefono manda al vincular o al pedir.
// viene en trozos (INITIAL_BOOTSTRAP, RECENT, ON_DEMAND...) y solo una vez,
// asi que hay que guardar todo lo que traiga sin esperar a que llegue mas.
//
// este paquete NO importa whatsmeow: recibe BloqueHistorial ya traducido por
// canal. es el criterio de §5.3 del plan, y permite cambiar de libreria
// sin tocar la logica de guardado.
package servicios

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"crm-wa/backend/interno/canal"
	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

// GuardaHistorial consume un bloque de historial y lo vuelca en la base.
type GuardaHistorial struct {
	Mensajes *repositorios.RepoMensajes
	LidMapa  *repositorios.RepoLid

	// contadores para poder decir cuanto se importo de verdad
	Importados atomic.Int64
	Duplicados atomic.Int64
	Errores    atomic.Int64
}

// Procesar recorre las conversaciones del bloque. Es idempotente: si whatsapp
// reenvia el mismo bloque, el on conflict de la base lo descarta.
func (g *GuardaHistorial) Procesar(ctx context.Context, bloque canal.BloqueHistorial) {
	slog.Info("historial recibido",
		"tipo", bloque.Tipo,
		"conversaciones", len(bloque.Conversaciones),
		"progreso", bloque.Progreso,
	)

	// los mapeos LID->numero vienen en el mismo bloque: se guardan primero
	// para que los mensajes se puedan resolver despues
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
	// la conversacion puede traer el par lid/pn; es la forma mas fiable de
	// resolver el numero sin depender del mapa global
	if conv.LidJID != "" && conv.PnJID != "" {
		if err := g.LidMapa.Guardar(ctx, conv.LidJID, conv.PnJID); err != nil {
			slog.Warn("no pude guardar el mapeo de la conversacion", "error", err)
		}
	}

	// una conversacion sin mensajes igual sirve: da nombre y fecha de contacto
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

// NuevoGuardaHistorial arma el importador con sus repositorios ya listos.
func NuevoGuardaHistorial(pool *pgxpool.Pool) *GuardaHistorial {
	return &GuardaHistorial{
		Mensajes: repositorios.NuevoRepoMensajes(pool),
		LidMapa:  repositorios.NuevoRepoLid(pool),
	}
}
