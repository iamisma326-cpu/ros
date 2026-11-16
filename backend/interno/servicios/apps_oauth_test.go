package servicios_test

import (
	"context"
	"net"
	"strings"
	"testing"

	"crm-wa/backend/interno/servicios"
)

// TestLasIPsInternasNoSonPublicas cubre el riesgo de ssrf del §16.4.
//
// 169.254.169.254 no es un ejemplo teorico: es el servicio de metadata de
// aws/gcp/azure, y es lo primero que se intenta cuando alguien puede elegir una
// url. en railway tiene la misma pinta.
func TestLasIPsInternasNoSonPublicas(t *testing.T) {
	internas := []string{
		"127.0.0.1",              // loopback
		"127.1.2.3",              // loopback, otro byte
		"10.1.2.3",               // privada
		"172.16.0.1",             // privada
		"172.31.255.254",         // borde alto de la privada
		"192.168.1.1",            // privada domestica
		"169.254.169.254",        // metadata de la nube
		"0.0.0.0",                // "esta red"
		"100.64.0.1",             // carrier-grade nat
		"::1",                    // loopback v6
		"fd00::1",                // unique-local v6
		"fe80::1",                // link-local v6
		"::ffff:10.0.0.1",        // ipv4 privada mapeada en v6
		"::ffff:169.254.169.254", // la metadata, mapeada
		"::ffff:127.0.0.1",       // loopback mapeado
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

// TestIPv4MapeadaNoSaltaElFiltro: ::ffff:10.0.0.1 es 10.0.0.1.
//
// sin normalizar con To4() el rango 10.0.0.0/8 no la ve y la comprobacion pasa
// sin bloquear nada. lo encontre porque el test de las publicas fallo.
func TestIPv4MapeadaNoSaltaElFiltro(t *testing.T) {
	for _, cruda := range []string{"::ffff:10.0.0.1", "::ffff:127.0.0.1", "::ffff:169.254.169.254"} {
		if servicios.IPEsPublica(net.ParseIP(cruda)) {
			t.Errorf("%s paso el filtro siendo interna", cruda)
		}
	}
	// y una publica mapeada sigue siendo publica
	if !servicios.IPEsPublica(net.ParseIP("::ffff:8.8.8.8")) {
		t.Error("8.8.8.8 mapeada se bloqueo")
	}
}

// TestLasIPsPublicasSiLoSon: no bloquear de mas.
func TestLasIPsPublicasSiLoSon(t *testing.T) {
	publicas := []string{"8.8.8.8", "1.1.1.1", "142.250.0.1", "2001:4860:4860::8888"}

	for _, cruda := range publicas {
		ip := net.ParseIP(cruda)
		if !servicios.IPEsPublica(ip) {
			t.Errorf("%s se bloqueo y es publica", cruda)
		}
	}
}

// TestMetadataDeLaNubeSeRechaza por el nombre: es el ataque tipico.
func TestMetadataDeLaNubeSeRechaza(t *testing.T) {
	_, err := servicios.ResolverValida(context.Background(), "169.254.169.254")
	if err == nil {
		t.Fatal("se acepto la ip de metadata")
	}
	if !strings.Contains(err.Error(), "no publica") {
		t.Errorf("el error no lo explica: %v", err)
	}
}

// TestLocalhostSeRechaza tanto por nombre como por ip.
func TestLocalhostSeRechaza(t *testing.T) {
	for _, host := range []string{"localhost", "127.0.0.1"} {
		if _, err := servicios.ResolverValida(context.Background(), host); err == nil {
			t.Errorf("se acepto %q", host)
		}
	}
}

// TestSoloHTTPS: los tokens no viajan en claro.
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

// TestUnEndpointInternoPorHTTPSSigueRechazado: el https no basta.
func TestUnEndpointInternoPorHTTPSSigueRechazado(t *testing.T) {
	if _, err := servicios.URLPublicaValida(context.Background(), "https://127.0.0.1/mcp"); err == nil {
		t.Fatal("se acepto https contra loopback")
	}
	if _, err := servicios.URLPublicaValida(context.Background(), "https://169.254.169.254/latest/meta-data"); err == nil {
		t.Fatal("se acepto https contra la metadata")
	}
}

// TestElStateEsAleatorioYUnico: reutilizarlo seria csrf.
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
		// 32 bytes en base64url sin relleno son 43 caracteres
		if len(s) != 43 {
			t.Errorf("el state mide %d caracteres, esperaba 43", len(s))
		}
	}
}

// TestElDesafioPKCEConcurrda: s256 sobre el verificador.
func TestElDesafioPKCEConcurrda(t *testing.T) {
	// valor de ejemplo de rfc 7636 apendice b
	verificador := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	esperado := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"

	if got := servicios.DesafioPKCE(verificador); got != esperado {
		t.Errorf("desafio pkce:\nesperaba %q\nobtuve   %q", esperado, got)
	}
}

// TestElVerificadorTieneElTamanioQuePideRFC7636: entre 43 y 128.
func TestElVerificadorTieneElTamanioQuePideRFC7636(t *testing.T) {
	v, err := servicios.NuevoVerificadorPKCE()
	if err != nil {
		t.Fatal(err)
	}
	if len(v) < 43 || len(v) > 128 {
		t.Errorf("el verificador mide %d, rfc 7636 pide 43-128", len(v))
	}
}
