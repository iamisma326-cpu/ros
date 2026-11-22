package transportes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DatosNumeroMeta es lo que graph sabe del numero: sirve para saludar al dueno
// con el nombre real en vez de solo el id que pego.
type DatosNumeroMeta struct {
	NumeroVisible    string
	NombreVerificado string
	Calidad          string
}

func (c ConfigMeta) conDefectos() ConfigMeta {
	if c.VersionGraph == "" {
		c.VersionGraph = "v21.0"
	}
	if c.URLGraph == "" {
		c.URLGraph = "https://graph.facebook.com"
	}
	return c
}

// ValidarCredencialesMeta pregunta a graph si el token puede hablar por este
// numero y si el numero pertenece a la WABA indicada. Se llama ANTES de
// guardar: descubrir que la credencial no sirve en el primer mensaje que no
// sale es lo que hace creer que la conexion quedo hecha.
func ValidarCredencialesMeta(
	ctx context.Context,
	cliente *http.Client,
	cfg ConfigMeta,
	wabaID string,
) (DatosNumeroMeta, error) {
	if cliente == nil {
		cliente = &http.Client{Timeout: 20 * time.Second}
	}
	cfg = cfg.conDefectos()
	if cfg.TokenAcceso == "" {
		return DatosNumeroMeta{}, fmt.Errorf("falta el token de acceso")
	}
	if cfg.IDNumero == "" {
		return DatosNumeroMeta{}, fmt.Errorf("falta el id del numero de telefono")
	}

	cuerpo, codigo, err := leerGraph(ctx, cliente, cfg,
		fmt.Sprintf("/%s?fields=display_phone_number,verified_name,quality_rating", cfg.IDNumero))
	if err != nil {
		return DatosNumeroMeta{}, err
	}
	if codigo != http.StatusOK {
		return DatosNumeroMeta{}, fmt.Errorf("%s", motivoDeGraph(cuerpo, codigo))
	}

	var numero struct {
		NumeroVisible    string `json:"display_phone_number"`
		NombreVerificado string `json:"verified_name"`
		Calidad          string `json:"quality_rating"`
	}
	if err := json.Unmarshal(cuerpo, &numero); err != nil {
		return DatosNumeroMeta{}, fmt.Errorf("graph devolvio una respuesta ilegible: %w", err)
	}

	if wabaID != "" {
		if err := numeroPerteneceAWaba(ctx, cliente, cfg, wabaID); err != nil {
			return DatosNumeroMeta{}, err
		}
	}

	return DatosNumeroMeta{
		NumeroVisible:    numero.NumeroVisible,
		NombreVerificado: numero.NombreVerificado,
		Calidad:          numero.Calidad,
	}, nil
}

// Numero visible en whatsapp: la respuesta trae el numero tal cual (con
// espacios), pero para mostrar y para el jid queremos algo estable.
func NumeroMetaNormalizado(visible string) string {
	var digitos strings.Builder
	for _, r := range visible {
		if r >= '0' && r <= '9' {
			digitos.WriteRune(r)
		}
	}
	return digitos.String()
}

// SuscribirAppMeta apunta la app duena del token a los eventos de esta WABA.
// Es best-effort: sin esto el canal envia pero no recibe, y la pantalla lo
// advierte. La suscripcion se puede hacer tambien desde el panel de Meta.
func SuscribirAppMeta(ctx context.Context, cliente *http.Client, cfg ConfigMeta, wabaID string) error {
	if cliente == nil {
		cliente = &http.Client{Timeout: 20 * time.Second}
	}
	cfg = cfg.conDefectos()
	if wabaID == "" {
		return fmt.Errorf("falta el id de la cuenta de whatsapp business")
	}
	cuerpo, codigo, err := escribirGraph(ctx, cliente, cfg, http.MethodPost,
		fmt.Sprintf("/%s/subscribed_apps", wabaID), nil)
	if err != nil {
		return err
	}
	if codigo != http.StatusOK {
		return fmt.Errorf("%s", motivoDeGraph(cuerpo, codigo))
	}
	return nil
}

func numeroPerteneceAWaba(
	ctx context.Context,
	cliente *http.Client,
	cfg ConfigMeta,
	wabaID string,
) error {
	cuerpo, codigo, err := leerGraph(ctx, cliente, cfg,
		fmt.Sprintf("/%s/phone_numbers?fields=id&limit=200", wabaID))
	if err != nil {
		return err
	}
	if codigo != http.StatusOK {
		return fmt.Errorf("%s", motivoDeGraph(cuerpo, codigo))
	}

	var lista struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(cuerpo, &lista); err != nil {
		return fmt.Errorf("graph devolvio una respuesta ilegible al listar los numeros: %w", err)
	}
	if len(lista.Data) == 0 {
		return fmt.Errorf("la cuenta %s no devolvio ningun numero; revisa que el token tenga acceso a esta cuenta en el panel de Meta", wabaID)
	}
	for _, item := range lista.Data {
		if item.ID == cfg.IDNumero {
			return nil
		}
	}
	return fmt.Errorf("el numero %s no pertenece a la cuenta %s; revisa en el panel de Meta a que cuenta esta ligado", cfg.IDNumero, wabaID)
}

func leerGraph(
	ctx context.Context,
	cliente *http.Client,
	cfg ConfigMeta,
	ruta string,
) ([]byte, int, error) {
	return escribirGraph(ctx, cliente, cfg, http.MethodGet, ruta, nil)
}

func escribirGraph(
	ctx context.Context,
	cliente *http.Client,
	cfg ConfigMeta,
	metodo, ruta string,
	cuerpo []byte,
) ([]byte, int, error) {
	url := strings.TrimRight(cfg.URLGraph, "/") + "/" + cfg.VersionGraph + ruta
	var lector io.Reader
	if cuerpo != nil {
		lector = strings.NewReader(string(cuerpo))
	}
	peticion, err := http.NewRequestWithContext(ctx, metodo, url, lector)
	if err != nil {
		return nil, 0, err
	}
	if cuerpo != nil {
		peticion.Header.Set("Content-Type", "application/json")
	}
	peticion.Header.Set("Authorization", "Bearer "+cfg.TokenAcceso)

	respuesta, err := cliente.Do(peticion)
	if err != nil {
		return nil, 0, fmt.Errorf("no pude llamar a graph: %w", err)
	}
	defer respuesta.Body.Close()
	recibido, err := io.ReadAll(io.LimitReader(respuesta.Body, 1<<20))
	if err != nil {
		return nil, 0, err
	}
	return recibido, respuesta.StatusCode, nil
}

func motivoDeGraph(cuerpo []byte, codigo int) string {
	var sobre struct {
		Error struct {
			Message   string `json:"message"`
			ErrorData struct {
				Details string `json:"details"`
			} `json:"error_data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(cuerpo, &sobre); err == nil {
		if detalle := strings.TrimSpace(sobre.Error.ErrorData.Details); detalle != "" {
			return detalle
		}
		if mensaje := strings.TrimSpace(sobre.Error.Message); mensaje != "" {
			return mensaje
		}
	}
	if texto := strings.TrimSpace(string(cuerpo)); texto != "" {
		return recortar(texto, 300)
	}
	return fmt.Sprintf("la API de Meta respondio HTTP %d", codigo)
}
