package servicios

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"ros/backend/interno/modelos"
)

const ComposioAPI = "https://backend.composio.dev/api/v3.1"

const ComposioUsuario = "ros-dueno"

const (
	maximoHerramientasDeUnToolkit = 100
	maximoCuentasComposio         = 100
)

var ErrComposio = errors.New("composio no se puede usar")

var ErrComposioClave = fmt.Errorf("%w: revisa la clave", ErrComposio)

func SlugComposio(toolkit string) string {
	limpio := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(toolkit)), "_", "-")
	limpio = strings.TrimPrefix(limpio, "composio-")
	return "composio-" + limpio
}

var aliasDeToolkit = map[string]string{
	"search": "composio_search",
}

func ToolkitDeSlug(slug string) string {
	if !strings.HasPrefix(slug, "composio-") {
		return ""
	}
	base := strings.ReplaceAll(strings.TrimPrefix(slug, "composio-"), "-", "_")
	if real, hay := aliasDeToolkit[base]; hay {
		return real
	}
	return base
}

func ClaveDeToolkit(toolkit string) string {
	return "composio:" + strings.ToLower(strings.TrimSpace(toolkit))
}

func EsComposio(c modelos.Conexion) bool {
	return c.Proveedor == modelos.ConexionComposio
}

func claveDeComposio(crudo string) (string, error) {
	clave := strings.TrimSpace(crudo)
	if clave == "" {
		return "", fmt.Errorf("%w: falta la clave", ErrComposioClave)
	}
	if !strings.HasPrefix(clave, "ak_") {
		return "", fmt.Errorf(
			"%w: la clave tiene que empezar por ak_ (una de consumer, ck_, no sirve aquí)",
			ErrComposioClave)
	}
	return clave, nil
}

func (s *ServicioApps) ConectarComposio(ctx context.Context, ownerID, apiKey string,
	callbackURL string) ([]modelos.Conexion, error) {

	if !s.Boveda.Configurada() {
		return nil, ErrBovedaSinClave
	}
	clave, err := claveDeComposio(apiKey)
	if err != nil {
		return nil, err
	}
	if _, err := s.composioPedir(ctx, clave, http.MethodGet, "/toolkits?limit=1", nil); err != nil {
		return nil, err
	}

	crudo, err := s.composioPedir(ctx, clave, http.MethodGet,
		fmt.Sprintf("/connected_accounts?limit=%d", maximoCuentasComposio), nil)
	if err != nil {
		return nil, err
	}
	var cuentas struct {
		Items []cuentaComposio `json:"items"`
	}
	if err := json.Unmarshal(crudo, &cuentas); err != nil {
		return nil, fmt.Errorf("%w: no entiendo la lista de cuentas", ErrComposio)
	}

	out := make([]modelos.Conexion, 0, len(cuentas.Items))
	for _, cuenta := range cuentas.Items {
		if !cuenta.Activa() {
			continue
		}
		toolkit := strings.ToLower(strings.TrimSpace(cuenta.Toolkit.Slug))
		if toolkit == "" || cuenta.ID == "" {
			continue
		}
		conexion, err := s.guardarToolkitComposio(ctx, ownerID, clave, toolkit, cuenta)
		if err != nil {
			return out, err
		}
		out = append(out, conexion)
	}
	return out, nil
}

func (s *ServicioApps) ConectarComposioSinAuth(ctx context.Context, ownerID, apiKey,
	toolkit string) (modelos.Conexion, error) {

	if !s.Boveda.Configurada() {
		return modelos.Conexion{}, ErrBovedaSinClave
	}
	clave, err := claveDeComposio(apiKey)
	if err != nil {
		return modelos.Conexion{}, err
	}
	toolkit = strings.ToLower(strings.TrimSpace(toolkit))
	if toolkit == "" || len(toolkit) > 60 {
		return modelos.Conexion{}, fmt.Errorf("%w: dime qué app quieres conectar", ErrComposio)
	}

	libre, err := s.toolkitSinAuth(ctx, clave, toolkit)
	if err != nil {
		return modelos.Conexion{}, err
	}
	if !libre {
		return modelos.Conexion{}, fmt.Errorf(
			"%w: %s pide que el dueño autorice una cuenta; usa el enlace", ErrComposio, toolkit)
	}

	return s.guardarToolkitComposio(ctx, ownerID, clave, toolkit, cuentaComposio{
		ID: "sin-autorizacion:" + toolkit,
	})
}

