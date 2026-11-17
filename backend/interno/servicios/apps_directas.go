// acciones integradas para las apps que no tienen servidor mcp.
//
// sheets, docs y tasks solo publican una api rest: no hay `tools/list` del que
// descubrir nada. sus acciones se declaran aqui, en codigo, y viajan al agente
// por el mismo camino que las de un mcp (`apps` las lista, `app_tool` las
// ejecuta): asi el modelo no aprende una segunda forma de llamar a las cosas.
//
// lo que NO se hace aqui: construir hojas a base de formulas ni reescribir
// documentos. cada accion es una peticion concreta a un endpoint concreto, y lo
// que devuelve se resume en texto para el turno.
package servicios

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"ros/backend/interno/modelos"
)

// largoMaximoRespuesta acota lo que se le mete al modelo en el turno.
const largoMaximoRespuesta = 6000

// HerramientaDirecta es una accion de una app sin mcp.
type HerramientaDirecta struct {
	Nombre      string
	Descripcion string
	Esquema     map[string]any
	// Armar prepara la peticion a partir de lo que mando el modelo
	Armar func(args map[string]any) (peticionDirecta, error)
}

// peticionDirecta es una llamada ya resuelta a la api de la app.
type peticionDirecta struct {
	Metodo  string
	Ruta    string
	Cuerpo  any
	Resumen func(datos []byte) string
}

// herramientasDe devuelve las acciones integradas de una app del catalogo.
//
// vacio para las apps mcp: esas traen las suyas al conectarse, y declararlas
// aqui haria que el agente viera dos veces la misma accion.
func herramientasDe(app App) []HerramientaDirecta {
	if app.Transporte != TransporteDirecto {
		return nil
	}
	switch app.Slug {
	case "googlesheets":
		return herramientasDeSheets()
	case "googledocs":
		return herramientasDeDocs()
	case "googletasks":
		return herramientasDeTasks()
	}
	return nil
}

// DescubiertasDe traduce las acciones integradas al formato que consume el
// agente, el mismo que el de las herramientas descubiertas de un mcp.
func DescubiertasDe(app App) []modelos.HerramientaDescubierta {
	out := make([]modelos.HerramientaDescubierta, 0, 4)
	for _, h := range herramientasDe(app) {
		esquema, err := json.Marshal(h.Esquema)
		if err != nil {
			continue
		}
		out = append(out, modelos.HerramientaDescubierta{
			RedirectURI: app.Endpoint,
			Nombre:      h.Nombre,
			Descripcion: h.Descripcion,
			Esquema:     esquema,
		})
	}
	return out
}

// TieneDirecta dice si la accion existe, sin ejecutarla.
func TieneDirecta(app App, herramienta string) bool {
	for _, h := range herramientasDe(app) {
		if h.Nombre == herramienta {
			return true
		}
	}
	return false
}

// EjecutarDirecta corre una accion integrada contra la api de la app.
func (s *ServicioApps) EjecutarDirecta(ctx context.Context, app App, token, herramienta string, args map[string]any) (string, error) {
	for _, h := range herramientasDe(app) {
		if h.Nombre != herramienta {
			continue
		}
		peticion, err := h.Armar(args)
		if err != nil {
			return "", err
		}
		datos, err := s.pedir(ctx, peticion.Metodo, app.Endpoint+peticion.Ruta, token, peticion.Cuerpo)
		if err != nil {
			return "", err
		}
		if peticion.Resumen == nil {
			return "hecho", nil
		}
		return peticion.Resumen(datos), nil
	}
	return "", fmt.Errorf("la aplicación %s no tiene la acción %q", app.Nombre, herramienta)
}

// --- cliente http ---

