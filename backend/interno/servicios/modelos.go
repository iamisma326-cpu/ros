package servicios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

type Proveedor struct {
	Nombre  string
	BaseURL string
}

var Proveedores = map[string]Proveedor{
	"openai":             {Nombre: "OpenAI", BaseURL: "https://api.openai.com/v1"},
	"openrouter":         {Nombre: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"},
	"anthropic":          {Nombre: "Anthropic", BaseURL: "https://api.anthropic.com/v1"},
	"google":             {Nombre: "Google Gemini", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai"},
	"groq":               {Nombre: "Groq", BaseURL: "https://api.groq.com/openai/v1"},
	"deepseek":           {Nombre: "DeepSeek", BaseURL: "https://api.deepseek.com/v1"},
	"mistral":            {Nombre: "Mistral", BaseURL: "https://api.mistral.ai/v1"},
	"nvidia":             {Nombre: "NVIDIA", BaseURL: "https://integrate.api.nvidia.com/v1"},
	"together":           {Nombre: "Together AI", BaseURL: "https://api.together.xyz/v1"},
	"xai":                {Nombre: "xAI", BaseURL: "https://api.x.ai/v1"},
	"zai":                {Nombre: "Z.AI", BaseURL: "https://api.z.ai/api/paas/v4"},
	"cerebras":           {Nombre: "Cerebras", BaseURL: "https://api.cerebras.ai/v1"},
	"fireworks":          {Nombre: "Fireworks AI", BaseURL: "https://api.fireworks.ai/inference/v1"},
	"moonshotai":         {Nombre: "Moonshot AI", BaseURL: "https://api.moonshot.ai/v1"},
	"minimax":            {Nombre: "MiniMax", BaseURL: "https://api.minimax.io/v1"},
	"baseten":            {Nombre: "Baseten", BaseURL: "https://inference.baseten.co/v1"},
	"huggingface":        {Nombre: "Hugging Face", BaseURL: "https://router.huggingface.co/v1"},
	"inception":          {Nombre: "Inception Labs", BaseURL: "https://api.inceptionlabs.ai/v1"},
	"vercel-ai-gateway":  {Nombre: "Vercel AI Gateway", BaseURL: "https://ai-gateway.vercel.sh/v1"},
	"qwen-token-plan":    {Nombre: "Qwen Token Plan", BaseURL: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"},
	"qwen-token-plan-cn": {Nombre: "Qwen Token Plan China", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1"},
}

const ProveedorCompatible = "compatible"

var (
	ErrProveedorDesconocido = errors.New("ese proveedor no está soportado todavía")
	ErrClaveVacia           = errors.New("hace falta la clave del proveedor")
	ErrSinSeleccion         = errors.New("no hay ningún modelo elegido")
)

type AlmacenModelos interface {
	ConexionesDeModelo(ctx context.Context, ownerID string) ([]modelos.ConexionDeModelo, error)
	ConexionDeModeloPorID(ctx context.Context, ownerID, id string) (modelos.ConexionDeModelo, error)
	GuardarConexionDeModelo(ctx context.Context, c modelos.ConexionDeModelo) (string, error)
	ActualizarModelosDeConexion(ctx context.Context, ownerID, id string, catalogo []byte) error
	MarcarErrorDeModelo(ctx context.Context, id, motivo string) error
	RevocarConexionDeModelo(ctx context.Context, ownerID, id string) (string, error)
	SeleccionDeModelo(ctx context.Context, ownerID string) (modelos.SeleccionDeModelo, error)
	GuardarSeleccionDeModelo(ctx context.Context, ownerID string, s modelos.SeleccionDeModelo) error
	BorrarSeleccionDeModelo(ctx context.Context, ownerID string) error
	GuardarEnBoveda(ctx context.Context, ownerID, etiqueta string, blob []byte) (string, error)
	LeerBoveda(ctx context.Context, id string) ([]byte, error)
	BorrarBoveda(ctx context.Context, id string) error
}

type ServicioModelos struct {
	Repo                AlmacenModelos
	Boveda              *Boveda
	OwnerID             string
	HTTP                *http.Client
	Entorno             ConfigLLM
	MaxTokens           int
	PrecioEntradaUSD    float64
	PrecioSalidaUSD     float64
	VerificarClave      func(ctx context.Context, provider, baseURL, clave string, catalogo []map[string]any) (string, error)
	EsperaPorModelo     time.Duration
	PresupuestoDePrueba time.Duration
}

func (s *ServicioModelos) esperaPorModelo() time.Duration {
	if s.EsperaPorModelo > 0 {
		return s.EsperaPorModelo
	}
	return esperaPorModelo
}

func (s *ServicioModelos) presupuestoDePrueba() time.Duration {
	if s.PresupuestoDePrueba > 0 {
		return s.PresupuestoDePrueba
	}
	return presupuestoDePrueba
}

func (s *ServicioModelos) http() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 45 * time.Second}
}

func (s *ServicioModelos) ahora() time.Time { return time.Now() }

func ProveedoresSoportados() []string {
	salida := make([]string, 0, len(Proveedores)+1)
	for slug := range Proveedores {
		salida = append(salida, slug)
	}
	sort.Strings(salida)
	return append(salida, ProveedorCompatible)
}

func (s *ServicioModelos) Listar(ctx context.Context) ([]map[string]any, map[string]any, error) {
	filas, err := s.Repo.ConexionesDeModelo(ctx, s.OwnerID)
	if err != nil {
		return nil, nil, err
	}
	conexiones := make([]map[string]any, 0, len(filas)+1)
	for _, c := range filas {
		conexiones = append(conexiones, filaDeModelo(c, false))
	}

	if strings.TrimSpace(s.Entorno.Clave) != "" {
		conexiones = append(conexiones, s.conexionDelEntorno())
	}

	var seleccion map[string]any
	elegida, err := s.Repo.SeleccionDeModelo(ctx, s.OwnerID)
	switch {
	case err == nil:
		seleccion = map[string]any{
			"connectionId": elegida.ConexionID,
			"modelId":      elegida.ModeloID,
			"effort":       esfuerzoGuardado(elegida.Esfuerzo),
		}
	case errors.Is(err, repositorios.ErrSinModelo), errors.Is(err, repositorios.ErrIDNoValido):
		if strings.TrimSpace(s.Entorno.Clave) != "" {
			seleccion = map[string]any{
				"connectionId": "entorno",
				"modelId":      s.Entorno.Modelo,
				"effort":       "off",
			}
		}
	default:
		return nil, nil, err
	}
	return conexiones, seleccion, nil
}

func (s *ServicioModelos) conexionDelEntorno() map[string]any {
	modelo := s.Entorno.Modelo
	if modelo == "" {
		modelo = "(sin modelo)"
	}
	return map[string]any{
		"id":       "entorno",
		"provider": proveedorDelEntorno(s.Entorno.BaseURL),
		"method":   "api_key",
		"label":    "Configurado en Rous ✨",
		"status":   "connected",
		"managed":  true,
		"models": []any{map[string]any{
			"id":            modelo,
			"name":          modelo,
			"efforts":       []any{"off"},
			"images":        false,
			"contextWindow": 0,
			"pricing":       "variable",
		}},
	}
}

func filaDeModelo(c modelos.ConexionDeModelo, conCatalogo bool) map[string]any {
	estado := "connected"
	if c.UltimoError != "" {
		estado = "reconnect"
	}
	fila := map[string]any{
		"id":       c.ID,
		"provider": c.Provider,
		"method":   c.Method,
		"label":    etiquetaDeModelo(c),
		"status":   estado,
		"managed":  false,
		"models":   modelosDeFila(c.Modelos),
	}
	if conCatalogo {
		fila["models"] = modelosDeFila(c.Modelos)
	}
	if c.ClaveFinal != "" {
		fila["keyEnding"] = c.ClaveFinal
	}
	if c.UltimoError != "" {
		fila["error"] = c.UltimoError
	}
	return fila
}

func etiquetaDeModelo(c modelos.ConexionDeModelo) string {
	if c.Etiqueta != "" {
		return c.Etiqueta
	}
	if p, ok := Proveedores[c.Provider]; ok {
		return p.Nombre
	}
	if c.Provider == ProveedorCompatible {
		return "Endpoint propio"
	}
	return c.Provider
}

func modelosDeFila(datos []byte) any {
	if len(datos) == 0 {
		return []any{}
	}
	var catalogo []any
	if json.Unmarshal(datos, &catalogo) != nil {
		return []any{}
	}
	return catalogo
}

func esfuerzoGuardado(valor string) string {
	if valor == "" {
		return "off"
	}
	return valor
}

func proveedorDelEntorno(baseURL string) string {
	switch {
	case strings.Contains(baseURL, "openrouter"):
		return "openrouter"
	case strings.Contains(baseURL, "openai"):
		return "openai"
	case strings.Contains(baseURL, "groq"):
		return "groq"
	case strings.Contains(baseURL, "nvidia"):
		return "nvidia"
	case strings.Contains(baseURL, "generativelanguage"):
		return "google"
	}
	return ProveedorCompatible
}

type PeticionDeClave struct {
	Provider string `json:"provider"`
	Key      string `json:"key"`
	URL      string `json:"url"`
}

func (s *ServicioModelos) Conectar(ctx context.Context, peticion PeticionDeClave) error {
	provider := strings.TrimSpace(strings.ToLower(peticion.Provider))
	clave := strings.TrimSpace(peticion.Key)
	if clave == "" {
		return ErrClaveVacia
	}

	baseURL := ""
	switch provider {
	case ProveedorCompatible:
		baseURL = strings.TrimRight(strings.TrimSpace(peticion.URL), "/")
		if baseURL == "" || !strings.HasPrefix(baseURL, "http") {
			return fmt.Errorf("ese endpoint no es una url: %q", peticion.URL)
		}
	default:
		p, ok := Proveedores[provider]
		if !ok {
			return fmt.Errorf("%w: %s", ErrProveedorDesconocido, provider)
		}
		baseURL = p.BaseURL
	}

	catalogo, err := s.catalogoDe(ctx, baseURL, clave)
	if err != nil {
		return err
	}
	modeloQueSirve, err := s.verificarClave(ctx, provider, baseURL, clave, catalogo)
	if err != nil {
		return err
	}

	blob, err := s.Boveda.Sellar([]byte(clave))
	if err != nil {
		return fmt.Errorf("no pude cifrar la clave: %w", err)
	}
	bovedaID, err := s.Repo.GuardarEnBoveda(ctx, s.OwnerID, "modelo:"+provider, blob)
	if err != nil {
		return err
	}

	crudo, err := json.Marshal(catalogo)
	if err != nil {
		_ = s.Repo.BorrarBoveda(ctx, bovedaID)
		return err
	}
	id, err := s.Repo.GuardarConexionDeModelo(ctx, modelos.ConexionDeModelo{
		OwnerID:    s.OwnerID,
		Provider:   provider,
		Method:     "api_key",
		BaseURL:    baseURL,
		ClaveFinal: finalDeClave(clave),
		Modelos:    crudo,
		BovedaID:   bovedaID,
	})
	if err != nil {
		_ = s.Repo.BorrarBoveda(ctx, bovedaID)
		return err
	}

	elegido := modeloQueSirve
	if elegido == "" {
		elegido = elegidoPorDefecto(catalogo, s.Entorno.Modelo)
	}
	if elegido != "" {
		return s.Repo.GuardarSeleccionDeModelo(ctx, s.OwnerID, modelos.SeleccionDeModelo{
			ConexionID: id,
			ModeloID:   elegido,
			Esfuerzo:   "off",
		})
	}
	return nil
}

func (s *ServicioModelos) Seleccionar(ctx context.Context, sel modelos.SeleccionDeModelo) error {
	if sel.ConexionID == "entorno" {
		if strings.TrimSpace(s.Entorno.Clave) == "" {
			return ErrSinSeleccion
		}
		return s.Repo.BorrarSeleccionDeModelo(ctx, s.OwnerID)
	}

	conexion, err := s.Repo.ConexionDeModeloPorID(ctx, s.OwnerID, sel.ConexionID)
	if err != nil {
		return err
	}
	if !estaEnCatalogo(conexion.Modelos, sel.ModeloID) {
		return fmt.Errorf("ese modelo no está en la lista de %s: vuelve a cargar los modelos",
			etiquetaDeModelo(conexion))
	}
	return s.Repo.GuardarSeleccionDeModelo(ctx, s.OwnerID, sel)
}

func (s *ServicioModelos) Desconectar(ctx context.Context, id string) error {
	bovedaID, err := s.Repo.RevocarConexionDeModelo(ctx, s.OwnerID, id)
	if errors.Is(err, repositorios.ErrSinModelo) {
		return nil
	}
	if err != nil {
		return err
	}
	if bovedaID != "" {
		_ = s.Repo.BorrarBoveda(ctx, bovedaID)
	}
	if elegida, err := s.Repo.SeleccionDeModelo(ctx, s.OwnerID); err == nil && elegida.ConexionID == id {
		_ = s.Repo.BorrarSeleccionDeModelo(ctx, s.OwnerID)
	}
	return nil
}

func (s *ServicioModelos) Refrescar(ctx context.Context, id string) error {
	conexion, err := s.Repo.ConexionDeModeloPorID(ctx, s.OwnerID, id)
	if err != nil {
		return err
	}
	clave, err := s.claveDe(ctx, conexion)
	if err != nil {
		return err
	}
	catalogo, err := s.catalogoDe(ctx, conexion.BaseURL, clave)
	if err != nil {
		_ = s.Repo.MarcarErrorDeModelo(ctx, conexion.ID, err.Error())
		return err
	}
	crudo, err := json.Marshal(catalogo)
	if err != nil {
		return err
	}
	return s.Repo.ActualizarModelosDeConexion(ctx, s.OwnerID, conexion.ID, crudo)
}

func (s *ServicioModelos) Config(ctx context.Context) (ConfigLLM, error) {
	base := ConfigLLM{
		MaxTokens:        s.MaxTokens,
		PrecioEntradaUSD: s.PrecioEntradaUSD,
		PrecioSalidaUSD:  s.PrecioSalidaUSD,
	}
	elegida, err := s.Repo.SeleccionDeModelo(ctx, s.OwnerID)
	if err != nil {
		if strings.TrimSpace(s.Entorno.Clave) == "" {
			return ConfigLLM{}, ErrSinLLM
		}
		return s.Entorno, nil
	}
	conexion, err := s.Repo.ConexionDeModeloPorID(ctx, s.OwnerID, elegida.ConexionID)
	if err != nil {
		if strings.TrimSpace(s.Entorno.Clave) == "" {
			return ConfigLLM{}, ErrSinLLM
		}
		return s.Entorno, nil
	}
	clave, err := s.claveDe(ctx, conexion)
	if err != nil {
		return ConfigLLM{}, err
	}
	base.Clave = clave
	base.BaseURL = conexion.BaseURL
	base.Modelo = elegida.ModeloID
	return base, nil
}

func (s *ServicioModelos) claveDe(ctx context.Context, conexion modelos.ConexionDeModelo) (string, error) {
	if conexion.BovedaID == "" {
		return "", fmt.Errorf("la conexión con %s no tiene clave guardada", etiquetaDeModelo(conexion))
	}
	blob, err := s.Repo.LeerBoveda(ctx, conexion.BovedaID)
	if err != nil {
		return "", fmt.Errorf("no pude leer la clave de %s: %w", etiquetaDeModelo(conexion), err)
	}
	claro, err := s.Boveda.Abrir(blob)
	if err != nil {
		return "", fmt.Errorf("no pude descifrar la clave de %s; hay que volver a conectarlo",
			etiquetaDeModelo(conexion))
	}
	return string(claro), nil
}

func (s *ServicioModelos) catalogoDe(ctx context.Context, baseURL, clave string) ([]map[string]any, error) {
	peticion, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	peticion.Header.Set("Authorization", "Bearer "+clave)
	peticion.Header.Set("Accept", "application/json")

	respuesta, err := s.http().Do(peticion)
	if err != nil {
		return nil, fmt.Errorf("no pude hablar con %s: %w", baseURL, err)
	}
	defer respuesta.Body.Close()

	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	switch respuesta.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("%s rechazó esa clave (%d): revisa que esté completa y sea de ese proveedor",
			baseURL, respuesta.StatusCode)
	}
	if respuesta.StatusCode < 200 || respuesta.StatusCode > 299 {
		return nil, fmt.Errorf("%s contestó %d al pedir los modelos: %s",
			baseURL, respuesta.StatusCode, recortarTexto(string(datos), 200))
	}

	catalogo := leerCatalogoDeModelos(datos)
	if len(catalogo) == 0 {
		return nil, fmt.Errorf("%s no devolvió ningún modelo; puede que la clave no tenga acceso a ninguno",
			baseURL)
	}
	return catalogo, nil
}

func (s *ServicioModelos) verificarClave(ctx context.Context, provider, baseURL, clave string,
	catalogo []map[string]any) (string, error) {
	if s.VerificarClave != nil {
		return s.VerificarClave(ctx, provider, baseURL, clave, catalogo)
	}
	switch provider {
	case "openrouter":
		return "", s.preguntarSiLaClaveVale(ctx, provider, clave, "openrouter.ai/settings/keys",
			http.MethodGet, baseURL+"/key", nil)
	case "nvidia":
		return s.probarConUnToken(ctx, provider, baseURL, clave, catalogo, "build.nvidia.com")
	case "inception":
		return s.probarConUnToken(ctx, provider, baseURL, clave, catalogo,
			"platform.inceptionlabs.ai")
	case "huggingface":
		return "", s.preguntarSiLaClaveVale(ctx, provider, clave, "huggingface.co/settings/tokens",
			http.MethodGet, "https://huggingface.co/api/whoami-v2", nil)
	}
	return "", nil
}

func (s *ServicioModelos) preguntarSiLaClaveVale(ctx context.Context, provider, clave, donde,
	metodo, url string, cuerpo []byte) error {

	var lector io.Reader
	if cuerpo != nil {
		lector = strings.NewReader(string(cuerpo))
	}
	peticion, err := http.NewRequestWithContext(ctx, metodo, url, lector)
	if err != nil {
		return err
	}
	peticion.Header.Set("Authorization", "Bearer "+clave)
	peticion.Header.Set("Accept", "application/json")
	if cuerpo != nil {
		peticion.Header.Set("Content-Type", "application/json")
	}

	respuesta, err := s.http().Do(peticion)
	if err != nil {
		return fmt.Errorf("no pude comprobar la clave con %s: %w", provider, err)
	}
	defer respuesta.Body.Close()
	datos, _ := io.ReadAll(io.LimitReader(respuesta.Body, 4<<10))
	if respuesta.StatusCode == http.StatusUnauthorized || respuesta.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%s no reconoce esa clave (%d): cópiala otra vez entera desde %s",
			provider, respuesta.StatusCode, donde)
	}
	if respuesta.StatusCode < 200 || respuesta.StatusCode > 299 {
		return fmt.Errorf("%s contestó %d al comprobar la clave: %s",
			provider, respuesta.StatusCode, recortarTexto(string(datos), 200))
	}
	return nil
}

