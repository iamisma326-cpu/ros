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

	"ros/backend/interno/modelos"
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
		// composio no tiene endpoint: su app se arma con el toolkit del slug y
		// sus herramientas viven bajo una clave aparte
		if EsComposio(c) {
			hs, _ := a.Almacen.HerramientasDe(ctx, ClaveDeToolkit(ToolkitDeSlug(c.Slug)))
			out = append(out, modelos.AppDelTurno{
				Slug:         c.Slug,
				Nombre:       primerNombre(c.Nombre, nombreDeToolkit(ToolkitDeSlug(c.Slug))),
				Cuenta:       c.CuentaMail,
				Herramientas: hs,
			})
			continue
		}
		endpoint, nombre, ok := endpointDeConexion(c)
		if !ok {
			// una app que salio del catalogo no se ofrece: no hay endpoint
			continue
		}
		// una app directa no tiene `tools/list` que descubrir: sus acciones
		// vienen del codigo, o el agente veria la app conectada y sin nada
		// que hacer con ella
		hs := []modelos.HerramientaDescubierta(nil)
		if app, delCatalogo := AppPorSlug(c.Slug); delCatalogo && app.Transporte == TransporteDirecto && c.Endpoint == "" {
			hs = DescubiertasDe(app)
		} else if descubiertas, err := a.Almacen.HerramientasDe(ctx, endpoint); err == nil {
			hs = descubiertas
		}
		out = append(out, modelos.AppDelTurno{
			Slug:         c.Slug,
			Nombre:       nombre,
			Cuenta:       c.CuentaMail,
			Herramientas: hs,
		})
	}
	return out, nil
}

