package servicios

import (
	"context"
	"strconv"
	"strings"
	"time"

	"ros/backend/interno/modelos"
)

// Los enrutadores: reglas que deciden quién atiende, antes que el agente por
// defecto y antes de los disparadores de los propios agentes.
//
// La diferencia con un disparador es el orden y la intención: una regla es
// una decisión explícita del dueño («si escribe por facturación, esto va a
// Administración»), y puede tener horario, día y etiqueta. Un disparador es
// cómo se presenta un agente.

// reglaCoincide dice si una regla se aplica a este mensaje en este momento.
func reglaCoincide(r modelos.ReglaDeEnrutador, texto string, etiquetas []string, ahora time.Time) bool {
	if !dentroDeLaFranja(r, ahora) {
		return false
	}
	// Sin condiciones de texto la regla es «todo lo que no encaje antes»: es
	// la forma de decir «de 9 a 18 todo va al agente humano».
	if len(r.PalabrasClave) == 0 && len(r.Etiquetas) == 0 {
		return true
	}
	for _, clave := range r.PalabrasClave {
		if contienePalabra(texto, clave) {
			return true
		}
	}
	for _, buscada := range r.Etiquetas {
		objetivo := normalizar(buscada)
		for _, tiene := range etiquetas {
			if normalizar(tiene) == objetivo {
				return true
			}
		}
	}
	return false
}

// dentroDeLaVentana aplica los días y la franja horaria de la regla.
func dentroDeLaFranja(r modelos.ReglaDeEnrutador, ahora time.Time) bool {
	momento := ahora
	if zona := strings.TrimSpace(r.Zona); zona != "" {
		if loc, err := time.LoadLocation(zona); err == nil {
			momento = ahora.In(loc)
		}
	}
	if len(r.Dias) > 0 {
		permitido := false
		for _, d := range r.Dias {
			if int(momento.Weekday()) == d {
				permitido = true
				break
			}
		}
		if !permitido {
			return false
		}
	}

	desde, hayDesde := horaDelDia(r.Desde)
	hasta, hayHasta := horaDelDia(r.Hasta)
	if !hayDesde && !hayHasta {
		return true
	}
	// una sola hora escrita es «desde esa hora en adelante».
	if hayDesde && !hayHasta {
		return minutosDe(momento) >= desde
	}
	if !hayDesde {
		return minutosDe(momento) < hasta
	}
	hoy := minutosDe(momento)
	if desde <= hasta {
		return hoy >= desde && hoy < hasta
	}
	// la ventana cruza la medianoche: de 22:00 a 06:00
	return hoy >= desde || hoy < hasta
}

// horaDelDia convierte 'HH:MM' en minutos desde la medianoche.
func horaDelDia(valor string) (int, bool) {
	valor = strings.TrimSpace(valor)
	if valor == "" {
		return 0, false
	}
	partes := strings.SplitN(valor, ":", 2)
	hora, err := strconv.Atoi(strings.TrimSpace(partes[0]))
	if err != nil || hora < 0 || hora > 23 {
		return 0, false
	}
	minutos := 0
	if len(partes) == 2 {
		if m, err := strconv.Atoi(strings.TrimSpace(partes[1])); err == nil && m >= 0 && m <= 59 {
			minutos = m
		}
	}
	return hora*60 + minutos, true
}

func minutosDe(t time.Time) int { return t.Hour()*60 + t.Minute() }

// evaluarReglas aplica los enrutadores. Devuelve el destino del primer
// acierto: un agente, la bandeja de una persona, o nada.
func (s *ServicioAgentes) evaluarReglas(ctx context.Context, texto string,
	etiquetas []string, ahora time.Time) (agenteID int64, pausar bool, aplicada bool, err error) {

	reglas, err := s.Repo.ReglasActivas(ctx, s.OwnerID)
	if err != nil {
		return 0, false, false, err
	}
	for _, regla := range reglas {
		if !reglaCoincide(regla, texto, etiquetas, ahora) {
			continue
		}
		if regla.Pausar {
			return 0, true, true, nil
		}
		if regla.AgenteID != nil {
			return *regla.AgenteID, false, true, nil
		}
	}
	return 0, false, false, nil
}
