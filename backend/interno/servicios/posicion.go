package servicios

import (
	"math"
	"strconv"
	"strings"
)

// la posicion de una tarjeta dentro de su etapa. la columna es numeric en la
// base, asi que moverse entre dos vecinos es un promedio y no una reescritura
// de toda la columna.
//
// el paso es 1000 para que la posicion se lea como "mil, dos mil" al mirar la
// base y para que promediar muchas veces seguidas no llegue al limite de
// precision antes de tiempo.

const (
	// PasoDePosicion es el hueco entre dos tarjetas creadas de cero.
	PasoDePosicion = 1000.0
	// MaximoDeDecimales es cuando se deja de promediar y se rebalancea la
	// columna. mas alla, dos tarjetas distintas empiezan a compartir posicion.
	MaximoDeDecimales = 20
)

// PuntoMedio devuelve la posicion entre dos vecinos. El segundo valor dice si
// la operacion salio: false significa "no hay hueco, rebalancea la columna".
func PuntoMedio(anterior, siguiente *float64) (float64, bool) {
	switch {
	case anterior == nil && siguiente == nil:
		return PasoDePosicion, true
	case anterior == nil:
		return *siguiente - PasoDePosicion, true
	case siguiente == nil:
		return *anterior + PasoDePosicion, true
	}
	if *anterior == *siguiente {
		return 0, false
	}
	medio := (*anterior + *siguiente) / 2
	if medio == *anterior || medio == *siguiente {
		return 0, false
	}
	if PrecisionFraccionaria(medio) > MaximoDeDecimales {
		return 0, false
	}
	return medio, true
}

// PosicionDeEntrada es donde nace una tarjeta que llega a una etapa: UN paso
// por encima de la primera. quien llega por ultimo es quien se mira primero,
// y no hay que reescribir la posicion de ninguna tarjeta existente.
func PosicionDeEntrada(primera *float64) float64 {
	posicion, _ := PuntoMedio(nil, primera)
	return posicion
}

// PrecisionFraccionaria cuenta los decimales de un numero, que es lo que dice
// si dos posiciones distintas siguen siendo distinguibles.
func PrecisionFraccionaria(n float64) int {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return MaximoDeDecimales + 1
	}
	texto := strconv.FormatFloat(n, 'f', -1, 64)
	if i := strings.IndexByte(texto, 'e'); i >= 0 {
		return 0
	}
	punto := strings.IndexByte(texto, '.')
	if punto < 0 {
		return 0
	}
	return len(texto) - punto - 1
}