// pedir hace la llamada a la api con el token del dueno.
//
// el token viaja en la cabecera y nunca en la url: una url acaba en logs y en
// el historial del navegador.
func (s *ServicioApps) pedir(ctx context.Context, metodo, destino, token string, cuerpo any) ([]byte, error) {
	var envio io.Reader
	if cuerpo != nil {
		crudo, err := json.Marshal(cuerpo)
		if err != nil {
			return nil, err
		}
		envio = strings.NewReader(string(crudo))
	}

	peticion, err := http.NewRequestWithContext(ctx, metodo, destino, envio)
	if err != nil {
		return nil, err
	}
	peticion.Header.Set("Authorization", "Bearer "+token)
	if cuerpo != nil {
		peticion.Header.Set("Content-Type", "application/json")
	}

	cliente := s.http()
	respuesta, err := cliente.Do(peticion)
	if err != nil {
		return nil, err
	}
	defer respuesta.Body.Close()

	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, largoMaximoRespuesta*4))
	if err != nil {
		return nil, err
	}
	if respuesta.StatusCode < 200 || respuesta.StatusCode > 299 {
		// el cuerpo del error de google dice justo lo que falta (scope, api sin
		// habilitar, id equivocado): tirarlo dejaria al dueno sin pista
		return nil, fmt.Errorf("la api contestó %d: %s", respuesta.StatusCode, recortarTexto(string(datos), 300))
	}
	return datos, nil
}

func recortarTexto(s string, maximo int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maximo {
		return s
	}
	return s[:maximo] + "…"
}

// --- utilidades ---

// idDeGoogle saca el id de una url de google o devuelve lo que le dieron.
//
// el dueno pega lo que tiene a mano, y casi siempre es la url del navegador.
func idDeGoogle(valor string) string {
	v := strings.TrimSpace(valor)
	if v == "" {
		return ""
	}
	if i := strings.Index(v, "/d/"); i >= 0 {
		resto := v[i+3:]
		if j := strings.IndexAny(resto, "/?#"); j >= 0 {
			return resto[:j]
		}
		return resto
	}
	if strings.Contains(v, "://") {
		if i := strings.LastIndex(v, "/"); i >= 0 {
			return v[i+1:]
		}
	}
	return v
}

// textoDe pide un campo de texto.
func textoDe(args map[string]any, campo string) string {
	v, _ := args[campo].(string)
	return strings.TrimSpace(v)
}

// valoresDe convierte lo que mando el modelo en filas de celdas.
//
// el modelo manda `["a","b"]` cuando la fila es una; sheets espera
// `[["a","b"]]`. se acepta lo primero porque es el error mas facil de cometer.
func valoresDe(args map[string]any) [][]any {
	crudo, ok := args["valores"].([]any)
	if !ok || len(crudo) == 0 {
		return nil
	}
	if _, esFila := crudo[0].([]any); !esFila {
		return [][]any{crudo}
	}
	filas := make([][]any, 0, len(crudo))
	for _, fila := range crudo {
		if celdas, ok := fila.([]any); ok {
			filas = append(filas, celdas)
		}
	}
	return filas
}

// esquemaDe arma el json schema de una accion. repetirlo a mano en once
// acciones es donde se cuelan los fallos.
func esquemaDe(propiedades map[string]any, obligatorios ...string) map[string]any {
	esquema := map[string]any{
		"type":       "object",
		"properties": propiedades,
	}
	if len(obligatorios) > 0 {
		esquema["required"] = obligatorios
	}
	return esquema
}

func campo(descripcion string) map[string]any {
	return map[string]any{"type": "string", "description": descripcion}
}

func listaDeFilas(descripcion string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": descripcion,
		"items":       map[string]any{"type": "array", "items": map[string]any{}},
	}
}

// --- google sheets ---