func (s *ServicioApps) toolkitSinAuth(ctx context.Context, clave, toolkit string) (bool, error) {
	crudo, err := s.composioPedir(ctx, clave, http.MethodGet, "/toolkits?limit=1000", nil)
	if err != nil {
		return false, err
	}
	var lista struct {
		Items []struct {
			Slug      string   `json:"slug"`
			AuthModos []string `json:"auth_schemes"`
			SinAuth   bool     `json:"no_auth"`
		} `json:"items"`
	}
	if err := json.Unmarshal(crudo, &lista); err != nil {
		return false, fmt.Errorf("%w: no entiendo la lista de toolkits", ErrComposio)
	}
	for _, t := range lista.Items {
		if !strings.EqualFold(t.Slug, toolkit) {
			continue
		}
		if t.SinAuth {
			return true, nil
		}
		for _, modo := range t.AuthModos {
			if strings.EqualFold(modo, "NO_AUTH") {
				return true, nil
			}
		}
		return false, nil
	}
	return false, fmt.Errorf("%w: composio no conoce la app %q", ErrComposio, toolkit)
}

func (s *ServicioApps) EnlazarComposio(ctx context.Context, ownerID, apiKey, toolkit,
	callbackURL string) (string, error) {

	if !s.Boveda.Configurada() {
		return "", ErrBovedaSinClave
	}
	clave, err := claveDeComposio(apiKey)
	if err != nil {
		return "", err
	}
	toolkit = strings.ToLower(strings.TrimSpace(toolkit))
	if toolkit == "" || len(toolkit) > 60 {
		return "", fmt.Errorf("%w: dime qué app quieres conectar", ErrComposio)
	}

	authConfigID, err := s.authConfigDeComposio(ctx, clave, toolkit)
	if err != nil {
		return "", err
	}

	cuerpo := map[string]any{
		"user_id":        ComposioUsuario,
		"auth_config_id": authConfigID,
	}
	if strings.TrimSpace(callbackURL) != "" {
		cuerpo["callback_url"] = callbackURL
	}

	crudo, err := s.composioPedir(ctx, clave, http.MethodPost, "/connected_accounts/link", cuerpo)
	if err != nil {
		return "", err
	}
	var respuesta struct {
		RedirectURL string `json:"redirect_url"`
	}
	if err := json.Unmarshal(crudo, &respuesta); err != nil || respuesta.RedirectURL == "" {
		return "", fmt.Errorf("%w: composio no devolvió un enlace", ErrComposio)
	}
	if !strings.HasPrefix(respuesta.RedirectURL, "https://") {
		return "", fmt.Errorf("%w: el enlace no es https", ErrComposio)
	}
	return respuesta.RedirectURL, nil
}

func (s *ServicioApps) authConfigDeComposio(ctx context.Context, clave, toolkit string) (string, error) {
	crudo, err := s.composioPedir(ctx, clave, http.MethodGet,
		fmt.Sprintf("/auth_configs?toolkit_slug=%s&limit=20", toolkit), nil)
	if err == nil {
		var lista struct {
			Items []struct {
				ID      string `json:"id"`
				Toolkit struct {
					Slug string `json:"slug"`
				} `json:"toolkit"`
			} `json:"items"`
		}
		if json.Unmarshal(crudo, &lista) == nil {
			for _, a := range lista.Items {
				if a.ID != "" && strings.EqualFold(a.Toolkit.Slug, toolkit) {
					return a.ID, nil
				}
			}
		}
	}

	creado, err := s.composioPedir(ctx, clave, http.MethodPost, "/auth_configs", map[string]any{
		"toolkit":     map[string]any{"slug": toolkit},
		"auth_config": map[string]any{"type": "use_composio_managed_auth", "name": nombreDeToolkit(toolkit)},
	})
	if err != nil {
		return "", err
	}
	var respuesta struct {
		AuthConfig struct {
			ID string `json:"id"`
		} `json:"auth_config"`
	}
	if err := json.Unmarshal(creado, &respuesta); err != nil || respuesta.AuthConfig.ID == "" {
		return "", fmt.Errorf("%w: no pude crear la configuración de %s", ErrComposio, toolkit)
	}
	return respuesta.AuthConfig.ID, nil
}

