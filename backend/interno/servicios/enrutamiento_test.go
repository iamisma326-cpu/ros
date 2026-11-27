package servicios

import (
	"testing"
	"time"

	"ros/backend/interno/modelos"
)

// Las condiciones de una regla: texto, etiqueta, día y franja horaria. Son
// deterministas, así que se prueban enteras sin base de datos.

func horaDe(t *testing.T, valor string) time.Time {
	t.Helper()
	momento, err := time.Parse(time.RFC3339, valor)
	if err != nil {
		t.Fatalf("hora invalida %q: %v", valor, err)
	}
	return momento
}

func TestLaFranjaHoraria(t *testing.T) {
	// 2026-11-27 es viernes.
	viernesManana := horaDe(t, "2026-11-27T10:00:00-05:00")
	viernesNoche := horaDe(t, "2026-11-27T23:30:00-05:00")
	viernesMadrugada := horaDe(t, "2026-11-27T02:00:00-05:00")

	regla := modelos.ReglaDeEnrutador{Desde: "09:00", Hasta: "18:00", Zona: "America/Lima"}
	if !dentroDeLaFranja(regla, viernesManana) {
		t.Error("a las 10:00 tiene que estar dentro de 09:00-18:00")
	}
	if dentroDeLaFranja(regla, viernesNoche) {
		t.Error("a las 23:30 no puede estar dentro de 09:00-18:00")
	}

	// una ventana que cruza la medianoche
	noche := modelos.ReglaDeEnrutador{Desde: "22:00", Hasta: "06:00", Zona: "America/Lima"}
	if !dentroDeLaFranja(noche, viernesNoche) {
		t.Error("a las 23:30 tiene que estar dentro de 22:00-06:00")
	}
	if !dentroDeLaFranja(noche, viernesMadrugada) {
		t.Error("a las 02:00 tiene que estar dentro de 22:00-06:00")
	}
	if dentroDeLaFranja(noche, viernesManana) {
		t.Error("a las 10:00 no puede estar dentro de 22:00-06:00")
	}

	// sin horas, siempre
	if !dentroDeLaFranja(modelos.ReglaDeEnrutador{}, viernesNoche) {
		t.Error("una regla sin horario aplica a cualquier hora")
	}
}

func TestLosDiasDeLaSemana(t *testing.T) {
	viernes := horaDe(t, "2026-11-27T10:00:00-05:00")
	sabado := horaDe(t, "2026-11-28T10:00:00-05:00")

	soloFinde := modelos.ReglaDeEnrutador{Dias: []int{6, 0}} // sábado y domingo
	if dentroDeLaFranja(soloFinde, viernes) {
		t.Error("un viernes no entra en una regla de fin de semana")
	}
	if !dentroDeLaFranja(soloFinde, sabado) {
		t.Error("un sábado sí entra")
	}
}

func TestLaReglaCoincidePorTextoYEtiqueta(t *testing.T) {
	ahora := horaDe(t, "2026-11-27T10:00:00-05:00")

	facturacion := modelos.ReglaDeEnrutador{PalabrasClave: []string{"factura", "cobro"}}
	if !reglaCoincide(facturacion, "necesito la factura de octubre", nil, ahora) {
		t.Error("«factura» tiene que activar la regla")
	}
	if reglaCoincide(facturacion, "hola, ¿cómo están?", nil, ahora) {
		t.Error("un saludo no activa la regla")
	}

	porEtiqueta := modelos.ReglaDeEnrutador{Etiquetas: []string{"moroso"}}
	if !reglaCoincide(porEtiqueta, "buenas", []string{"Moroso"}, ahora) {
		t.Error("la etiqueta tiene que coincidir sin importar mayúsculas")
	}

	// una regla sin condiciones es «todo lo que no encajó antes»
	if !reglaCoincide(modelos.ReglaDeEnrutador{}, "cualquier cosa", nil, ahora) {
		t.Error("una regla sin condiciones aplica a todo")
	}
}
