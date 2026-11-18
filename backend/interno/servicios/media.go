package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

const tamanoMaximoPorDefecto = 16 << 20

type ServicioMedia struct {
	Repo         *repositorios.RepoMedia
	WA           canal.Transporte
	TamanoMaximo int64

	mu          sync.Mutex
	descargando map[string]bool
}

func NuevoServicioMedia(repo *repositorios.RepoMedia, wa canal.Transporte) *ServicioMedia {
	return &ServicioMedia{
		Repo:         repo,
		WA:           wa,
		TamanoMaximo: tamanoMaximoPorDefecto,
		descargando:  make(map[string]bool),
	}
}

func (s *ServicioMedia) Guardar(ctx context.Context, m modelos.Media) error {
	if s == nil || s.Repo == nil {
		return nil
	}
	if err := s.Repo.Guardar(ctx, m); err != nil {
		if repositorios.EsNoExiste(err) {
			slog.Warn("wa_media no existe; el adjunto se pierde", "error", err)
			return nil
		}
		return err
	}
	return nil
}

func (s *ServicioMedia) Abrir(ctx context.Context, chatJID, msgID string) (modelos.Media, error) {
	m, err := s.Repo.De(ctx, chatJID, msgID)
	if err != nil {
		return modelos.Media{}, err
	}

	if m.Contenido != nil {
		return m, nil
	}

	clave := chatJID + "|" + msgID
	if !s.reclamar(clave) {
		return modelos.Media{}, fmt.Errorf("el adjunto se esta bajando; espera un momento")
	}
	defer s.liberar(clave)

	if s.WA == nil {
		return modelos.Media{}, errors.New("no hay transporte para bajar adjuntos")
	}

	datos, err := s.WA.DescargarMedia(ctx, chatJID, msgID)
	if err != nil {
		return modelos.Media{}, err
	}
	if len(datos) == 0 {
		return modelos.Media{}, errors.New("whatsapp devolvio un archivo vacio")
	}

	if err := s.Repo.GuardarBytes(ctx, chatJID, msgID, datos); err != nil {
		slog.Warn("no pude guardar los bytes del adjunto", "error", err, "msg", msgID)
	}

	m.Contenido = datos
	if m.Tamano == 0 {
		m.Tamano = int64(len(datos))
	}
	return m, nil
}

func (s *ServicioMedia) Precargar(ctx context.Context, limite int) (int, error) {
	if s == nil || s.Repo == nil || s.WA == nil {
		return 0, nil
	}

	pendientes, err := s.Repo.Pendientes(ctx, limite, s.TamanoMaximo)
	if err != nil {
		return 0, err
	}

	bajados := 0
	for _, m := range pendientes {
		select {
		case <-ctx.Done():
			return bajados, ctx.Err()
		default:
		}

		datos, err := s.WA.DescargarMedia(ctx, m.ChatJID, m.MsgID)
		if err != nil {
			slog.Debug("no pude precargar un adjunto", "msg", m.MsgID, "error", err)
			continue
		}
		if err := s.Repo.GuardarBytes(ctx, m.ChatJID, m.MsgID, datos); err != nil {
			slog.Warn("no pude guardar un adjunto precargado", "error", err)
			continue
		}
		bajados++
	}

	if bajados > 0 {
		slog.Info("adjuntos precargados", "cantidad", bajados)
	}
	return bajados, nil
}

func (s *ServicioMedia) PendientesPorBajar(ctx context.Context) (int64, int64, error) {
	if s == nil || s.Repo == nil {
		return 0, 0, nil
	}
	e, err := s.Repo.Estadisticas(ctx)
	if err != nil {
		return 0, 0, err
	}
	return e.Total, e.Total - e.Descargados, nil
}

func (s *ServicioMedia) reclamar(clave string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.descargando[clave] {
		return false
	}
	s.descargando[clave] = true
	return true
}

func (s *ServicioMedia) liberar(clave string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.descargando, clave)
}