func herramientasDeSheets() []HerramientaDirecta {
	return []HerramientaDirecta{
		{
			Nombre:      "leer_rango",
			Descripcion: "Lee celdas de una hoja de cálculo. Devuelve las filas con las celdas separadas por tabuladores.",
			Esquema: esquemaDe(map[string]any{
				"id":    campo("id de la hoja de cálculo, o su url entera"),
				"rango": campo("rango A1, ej: Hoja 1!A1:D20"),
			}, "id", "rango"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id, rango := idDeGoogle(textoDe(args, "id")), textoDe(args, "rango")
				if id == "" || rango == "" {
					return peticionDirecta{}, fmt.Errorf("hacen falta `id` y `rango`")
				}
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/spreadsheets/" + url.PathEscape(id) + "/values/" + url.PathEscape(rango),
					Resumen: func(datos []byte) string {
						var salida struct {
							Values [][]any `json:"values"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Values) == 0 {
							return "el rango está vacío"
						}
						lineas := make([]string, 0, len(salida.Values))
						for _, fila := range salida.Values {
							celdas := make([]string, 0, len(fila))
							for _, celda := range fila {
								celdas = append(celdas, fmt.Sprint(celda))
							}
							lineas = append(lineas, strings.Join(celdas, "\t"))
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
		{
			Nombre:      "escribir_rango",
			Descripcion: "Escribe valores en un rango, reemplazando lo que hubiera. Los valores pueden ser números o texto.",
			Esquema: esquemaDe(map[string]any{
				"id":      campo("id de la hoja de cálculo, o su url entera"),
				"rango":   campo("rango A1 donde empieza, ej: Hoja 1!A1"),
				"valores": listaDeFilas("filas a escribir, cada fila es una lista de celdas"),
			}, "id", "rango", "valores"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id, rango := idDeGoogle(textoDe(args, "id")), textoDe(args, "rango")
				filas := valoresDe(args)
				if id == "" || rango == "" || len(filas) == 0 {
					return peticionDirecta{}, fmt.Errorf("hacen falta `id`, `rango` y `valores`")
				}
				return peticionDirecta{
					Metodo: http.MethodPut,
					Ruta: "/spreadsheets/" + url.PathEscape(id) + "/values/" + url.PathEscape(rango) +
						"?valueInputOption=USER_ENTERED",
					Cuerpo:  map[string]any{"values": filas},
					Resumen: resumenDeEscritura,
				}, nil
			},
		},
		{
			Nombre:      "anadir_filas",
			Descripcion: "Añade filas al final de los datos de una hoja, sin pisar lo que ya hay.",
			Esquema: esquemaDe(map[string]any{
				"id":      campo("id de la hoja de cálculo, o su url entera"),
				"rango":   campo("hoja y columna donde buscar el final, ej: Hoja 1!A1"),
				"valores": listaDeFilas("filas a añadir"),
			}, "id", "rango", "valores"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id, rango := idDeGoogle(textoDe(args, "id")), textoDe(args, "rango")
				filas := valoresDe(args)
				if id == "" || rango == "" || len(filas) == 0 {
					return peticionDirecta{}, fmt.Errorf("hacen falta `id`, `rango` y `valores`")
				}
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta: "/spreadsheets/" + url.PathEscape(id) + "/values/" + url.PathEscape(rango) +
						":append?valueInputOption=USER_ENTERED",
					Cuerpo:  map[string]any{"values": filas},
					Resumen: resumenDeEscritura,
				}, nil
			},
		},
		{
			Nombre:      "listar_hojas",
			Descripcion: "Dice cómo se llama la hoja de cálculo y qué pestañas tiene, con su id numérico.",
			Esquema: esquemaDe(map[string]any{
				"id": campo("id de la hoja de cálculo, o su url entera"),
			}, "id"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id := idDeGoogle(textoDe(args, "id"))
				if id == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `id`")
				}
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/spreadsheets/" + url.PathEscape(id) + "?fields=properties.title,sheets.properties",
					Resumen: func(datos []byte) string {
						var salida struct {
							Properties struct {
								Title string `json:"title"`
							} `json:"properties"`
							Sheets []struct {
								Properties struct {
									SheetID int    `json:"sheetId"`
									Title   string `json:"title"`
								} `json:"properties"`
							} `json:"sheets"`
						}
						if json.Unmarshal(datos, &salida) != nil {
							return recortarTexto(string(datos), 500)
						}
						partes := make([]string, 0, len(salida.Sheets))
						for _, hoja := range salida.Sheets {
							partes = append(partes, fmt.Sprintf("%s (id %d)", hoja.Properties.Title, hoja.Properties.SheetID))
						}
						return fmt.Sprintf("%s — pestañas: %s", salida.Properties.Title, strings.Join(partes, ", "))
					},
				}, nil
			},
		},
		{
			Nombre:      "crear_hoja",
			Descripcion: "Crea una hoja de cálculo nueva y devuelve su enlace.",
			Esquema: esquemaDe(map[string]any{
				"titulo": campo("nombre de la hoja de cálculo"),
			}, "titulo"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				titulo := textoDe(args, "titulo")
				if titulo == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `titulo`")
				}
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/spreadsheets",
					Cuerpo: map[string]any{"properties": map[string]any{"title": titulo}},
					Resumen: func(datos []byte) string {
						var salida struct {
							SpreadsheetID  string `json:"spreadsheetId"`
							SpreadsheetURL string `json:"spreadsheetUrl"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.SpreadsheetID == "" {
							return recortarTexto(string(datos), 500)
						}
						return fmt.Sprintf("creada: %s (id %s)", salida.SpreadsheetURL, salida.SpreadsheetID)
					},
				}, nil
			},
		},
	}
}

