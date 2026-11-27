package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Los casos: la conversación que la IA dejó a una persona.
//
// Abrir un caso no reemplaza a la bandeja. La bandeja es el chat y sigue
// ahí; el caso es el trabajo pendiente sobre ese chat: por qué llegó a una
// persona, quién lo tomó, qué se contestó y cuándo se cerró.

var (
	// ErrCasoYaResuelto = un caso cerrado no se responde ni se vuelve a tomar.
	ErrCasoYaResuelto = errors.New("el caso ya está resuelto")
	// ErrTextoVacio = una respuesta o un cierre sin texto no deja rastro.
	ErrTextoVacio = errors.New("escribe algo")
)

type ServicioCasos struct {
	// Webhooks avisa de que una conversación llegó a una persona. nil = sin
	// webhooks.
	Webhooks *ServicioWebhooks
	Repo     *repositorios.RepoCasos
	OwnerID  string
	WA       canal.Transporte
	Mensajes RegistroDeMensajes
	Pausador PausadorDeConversaciones
	Difusor  *Difusor
}

func NuevoServicioCasos(repo *repositorios.RepoCasos, ownerID string) *ServicioCasos {
	if ownerID == "" {
		ownerID = "dueno"
	}
	return &ServicioCasos{Repo: repo, OwnerID: ownerID}
}

// CasosDeConversacion es lo que el motor de turnos necesita de los casos: que
// el traspaso deje uno abierto. Nil = el chat se pausa y no queda registro.
type CasosDeConversacion interface {
	AbrirPorTraspaso(ctx context.Context, chatJID, motivo, resumen string, agenteID int64) error
}

var _ CasosDeConversacion = (*ServicioCasos)(nil)

// AbrirPorTraspaso crea el caso de un chat que se pausa. Si ya había uno sin
// resolver, se reutiliza: el dueño no necesita dos.
func (s *ServicioCasos) AbrirPorTraspaso(ctx context.Context, chatJID, motivo, resumen string, agenteID int64) error {
	if s == nil || s.Repo == nil {
		return nil
	}
	caso := modelos.Caso{
		OwnerID: s.OwnerID,
		ChatJID: chatJID,
		Motivo:  motivo,
		Resumen: strings.TrimSpace(resumen),
	}
	if agenteID != 0 {
		caso.AgenteID = &agenteID
	}
	abierto, err := s.Repo.AbrirCaso(ctx, caso)
	if err != nil {
		return err
	}
	if s.Difusor != nil {
		s.Difusor.Publicar(Difusion{Tipo: "refresh"})
	}
	if s.Webhooks != nil {
		// el id del caso, no el resumen: lo que el receptor quiere es la llave
		// para abrirlo, no otra copia del texto
		s.Webhooks.Publicar(ctx, "caso.abierto", map[string]any{
			"chatJid": chatJID,
			"casoId":  abierto.ID,
			"motivo":  motivo,
		})
	}
	slog.Info("caso abierto", "chat", chatJID, "caso", abierto.ID, "motivo", motivo)
	return nil
}

// Listar devuelve los casos con su estado.
func (s *ServicioCasos) Listar(ctx context.Context, estado string, limite int) ([]modelos.Caso, error) {
	if estado != "" && estado != modelos.CasoAbierto &&
		estado != modelos.CasoEnCurso && estado != modelos.CasoResuelto {
		return nil, fmt.Errorf("%q no es un estado de caso", estado)
	}
	return s.Repo.Listar(ctx, s.OwnerID, repositorios.FiltroCasos{Estado: estado, Limite: limite})
}

// Detalle devuelve el caso con su hilo.
func (s *ServicioCasos) Detalle(ctx context.Context, id int64) (modelos.Caso, []modelos.CasoMensaje, error) {
	caso, err := s.Repo.PorID(ctx, s.OwnerID, id)
	if err != nil {
		return modelos.Caso{}, nil, err
	}
	mensajes, err := s.Repo.MensajesDe(ctx, id)
	return caso, mensajes, err
}

