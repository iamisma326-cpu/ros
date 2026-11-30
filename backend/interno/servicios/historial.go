package servicios

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/canal"
	"ros/backend/interno/repositorios"
)

// GuardaHistorial se queda solo con los mapeos LID -> telefono del historial.
//
// Al vincularse, el telefono manda TODA la conversacion vieja: anos de chats,
// grupos y mensajes ya contestados. Nada de eso es trabajo pendiente y, si se
// importa, la bandeja amanece llena de conversaciones que nadie esta esperando.
// La bandeja se llena con lo que llegue despues de conectar. Del historial solo
// sirve la traduccion de LID a numero, que es lo que permite nombrar contactos.
type GuardaHistorial struct {
	LidMapa *repositorios.RepoLid

	Mapeos  atomic.Int64
	Errores atomic.Int64
}

func (g *GuardaHistorial) Procesar(ctx context.Context, bloque canal.BloqueHistorial) {
	slog.Info("historial recibido",
		"tipo", bloque.Tipo,
		"conversaciones", len(bloque.Conversaciones),
		"progreso", bloque.Progreso,
	)

	for _, m := range bloque.MapeosLid {
		g.guardarMapeo(ctx, m.Lid, m.Pn)
	}
	// Cada conversacion trae su propio par lid/pn aunque no este en la lista
	// global; es el unico dato que se aprovecha de ellas.
	for _, conv := range bloque.Conversaciones {
		if conv.LidJID != "" && conv.PnJID != "" {
			g.guardarMapeo(ctx, conv.LidJID, conv.PnJID)
		}
	}

	slog.Info("historial procesado",
		"mapeos", g.Mapeos.Load(),
		"errores", g.Errores.Load(),
	)
}

func (g *GuardaHistorial) guardarMapeo(ctx context.Context, lid, pn string) {
	if err := g.LidMapa.Guardar(ctx, lid, pn); err != nil {
		g.Errores.Add(1)
		slog.Warn("no pude guardar el mapeo lid", "error", err)
		return
	}
	g.Mapeos.Add(1)
}

func NuevoGuardaHistorial(pool *pgxpool.Pool) *GuardaHistorial {
	return &GuardaHistorial{
		LidMapa: repositorios.NuevoRepoLid(pool),
	}
}
