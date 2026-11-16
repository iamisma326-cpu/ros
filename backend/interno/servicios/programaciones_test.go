// las programaciones, sin base: el cron, la zona y las herramientas.
//
// lo que importa aqui es que un cron malo falle al crear y no de madrugada
// en un log, y que editar con una revision vieja no pise un cambio nuevo.
package servicios_test

import (
	"testing"
	"time"

	"crm-wa/backend/interno/servicios"
)

func TestValidarCronBuenos(t *testing.T) {
	buenos := []string{
		"*/5 * * * *",
		"0 8 * * *",
		"30 9 * * 1-5",
		"0 0 1 * *",
	}
	for _, c := range buenos {
		if err := servicios.ValidarCron(c); err != nil {
			t.Errorf("%q deberia valer: %v", c, err)
		}
	}
}

func TestValidarCronMalos(t *testing.T) {
	malos := []string{
		"",            // vacio
		"cada rato",   // no es cron
		"* * *",       // faltan campos
		"* * * * * *", // 6 campos: los segundos no se aceptan
		"60 * * * *",  // minuto fuera de rango
		"0 25 * * *",  // hora fuera de rango
	}
	for _, c := range malos {
		if err := servicios.ValidarCron(c); err == nil {
			t.Errorf("%q NO deberia valer", c)
		}
	}
}

func TestValidarZona(t *testing.T) {
	if err := servicios.ValidarZona("America/Lima"); err != nil {
		t.Errorf("Lima deberia valer: %v", err)
	}
	for _, z := range []string{"", "Marte/Olympus", "   "} {
		if err := servicios.ValidarZona(z); err == nil {
			t.Errorf("%q NO deberia valer", z)
		}
	}
}

// la proxima se calcula en la zona de la programacion, no en UTC.
func TestProximaTocaRespetaZona(t *testing.T) {
	// 2026-03-10 23:00 en Lima = 2026-03-11 04:00 UTC
	desde := time.Date(2026, 3, 11, 4, 0, 0, 0, time.UTC)

	proxima, err := servicios.ProximaToca("0 8 * * *", "America/Lima", desde)
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}

	lima, _ := time.LoadLocation("America/Lima")
	enLima := proxima.In(lima)
	if enLima.Hour() != 8 || enLima.Minute() != 0 {
		t.Errorf("proxima en lima = %s, queria las 8:00", enLima.Format("15:04"))
	}
	// y es el dia siguiente, porque las 8 de hoy ya pasaron
	if enLima.Day() != 11 {
		t.Errorf("dia=%d, queria 11", enLima.Day())
	}
}

func TestProximaTocaCronRoto(t *testing.T) {
	if _, err := servicios.ProximaToca("no es cron", "America/Lima", time.Now()); err == nil {
		t.Fatal("deberia fallar")
	}
	if _, err := servicios.ProximaToca("0 8 * * *", "Marte/Olympus", time.Now()); err == nil {
		t.Fatal("deberia fallar con zona desconocida")
	}
}

// una programacion que toco hace mucho no se ejecuta: se salta.
func TestAtrasoMaximoEs10Minutos(t *testing.T) {
	if servicios.AtrasoMaximo != 10*time.Minute {
		t.Errorf("atraso maximo=%s, el plan pide 10m", servicios.AtrasoMaximo)
	}
}

// cinco campos, no seis: el plan lo fija y un cambio silencioso romperia las
// expresiones ya guardadas
func TestCronEsDeCincoCampos(t *testing.T) {
	if err := servicios.ValidarCron("0 0 8 * * *"); err == nil {
		t.Error("se acepto un cron de 6 campos")
	}
}