// Tomar deja el caso en curso: alguien lo está mirando.
func (s *ServicioCasos) Tomar(ctx context.Context, id int64) (modelos.Caso, error) {
	caso, err := s.Repo.PorID(ctx, s.OwnerID, id)
	if err != nil {
		return modelos.Caso{}, err
	}
	if caso.Estado == modelos.CasoResuelto {
		return modelos.Caso{}, ErrCasoYaResuelto
	}
	if caso.Estado == modelos.CasoEnCurso {
		return caso, nil
	}
	if err := s.Repo.Anotar(ctx, id, "sistema", "el caso pasó a una persona"); err != nil {
		return modelos.Caso{}, err
	}
	return s.Repo.CambiarEstado(ctx, s.OwnerID, id, modelos.CasoEnCurso, "")
}

// Responder manda el mensaje al cliente y lo deja anotado en el caso. El
// mensaje sale por el canal de la conversación, igual que los del agente.
func (s *ServicioCasos) Responder(ctx context.Context, id int64, texto string) (modelos.Caso, error) {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return modelos.Caso{}, ErrTextoVacio
	}
	caso, err := s.Repo.PorID(ctx, s.OwnerID, id)
	if err != nil {
		return modelos.Caso{}, err
	}
	if caso.Estado == modelos.CasoResuelto {
		return modelos.Caso{}, ErrCasoYaResuelto
	}

	msgID := ""
	if s.WA != nil && !strings.HasPrefix(caso.ChatJID, "web") {
		idEnviado, errEnvio := s.WA.Enviar(ctx, caso.ChatJID, texto)
		if errEnvio != nil {
			return modelos.Caso{}, fmt.Errorf("no se envió: %w", errEnvio)
		}
		msgID = idEnviado
	}

	if s.Mensajes != nil {
		guardado := msgID
		if guardado == "" {
			guardado = fmt.Sprintf("caso-%d", time.Now().UnixNano())
		}
		if _, _, errGuardar := s.Mensajes.Guardar(ctx, modelos.Mensaje{
			MsgID:       guardado,
			ChatJID:     caso.ChatJID,
			DesdeMi:     true,
			Momento:     time.Now().UTC(),
			Tipo:        "texto",
			Texto:       texto,
			OrigenDatos: "caso",
		}); errGuardar != nil {
			slog.Warn("el mensaje salió pero no pude guardarlo", "caso", id, "error", errGuardar)
		}
	}

	if err := s.Repo.Anotar(ctx, id, "persona", texto); err != nil {
		return modelos.Caso{}, err
	}
	if caso.Estado == modelos.CasoAbierto {
		caso, err = s.Repo.CambiarEstado(ctx, s.OwnerID, id, modelos.CasoEnCurso, "")
		if err != nil {
			return modelos.Caso{}, err
		}
	}
	if s.Difusor != nil {
		s.Difusor.Publicar(Difusion{Tipo: "refresh"})
	}
	return caso, nil
}

// Resolver cierra el caso y, si se pide, devuelve la conversación a la IA.
//
// Reactivar es una decisión aparte del cierre a propósito: un caso se puede
// cerrar porque el dueño ya lo atendió por teléfono y no quiere que la IA
// siga contestando.
func (s *ServicioCasos) Resolver(ctx context.Context, id int64, resolucion string, reactivar bool) (modelos.Caso, error) {
	caso, err := s.Repo.PorID(ctx, s.OwnerID, id)
	if err != nil {
		return modelos.Caso{}, err
	}
	if caso.Estado == modelos.CasoResuelto {
		return caso, nil
	}
	cierre := strings.TrimSpace(resolucion)
	if cierre == "" {
		cierre = "atendido"
	}
	if err := s.Repo.Anotar(ctx, id, "sistema", "caso resuelto: "+cierre); err != nil {
		return modelos.Caso{}, err
	}
	caso, err = s.Repo.CambiarEstado(ctx, s.OwnerID, id, modelos.CasoResuelto, cierre)
	if err != nil {
		return modelos.Caso{}, err
	}

	if reactivar && s.Pausador != nil {
		if err := s.Pausador.Pausar(ctx, caso.ChatJID, s.OwnerID, false, ""); err != nil {
			return caso, fmt.Errorf("el caso se cerró pero no pude reactivar la IA: %w", err)
		}
	}
	if s.Difusor != nil {
		s.Difusor.Publicar(Difusion{Tipo: "refresh"})
	}
	return caso, nil
}

// Contar devuelve los casos por estado, para el contador de la barra.
func (s *ServicioCasos) Contar(ctx context.Context) (map[string]int, error) {
	return s.Repo.Contar(ctx, s.OwnerID)
}
