package servicios

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"ros/backend/interno/modelos"
)

type AdaptadorApps struct {
	Servicio *ServicioApps
	Almacen  AlmacenApps
	MCP      *ClienteMCP
}

func (a *AdaptadorApps) ListarApps(ctx context.Context, ownerID string) ([]modelos.AppDelTurno, error) {
	conexiones, err := a.Almacen.ConexionesDe(ctx, ownerID, "")
	if err != nil {
		return nil, err
	}

	var out []modelos.AppDelTurno
	for _, c := range conexiones {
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
			continue
		}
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

func (a *AdaptadorApps) LlamarApp(ctx context.Context, ownerID, slug, herramienta string, argumentos map[string]any) (string, error) {
	conexion, err := a.Almacen.ConexionDeUno(ctx, ownerID, slug)
	if err != nil {
		app, existe := AppPorSlug(slug)
		if !existe {
			return "", fmt.Errorf("no existe la aplicación %q", slug)
		}
		return "", fmt.Errorf("la aplicación %s no está conectada", app.Nombre)
	}

	if EsComposio(conexion) {
		return a.ejecutarComposio(ctx, conexion, herramienta, argumentos)
	}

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
		return "", fmt.Errorf("no pude leer el acceso de %s; hay que reconectar la aplicación", app.Nombre)
	}

	if tokens.Vencido(a.Servicio.ahora()) {
		if conexion.Endpoint != "" {
			return "", fmt.Errorf("el token de %s caducó; vuelve a conectarlo", nombre)
		}
		renovados, errRenovar := a.Servicio.renovar(ctx, app, conexion, tokens)
		if errRenovar != nil {
			_ = a.Almacen.MarcarError(ctx, conexion.ID, errRenovar.Error())
			return "", fmt.Errorf("la conexión con %s caducó y no pude renovarla; hay que reconectar", app.Nombre)
		}
		tokens = renovados
	}

	if delCatalogo && app.Transporte == TransporteDirecto && conexion.Endpoint == "" {
		if !TieneDirecta(app, herramienta) {
			return "", fmt.Errorf("la aplicación %s no tiene la acción %q", app.Nombre, herramienta)
		}
		salida, err := a.Servicio.EjecutarDirecta(ctx, app, tokens.AccessToken, herramienta, argumentos)
		if err == nil {
			return salida, nil
		}
		if esfalloDeToken(err) {
			if renovados, errRenovar := a.Servicio.renovar(ctx, app, conexion, tokens); errRenovar == nil {
				if otra, errOtra := a.Servicio.EjecutarDirecta(ctx, app, renovados.AccessToken, herramienta, argumentos); errOtra == nil {
					return otra, nil
				}
			}
		}
		_ = a.Almacen.MarcarError(ctx, conexion.ID, err.Error())
		return "", fmt.Errorf("%s no pudo hacer %q: %s", app.Nombre, herramienta, recortar(err.Error(), 200))
	}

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
			if renovados, errRenovar := a.Servicio.renovar(ctx, app, conexion, tokens); errRenovar == nil {
				return mcp.LlamarCon(ctx, app.Endpoint, renovados.AccessToken, conexion.Auth,
					herramienta, argumentos)
			}
		}
		// Si el servidor respondió y lo que falló fue la llamada, la conexión
		// sigue en pie: marcarla como rota daría una alarms falsa.
		if !errors.Is(err, ErrHerramienta) {
			_ = a.Almacen.MarcarError(ctx, conexion.ID, err.Error())
		}
		return "", fmt.Errorf("%s no pudo hacer %q: %s", app.Nombre, herramienta, recortar(err.Error(), 200))
	}
	// Una llamada que sí salió borra el error viejo: la conexión está sana.
	_ = a.Almacen.MarcarError(ctx, conexion.ID, "")
	return salida, nil
}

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

	if toolkit == "gmail" {
		normalizados, errNormalizar := NormalizarArgumentosGmail(herramienta, argumentos)
		if errNormalizar != nil {
			return "", fmt.Errorf("%s: %w", nombre, errNormalizar)
		}
		argumentos = normalizados
	}

	salida, err := a.Servicio.EjecutarComposio(ctx, tokens.AccessToken, toolkit,
		conexion.CuentaID, herramienta, argumentos)
	if err != nil {
		_ = a.Almacen.MarcarError(ctx, conexion.ID, err.Error())
		return "", fmt.Errorf("%s no pudo hacer %q: %s", nombre, herramienta, recortar(err.Error(), 200))
	}
	return salida, nil
}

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

func esfalloDeToken(err error) bool {
	return err != nil && strings.Contains(err.Error(), "401")
}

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
