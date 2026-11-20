package servicios

import (
	"context"
	"errors"
	"strings"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// La ficha del contacto: lo que se ve, lo que se puede editar y lo que se puede
// hacer con ella. Las reglas de verdad ("se le puede escribir?") viven en
// optout.go y son funciones puras; aqui solo se leen los datos y se aplican.

var (
	ErrTelefonoInvalido = errors.New("el telefono tiene que ir en formato E.164, por ejemplo +51999888777")
	ErrSinDireccion     = errors.New("hace falta el jid del contacto")
)

type ServicioContactos struct {
	Repo     *repositorios.RepoContactos
	Negocios *repositorios.RepoVentas
	Mensajes *repositorios.RepoMensajes
	OwnerID  string
}

func NuevoServicioContactos(repo *repositorios.RepoContactos, negocios *repositorios.RepoVentas, mensajes *repositorios.RepoMensajes, ownerID string) *ServicioContactos {
	return &ServicioContactos{Repo: repo, Negocios: negocios, Mensajes: mensajes, OwnerID: ownerID}
}

func (s *ServicioContactos) dueno() string {
	if s == nil || s.OwnerID == "" {
		return "dueno"
	}
	return s.OwnerID
}

// FichaContacto es la vista 360: quien es, que se le vendio, que se le anoto y
// si se le puede escribir. Todo junto porque en la pantalla se lee junto.
type FichaContacto struct {
	Contacto       repositorios.Contacto
	Negocios       []repositorios.Negocio
	Actividades    []repositorios.Actividad
	Mensajes       []modelos.Mensaje
	PuedeResponder bool
	MotivoDelVeto  string
}

func (s *ServicioContactos) Ficha(ctx context.Context, jid string) (FichaContacto, error) {
	if strings.TrimSpace(jid) == "" {
		return FichaContacto{}, ErrSinDireccion
	}

	contacto, err := s.Repo.Asegurar(ctx, jid)
	if err != nil {
		return FichaContacto{}, err
	}

	ficha := FichaContacto{Contacto: contacto}

	if s.Negocios != nil {
		if ficha.Negocios, err = s.Negocios.DelContacto(ctx, s.dueno(), jid); err != nil {
			return FichaContacto{}, err
		}
		if ficha.Actividades, err = s.Negocios.ActividadesDelContacto(ctx, s.dueno(), jid, 50); err != nil {
			return FichaContacto{}, err
		}
	}

	if s.Mensajes != nil {
		if ficha.Mensajes, err = s.Mensajes.Hilo(ctx, jid, 30); err != nil {
			return FichaContacto{}, err
		}
	}

	ficha.PuedeResponder, ficha.MotivoDelVeto = PuedeResponder(paraDecidir(contacto))
	return ficha, nil
}

func (s *ServicioContactos) Actualizar(ctx context.Context, jid string, cambio repositorios.CambioContacto) (repositorios.Contacto, error) {
	if cambio.Numero != nil {
		numero := strings.TrimSpace(*cambio.Numero)
		if numero == "" {
			cambio.Numero = &numero
		} else {
			if !TelefonoE164Valido(numero) {
				return repositorios.Contacto{}, ErrTelefonoInvalido
			}
			cambio.Numero = &numero
		}
	}
	if cambio.Nombre != nil {
		nombre := strings.TrimSpace(*cambio.Nombre)
		cambio.Nombre = &nombre
	}
	if cambio.Alias != nil {
		alias := strings.TrimSpace(*cambio.Alias)
		cambio.Alias = &alias
	}
	return s.Repo.Actualizar(ctx, jid, cambio)
}

// PuedeEscribir es el veto aplicado a una conversacion. La usan send_message y,
// en la fase 6, la preparacion de cada envio: una sola funcion, dos llamadas.
func (s *ServicioContactos) PuedeEscribir(ctx context.Context, jid string) (bool, string) {
	contacto, err := s.Repo.PorJID(ctx, jid)
	if err != nil {
		// si no hay ficha todavia no hay veto que aplicar: el chat existe y se
		// puede contestar. Crear la ficha aqui seria un efecto secundario caro
		// en un camino que solo pregunta.
		if errors.Is(err, repositorios.ErrContactoNoExiste) {
			return PuedeResponder(ContactoParaDecidir{JID: jid})
		}
		return true, ""
	}
	return PuedeResponder(paraDecidir(contacto))
}

func paraDecidir(c repositorios.Contacto) ContactoParaDecidir {
	return ContactoParaDecidir{
		JID:       c.JID,
		Telefono:  c.Numero,
		Bloqueado: c.Bloqueado,
		Recusa:    c.Recusa,
	}
}
