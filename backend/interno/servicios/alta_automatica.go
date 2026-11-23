package servicios

import (
	"context"
	"errors"
	"strings"
	"time"

	"ros/backend/interno/repositorios"
)

// La regla que convierte una conversacion en un negocio.
//
// Es la pieza que hace que el CRM no dependa de que alguien se acuerde de crear
// la tarjeta: entra el primer mensaje de un numero nuevo y el negocio aparece en
// la etapa de entrada. Deterministico, sin modelo de lenguaje de por medio: si
// la decision dependiera del LLM, dos mensajes iguales podrian dar resultados
// distintos y nadie sabria explicar por que hay (o falta) una tarjeta.
//
// Los rechazos importan tanto como las altas. Un automatismo que hace las cosas
// y calla cuando no las hace es indistinguible de uno roto, asi que cada "no" se
// devuelve con su motivo y se registra en el log.

const (
	MotivoGrupo     = "grupo"
	MotivoOptout    = "optout"
	MotivoYaAbierto = "ya_abierto"
)

type Decision struct {
	Crear  bool
	Motivo string
}

// DecidirAlta es pura: recibe lo que ya se leyo y decide. Sin base de datos y
// sin efectos, para poder probarla con una tabla de casos.
func DecidirAlta(chatJID string, bloqueado bool, recusa *time.Time, negocioAbierto bool) Decision {
	switch {
	case !EsChatDePersona(chatJID):
		return Decision{Motivo: MotivoGrupo}
	case bloqueado, recusa != nil:
		return Decision{Motivo: MotivoOptout}
	case negocioAbierto:
		return Decision{Motivo: MotivoYaAbierto}
	default:
		return Decision{Crear: true}
	}
}

type ServicioAlta struct {
	Ventas    *ServicioVentas
	Contactos *repositorios.RepoContactos
	Negocios  *repositorios.RepoVentas
}

func NuevoServicioAlta(ventas *ServicioVentas, contactos *repositorios.RepoContactos, negocios *repositorios.RepoVentas) *ServicioAlta {
	return &ServicioAlta{Ventas: ventas, Contactos: contactos, Negocios: negocios}
}

// Ocuparse aplica la regla al chat del que llego un mensaje. Es idempotente: si
// ya hay negocio abierto no crea otro, asi que se puede llamar en cada mensaje
// entrante sin miedo y se arregla sola si una vez fallo.
func (s *ServicioAlta) Ocuparse(ctx context.Context, chatJID string) (Decision, error) {
	if s == nil || s.Ventas == nil || s.Negocios == nil {
		return Decision{}, nil
	}

	var contacto repositorios.Contacto
	if s.Contactos != nil {
		c, err := s.Contactos.PorJID(ctx, chatJID)
		if err != nil && !errors.Is(err, repositorios.ErrContactoNoExiste) {
			return Decision{}, err
		}
		contacto = c
	}

	_, abierto, err := s.Negocios.NegocioAbiertoDe(ctx, s.Ventas.dueno(), chatJID)
	if err != nil {
		return Decision{}, err
	}

	decision := DecidirAlta(chatJID, contacto.Bloqueado, contacto.Recusa, abierto)
	if !decision.Crear {
		return decision, nil
	}

	origen := "whatsapp"
	if strings.HasPrefix(chatJID, "telegram:") {
		origen = "telegram"
	}
	if _, err := s.Ventas.Crear(ctx, EntradaNegocio{
		ContactoJID: chatJID,
		Origen:      origen,
	}); err != nil {
		return Decision{}, err
	}
	return decision, nil
}
