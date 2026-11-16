// oauth para las apps conectadas: pkce y proteccion ssrf.
//
// la fase 7 tiene dos riesgos que este archivo ataca directamente:
//
//  1. un endpoint manipulado que apunte a la red interna de railway
//     (127.0.0.1, 169.254.169.254, 10/8). por eso no basta con mirar el nombre:
//     se resuelve el dns, se comprueba que la ip es publica y se CONECTA A LA IP,
//     no al nombre, para que un segundo dns no cambie la respuesta.
//
//  2. un `state` reutilizable. 32 bytes aleatorios, un solo uso, 15 minutos.
package servicios

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"time"
)

// ErrEndpointNoPublico se devuelve cuando una url apunta a la red interna.
var ErrEndpointNoPublico = errors.New("el endpoint apunta a una direccion no publica")

// Prefijos de IP que nunca se deben alcanzar desde el servidor.
//
// no es una lista completa de todo lo raro (multicast, reservado), pero cubre
// lo que de verdad se explota: loopback, link-local (metadata de la nube),
// privadas de los tres rangos y unique-local ipv6.
var rangosInternos = []string{
	"127.0.0.0/8",    // loopback
	"10.0.0.0/8",     // privada clase a
	"172.16.0.0/12",  // privada clase b
	"192.168.0.0/16", // privada clase c
	"169.254.0.0/16", // link-local: 169.254.169.254 es la metadata de aws/gcp
	"0.0.0.0/8",      // "esta red"
	"100.64.0.0/10",  // carrier-grade nat
	"192.0.2.0/24",   // documentacion
	"198.18.0.0/15",  // benchmarking
	"::1/128",        // loopback ipv6
	"fc00::/7",       // unique-local ipv6
	"fe80::/10",      // link-local ipv6
}

var redesInternas []*net.IPNet

func init() {
	for _, c := range rangosInternos {
		_, red, err := net.ParseCIDR(c)
		if err != nil {
			// un cidr mal escrito en el codigo es un bug de programacion, no de
			// ejecucion: se nota al arrancar y no en produccion
			panic("cidr invalido en rangosInternos: " + c)
		}
		redesInternas = append(redesInternas, red)
	}
}

// IPEsPublica dice si una ip se puede alcanzar.
func IPEsPublica(ip net.IP) bool {
	if ip == nil {
		return false
	}
	// una ipv4 mapeada en ipv6 (::ffff:10.0.0.1) tiene que mirarse como ipv4:
	// si no, `10.0.0.0/8` no la ve y pasa el filtro
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	// una ip que no es ni v4 ni v6 no se alcanza
	if ip.To16() == nil {
		return false
	}
	for _, red := range redesInternas {
		if red.Contains(ip) {
			return false
		}
	}
	return true
}

// ResolverValida resuelve un host y devuelve la ip a la que conectarse.
//
// devuelve la primera ip publica. si TODAS las respuestas son internas, falla:
// un nombre con una respuesta publica y otra privada es un intento de
// rebinding, y conectarse a la publica no salva de que la siguiente consulta
// devuelva la privada. por eso se conecta a la ip resuelta, no al nombre.
func ResolverValida(ctx context.Context, host string) (net.IP, error) {
	if host == "" {
		return nil, errors.New("el host esta vacio")
	}

	// un host que ya es ip no se resuelve
	if ip := net.ParseIP(host); ip != nil {
		if !IPEsPublica(ip) {
			return nil, fmt.Errorf("%w: %s", ErrEndpointNoPublico, ip)
		}
		return ip, nil
	}

	resolvedor := net.DefaultResolver
	ips, err := resolvedor.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("no pude resolver %q: %w", host, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("%q no resolvio a ninguna direccion", host)
	}

	for _, r := range ips {
		if !IPEsPublica(r.IP) {
			// no se sigue con las demas: si una respuesta es interna, el
			// endpoint no es de fiar
			return nil, fmt.Errorf("%w: %q resuelve a %s", ErrEndpointNoPublico, host, r.IP)
		}
	}
	return ips[0].IP, nil
}

// URLPublicaValida comprueba esquema, host y puerto de una url.
func URLPublicaValida(ctx context.Context, cruda string) (*url.URL, error) {
	u, err := url.Parse(cruda)
	if err != nil {
		return nil, fmt.Errorf("url invalida: %w", err)
	}
	// solo https: los tokens no viajan en claro
	if u.Scheme != "https" {
		return nil, fmt.Errorf("solo se admite https, no %q", u.Scheme)
	}
	if _, err := ResolverValida(ctx, u.Hostname()); err != nil {
		return nil, err
	}
	return u, nil
}

// NuevoState devuelve 32 bytes aleatorios en base64url.
//
// es lo unico que protege el callback, que es publico porque el proveedor no
// manda cookies.
func NuevoState() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NuevoVerificadorPKCE devuelve un verificador de 32 bytes en base64url.
func NuevoVerificadorPKCE() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	// 43 caracteres: dentro del rango que exige rfc 7636 (43-128)
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// DesafioPKCE calcula el code_challenge s256.
func DesafioPKCE(verificador string) string {
	sum := sha256.Sum256([]byte(verificador))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// VidaDelState es cuanto vale un state sin usarse.
const VidaDelState = 15 * time.Minute

// AvisarEndpointRechazado deja constancia sin romper el turno.
//
// un catalogo manipulado es un incidente, no un error de usuario: tiene que
// quedar en el log con el host que se intento.
func AvisarEndpointRechazado(host string, err error) {
	slog.Warn("endpoint rechazado por ssrf", "host", host, "error", err)
}
