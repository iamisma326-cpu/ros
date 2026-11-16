// nombres: rellena contacts.nombre para que la bandeja no muestre jids.
//
// hay dos fuentes y el orden importa:
//  1. whatsmeow_contacts, que whatsapp ya sincroniza y cuesta cero
//  2. preguntar al servidor, que solo hace falta para grupos y canales
//
// el nombre se cachea en contacts porque preguntarlo en cada carga de la
// bandeja seria una ida a whatsapp por cada fila.
package servicios

import (
	"context"
	"log/slog"
	"strings"
	"sync"

	"crm-wa/backend/interno/canal"
	"crm-wa/backend/interno/repositorios"
)

type ServicioNombres struct {
	Repo *repositorios.RepoNombres
	WA   canal.Transporte

	// evita repetir la pregunta cuando llegan varios mensajes seguidos del
	// mismo grupo antes de que el primero termine
	mu       sync.Mutex
	pregunta map[string]bool
}

func NuevoServicioNombres(repo *repositorios.RepoNombres, wa canal.Transporte) *ServicioNombres {
	return &ServicioNombres{Repo: repo, WA: wa, pregunta: make(map[string]bool)}
}

// Asegurar intenta poner nombre a un chat. Nunca devuelve error al llamador
// del mensaje: un chat sin nombre se pinta con su jid, que es feo pero no roto.
func (s *ServicioNombres) Asegurar(ctx context.Context, jid string) {
	if jid == "" || s.Repo == nil {
		return
	}
	if s.Repo.NombreGuardado(ctx, jid) != "" {
		return // ya tiene nombre
	}

	// primero lo gratis
	if nombre := s.Repo.NombreDeWhatsmeow(ctx, jid); nombre != "" {
		s.guardar(ctx, jid, nombre)
		return
	}

	// solo grupos y canales llegan aqui
	if !esGrupal(jid) {
		return
	}
	if !s.reclamar(jid) {
		return // otro ya lo esta preguntando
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

// Rellenar recorre los chats grupales sin nombre. Se llama al arrancar y
// desde un endpoint, para no esperar a que llegue un mensaje nuevo.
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

// esGrupal distingue grupo y canal de persona. whatsmeow usa los mismos
// sufijos que whatsapp web.
func esGrupal(jid string) bool {
	return strings.HasSuffix(jid, "@g.us") || strings.HasSuffix(jid, "@newsletter")
}
