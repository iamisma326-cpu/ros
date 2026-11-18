package servicios_test

import (
	"context"
	"net"
	"strings"
	"testing"

	"ros/backend/interno/servicios"
)

func TestLasIPsInternasNoSonPublicas(t *testing.T) {
	internas := []string{
		"127.0.0.1",
		"127.1.2.3",
		"10.1.2.3",
		"172.16.0.1",
		"172.31.255.254",
		"192.168.1.1",
		"169.254.169.254",
		"0.0.0.0",
		"100.64.0.1",
		"::1",
		"fd00::1",
		"fe80::1",
		"::ffff:10.0.0.1",
		"::ffff:169.254.169.254",
		"::ffff:127.0.0.1",
	}

	for _, cruda := range internas {
		ip := net.ParseIP(cruda)
		if ip == nil {
			t.Fatalf("no pude parsear %q", cruda)
		}
		if servicios.IPEsPublica(ip) {
			t.Errorf("%s se considero publica y es interna", cruda)
		}
	}
}

func TestIPv4MapeadaNoSaltaElFiltro(t *testing.T) {
	for _, cruda := range []string{"::ffff:10.0.0.1", "::ffff:127.0.0.1", "::ffff:169.254.169.254"} {
		if servicios.IPEsPublica(net.ParseIP(cruda)) {
			t.Errorf("%s paso el filtro siendo interna", cruda)
		}
	}
	if !servicios.IPEsPublica(net.ParseIP("::ffff:8.8.8.8")) {
		t.Error("8.8.8.8 mapeada se bloqueo")
	}
}

func TestLasIPsPublicasSiLoSon(t *testing.T) {
	publicas := []string{"8.8.8.8", "1.1.1.1", "142.250.0.1", "2001:4860:4860::8888"}

	for _, cruda := range publicas {
		ip := net.ParseIP(cruda)
		if !servicios.IPEsPublica(ip) {
			t.Errorf("%s se bloqueo y es publica", cruda)
		}
	}
}

func TestMetadataDeLaNubeSeRechaza(t *testing.T) {
	_, err := servicios.ResolverValida(context.Background(), "169.254.169.254")
	if err == nil {
		t.Fatal("se acepto la ip de metadata")
	}
	if !strings.Contains(err.Error(), "no publica") {
		t.Errorf("el error no lo explica: %v", err)
	}
}

func TestLocalhostSeRechaza(t *testing.T) {
	for _, host := range []string{"localhost", "127.0.0.1"} {
		if _, err := servicios.ResolverValida(context.Background(), host); err == nil {
			t.Errorf("se acepto %q", host)
		}
	}
}

func TestSoloHTTPS(t *testing.T) {
	for _, cruda := range []string{
		"http://mcp.notion.com/mcp",
		"ftp://ejemplo.com",
		"file:///etc/passwd",
	} {
		if _, err := servicios.URLPublicaValida(context.Background(), cruda); err == nil {
			t.Errorf("se acepto el esquema de %q", cruda)
		}
	}
}

func TestUnEndpointInternoPorHTTPSSigueRechazado(t *testing.T) {
	if _, err := servicios.URLPublicaValida(context.Background(), "https://127.0.0.1/mcp"); err == nil {
		t.Fatal("se acepto https contra loopback")
	}
	if _, err := servicios.URLPublicaValida(context.Background(), "https://169.254.169.254/latest/meta-data"); err == nil {
		t.Fatal("se acepto https contra la metadata")
	}
}

func TestElStateEsAleatorioYUnico(t *testing.T) {
	vistos := map[string]bool{}
	for i := 0; i < 50; i++ {
		s, err := servicios.NuevoState()
		if err != nil {
			t.Fatal(err)
		}
		if vistos[s] {
			t.Fatalf("state repetido: %q", s)
		}
		vistos[s] = true
		if len(s) != 43 {
			t.Errorf("el state mide %d caracteres, esperaba 43", len(s))
		}
	}
}

func TestElDesafioPKCEConcurrda(t *testing.T) {
	verificador := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	esperado := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"

	if got := servicios.DesafioPKCE(verificador); got != esperado {
		t.Errorf("desafio pkce:\nesperaba %q\nobtuve   %q", esperado, got)
	}
}

func TestElVerificadorTieneElTamanioQuePideRFC7636(t *testing.T) {
	v, err := servicios.NuevoVerificadorPKCE()
	if err != nil {
		t.Fatal(err)
	}
	if len(v) < 43 || len(v) > 128 {
		t.Errorf("el verificador mide %d, rfc 7636 pide 43-128", len(v))
	}
}
