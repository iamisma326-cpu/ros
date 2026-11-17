// servidores mcp propios: la via que no depende de registrar apps oauth.
//
// el catalogo de `apps_catalogo.go` solo funciona si alguien registra una app
// oauth en Google, Notion, Linear y Slack, y pone su client_id/secret en el
// entorno. eso es trabajo externo y, hasta que exista, la pantalla de apps no
// puede conectar nada.
//
// aqui esta la otra via: el dueno pega la url de un servidor mcp y su token.
// se comprueba que el servidor responde de verdad (`initialize` + `tools/list`)
// antes de guardar nada, para no dejar conexiones muertas en la lista.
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

// ErrMCPPropio es un fallo que el dueno arregla cambiando el formulario.
var ErrMCPPropio = errors.New("ese servidor mcp no se puede conectar")

// LargoMaximoEndpoint acota una url. 2048 es lo que acepta el navegador y lo
// que ya limita el formulario.
const LargoMaximoEndpoint = 2048

// SlugParaEndpoint deriva el slug de un servidor propio.
//
// estable y sin espacios: el slug viaja a la interfaz, a la url del icono y al
// nombre que ve el agente. se corta a 12 hex porque solo tiene que ser unico
// por dueno, no criptografico.
func SlugParaEndpoint(endpoint string) string {
	suma := sha256.Sum256([]byte(strings.TrimSpace(endpoint)))
	return "mcp-" + hex.EncodeToString(suma[:])[:12]
}

// normalizarEndpoint valida la url de un servidor mcp.
//
// exige https y nada de query ni fragmento: un token en la query acaba en los
// logs del proxy, y un fragmento no se manda al servidor. la comprobacion de
// que no apunta a la red interna la hace el cliente mcp antes de cada salto.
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

// primerNombre evita que una conexion sin nombre se vea como "mcp-3f2a91b0".
func primerNombre(nombre, respaldo string) string {
	if recortado := strings.TrimSpace(nombre); recortado != "" {
		return recortado
	}
	return respaldo
}

// ConectarMCPPropio comprueba y guarda un servidor mcp con su token.
//
// el orden importa: primero se habla con el servidor y solo despues se escribe.
// guardar antes dejaria en la lista un servidor que nunca respondio, y el dueno
// no sabria si el problema es su token o el codigo.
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
		// un servidor propio por oauth necesita client_id/secret, y no hay
		// registro dinamico: decirlo claro en vez de mandar al dueno a un
		// bucle de redirecciones que acaba en 400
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

	// hablar con el servidor: si no contesta o el token no vale, no se guarda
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

	// las herramientas ya estan en la mano: guardarlas ahora evita pedirlas en
	// el primer turno, que es justo cuando el dueno esta mirando
	if err := s.Almacen.GuardarHerramientas(ctx, endpoint, herramientas); err != nil {
		AvisarEndpointRechazado(endpoint, err)
	}
	return conexion, nil
}

// RevocarCuenta desconecta una cuenta concreta y borra su token.
//
// desconectar dos veces no es un fallo: la segunda pulsacion del boton llega
// cuando la fila ya esta revocada, y responder 400 ahi le dice al dueno que la
// app se niega a desconectar algo que en realidad ya no esta.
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
	// el blob se borra: un token revocado que sigue guardado es una llave
	// vieja en el cajon
	return s.Almacen.BorrarBoveda(ctx, bovedaID)
}
