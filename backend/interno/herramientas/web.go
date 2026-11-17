// web_search: buscar en internet con Tavily.
//
// sin esta herramienta el agente solo sabe lo que se dijo en el chat y lo que
// viene en el prompt: no puede responder "¿cómo está el dólar hoy?".
// Tavily da 1.000 consultas al mes gratis; la llamada es una POST con la
// clave y devuelve snippets ya limpios.
package herramientas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var (
	urlTavily     = "https://api.tavily.com/search" // var para que los tests la cambien
	timeoutTavily = 15 * time.Second
	menteRespTav  = int64(1) << 16 // 64 KB: suficiente para 8 resultados
)

// resultadoTavily es un resultado del buscador.
type resultadoTavily struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

// WebSearch es lo que web_search necesita: correr la búsqueda.
type WebSearch interface {
	BuscarWeb(ctx context.Context, query string, days int) (string, error)
}

// ClaveWebSearch lee la clave por turno: si el dueno la agrega en railway, el
// próximo turno ya funciona sin redesplegar.
func ClaveWebSearch() string {
	return strings.TrimSpace(os.Getenv("TAVILY_API_KEY"))
}

// RegistrarWebSearch añade web_search si hay clave. sin clave no se registra:
// el modelo no debe ver un boton que solo sabe reventar, y Tavily cobra por
// consulta, así que que las herramientas visibles digan la verdad.
func RegistrarWebSearch(r *Registro, p WebSearch) {
	if p == nil {
		return
	}
	r.Registrar(Herramienta{
		Nombre: "web_search",
		Descripcion: "Busca en internet. Úsala para datos de hoy (precios, noticias, clima) " +
			"o cualquier cosa que no esté en la conversación. Devuelve extractos, no documentos " +
			"completos: si un resultado apunta a un PDF o a una hoja publicada, ábrela después " +
			"con una acción que lea páginas (`buscar_herramientas` te dice cuál) antes de dar " +
			"el dato por perdido.",
		Esquema: objeto(map[string]any{
			"query": texto("la búsqueda, como la escribirías en un buscador"),
			"days":  entero("opcional: limita a resultados de los últimos N días"),
		}, "query"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Query string `json:"query"`
				Days  int    `json:"days"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			in.Query = strings.TrimSpace(in.Query)
			if in.Query == "" {
				return "", errors.New("la consulta esta vacia")
			}
			return p.BuscarWeb(c, in.Query, in.Days)
		},
	})
}

// Tavily es el proveedor por defecto.
type Tavily struct {
	Clave   string
	Cliente *http.Client
}

func NuevoTavily(clave string) *Tavily {
	return &Tavily{Clave: clave, Cliente: &http.Client{Timeout: timeoutTavily}}
}

// BuscarWeb manda la consulta y arma un texto compacto para el modelo.
func (t *Tavily) BuscarWeb(ctx context.Context, query string, days int) (string, error) {
	if strings.TrimSpace(t.Clave) == "" {
		return "", errors.New("la búsqueda web no está configurada: falta TAVILY_API_KEY")
	}
	cuerpo := map[string]any{
		"query":          query,
		"max_results":    8,
		"search_depth":   "basic",
		"include_answer": true,
	}
	if days > 0 {
		cuerpo["days"] = days
	}
	raw, err := json.Marshal(cuerpo)
	if err != nil {
		return "", err
	}
	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, urlTavily, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	peticion.Header.Set("Content-Type", "application/json")
	peticion.Header.Set("Authorization", "Bearer "+t.Clave)

	respuesta, err := t.Cliente.Do(peticion)
	if err != nil {
		return "", fmt.Errorf("no pude hablar con el buscador: %w", err)
	}
	defer respuesta.Body.Close()

	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, menteRespTav))
	if err != nil {
		return "", err
	}
	if respuesta.StatusCode != http.StatusOK {
		return "", fmt.Errorf("el buscador respondio %d: %s", respuesta.StatusCode, truncar(string(datos), 300))
	}

	var out struct {
		Answer  string            `json:"answer"`
		Results []resultadoTavily `json:"results"`
	}
	if err := json.Unmarshal(datos, &out); err != nil {
		return "", fmt.Errorf("no entendi la respuesta del buscador: %w", err)
	}
	if len(out.Results) == 0 && out.Answer == "" {
		return "No encontré nada útil. Prueba con otras palabras.", nil
	}

	var b strings.Builder
	if out.Answer != "" {
		b.WriteString("Resumen: " + out.Answer + "\n\n")
	}
	for i, r := range out.Results {
		b.WriteString(fmt.Sprintf("%d. %s (%s)\n", i+1, r.Title, r.URL))
		resumen := r.Content
		if tr := []rune(resumen); len(tr) > 400 {
			resumen = string(tr[:400]) + "…"
		}
		resumen = strings.ReplaceAll(resumen, "\n\n", "\n")
		b.WriteString(resumen + "\n\n")
	}
	return b.String(), nil
}

func truncar(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
