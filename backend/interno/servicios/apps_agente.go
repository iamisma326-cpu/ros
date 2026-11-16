// el puente entre las apps conectadas y el agente (fase 7).
//
// ServicioApps sabe de oauth, boveda y repositorio; el agente solo necesita
// "que hay" y "ejecuta esto". esta capa traduce, y es tambien donde se decide
// que pasa cuando un token caduco a mitad de un turno.
package servicios

import (
	"context"
	"fmt"
	"strings"

	"crm-wa/backend/interno/modelos"
)

// AdaptadorApps deja usar ServicioApps desde un turno.
type AdaptadorApps struct {
	Servicio *ServicioApps
	Almacen  AlmacenApps
	MCP      *ClienteMCP
}

// ListarApps devuelve las apps conectadas con sus acciones.
//
// las acciones salen de lo descubierto al conectar: pedirlas al servidor en
// cada turno seria una llamada de red por cada mensaje del dueño.
func (a *AdaptadorApps) ListarApps(ctx context.Context, ownerID string) ([]modelos.AppDelTurno, error) {
	conexiones, err := a.Almacen.ConexionesDe(ctx, ownerID, "")
	if err != nil {
		return nil, err
	}

	var out []modelos.AppDelTurno
	for _, c := range conexiones {
		app, ok := AppPorSlug(c.Slug)
		if !ok {
			// una app que salio del catalogo no se ofrece: no hay endpoints
			continue
		}
		hs, err := a.Almacen.HerramientasDe(ctx, app.Endpoint)
		if err != nil {
			hs = nil
		}
		out = append(out, modelos.AppDelTurno{
			Slug:         c.Slug,
			Nombre:       app.Nombre,
			Cuenta:       c.CuentaMail,
			Herramientas: hs,
		})
	}
	return out, nil
}

// LlamarApp ejecuta una accion de una app conectada.
func (a *AdaptadorApps) LlamarApp(ctx context.Context, ownerID, slug, herramienta string, argumentos map[string]any) (string, error) {
	app, ok := AppPorSlug(slug)
	if !ok {
		return "", fmt.Errorf("no existe la aplicación %q", slug)
	}

	conexion, err := a.Almacen.ConexionDeUno(ctx, ownerID, slug)
	if err != nil {
		return "", fmt.Errorf("la aplicación %s no está conectada", app.Nombre)
	}

	tokens, err := a.Servicio.TokensDe(ctx, conexion)
	if err != nil {
		// el blob no abre: la clave cambio o los datos estan corruptos. lo
		// unico que puede hacer el dueño es reconectar
		return "", fmt.Errorf("no pude leer el acceso de %s; hay que reconectar la aplicación", app.Nombre)
	}

	if tokens.Vencido(a.Servicio.ahora()) {
		// renovar aqui, no al conectar: un token de google dura una hora y el
		// dueño puede usar la app semanas despues de conectarla
		renovados, errRenovar := a.Servicio.renovar(ctx, app, conexion, tokens)
		if errRenovar != nil {
			_ = a.Almacen.MarcarError(ctx, conexion.ID, errRenovar.Error())
			return "", fmt.Errorf("la conexión con %s caducó y no pude renovarla; hay que reconectar", app.Nombre)
		}
		tokens = renovados
	}

	// solo se llama lo que el servidor expuso: llamar a ciegas un nombre
	// inventado es como se filtran acciones que el dueño no quiso dar
	if !a.expuesta(ctx, app, herramienta) {
		return "", fmt.Errorf("la aplicación %s no tiene la acción %q", app.Nombre, herramienta)
	}

	mcp := a.MCP
	if mcp == nil {
		mcp = &ClienteMCP{PermitirEndpointPrivado: a.Servicio.PermitirEndpointPrivado}
	}

	salida, err := mcp.Llamar(ctx, app.Endpoint, tokens.AccessToken, herramienta, argumentos)
	if err != nil {
		if esfalloDeToken(err) {
			// el proveedor dice 401 aunque el reloj dijera que valia: se
			// renueva y se reintenta una vez, no en bucle
			if renovados, errRenovar := a.Servicio.renovar(ctx, app, conexion, tokens); errRenovar == nil {
				return mcp.Llamar(ctx, app.Endpoint, renovados.AccessToken, herramienta, argumentos)
			}
		}
		_ = a.Almacen.MarcarError(ctx, conexion.ID, err.Error())
		return "", fmt.Errorf("%s no pudo hacer %q: %s", app.Nombre, herramienta, recortar(err.Error(), 200))
	}
	return salida, nil
}

// expuesta dice si el servidor anuncio esa herramienta.
func (a *AdaptadorApps) expuesta(ctx context.Context, app App, herramienta string) bool {
	hs, err := a.Almacen.HerramientasDe(ctx, app.Endpoint)
	if err != nil {
		return false
	}
	for _, h := range hs {
		if h.Nombre == herramienta {
			return true
		}
	}
	return false
}

// esfalloDeToken detecta el 401 en el error del cliente mcp.
func esfalloDeToken(err error) bool {
	return err != nil && strings.Contains(err.Error(), "401")
}