func candidatosParaProbar(_ string, catalogo []map[string]any) []string {
	salida := make([]string, 0, maximoIntentosDeClave)
	for _, m := range catalogo {
		id, _ := m["id"].(string)
		if id == "" || esModeloQueNoConversa(id) {
			continue
		}
		salida = append(salida, id)
		if len(salida) == maximoIntentosDeClave {
			break
		}
	}
	return salida
}

const maximoIntentosDeClave = 12

func (s *ServicioModelos) probarConUnToken(ctx context.Context, provider, baseURL, clave string,
	catalogo []map[string]any, donde string) (string, error) {

	candidatos := candidatosParaProbar(provider, catalogo)
	if len(candidatos) == 0 {
		return "", nil
	}

	ctx, cancelar := context.WithTimeout(ctx, s.presupuestoDePrueba())
	defer cancelar()

	type intento struct {
		modelo  string
		estado  int
		detalle string
		error   error
	}
	salida := make(chan intento, len(candidatos))
	entrada := make(chan string)

	var corredores sync.WaitGroup
	for i := 0; i < intentosALaVez; i++ {
		corredores.Add(1)
		go func() {
			defer corredores.Done()
			for modelo := range entrada {
				salida <- s.intentarUnModelo(ctx, provider, baseURL, clave, modelo)
			}
		}()
	}
	go func() {
		defer close(entrada)
		for _, modelo := range candidatos {
			select {
			case entrada <- modelo:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		corredores.Wait()
		close(salida)
	}()

	var ultimo error
	sinModelos := true
	sinRespuesta, otros, probados := 0, 0, 0
	for resultado := range salida {
		probados++
		if resultado.error != nil {
			sinModelos = false
			sinRespuesta++
			ultimo = fmt.Errorf("%s no contestó a tiempo con %q: %w",
				provider, resultado.modelo, resultado.error)
			continue
		}
		switch {
		case resultado.estado >= 200 && resultado.estado <= 299:
			return resultado.modelo, nil
		case resultado.estado == http.StatusUnauthorized || resultado.estado == http.StatusForbidden:
			return "", fmt.Errorf("%s no reconoce esa clave (%d): cópiala otra vez entera desde %s",
				provider, resultado.estado, donde)
		case resultado.estado == http.StatusNotFound && esFuncionNoEncontrada(resultado.detalle):
			ultimo = fmt.Errorf("%s contestó 404 al comprobar la clave: %s",
				provider, recortarTexto(resultado.detalle, 200))
		case resultado.estado == http.StatusGone:
			ultimo = fmt.Errorf("%s retiró ese modelo (%d): %s",
				provider, resultado.estado, recortarTexto(resultado.detalle, 200))
		default:
			sinModelos = false
			otros++
			ultimo = fmt.Errorf("%s contestó %d al comprobar la clave: %s",
				provider, resultado.estado, recortarTexto(resultado.detalle, 200))
		}
	}

	switch {
	case sinModelos:
		return "", fmt.Errorf("%s acepta la clave, pero esa cuenta todavía no tiene ningún modelo habilitado: "+
			"NVIDIA contesta 404 «Not found for account» a todos los que probé. "+
			"Pide que activen «Public API Endpoints» en %s o conecta otro proveedor", provider, donde)
	case sinRespuesta > 0 && sinRespuesta == probados:
		return "", fmt.Errorf("%s tardó demasiado en contestar (%s probando modelos): la clave no llegó a "+
			"comprobarse. No es que esté mal: suele ser lentitud del proveedor. Vuelve a intentarlo en un "+
			"minuto; el detalle: %w", provider, s.presupuestoDePrueba(), ultimo)
	}
	return "", fmt.Errorf("%s no me dejó comprobar la clave con ningún modelo: %w", provider, ultimo)
}

func (s *ServicioModelos) intentarUnModelo(ctx context.Context, provider, baseURL, clave, modelo string) struct {
	modelo  string
	estado  int
	detalle string
	error   error
} {
	salida := struct {
		modelo  string
		estado  int
		detalle string
		error   error
	}{modelo: modelo}

	cuerpo, err := json.Marshal(map[string]any{
		"model":      modelo,
		"messages":   []map[string]any{{"role": "user", "content": "ping"}},
		"max_tokens": 1,
	})
	if err != nil {
		salida.error = err
		return salida
	}
	ctx, cancelar := context.WithTimeout(ctx, s.esperaPorModelo())
	defer cancelar()
	salida.estado, salida.detalle, salida.error = s.pedirUnToken(ctx, clave,
		baseURL+"/chat/completions", cuerpo)
	return salida
}

const presupuestoDePrueba = 20 * time.Second

const esperaPorModelo = 12 * time.Second

const intentosALaVez = 3

func esFuncionNoEncontrada(detalle string) bool {
	return strings.Contains(strings.ToLower(detalle), "not found for account")
}

func (s *ServicioModelos) pedirUnToken(ctx context.Context, clave, url string,
	cuerpo []byte) (int, string, error) {

	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(cuerpo)))
	if err != nil {
		return 0, "", err
	}
	peticion.Header.Set("Authorization", "Bearer "+clave)
	peticion.Header.Set("Content-Type", "application/json")
	peticion.Header.Set("Accept", "application/json")

	respuesta, err := s.http().Do(peticion)
	if err != nil {
		return 0, "", err
	}
	defer respuesta.Body.Close()
	datos, _ := io.ReadAll(io.LimitReader(respuesta.Body, 4<<10))
	return respuesta.StatusCode, string(datos), nil
}

