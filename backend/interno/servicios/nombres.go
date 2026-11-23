package servicios

import (
	"context"
	"log/slog"
	"strings"
	"sync"

	"ros/backend/interno/canal"
	"ros/backend/interno/repositorios"
)

type ServicioNombres struct {
	Repo *repositorios.RepoNombres
	WA   canal.Transporte

	mu       sync.Mutex
	pregunta map[string]bool
}

func NuevoServicioNombres(repo *repositorios.RepoNombres, wa canal.Transporte) *ServicioNombres {
	return &ServicioNombres{Repo: repo, WA: wa, pregunta: make(map[string]bool)}
}

func (s *ServicioNombres) Asegurar(ctx context.Context, jid string) {
	if jid == "" || s.Repo == nil {
		return
	}
	if s.Repo.NombreGuardado(ctx, jid) != "" {
		return
	}

	if nombre := s.Repo.NombreDeWhatsmeow(ctx, jid); nombre != "" {
		s.guardar(ctx, jid, nombre)
		return
	}

	if !esGrupal(jid) && !strings.HasPrefix(jid, "telegram:") {
		return
	}
	if !s.reclamar(jid) {
		return
	}
	defer s.liberar(jid)

	if s.WA == nil {
		return
	}
	nombre, err := s.WA.NombreChat(ctx, jid)
	if err != nil {
		slog.Warn("no pude preguntar el nombre del chat", "chat", jid, "error", err)
		return
	}
	s.guardar(ctx, jid, nombre)
}

func (s *ServicioNombres) Rellenar(ctx context.Context) (int, error) {
	pendientes, err := s.Repo.SinNombre(ctx, 200)
	if err != nil {
		return 0, err
	}

	puestos := 0
	for _, jid := range pendientes {
		antes := s.Repo.NombreGuardado(ctx, jid)
		s.Asegurar(ctx, jid)
		if s.Repo.NombreGuardado(ctx, jid) != antes {
			puestos++
		}
	}
	return puestos, nil
}

func (s *ServicioNombres) guardar(ctx context.Context, jid, nombre string) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return
	}
	if err := s.Repo.GuardarNombre(ctx, jid, nombre); err != nil {
		slog.Warn("no pude guardar el nombre", "chat", jid, "error", err)
		return
	}
	slog.Info("chat nombrado", "chat", jid, "nombre", nombre)
}

func (s *ServicioNombres) reclamar(jid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pregunta[jid] {
		return false
	}
	s.pregunta[jid] = true
	return true
}

func (s *ServicioNombres) liberar(jid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pregunta, jid)
}

func esGrupal(jid string) bool {
	return strings.HasSuffix(jid, "@g.us") || strings.HasSuffix(jid, "@newsletter")
}