func (s *ServicioApps) EjecutarComposio(ctx context.Context, apiKey, toolkit, cuentaID,
	herramienta string, argumentos map[string]any) (string, error) {

	clave, err := claveDeComposio(apiKey)
	if err != nil {
		return "", err
	}
	if argumentos == nil {
		argumentos = map[string]any{}
	}

	slug := strings.ToUpper(toolkit) + "_" + strings.ToUpper(herramienta)
	cuerpo := map[string]any{
		"version":   "latest",
		"arguments": argumentos,
	}
	if cuentaID != "" {
		cuerpo["connected_account_id"] = cuentaID
	}
	cuerpo["user_id"] = ComposioUsuario

	salida, err := s.composioPedir(ctx, clave, http.MethodPost, "/tools/execute/"+slug, cuerpo)
	if err != nil && cuentaID != "" && strings.Contains(err.Error(), "connected_account_id") {
		borrado := map[string]any{"version": "latest", "arguments": argumentos, "user_id": ComposioUsuario}
		salida, err = s.composioPedir(ctx, clave, http.MethodPost, "/tools/execute/"+slug, borrado)
	}
	if err != nil {
		return "", err
	}
	return resultadoDeComposio(salida), nil
}

func (s *ServicioApps) composioPedir(ctx context.Context, clave, metodo, ruta string,
	cuerpo any) ([]byte, error) {

	base := s.ComposioBase
	if base == "" {
		base = ComposioAPI
	}

	var lector io.Reader
	if cuerpo != nil {
		datos, err := json.Marshal(cuerpo)
		if err != nil {
			return nil, err
		}
		lector = bytes.NewReader(datos)
	}

	peticion, err := http.NewRequestWithContext(ctx, metodo, strings.TrimRight(base, "/")+ruta, lector)
	if err != nil {
		return nil, fmt.Errorf("%w: no pude armar la petición", ErrComposio)
	}
	peticion.Header.Set("x-api-key", clave)
	peticion.Header.Set("Content-Type", "application/json")

	respuesta, err := s.http().Do(peticion)
	if err != nil {
		return nil, fmt.Errorf("%w: no respondió: %v", ErrComposio, recortar(err.Error(), 120))
	}
	defer respuesta.Body.Close()

	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: la respuesta se cortó", ErrComposio)
	}
	if respuesta.StatusCode >= 200 && respuesta.StatusCode <= 299 {
		return datos, nil
	}
	mismo := motivoDeComposio(respuesta.StatusCode, datos)
	if respuesta.StatusCode == http.StatusUnauthorized || respuesta.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%w: la clave de composio no vale (%s)", ErrComposio, mismo)
	}
	return nil, fmt.Errorf("%w: %s", ErrComposio, mismo)
}

func motivoDeComposio(estado int, datos []byte) string {
	var cuerpo struct {
		Error struct {
			Message      string `json:"message"`
			SuggestedFix string `json:"suggested_fix"`
		} `json:"error"`
	}
	if json.Unmarshal(datos, &cuerpo) == nil && cuerpo.Error.Message != "" {
		motivo := cuerpo.Error.Message
		if cuerpo.Error.SuggestedFix != "" {
			motivo += " — " + cuerpo.Error.SuggestedFix
		}
		return recortar(motivo, 240)
	}
	if estado == http.StatusUnauthorized || estado == http.StatusForbidden {
		return "la clave no vale"
	}
	return "error " + http.StatusText(estado)
}

