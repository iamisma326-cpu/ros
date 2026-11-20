package servicios_test

import (
	"testing"

	"ros/backend/interno/servicios"
)

func flotante(v float64) *float64 { return &v }

func TestPuntoMedio(t *testing.T) {
	casos := []struct {
		nombre    string
		anterior  *float64
		siguiente *float64
		esperado  float64
		hay       bool
	}{
		{"etapa vacia", nil, nil, 1000, true},
		{"arriba de la primera", nil, flotante(1000), 0, true},
		{"al final", flotante(3000), nil, 4000, true},
		{"entre dos", flotante(1000), flotante(2000), 1500, true},
		{"sin hueco", flotante(1000), flotante(1000), 0, false},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			posicion, hay := servicios.PuntoMedio(caso.anterior, caso.siguiente)
			if hay != caso.hay {
				t.Fatalf("hay = %v, esperaba %v", hay, caso.hay)
			}
			if hay && posicion != caso.esperado {
				t.Fatalf("posicion = %v, esperaba %v", posicion, caso.esperado)
			}
		})
	}
}

// promediar muchas veces seguidas tiene que rendirse antes de que dos tarjetas
// distintas compartan posicion: ahi no hay orden posible.
func TestPuntoMedioSeRindeAntesDePerderPrecision(t *testing.T) {
	anterior, siguiente := flotante(1000), flotante(1001)
	for i := 0; i < 100; i++ {
		medio, hay := servicios.PuntoMedio(anterior, siguiente)
		if !hay {
			return
		}
		anterior = &medio
	}
	t.Fatal("promediar cien veces nunca se rindio: la posicion pierde precision en silencio")
}

func TestPosicionDeEntradaQuedaArriba(t *testing.T) {
	if posicion := servicios.PosicionDeEntrada(nil); posicion != 1000 {
		t.Fatalf("etapa vacia = %v, esperaba 1000", posicion)
	}
	primera := flotante(1000)
	if posicion := servicios.PosicionDeEntrada(primera); posicion >= *primera {
		t.Fatalf("la entrada (%v) tiene que quedar por encima de la primera (%v)", posicion, *primera)
	}
}

func TestPrecisionFraccionaria(t *testing.T) {
	casos := map[float64]int{1000: 0, 1500: 0, 1500.5: 1, 0.125: 3}
	for numero, esperado := range casos {
		if obtenido := servicios.PrecisionFraccionaria(numero); obtenido != esperado {
			t.Errorf("PrecisionFraccionaria(%v) = %d, esperaba %d", numero, obtenido, esperado)
		}
	}
}