func resumenDeEscritura(datos []byte) string {
	var salida struct {
		Updates struct {
			UpdatedRange string `json:"updatedRange"`
			UpdatedCells int    `json:"updatedCells"`
		} `json:"updates"`
	}
	if json.Unmarshal(datos, &salida) != nil || salida.Updates.UpdatedRange == "" {
		return "escrito"
	}
	return fmt.Sprintf("escritas %d celdas en %s", salida.Updates.UpdatedCells, salida.Updates.UpdatedRange)
}

// --- google docs ---

func herramientasDeDocs() []HerramientaDirecta {
	return []HerramientaDirecta{
		{
			Nombre:      "leer_documento",
			Descripcion: "Devuelve el texto de un documento de Google Docs.",
			Esquema: esquemaDe(map[string]any{
				"id": campo("id del documento, o su url entera"),
			}, "id"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id := idDeGoogle(textoDe(args, "id"))
				if id == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `id`")
				}
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/documents/" + url.PathEscape(id),
					Resumen: func(datos []byte) string {
						var doc struct {
							Title string `json:"title"`
							Body  struct {
								Content []struct {
									Paragraph struct {
										Elements []struct {
											TextRun struct {
												Content string `json:"content"`
											} `json:"textRun"`
										} `json:"elements"`
									} `json:"paragraph"`
								} `json:"content"`
							} `json:"body"`
						}
						if json.Unmarshal(datos, &doc) != nil {
							return recortarTexto(string(datos), 500)
						}
						var texto strings.Builder
						for _, bloque := range doc.Body.Content {
							for _, elemento := range bloque.Paragraph.Elements {
								texto.WriteString(elemento.TextRun.Content)
							}
						}
						salida := strings.TrimSpace(texto.String())
						if salida == "" {
							return fmt.Sprintf("%s — el documento está vacío", doc.Title)
						}
						return doc.Title + "\n\n" + recortarTexto(salida, largoMaximoRespuesta)
					},
				}, nil
			},
		},
		{
			Nombre:      "crear_documento",
			Descripcion: "Crea un documento nuevo y devuelve su enlace.",
			Esquema: esquemaDe(map[string]any{
				"titulo": campo("título del documento"),
			}, "titulo"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				titulo := textoDe(args, "titulo")
				if titulo == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `titulo`")
				}
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/documents",
					Cuerpo: map[string]any{"title": titulo},
					Resumen: func(datos []byte) string {
						var salida struct {
							DocumentID string `json:"documentId"`
							Title      string `json:"title"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.DocumentID == "" {
							return recortarTexto(string(datos), 500)
						}
						return fmt.Sprintf("creado: https://docs.google.com/document/d/%s/edit (id %s)",
							salida.DocumentID, salida.DocumentID)
					},
				}, nil
			},
		},
		{
			Nombre:      "anadir_texto",
			Descripcion: "Escribe texto al final de un documento.",
			Esquema: esquemaDe(map[string]any{
				"id":    campo("id del documento, o su url entera"),
				"texto": campo("texto a añadir al final"),
			}, "id", "texto"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id, texto := idDeGoogle(textoDe(args, "id")), textoDe(args, "texto")
				if id == "" || texto == "" {
					return peticionDirecta{}, fmt.Errorf("hacen falta `id` y `texto`")
				}
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/documents/" + url.PathEscape(id) + ":batchUpdate",
					Cuerpo: map[string]any{"requests": []any{
						map[string]any{"insertText": map[string]any{
							"text": texto,
							// sin ubicación, google lo pone al final del cuerpo
							"endOfSegmentLocation": map[string]any{"segmentId": ""},
						}},
					}},
					Resumen: func([]byte) string { return "texto añadido al final del documento" },
				}, nil
			},
		},
	}
}

// --- google tasks ---

func herramientasDeTasks() []HerramientaDirecta {
	return []HerramientaDirecta{
		{
			Nombre:      "listar_tareas",
			Descripcion: "Lista las tareas pendientes de la lista principal.",
			Esquema:     esquemaDe(map[string]any{}),
			Armar: func(map[string]any) (peticionDirecta, error) {
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/lists/@default/tasks?showCompleted=false&maxResults=100",
					Resumen: func(datos []byte) string {
						var salida struct {
							Items []struct {
								Title  string `json:"title"`
								Status string `json:"status"`
								Due    string `json:"due"`
							} `json:"items"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Items) == 0 {
							return "no hay tareas pendientes"
						}
						lineas := make([]string, 0, len(salida.Items))
						for _, t := range salida.Items {
							linea := "- " + t.Title
							if t.Due != "" {
								linea += " (vence " + t.Due[:min(10, len(t.Due))] + ")"
							}
							lineas = append(lineas, linea)
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
		{
			Nombre:      "crear_tarea",
			Descripcion: "Añade una tarea a la lista principal, con notas y fecha si hacen falta.",
			Esquema: esquemaDe(map[string]any{
				"titulo": campo("título de la tarea"),
				"notas":  campo("detalle opcional"),
				"vence":  campo("fecha límite en formato AAAA-MM-DD, opcional"),
			}, "titulo"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				titulo := textoDe(args, "titulo")
				if titulo == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `titulo`")
				}
				cuerpo := map[string]any{"title": titulo}
				if notas := textoDe(args, "notas"); notas != "" {
					cuerpo["notes"] = notas
				}
				if vence := textoDe(args, "vence"); vence != "" {
					cuerpo["due"] = vence + "T00:00:00.000Z"
				}
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/lists/@default/tasks",
					Cuerpo: cuerpo,
					Resumen: func(datos []byte) string {
						var salida struct {
							Title  string `json:"title"`
							Status string `json:"status"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.Title == "" {
							return "tarea creada"
						}
						return fmt.Sprintf("tarea creada: %s (%s)", salida.Title, salida.Status)
					},
				}, nil
			},
		},
		{
			Nombre:      "completar_tarea",
			Descripcion: "Marca una tarea como completada. Necesita su id, que sale de listar_tareas.",
			Esquema: esquemaDe(map[string]any{
				"id": campo("id de la tarea"),
			}, "id"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id := textoDe(args, "id")
				if id == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `id`")
				}
				return peticionDirecta{
					Metodo: http.MethodPatch,
					Ruta:   "/lists/@default/tasks/" + url.PathEscape(id),
					Cuerpo: map[string]any{"status": "completed"},
					Resumen: func([]byte) string {
						return "tarea marcada como completada"
					},
				}, nil
			},
		},
	}
}