func resultadoDeComposio(datos []byte) string {
	var sobre struct {
		Data       json.RawMessage `json:"data"`
		Successful *bool           `json:"successful"`
		Error      *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(datos, &sobre) != nil {
		return recortar(string(datos), 8000)
	}
	if sobre.Error != nil && sobre.Error.Message != "" {
		return recortar("error: "+sobre.Error.Message, 1000)
	}
	if sobre.Successful != nil && !*sobre.Successful {
		return recortar("la herramienta no se ejecutó", 1000)
	}
	if len(sobre.Data) > 0 && string(sobre.Data) != "null" {
		return recortar(string(sobre.Data), 8000)
	}
	return recortar(string(datos), 8000)
}

func (s *ServicioApps) guardarToolkitComposio(ctx context.Context, ownerID, clave,
	toolkit string, cuenta cuentaComposio) (modelos.Conexion, error) {

	herramientas, err := s.herramientasDeComposio(ctx, clave, toolkit)
	if err != nil {
		return modelos.Conexion{}, err
	}
	if len(herramientas) == 0 {
		return modelos.Conexion{}, fmt.Errorf("%w: %s no expone ninguna herramienta", ErrComposio, toolkit)
	}

	claro, err := json.Marshal(Tokens{AccessToken: clave, TokenType: AuthAPIKey})
	if err != nil {
		return modelos.Conexion{}, err
	}
	blob, err := s.Boveda.Sellar(claro)
	if err != nil {
		return modelos.Conexion{}, fmt.Errorf("no pude cifrar la clave: %w", err)
	}

	slug := SlugComposio(toolkit)
	bovedaID, err := s.Almacen.GuardarEnBoveda(ctx, ownerID, slug+":"+ownerID, blob)
	if err != nil {
		return modelos.Conexion{}, err
	}

	conexion, err := s.Almacen.GuardarConexion(ctx, modelos.Conexion{
		OwnerID:    ownerID,
		Slug:       slug,
		Proveedor:  modelos.ConexionComposio,
		CuentaID:   cuenta.ID,
		CuentaMail: cuenta.Cuenta,
		Nombre:     nombreDeToolkit(toolkit),
		BovedaID:   &bovedaID,
		Auth:       AuthAPIKey,
	})
	if err != nil {
		return modelos.Conexion{}, err
	}

	if err := s.Almacen.GuardarHerramientas(ctx, ClaveDeToolkit(toolkit), herramientas); err != nil {
		AvisarEndpointRechazado(ClaveDeToolkit(toolkit), err)
	}
	return conexion, nil
}

func (s *ServicioApps) herramientasDeComposio(ctx context.Context, clave, toolkit string) (
	[]modelos.HerramientaDescubierta, error) {

	crudo, err := s.composioPedir(ctx, clave, http.MethodGet,
		fmt.Sprintf("/tools?toolkit_slug=%s&limit=%d", toolkit, maximoHerramientasDeUnToolkit), nil)
	if err != nil {
		return nil, err
	}
	var lista struct {
		Items []struct {
			Slug            string          `json:"slug"`
			Name            string          `json:"name"`
			Description     string          `json:"description"`
			InputParameters json.RawMessage `json:"input_parameters"`
		} `json:"items"`
	}
	if err := json.Unmarshal(crudo, &lista); err != nil {
		return nil, fmt.Errorf("%w: no entiendo las herramientas de %s", ErrComposio, toolkit)
	}

	out := make([]modelos.HerramientaDescubierta, 0, len(lista.Items))
	for _, h := range lista.Items {
		nombre := accionDeSlugComposio(toolkit, h.Slug)
		if nombre == "" {
			continue
		}
		descripcion := strings.TrimSpace(h.Description)
		if descripcion == "" {
			descripcion = strings.TrimSpace(h.Name)
		}
		esquema := h.InputParameters
		if len(esquema) == 0 {
			esquema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, modelos.HerramientaDescubierta{
			Nombre:      nombre,
			Descripcion: recortar(descripcion, 400),
			Esquema:     esquema,
		})
	}
	return out, nil
}

func accionDeSlugComposio(toolkit, slug string) string {
	prefijo := strings.ToUpper(toolkit) + "_"
	accion := strings.TrimSpace(slug)
	if strings.HasPrefix(strings.ToUpper(accion), prefijo) {
		accion = accion[len(prefijo):]
	}
	return strings.ToLower(strings.TrimSpace(accion))
}

func nombreDeToolkit(toolkit string) string {
	if toolkit == "" {
		return "composio"
	}
	palabras := strings.FieldsFunc(toolkit, func(r rune) bool { return r == '_' || r == '-' })
	for i, p := range palabras {
		palabras[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(palabras, " ")
}

type cuentaComposio struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	UserID  string `json:"user_id"`
	Cuenta  string `json:"account_email"`
	Toolkit struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"toolkit"`
}

func (c cuentaComposio) Activa() bool {
	return strings.EqualFold(strings.TrimSpace(c.Status), "ACTIVE")
}
