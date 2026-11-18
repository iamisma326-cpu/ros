package servicios_test

import (
	"testing"
	"time"

	"ros/backend/interno/servicios"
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
		"",
		"cada rato",
		"* * *",
		"* * * * * *",
		"60 * * * *",
		"0 25 * * *",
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

func TestProximaTocaRespetaZona(t *testing.T) {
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

func TestAtrasoMaximoEs10Minutos(t *testing.T) {
	if servicios.AtrasoMaximo != 10*time.Minute {
		t.Errorf("atraso maximo=%s, el plan pide 10m", servicios.AtrasoMaximo)
	}
}

func TestCronEsDeCincoCampos(t *testing.T) {
	if err := servicios.ValidarCron("0 0 8 * * *"); err == nil {
		t.Error("se acepto un cron de 6 campos")
	}
}