func leerCatalogoDeModelos(datos []byte) []map[string]any {
	var envoltorio struct {
		Data []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			ContextLength int    `json:"context_length"`
			Pricing       *struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
			TopProvider struct {
				ContextLength int `json:"context_length"`
			} `json:"top_provider"`
			Architecture struct {
				InputModalities []string `json:"input_modalities"`
			} `json:"architecture"`
			Modality string `json:"modality"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if json.Unmarshal(datos, &envoltorio) != nil {
		return nil
	}

	salida := make([]map[string]any, 0, len(envoltorio.Data)+len(envoltorio.Models))
	for _, m := range envoltorio.Data {
		if m.ID == "" {
			continue
		}
		nombre := m.Name
		if nombre == "" {
			nombre = m.ID
		}
		contexto := m.ContextLength
		if contexto == 0 {
			contexto = m.TopProvider.ContextLength
		}
		entry := map[string]any{
			"id":            m.ID,
			"name":          nombre,
			"efforts":       []any{"off"},
			"images":        tieneImagenes(m.Architecture.InputModalities, m.Modality),
			"contextWindow": contexto,
		}
		if m.Pricing != nil {
			if entrada, okE := porMillon(m.Pricing.Prompt); okE {
				if salida, okS := porMillon(m.Pricing.Completion); okS {
					entry["pricing"] = map[string]any{"input": entrada, "output": salida}
				}
			}
		}
		if _, hay := entry["pricing"]; !hay {
			entry["pricing"] = "variable"
		}
		salida = append(salida, entry)
	}
	for _, m := range envoltorio.Models {
		if m.Name == "" {
			continue
		}
		salida = append(salida, map[string]any{
			"id":            m.Name,
			"name":          m.Name,
			"efforts":       []any{"off"},
			"images":        false,
			"contextWindow": 0,
			"pricing":       "variable",
		})
	}
	return salida
}

func tieneImagenes(modalities []string, modalidad string) bool {
	for _, m := range modalities {
		if m == "image" {
			return true
		}
	}
	return strings.Contains(modalidad, "image")
}

func porMillon(valor string) (float64, bool) {
	if valor == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(valor, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return math.Round(n*1_000_000*1e6) / 1e6, true
}

func elegidoPorDefecto(catalogo []map[string]any, modeloDelEntorno string) string {
	if modeloDelEntorno != "" {
		for _, m := range catalogo {
			if m["id"] == modeloDelEntorno {
				return modeloDelEntorno
			}
		}
	}
	for _, m := range catalogo {
		id, _ := m["id"].(string)
		if id != "" && !esModeloQueNoConversa(id) {
			return id
		}
	}
	return ""
}

func esModeloQueNoConversa(id string) bool {
	minuscula := strings.ToLower(id)
	for _, palabra := range []string{
		"embed", "rerank", "whisper", "tts", "dall-e", "moderation",
		"stable-diffusion", "flux", "guard", "bge-", "e5-",
	} {
		if strings.Contains(minuscula, palabra) {
			return true
		}
	}
	return false
}

func finalDeClave(clave string) string {
	if len(clave) <= 4 {
		return clave
	}
	return clave[len(clave)-4:]
}

func estaEnCatalogo(catalogo []byte, modeloID string) bool {
	var lista []struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(catalogo, &lista) != nil {
		return false
	}
	for _, m := range lista {
		if m.ID == modeloID {
			return true
		}
	}
	return false
}

func NombreDeProveedor(baseURL string) string {
	return proveedorDelEntorno(baseURL)
}
