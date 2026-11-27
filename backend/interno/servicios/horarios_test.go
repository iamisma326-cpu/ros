package servicios

import (
	"testing"
	"time"

	"ros/backend/interno/modelos"
)

// El horario decide si el agente contesta o manda el aviso de cerrado. Es
// aritmética de minutos y días, y por eso mismo es donde se cuelan los errores:
// una franja que cruza la medianoche se lee al revés con facilidad.

func horario(dias []int, desde, hasta string) modelos.HorarioDeAtencion {
	return modelos.HorarioDeAtencion{
		Activo: true, Zona: "America/Lima", Dias: dias,
		Desde: desde, Hasta: hasta, Mensaje: "Estamos cerrados, te escribimos mañana.",
	}
}

func TestElHorarioNormalAbreYcierra(t *testing.T) {
	h := horario([]int{1, 2, 3, 4, 5}, "09:00", "18:00") // lunes a viernes

	// miércoles 27 de mayo de 2026, 12:00 en Lima (UTC-5)
	dentro := time.Date(2026, 5, 27, 17, 0, 0, 0, time.UTC)
	if cerrado, _ := CerradoAhora(h, dentro); cerrado {
		t.Fatal("a las 12:00 de un miércoles el negocio está abierto")
	}

	fuera := time.Date(2026, 5, 27, 2, 0, 0, 0, time.UTC) // 21:00 en Lima
	if cerrado, motivo := CerradoAhora(h, fuera); !cerrado || motivo == "" {
		t.Fatalf("a las 21:00 tendría que estar cerrado: cerrado=%v motivo=%q", cerrado, motivo)
	}

	// domingo: no está en los días, cerrado aunque sean las 12:00
	domingo := time.Date(2026, 5, 31, 17, 0, 0, 0, time.UTC)
	if cerrado, _ := CerradoAhora(h, domingo); !cerrado {
		t.Fatal("el domingo no se atiende")
	}
}

func TestLaFranjaQueCruzaLaMedianoche(t *testing.T) {
	// turno de noche: 22:00 a 06:00, todos los días
	h := horario([]int{0, 1, 2, 3, 4, 5, 6}, "22:00", "06:00")

	// 23:00 en Lima: dentro
	dentro := time.Date(2026, 5, 28, 4, 0, 0, 0, time.UTC)
	if cerrado, _ := CerradoAhora(h, dentro); cerrado {
		t.Fatal("a las 23:00 el turno de noche está abierto")
	}

	// 03:00 en Lima: dentro, aunque sea de madrugada
	madrugada := time.Date(2026, 5, 28, 8, 0, 0, 0, time.UTC)
	if cerrado, _ := CerradoAhora(h, madrugada); cerrado {
		t.Fatal("a las 03:00 el turno de noche sigue abierto")
	}

	// 12:00 en Lima: fuera
	mediodia := time.Date(2026, 5, 28, 17, 0, 0, 0, time.UTC)
	if cerrado, _ := CerradoAhora(h, mediodia); !cerrado {
		t.Fatal("a las 12:00 el turno de noche está cerrado")
	}
}

func TestSinMensajeNoSeCierra(t *testing.T) {
	h := horario([]int{1}, "09:00", "10:00")
	h.Mensaje = "   "

	domingo := time.Date(2026, 5, 31, 17, 0, 0, 0, time.UTC)
	if cerrado, _ := CerradoAhora(h, domingo); cerrado {
		t.Fatal("sin mensaje de fuera de horario no se puede cerrar: el cliente quedaría solo")
	}

	h.Activo = false
	if cerrado, _ := CerradoAhora(h, domingo); cerrado {
		t.Fatal("un horario desactivado no cierra nada")
	}
}
