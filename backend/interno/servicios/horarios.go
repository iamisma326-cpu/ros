package servicios

import (
	"strings"
	"time"

	"ros/backend/interno/modelos"
)

// El horario de atención.
//
// Se evalúa antes que cualquier regla o disparador: si el negocio está
// cerrado, no importa qué agente tocaría ni qué palabra dijo el cliente.
// Fuera de horario el agente manda el mensaje que escribió el dueño y calla.

// CerradoAhora dice si el negocio está cerrado en ese instante, y por qué.
//
// La franja puede cruzar la medianoche (22:00 a 06:00): en ese caso «dentro»
// significa después de las 22 o antes de las 6, no lo contrario.
func CerradoAhora(h modelos.HorarioDeAtencion, ahora time.Time) (bool, string) {
	if !h.Activo {
		return false, ""
	}
	if strings.TrimSpace(h.Mensaje) == "" {
		// sin mensaje, cerrar sería dejar al cliente hablando solo
		return false, ""
	}

	lugar, err := time.LoadLocation(h.Zona)
	if err != nil {
		lugar = time.UTC
	}
	local := ahora.In(lugar)

	dia := int(local.Weekday())
	dentroDelDia := false
	for _, d := range h.Dias {
		if d == dia {
			dentroDelDia = true
			break
		}
	}

	desde, okDesde := horaDelDia(h.Desde)
	hasta, okHasta := horaDelDia(h.Hasta)
	if !okDesde || !okHasta {
		return false, ""
	}
	ahoraMin := local.Hour()*60 + local.Minute()

	var dentro bool
	switch {
	case desde == hasta:
		dentro = true
	case desde < hasta:
		dentro = ahoraMin >= desde && ahoraMin < hasta
	default: // cruza la medianoche
		dentro = ahoraMin >= desde || ahoraMin < hasta
	}

	if dentroDelDia && dentro {
		return false, ""
	}
	return true, "fuera de horario de atención"
}