// LlamarApp ejecuta una accion de una app conectada.
func (a *AdaptadorApps) LlamarApp(ctx context.Context, ownerID, slug, herramienta string, argumentos map[string]any) (string, error) {
	conexion, err := a.Almacen.ConexionDeUno(ctx, ownerID, slug)
	if err != nil {
		app, existe := AppPorSlug(slug)
		if !existe {
			return "", fmt.Errorf("no existe la aplicación %q", slug)
		}
		return "", fmt.Errorf("la aplicación %s no está conectada", app.Nombre)
	}

	// composio no tiene endpoint y no esta en el catalogo: se resuelve antes de
	// pedir un endpoint, o la conexion se descartaria por no tener uno
	if EsComposio(conexion) {
		return a.ejecutarComposio(ctx, conexion, herramienta, argumentos)
	}

	// el endpoint sale de la conexion cuando es un servidor propio; si no, del
	// catalogo. esto es lo que permite usar un mcp que no esta en el codigo.
	//
	// una app del catalogo se toma entera: renovar el token necesita sus
	// endpoints de oauth, que una copia con solo slug/nombre no tiene
	endpoint, nombre, ok := endpointDeConexion(conexion)
	if !ok {
		return "", fmt.Errorf("no existe la aplicación %q", slug)
	}
	app, delCatalogo := AppPorSlug(conexion.Slug)
	if conexion.Endpoint != "" || !delCatalogo {
		app = App{Slug: conexion.Slug, Nombre: nombre, Transporte: TransporteMCP, Endpoint: endpoint}
	}

	tokens, err := a.Servicio.TokensDe(ctx, conexion)
	if err != nil {
		// el blob no abre: la clave cambio o los datos estan corruptos. lo
		// unico que puede hacer el dueño es reconectar
		return "", fmt.Errorf("no pude leer el acceso de %s; hay que reconectar la aplicación", app.Nombre)
	}

	if tokens.Vencido(a.Servicio.ahora()) {
		// un token pegado a mano no se renueva: no hay refresh_token. pedir
		// reconectar es lo unico honesto
		if conexion.Endpoint != "" {
			return "", fmt.Errorf("el token de %s caducó; vuelve a conectarlo", nombre)
		}
		// renovar aqui, no al conectar: un token de google dura una hora y el
		// dueño puede usar la app semanas despues de conectarla
		renovados, errRenovar := a.Servicio.renovar(ctx, app, conexion, tokens)
		if errRenovar != nil {
			_ = a.Almacen.MarcarError(ctx, conexion.ID, errRenovar.Error())
			return "", fmt.Errorf("la conexión con %s caducó y no pude renovarla; hay que reconectar", app.Nombre)
		}
		tokens = renovados
	}

	// una app directa no habla mcp: su accion se traduce a una peticion rest
	// contra su api. va antes del descubrimiento porque aqui no hay nada que
	// descubrir: las acciones las pone el catalogo.
	if delCatalogo && app.Transporte == TransporteDirecto && conexion.Endpoint == "" {
		if !TieneDirecta(app, herramienta) {
			return "", fmt.Errorf("la aplicación %s no tiene la acción %q", app.Nombre, herramienta)
		}
		salida, err := a.Servicio.EjecutarDirecta(ctx, app, tokens.AccessToken, herramienta, argumentos)
		if err == nil {
			return salida, nil
		}
		if esfalloDeToken(err) {
			// el proveedor dice 401 aunque el reloj dijera que valia: se
			// renueva y se reintenta una vez, no en bucle
			if renovados, errRenovar := a.Servicio.renovar(ctx, app, conexion, tokens); errRenovar == nil {
				if otra, errOtra := a.Servicio.EjecutarDirecta(ctx, app, renovados.AccessToken, herramienta, argumentos); errOtra == nil {
					return otra, nil
				}
			}
		}
		_ = a.Almacen.MarcarError(ctx, conexion.ID, err.Error())
		return "", fmt.Errorf("%s no pudo hacer %q: %s", app.Nombre, herramienta, recortar(err.Error(), 200))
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

	salida, err := mcp.LlamarCon(ctx, app.Endpoint, tokens.AccessToken, conexion.Auth, herramienta, argumentos)
	if err != nil {
		if esfalloDeToken(err) && conexion.Endpoint == "" {
			// el proveedor dice 401 aunque el reloj dijera que valia: se
			// renueva y se reintenta una vez, no en bucle
			if renovados, errRenovar := a.Servicio.renovar(ctx, app, conexion, tokens); errRenovar == nil {
				return mcp.LlamarCon(ctx, app.Endpoint, renovados.AccessToken, conexion.Auth,
					herramienta, argumentos)
			}
		}
		_ = a.Almacen.MarcarError(ctx, conexion.ID, err.Error())
		return "", fmt.Errorf("%s no pudo hacer %q: %s", app.Nombre, herramienta, recortar(err.Error(), 200))
	}
	return salida, nil
}

// endpointDeConexion resuelve donde vive la app y como se llama.
//
// un servidor mcp propio lleva su endpoint en la fila; una app del catalogo lo
// lleva en el codigo. la diferencia importa porque el catalogo no puede
// contener servidores que el dueno añade despues.
func endpointDeConexion(c modelos.Conexion) (string, string, bool) {
	if c.Endpoint != "" {
		return c.Endpoint, primerNombre(c.Nombre, c.Slug), true
	}
	app, ok := AppPorSlug(c.Slug)
	if !ok {
		return "", "", false
	}
	return app.Endpoint, app.Nombre, true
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

// ejecutarComposio corre una accion del catalogo remoto.
//
// composio no habla mcp: la herramienta se rearma con el slug completo del
// toolkit (`enviar_mensaje` -> `SLACK_ENVIAR_MENSAJE`) y la cuenta autorizada.
func (a *AdaptadorApps) ejecutarComposio(ctx context.Context, conexion modelos.Conexion,
	herramienta string, argumentos map[string]any) (string, error) {

	toolkit := ToolkitDeSlug(conexion.Slug)
	if toolkit == "" {
		return "", fmt.Errorf("la aplicación %q no está bien conectada", conexion.Slug)
	}
	nombre := primerNombre(conexion.Nombre, nombreDeToolkit(toolkit))

	tokens, err := a.Servicio.TokensDe(ctx, conexion)
	if err != nil {
		return "", fmt.Errorf("no pude leer el acceso de %s; vuelve a conectar composio", nombre)
	}
	if !a.expuestaClave(ctx, ClaveDeToolkit(toolkit), herramienta) {
		return "", fmt.Errorf("la aplicación %s no tiene la acción %q", nombre, herramienta)
	}

	salida, err := a.Servicio.EjecutarComposio(ctx, tokens.AccessToken, toolkit,
		conexion.CuentaID, herramienta, argumentos)
	if err != nil {
		_ = a.Almacen.MarcarError(ctx, conexion.ID, err.Error())
		return "", fmt.Errorf("%s no pudo hacer %q: %s", nombre, herramienta, recortar(err.Error(), 200))
	}
	return salida, nil
}

// expuestaClave dice si esa clave de herramientas anuncia la accion.
func (a *AdaptadorApps) expuestaClave(ctx context.Context, clave, herramienta string) bool {
	hs, err := a.Almacen.HerramientasDe(ctx, clave)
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

// NombreDeAccion es el nombre con el que el modelo ve una accion de una app.
//
// vive aqui y no en herramientas porque el prompt tambien lo necesita: la
// lista de apps del promt tiene que decir el nombre exacto de la herramienta,
// no el nombre suelto de la accion. si cada lado armara el suyo, el modelo
// veria «crear_hoja» en el prompt y tendria que adivinar el prefijo.
func NombreDeAccion(slug, accion string) string {
	limpio := func(v string) string {
		var b strings.Builder
		for _, c := range strings.ToLower(v) {
			switch {
			case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_', c == '-':
				b.WriteRune(c)
			default:
				b.WriteRune('_')
			}
		}
		return strings.Trim(b.String(), "_")
	}
	nombre := limpio(slug) + "_" + limpio(accion)
	if len(nombre) > 60 {
		nombre = nombre[:60]
	}
	return nombre
}
