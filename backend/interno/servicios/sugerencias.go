package servicios

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
)

// La sugerencia de IA en el compositor.
//
// No es un turno de la conversación: el cliente no escribió nada, el dueño
// está pidiendo «qué le contesto». Por eso la respuesta no se manda y el gasto
// sí se cuenta: el modelo trabajó y el dinero salió.

// Sugerencia es una respuesta propuesta, sin enviar.
type Sugerencia struct {
	Texto         string  `json:"texto"`
	CosteUSD      float64 `json:"costeUSD"`
	TokensEntrada int64   `json:"tokensEntrada"`
	TokensSalida  int64   `json:"tokensSalida"`
	Agente        string  `json:"agente"`
	TurnoID       int64   `json:"turnoId"`
}

// Sugerir propone el próximo mensaje para un chat.
//
// El agente es el que atiende ese chat; si la conversación no tiene agente
// asignado se usa el de por defecto, porque el dueño espera el tono del
// negocio y no una sugerencia genérica.
func (s *ServicioAgentes) Sugerir(ctx context.Context, chatJID, transcripcion string) (Sugerencia, error) {
	if s.Repo == nil || s.Armar == nil || s.Hitos == nil {
		return Sugerencia{}, errors.New("no hay agente configurado")
	}
	if strings.TrimSpace(transcripcion) == "" {
		return Sugerencia{}, errors.New("no hay nada que contestar todavía")
	}

	var agente modelos.Agente
	estado, err := s.Repo.ConversacionParaEnrutar(ctx, chatJID)
	switch {
	case err == nil && estado.AgenteID != nil:
		agente, err = s.Repo.PorID(ctx, s.OwnerID, *estado.AgenteID)
	case true:
		agente, err = s.Repo.PorDefecto(ctx, s.OwnerID)
	}
	if err != nil {
		return Sugerencia{}, errors.New("no hay un agente que pueda sugerir")
	}

	version, err := s.Repo.VersionPublicada(ctx, agente.ID)
	if err != nil {
		return Sugerencia{}, ErrVersionNoPublicada
	}

	base := s.Armar()
	if base == nil {
		return Sugerencia{}, errors.New("no hay modelo configurado")
	}
	perfil := &PerfilAgente{AgenteID: agente.ID, Nombre: agente.Nombre, Version: version}
	simulado := base.ConPerfil(perfil)
	// Las herramientas que escriben en el mundo quedan prohibidas: una
	// sugerencia que se manda sola al cliente no es una sugerencia.
	simulado.HerramientasProhibidas = herramientasQueNoSePrueban

	empezado := time.Now()
	res, err := simulado.Ejecutar(ctx, EntradaAgente{
		Instruccion: InstruccionDeSugerencia(transcripcion),
		OwnerID:     s.OwnerID,
		Canal:       modelos.CanalWeb,
	}, canal.NuevoTransporteSimulado())
	if err != nil {
		return Sugerencia{}, err
	}

	sugerencia := Sugerencia{
		Texto:         strings.TrimSpace(res.Respuesta),
		CosteUSD:      res.CosteUSD,
		TokensEntrada: res.TokensEntrada,
		TokensSalida:  res.TokensSalida,
		Agente:        agente.Nombre,
	}

	// Se archiva como turno manual del hilo del chat: el gasto es real y tiene
	// que aparecer en el panel, aunque la respuesta no se haya enviado.
	hilo, err := s.Hitos.HiloDeChat(ctx, s.OwnerID, chatJID)
	if err != nil {
		slog.Warn("no pude archiviar la sugerencia", "chat", chatJID, "error", err)
		return sugerencia, nil
	}
	id, err := s.Repo.GuardarTurnoDeSugerencia(ctx, s.OwnerID, hilo.ID, modelos.TurnoDePrueba{
		AgenteID:      agente.ID,
		VersionID:     version.ID,
		VersionNumero: version.Numero,
		Instruccion:   "sugerencia para el dueño",
		Respuesta:     sugerencia.Texto,
		TokensEntrada: sugerencia.TokensEntrada,
		TokensSalida:  sugerencia.TokensSalida,
		CosteUSD:      sugerencia.CosteUSD,
		LatenciaMs:    int(time.Since(empezado).Milliseconds()),
	})
	if err != nil {
		slog.Warn("no pude archivar la sugerencia", "chat", chatJID, "error", err)
		return sugerencia, nil
	}
	sugerencia.TurnoID = id
	return sugerencia, nil
}
