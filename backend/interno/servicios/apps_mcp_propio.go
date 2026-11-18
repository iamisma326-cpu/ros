package servicios

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

var ErrMCPPropio = errors.New("ese servidor mcp no se puede conectar")

const LargoMaximoEndpoint = 2048

func SlugParaEndpoint(endpoint string) string {
	suma := sha256.Sum256([]byte(strings.TrimSpace(endpoint)))
	return "mcp-" + hex.EncodeToString(suma[:])[:12]
}

func normalizarEndpoint(crudo string) (string, error) {
	endpoint := strings.TrimSpace(crudo)
	if endpoint == "" {
		return "", fmt.Errorf("%w: falta la url del servidor", ErrMCPPropio)
	}
	if len(endpoint) > LargoMaximoEndpoint {
		return "", fmt.Errorf("%w: la url es demasiado larga", ErrMCPPropio)
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("%w: la url no se entiende", ErrMCPPropio)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("%w: tiene que ser https", ErrMCPPropio)
	}
	if u.Host == "" {
		return "", fmt.Errorf("%w: la url no tiene servidor", ErrMCPPropio)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%w: la url no puede llevar ? ni #", ErrMCPPropio)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: la url no puede llevar usuario ni contraseña", ErrMCPPropio)
	}
	return u.String(), nil
}

func primerNombre(nombre, respaldo string) string {
	if recortado := strings.TrimSpace(nombre); recortado != "" {
		return recortado
	}
	return respaldo
}

func (s *ServicioApps) ConectarMCPPropio(ctx context.Context, ownerID, nombre, endpointCrudo, auth, token string) (modelos.Conexion, error) {
	if !s.Boveda.Configurada() {
		return modelos.Conexion{}, ErrBovedaSinClave
	}

	nombre = strings.TrimSpace(nombre)
	if nombre == "" || len(nombre) > 80 {
		return modelos.Conexion{}, fmt.Errorf("%w: ponle un nombre de 1 a 80 caracteres", ErrMCPPropio)
	}

	endpoint, err := normalizarEndpoint(endpointCrudo)
	if err != nil {
		return modelos.Conexion{}, err
	}

	if !AuthValida(auth) {
		return modelos.Conexion{}, fmt.Errorf("%w: forma de autenticación desconocida", ErrMCPPropio)
	}
	if auth == AuthOAuth {
		return modelos.Conexion{}, fmt.Errorf(
			"%w: para oauth en un servidor propio hacen falta credenciales del proveedor; "+
				"usa un token de acceso", ErrMCPPropio)
	}
	token = strings.TrimSpace(token)
	if token == "" && auth != AuthNinguna {
		return modelos.Conexion{}, fmt.Errorf("%w: falta el token", ErrMCPPropio)
	}
	if auth == AuthNinguna {
		token = ""
	}

	mcp := s.MCP
	if mcp == nil {
		mcp = &ClienteMCP{PermitirEndpointPrivado: s.PermitirEndpointPrivado}
	}

	if _, err := mcp.IniciarCon(ctx, endpoint, token, auth); err != nil {
		return modelos.Conexion{}, fmt.Errorf("%w: el servidor no respondió: %v", ErrMCPPropio, err)
	}
	herramientas, err := mcp.HerramientasCon(ctx, endpoint, token, auth)
	if err != nil {
		return modelos.Conexion{}, fmt.Errorf("%w: no pude leer sus herramientas: %v", ErrMCPPropio, err)
	}
	if len(herramientas) == 0 {
		return modelos.Conexion{}, fmt.Errorf(
			"%w: el servidor no expone ninguna herramienta", ErrMCPPropio)
	}

	claro, err := json.Marshal(Tokens{AccessToken: token, TokenType: auth})
	if err != nil {
		return modelos.Conexion{}, err
	}
	blob, err := s.Boveda.Sellar(claro)
	if err != nil {
		return modelos.Conexion{}, fmt.Errorf("no pude cifrar el token: %w", err)
	}

	slug := SlugParaEndpoint(endpoint)
	bovedaID, err := s.Almacen.GuardarEnBoveda(ctx, ownerID, slug+":"+ownerID, blob)
	if err != nil {
		return modelos.Conexion{}, err
	}

	conexion, err := s.Almacen.GuardarConexionPropia(ctx, modelos.Conexion{
		OwnerID:   ownerID,
		Slug:      slug,
		Proveedor: modelos.ConexionMCP,
		BovedaID:  &bovedaID,
		Endpoint:  endpoint,
		Auth:      auth,
		Nombre:    nombre,
	})
	if err != nil {
		return modelos.Conexion{}, err
	}

	if err := s.Almacen.GuardarHerramientas(ctx, endpoint, herramientas); err != nil {
		AvisarEndpointRechazado(endpoint, err)
	}
	return conexion, nil
}

func (s *ServicioApps) RevocarCuenta(ctx context.Context, ownerID, id string) error {
	bovedaID, err := s.Almacen.RevocarConexionPorID(ctx, ownerID, id)
	if err != nil {
		if errors.Is(err, repositorios.ErrSinConexion) {
			return nil
		}
		return err
	}
	if bovedaID == "" {
		return nil
	}
	return s.Almacen.BorrarBoveda(ctx, bovedaID)
}
