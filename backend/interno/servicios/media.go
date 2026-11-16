// media: descarga de adjuntos bajo demanda, con cache.
//
// el principio es que una foto que nadie abre no debe costar una descarga ni
// espacio. por eso al recibir un mensaje solo se apunta la metadata, y los
// bytes se piden cuando alguien abre el archivo. la primera vez se baja de
// whatsapp; las siguientes se sirven de la base.
package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"crm-wa/backend/interno/canal"
	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

// tamanoMaximoPorDefecto es el limite para bajar solo. por encima, se pide
// igual pero se avisa: un video de 100 MB en la base de un CRM personal es
// una decision del usuario, no un descuido.
const tamanoMaximoPorDefecto = 16 << 20 // 16 MB

// ServicioMedia baja y cachea adjuntos.
type ServicioMedia struct {
	Repo *repositorios.RepoMedia
	WA   canal.Transporte
	// TamanoMaximo es el corte para la precarga automatica
	TamanoMaximo int64

	// descargando evita que dos peticiones simultaneas de la misma foto
	// disparen dos descargas de whatsapp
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

// Guardar apunta la metadata de un adjunto recien llegado. no descarga.
func (s *ServicioMedia) Guardar(ctx context.Context, m modelos.Media) error {
	if s == nil || s.Repo == nil {
		return nil
	}
	if err := s.Repo.Guardar(ctx, m); err != nil {
		// una tabla que no existe no debe tumbar la ingesta del mensaje: el
		// texto sigue siendo valido aunque el adjunto no se pueda guardar
		if repositorios.EsNoExiste(err) {
			slog.Warn("wa_media no existe; el adjunto se pierde", "error", err)
			return nil
		}
		return err
	}
	return nil
}

// Abrir devuelve los bytes de un adjunto, bajandolos si hace falta.
//
// devuelve tambien la metadata para que el controlador ponga el Content-Type.
func (s *ServicioMedia) Abrir(ctx context.Context, chatJID, msgID string) (modelos.Media, error) {
	m, err := s.Repo.De(ctx, chatJID, msgID)
	if err != nil {
		return modelos.Media{}, err
	}

	// ya esta descargado: se sirve de la base sin tocar whatsapp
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
		// si no se pudo guardar, igual se devuelve: el usuario ve su foto y
		// se reintenta la proxima vez
		slog.Warn("no pude guardar los bytes del adjunto", "error", err, "msg", msgID)
	}

	m.Contenido = datos
	if m.Tamano == 0 {
		m.Tamano = int64(len(datos))
	}
	return m, nil
}

// Precargar baja los adjuntos pendientes mas recientes que quepan en el
// limite. es opcional: sirve para que la primera foto que abres ya este.
//
// devuelve cuantos bajo. no falla por un archivo suelto: sigue con el resto.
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
			// el proto ya no esta en memoria: normal al arrancar. no es un
			// error que deba aparecer como tal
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

// PendientesPorBajar dice cuantos adjuntos hay sin bytes, para el estado.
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
