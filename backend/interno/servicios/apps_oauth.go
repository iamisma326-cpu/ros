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

var ErrEndpointNoPublico = errors.New("el endpoint apunta a una direccion no publica")

var rangosInternos = []string{
	"127.0.0.0/8",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"169.254.0.0/16",
	"0.0.0.0/8",
	"100.64.0.0/10",
	"192.0.2.0/24",
	"198.18.0.0/15",
	"::1/128",
	"fc00::/7",
	"fe80::/10",
}

var redesInternas []*net.IPNet

func init() {
	for _, c := range rangosInternos {
		_, red, err := net.ParseCIDR(c)
		if err != nil {
			panic("cidr invalido en rangosInternos: " + c)
		}
		redesInternas = append(redesInternas, red)
	}
}

func IPEsPublica(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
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

func ResolverValida(ctx context.Context, host string) (net.IP, error) {
	if host == "" {
		return nil, errors.New("el host esta vacio")
	}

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
			return nil, fmt.Errorf("%w: %q resuelve a %s", ErrEndpointNoPublico, host, r.IP)
		}
	}
	return ips[0].IP, nil
}

func URLPublicaValida(ctx context.Context, cruda string) (*url.URL, error) {
	u, err := url.Parse(cruda)
	if err != nil {
		return nil, fmt.Errorf("url invalida: %w", err)
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("solo se admite https, no %q", u.Scheme)
	}
	if _, err := ResolverValida(ctx, u.Hostname()); err != nil {
		return nil, err
	}
	return u, nil
}

func NuevoState() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func NuevoVerificadorPKCE() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func DesafioPKCE(verificador string) string {
	sum := sha256.Sum256([]byte(verificador))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

const VidaDelState = 15 * time.Minute

func AvisarEndpointRechazado(host string, err error) {
	slog.Warn("endpoint rechazado por ssrf", "host", host, "error", err)
}
