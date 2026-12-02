package servicios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ros/backend/interno/modelos"
)

const largoMaximoRespuesta = 6000

type HerramientaDirecta struct {
	Nombre      string
	Descripcion string
	Esquema     map[string]any
	Armar       func(args map[string]any) (peticionDirecta, error)
}

type peticionDirecta struct {
	Metodo  string
	Ruta    string
	Cuerpo  any
	Resumen func(datos []byte) string
	Despues func(datos []byte) (*peticionDirecta, error)
	// Pasos permite encadenar más peticiones que el tope por defecto (por
	// ejemplo, una por cada correo que devuelve una búsqueda de Gmail).
	Pasos int
}

const pasosMaximos = 3

func herramientasDe(app App) []HerramientaDirecta {
	if app.Transporte != TransporteDirecto {
		return nil
	}
	switch app.Slug {
	case "gmail":
		return herramientasDeGmail()
	case "googlesheets":
		return herramientasDeSheets()
	case "googledocs":
		return herramientasDeDocs()
	case "googletasks":
		return herramientasDeTasks()
	case "googlecalendar":
		return herramientasDeCalendar()
	case "googledrive":
		return herramientasDeDrive()
	case "googleclassroom":
		return herramientasDeClassroom()
	}
	return nil
}

// idDeCurso normaliza lo que el modelo mande como "curso". Los ids de
// Classroom son números largos; un nombre ("Legislación") o un enlace pegado
// construye una URL rota y Google responde 404 con HTML. Se acepta el número
// pelado, un alias "courses/123" y el id dentro de un enlace.
func idDeCurso(crudo string) (string, error) {
	x := strings.TrimSpace(crudo)
	x = strings.TrimPrefix(x, "courses/")
	if i := strings.LastIndex(x, "/"); i >= 0 { // enlace completo alternateLink (…/c/4315…)
		x = x[i+1:]
	}
	if j := strings.LastIndex(x, "#"); j >= 0 {
		x = x[:j]
	}
	x = strings.TrimSpace(x)
	if x == "" {
		return "", errors.New("el id del curso llegó vacío: llama listar_cursos y usa el número que sale entre [id: …]")
	}
	for _, r := range x {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("%q no es un id de Classroom (son números, ej: 43152397723): llama listar_cursos y copia el [id: …]", recortar(crudo, 60))
		}
	}
	return x, nil
}

func herramientasDeClassroom() []HerramientaDirecta {
	return []HerramientaDirecta{
		{
			Nombre:      "listar_cursos",
			Descripcion: "Lista tus clases activas de Google Classroom.",
			Esquema: esquemaDe(map[string]any{
				"cuantos": campo("cuántas clases como máximo, por defecto 30"),
			}),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				consulta := url.Values{}
				consulta.Set("pageSize", cuantosDe(args, 30))
				consulta.Set("courseStates", "ACTIVE")
				consulta.Set("fields", "courses(id,name,section,alternateLink,courseState)")
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/courses?" + consulta.Encode(),
					Resumen: func(datos []byte) string {
						var salida struct {
							Courses []struct {
								Id      string `json:"id"`
								Name    string `json:"name"`
								Section string `json:"section"`
								Link    string `json:"alternateLink"`
								Estado  string `json:"courseState"`
							} `json:"courses"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Courses) == 0 {
							return "no hay clases activas en Classroom"
						}
						lineas := make([]string, 0, len(salida.Courses))
						for _, c := range salida.Courses {
							linea := "- " + c.Name
							if c.Section != "" {
								linea += " (" + c.Section + ")"
							}
							if c.Id != "" {
								linea += " [id: " + c.Id + "]"
							}
							lineas = append(lineas, linea)
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
		{
			Nombre:      "ver_curso",
			Descripcion: "Muestra el detalle de una clase: sección, descripción, código de inscripción y enlace.",
			Esquema: esquemaDe(map[string]any{
				"curso": campo("id de la clase, sale de listar_cursos"),
			}, "curso"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				curso, errCurso := idDeCurso(textoDe(args, "curso"))
				if errCurso != nil {
					return peticionDirecta{}, errCurso
				}
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/courses/" + url.QueryEscape(curso) + "?fields=name,section,descriptionHeading,description,room,enrollmentCode,alternateLink,courseState",
					Resumen: func(datos []byte) string {
						var salida struct {
							Name    string `json:"name"`
							Section string `json:"section"`
							Titulo  string `json:"descriptionHeading"`
							Detalle string `json:"description"`
							Room    string `json:"room"`
							Codigo  string `json:"enrollmentCode"`
							Link    string `json:"alternateLink"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.Name == "" {
							return "no pude leer esa clase"
						}
						lineas := []string{"Clase: " + salida.Name}
						if salida.Section != "" {
							lineas = append(lineas, "Sección: "+salida.Section)
						}
						if salida.Titulo != "" {
							lineas = append(lineas, "Tema: "+salida.Titulo)
						}
						if salida.Detalle != "" {
							lineas = append(lineas, "Detalle: "+salida.Detalle)
						}
						if salida.Room != "" {
							lineas = append(lineas, "Aula: "+salida.Room)
						}
						if salida.Codigo != "" {
							lineas = append(lineas, "Código de inscripción: "+salida.Codigo)
						}
						if salida.Link != "" {
							lineas = append(lineas, "Enlace: "+salida.Link)
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
		{
			Nombre:      "listar_avisos",
			Descripcion: "Lista los avisos recientes de una clase.",
			Esquema: esquemaDe(map[string]any{
				"curso":   campo("id de la clase, sale de listar_cursos"),
				"cuantos": campo("cuántos avisos como máximo, por defecto 10"),
			}, "curso"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				curso, errCurso := idDeCurso(textoDe(args, "curso"))
				if errCurso != nil {
					return peticionDirecta{}, errCurso
				}
				consulta := url.Values{}
				consulta.Set("pageSize", cuantosDe(args, 10))
				consulta.Set("fields", "announcements(id,text,createTime)")
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/courses/" + url.QueryEscape(curso) + "/announcements?" + consulta.Encode(),
					Resumen: func(datos []byte) string {
						var salida struct {
							Avisos []struct {
								Id     string `json:"id"`
								Texto  string `json:"text"`
								Creado string `json:"createTime"`
							} `json:"announcements"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Avisos) == 0 {
							return "no hay avisos en esa clase"
						}
						lineas := make([]string, 0, len(salida.Avisos))
						for _, a := range salida.Avisos {
							linea := "- " + a.Creado + " · " + a.Texto
							if a.Id != "" {
								linea += " [id: " + a.Id + "]"
							}
							lineas = append(lineas, linea)
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
		{
			Nombre:      "listar_trabajos",
			Descripcion: "Lista las tareas y materiales evaluados de una clase, con su fecha de entrega.",
			Esquema: esquemaDe(map[string]any{
				"curso":   campo("id de la clase, sale de listar_cursos"),
				"cuantos": campo("cuántos trabajos como máximo, por defecto 25"),
			}, "curso"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				curso, errCurso := idDeCurso(textoDe(args, "curso"))
				if errCurso != nil {
					return peticionDirecta{}, errCurso
				}
				consulta := url.Values{}
				consulta.Set("pageSize", cuantosDe(args, 25))
				consulta.Set("fields", "courseWork(id,title,dueDate,dueTime,maxPoints,alternateLink)")
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/courses/" + url.QueryEscape(curso) + "/courseWork?" + consulta.Encode(),
					Resumen: func(datos []byte) string {
						var salida struct {
							Trabajos []struct {
								Id      string `json:"id"`
								Titulo  string `json:"title"`
								Entrega struct {
									Year  int `json:"year"`
									Month int `json:"month"`
									Day   int `json:"day"`
								} `json:"dueDate"`
								Hora struct {
									Hours   int `json:"hours"`
									Minutes int `json:"minutes"`
								} `json:"dueTime"`
								Puntos int `json:"maxPoints"`
							} `json:"courseWork"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Trabajos) == 0 {
							return "no hay trabajos publicados en esa clase"
						}
						lineas := make([]string, 0, len(salida.Trabajos))
						for _, t := range salida.Trabajos {
							linea := "- " + t.Titulo
							if t.Entrega.Year > 0 {
								cuando := fmt.Sprintf("%04d-%02d-%02d", t.Entrega.Year, t.Entrega.Month, t.Entrega.Day)
								if t.Hora.Hours > 0 || t.Hora.Minutes > 0 {
									cuando += fmt.Sprintf(" %02d:%02d", t.Hora.Hours, t.Hora.Minutes)
								}
								linea += " — entrega: " + cuando
							} else {
								linea += " — sin fecha de entrega"
							}
							if t.Puntos > 0 {
								linea += fmt.Sprintf(" · %d puntos", t.Puntos)
							}
							if t.Id != "" {
								linea += " [id: " + t.Id + "]"
							}
							lineas = append(lineas, linea)
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
		{
			Nombre:      "mis_entregas",
			Descripcion: "Lista tus entregas en una clase y su estado (sin entregar, entregada, calificada). Cruza los ids con listar_trabajos para saber de qué tarea se trata.",
			Esquema: esquemaDe(map[string]any{
				"curso":   campo("id de la clase, sale de listar_cursos"),
				"cuantos": campo("cuántas entregas como máximo, por defecto 30"),
			}, "curso"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				curso, errCurso := idDeCurso(textoDe(args, "curso"))
				if errCurso != nil {
					return peticionDirecta{}, errCurso
				}
				consulta := url.Values{}
				consulta.Set("userId", "me")
				consulta.Set("pageSize", cuantosDe(args, 30))
				consulta.Set("fields", "studentSubmissions(courseWorkId,state,updateTime)")
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/courses/" + url.QueryEscape(curso) + "/studentSubmissions?" + consulta.Encode(),
					Resumen: func(datos []byte) string {
						var salida struct {
							Entregas []struct {
								Trabajo string `json:"courseWorkId"`
								Estado  string `json:"state"`
								Cambio  string `json:"updateTime"`
							} `json:"studentSubmissions"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Entregas) == 0 {
							return "no hay entregas registradas para ti en esa clase"
						}
						estados := map[string]string{
							"NEW":                  "sin entregar",
							"CREATED":              "borrador",
							"TURNED_IN":            "entregada",
							"RETURNED":             "revisada y devuelta",
							"RECLAIMED_BY_STUDENT": "reabierta",
						}
						lineas := make([]string, 0, len(salida.Entregas))
						for _, e := range salida.Entregas {
							linea := "- tarea " + e.Trabajo
							if estado, hay := estados[e.Estado]; hay {
								linea += " — " + estado
							} else {
								linea += " — " + e.Estado
							}
							if e.Cambio != "" {
								linea += " (" + e.Cambio + ")"
							}
							lineas = append(lineas, linea)
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
	}
}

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

func TieneDirecta(app App, herramienta string) bool {
	for _, h := range herramientasDe(app) {
		if h.Nombre == herramienta {
			return true
		}
	}
	return false
}

func (s *ServicioApps) EjecutarDirecta(ctx context.Context, app App, token, herramienta string, args map[string]any) (string, error) {
	for _, h := range herramientasDe(app) {
		if h.Nombre != herramienta {
			continue
		}
		peticion, err := h.Armar(args)
		if err != nil {
			return "", err
		}

		partes := make([]string, 0, 2)
		limite := pasosMaximos
		if peticion.Pasos > limite {
			limite = peticion.Pasos
		}
		for paso := 0; paso < limite; paso++ {
			datos, err := s.pedir(ctx, peticion.Metodo, app.Endpoint+peticion.Ruta, token, peticion.Cuerpo)
			if err != nil {
				if otra, corregido := s.corregirPestana(ctx, app, token, &peticion, err); corregido {
					peticion = *otra
					datos, err = s.pedir(ctx, peticion.Metodo, app.Endpoint+peticion.Ruta, token, peticion.Cuerpo)
				}
				if err != nil {
					if len(partes) > 0 {
						return strings.Join(partes, " — ") + "; no pude escribir los datos: " + err.Error(), nil
					}
					return "", err
				}
			}

			if peticion.Resumen != nil {
				if texto := peticion.Resumen(datos); texto != "" {
					partes = append(partes, texto)
				}
			}
			if peticion.Despues == nil {
				break
			}
			siguiente, err := peticion.Despues(datos)
			if err != nil {
				if len(partes) > 0 {
					return strings.Join(partes, " — ") + "; quedó a medias: " + err.Error(), nil
				}
				return "", err
			}
			if siguiente == nil {
				break
			}
			if siguiente.Pasos > limite {
				limite = siguiente.Pasos
			}
			peticion = *siguiente
		}

		if len(partes) == 0 {
			return "hecho", nil
		}
		return strings.Join(partes, " — "), nil
	}
	return "", fmt.Errorf("la aplicación %s no tiene la acción %q", app.Nombre, herramienta)
}

func (s *ServicioApps) corregirPestana(ctx context.Context, app App, token string, p *peticionDirecta, err error) (*peticionDirecta, bool) {
	if err == nil || app.Slug != "googlesheets" {
		return nil, false
	}
	if !strings.Contains(err.Error(), "Unable to parse range") {
		return nil, false
	}
	id, rango, resto, ok := partesDelRango(p.Ruta)
	if !ok {
		return nil, false
	}
	real, errPestana := s.pestanaDe(ctx, app, token, id)
	if errPestana != nil || real == "" {
		return nil, false
	}
	copia := *p
	copia.Ruta = "/spreadsheets/" + url.PathEscape(id) + "/values/" +
		url.PathEscape(real+"!"+rango) + resto
	return &copia, true
}

func partesDelRango(ruta string) (id, rango, resto string, ok bool) {
	despues, resto, _ := strings.Cut(ruta, "?")
	if resto != "" {
		resto = "?" + resto
	}
	i := strings.Index(despues, "/values/")
	if i < 0 {
		return "", "", "", false
	}
	nombre := despues[:i]
	nombre = strings.TrimPrefix(nombre, "/spreadsheets/")
	crudo, err := url.PathUnescape(despues[i+len("/values/"):])
	if err != nil {
		return "", "", "", false
	}
	j := strings.Index(crudo, "!")
	if j < 0 || j == 0 {
		return "", "", "", false
	}
	return nombre, crudo[j+1:], resto, true
}

func (s *ServicioApps) pestanaDe(ctx context.Context, app App, token, id string) (string, error) {
	datos, err := s.pedir(ctx, http.MethodGet,
		app.Endpoint+"/spreadsheets/"+url.PathEscape(id)+"?fields=sheets.properties.title", token, nil)
	if err != nil {
		return "", err
	}
	var salida struct {
		Sheets []struct {
			Properties struct {
				Title string `json:"title"`
			} `json:"properties"`
		} `json:"sheets"`
	}
	if json.Unmarshal(datos, &salida) != nil || len(salida.Sheets) == 0 {
		return "", fmt.Errorf("la hoja no dijo cómo se llama su primera pestaña")
	}
	return salida.Sheets[0].Properties.Title, nil
}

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

func textoDe(args map[string]any, campo string) string {
	v, _ := args[campo].(string)
	return strings.TrimSpace(v)
}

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
			Nombre: "escribir_rango",
			Descripcion: "Escribe valores en un rango, reemplazando lo que hubiera. Los valores pueden ser números o texto. " +
				"El rango lleva delante la pestaña, tal como la devolvió `crear_hoja`.",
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
			Nombre: "anadir_filas",
			Descripcion: "Añade filas al final de los datos de una hoja, sin pisar lo que ya hay. " +
				"El rango lleva delante la pestaña, tal como la devolvió `crear_hoja`.",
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
			Nombre: "crear_hoja",
			Descripcion: "Crea una hoja de cálculo nueva. Si le pasas `valores`, la crea ya llena en la misma acción: " +
				"es lo que hay que hacer cuando piden una hoja CON datos. Devuelve el enlace, el id y el nombre de la pestaña.",
			Esquema: esquemaDe(map[string]any{
				"titulo":  campo("nombre del archivo de la hoja de cálculo"),
				"pestana": campo("nombre de la primera pestaña; por defecto «Hoja 1»"),
				"valores": listaDeFilas("filas a escribir, con su cabecera si la lleva. cada fila es una lista de celdas"),
			}, "titulo"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				titulo := textoDe(args, "titulo")
				if titulo == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `titulo`")
				}
				pestana := textoDe(args, "pestana")
				if pestana == "" {
					pestana = "Hoja 1"
				}
				filas := valoresDe(args)
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/spreadsheets?fields=spreadsheetId,spreadsheetUrl,sheets.properties.title",
					Cuerpo: map[string]any{
						"properties": map[string]any{"title": titulo},
						"sheets": []any{
							map[string]any{"properties": map[string]any{"title": pestana}},
						},
					},
					Resumen: func(datos []byte) string {
						var salida struct {
							SpreadsheetID  string `json:"spreadsheetId"`
							SpreadsheetURL string `json:"spreadsheetUrl"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.SpreadsheetID == "" {
							return recortarTexto(string(datos), 500)
						}
						return fmt.Sprintf("creada: %s (id %s, pestaña «%s»)",
							salida.SpreadsheetURL, salida.SpreadsheetID, pestana)
					},
					Despues: func(datos []byte) (*peticionDirecta, error) {
						if len(filas) == 0 {
							return nil, nil
						}
						var salida struct {
							SpreadsheetID string `json:"spreadsheetId"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.SpreadsheetID == "" {
							return nil, fmt.Errorf("la hoja se creó pero no pude leer su id para escribirle los datos")
						}
						return &peticionDirecta{
							Metodo: http.MethodPut,
							Ruta: "/spreadsheets/" + url.PathEscape(salida.SpreadsheetID) +
								"/values/" + url.PathEscape(pestana+"!A1") +
								"?valueInputOption=USER_ENTERED",
							Cuerpo:  map[string]any{"values": filas},
							Resumen: resumenDeEscritura,
						}, nil
					},
				}, nil
			},
		},
	}
}

func resumenDeEscritura(datos []byte) string {
	var salida struct {
		UpdatedRange string `json:"updatedRange"`
		UpdatedCells int    `json:"updatedCells"`
		Updates      struct {
			UpdatedRange string `json:"updatedRange"`
			UpdatedCells int    `json:"updatedCells"`
		} `json:"updates"`
	}
	if json.Unmarshal(datos, &salida) != nil {
		return "escrito"
	}
	rango, celdas := salida.UpdatedRange, salida.UpdatedCells
	if rango == "" {
		rango, celdas = salida.Updates.UpdatedRange, salida.Updates.UpdatedCells
	}
	if rango == "" {
		return "escrito"
	}
	return fmt.Sprintf("escritas %d celdas en %s", celdas, rango)
}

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
							"text":                 texto,
							"endOfSegmentLocation": map[string]any{"segmentId": ""},
						}},
					}},
					Resumen: func([]byte) string { return "texto añadido al final del documento" },
				}, nil
			},
		},
	}
}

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

func herramientasDeCalendar() []HerramientaDirecta {
	return []HerramientaDirecta{
		{
			Nombre:      "listar_eventos",
			Descripcion: "Lista los próximos eventos del calendario principal.",
			Esquema: esquemaDe(map[string]any{
				"desde":   campo("fecha y hora de inicio en formato RFC3339, opcional: por defecto ahora"),
				"hasta":   campo("fecha y hora de fin en formato RFC3339, opcional"),
				"cuantos": campo("cuántos eventos como máximo, por defecto 25"),
			}),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				consulta := url.Values{}
				consulta.Set("singleEvents", "true")
				consulta.Set("orderBy", "startTime")
				desde := textoDe(args, "desde")
				if desde == "" {
					desde = ahoraRFC3339()
				}
				consulta.Set("timeMin", desde)
				if hasta := textoDe(args, "hasta"); hasta != "" {
					consulta.Set("timeMax", hasta)
				}
				consulta.Set("maxResults", cuantosDe(args, 25))
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/calendars/primary/events?" + consulta.Encode(),
					Resumen: func(datos []byte) string {
						var salida struct {
							Items []struct {
								Id      string `json:"id"`
								Summary string `json:"summary"`
								Start   struct {
									DateTime string `json:"dateTime"`
									Date     string `json:"date"`
								} `json:"start"`
								Location string `json:"location"`
							} `json:"items"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Items) == 0 {
							return "no hay eventos en ese rango"
						}
						lineas := make([]string, 0, len(salida.Items))
						for _, e := range salida.Items {
							cuando := e.Start.DateTime
							if cuando == "" {
								cuando = e.Start.Date + " (todo el día)"
							}
							linea := "- " + cuando + " · " + e.Summary
							if e.Location != "" {
								linea += " (" + e.Location + ")"
							}
							if e.Id != "" {
								linea += " [id: " + e.Id + "]"
							}
							lineas = append(lineas, linea)
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
		{
			Nombre:      "crear_evento",
			Descripcion: "Crea un evento en el calendario principal. Si solo se da la fecha, dura todo el día.",
			Esquema: esquemaDe(map[string]any{
				"titulo":      campo("título del evento"),
				"inicio":      campo("inicio: RFC3339 (2026-03-04T15:00:00-05:00) o fecha AAAA-MM-DD"),
				"fin":         campo("fin, mismo formato que inicio; opcional"),
				"descripcion": campo("detalle opcional"),
				"lugar":       campo("lugar opcional"),
			}, "titulo", "inicio"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				titulo := textoDe(args, "titulo")
				inicio := textoDe(args, "inicio")
				if titulo == "" || inicio == "" {
					return peticionDirecta{}, fmt.Errorf("hacen falta `titulo` e `inicio`")
				}
				fin := textoDe(args, "fin")
				cuerpo := map[string]any{"summary": titulo}
				if todoElDia(inicio) {
					if fin == "" || !todoElDia(fin) {
						fin = diaSiguiente(inicio)
					}
					cuerpo["start"] = map[string]any{"date": inicio}
					cuerpo["end"] = map[string]any{"date": fin}
				} else {
					if fin == "" {
						fin = unaHoraDespues(inicio)
					}
					cuerpo["start"] = map[string]any{"dateTime": inicio}
					cuerpo["end"] = map[string]any{"dateTime": fin}
				}
				if descripcion := textoDe(args, "descripcion"); descripcion != "" {
					cuerpo["description"] = descripcion
				}
				if lugar := textoDe(args, "lugar"); lugar != "" {
					cuerpo["location"] = lugar
				}
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/calendars/primary/events",
					Cuerpo: cuerpo,
					Resumen: func(datos []byte) string {
						var salida struct {
							Summary string `json:"summary"`
							Start   struct {
								DateTime string `json:"dateTime"`
								Date     string `json:"date"`
							} `json:"start"`
							HTMLLink string `json:"htmlLink"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.Summary == "" {
							return "evento creado"
						}
						cuando := salida.Start.DateTime
						if cuando == "" {
							cuando = salida.Start.Date
						}
						return fmt.Sprintf("evento creado: %s el %s", salida.Summary, cuando)
					},
				}, nil
			},
		},
		{
			Nombre:      "borrar_evento",
			Descripcion: "Borra un evento. Necesita su id, que sale de listar_eventos.",
			Esquema: esquemaDe(map[string]any{
				"id": campo("id del evento"),
			}, "id"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id := textoDe(args, "id")
				if id == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `id`")
				}
				return peticionDirecta{
					Metodo: http.MethodDelete,
					Ruta:   "/calendars/primary/events/" + url.PathEscape(id),
					Resumen: func([]byte) string {
						return "evento borrado"
					},
				}, nil
			},
		},
		{
			Nombre:      "listar_calendarios",
			Descripcion: "Lista los calendarios de la cuenta con su id.",
			Esquema:     esquemaDe(map[string]any{}),
			Armar: func(map[string]any) (peticionDirecta, error) {
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/users/me/calendarList?maxResults=50",
					Resumen: func(datos []byte) string {
						var salida struct {
							Items []struct {
								Summary string `json:"summary"`
								Primary bool   `json:"primary"`
							} `json:"items"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Items) == 0 {
							return "no hay calendarios"
						}
						lineas := make([]string, 0, len(salida.Items))
						for _, c := range salida.Items {
							linea := "- " + c.Summary
							if c.Primary {
								linea += " (principal)"
							}
							lineas = append(lineas, linea)
						}
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
	}
}

func herramientasDeDrive() []HerramientaDirecta {
	const campos = "fields=files(id,name,mimeType,modifiedTime,webViewLink)"
	return []HerramientaDirecta{
		{
			Nombre:      "listar_archivos",
			Descripcion: "Lista los archivos más recientes que Rous puede ver.",
			Esquema: esquemaDe(map[string]any{
				"cuantos": campo("cuántos archivos como máximo, por defecto 25"),
			}),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				consulta := url.Values{}
				consulta.Set("pageSize", cuantosDe(args, 25))
				consulta.Set("orderBy", "modifiedTime desc")
				consulta.Set("fields", "files(id,name,mimeType,modifiedTime,webViewLink)")
				return peticionDirecta{
					Metodo:  http.MethodGet,
					Ruta:    "/files?" + consulta.Encode(),
					Resumen: resumenDeArchivos,
				}, nil
			},
		},
		{
			Nombre:      "buscar_archivos",
			Descripcion: "Busca archivos por nombre.",
			Esquema: esquemaDe(map[string]any{
				"nombre": campo("parte del nombre a buscar"),
			}, "nombre"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				nombre := textoDe(args, "nombre")
				if nombre == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `nombre`")
				}
				consulta := url.Values{}
				consulta.Set("q", "name contains '"+escaparDeDrive(nombre)+"' and trashed=false")
				consulta.Set("pageSize", "25")
				consulta.Set("fields", "files(id,name,mimeType,modifiedTime,webViewLink)")
				return peticionDirecta{
					Metodo:  http.MethodGet,
					Ruta:    "/files?" + consulta.Encode(),
					Resumen: resumenDeArchivos,
				}, nil
			},
		},
		{
			Nombre:      "crear_carpeta",
			Descripcion: "Crea una carpeta en el Drive.",
			Esquema: esquemaDe(map[string]any{
				"nombre": campo("nombre de la carpeta"),
				"dentro": campo("id de la carpeta madre, opcional"),
			}, "nombre"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				nombre := textoDe(args, "nombre")
				if nombre == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `nombre`")
				}
				cuerpo := map[string]any{
					"name":     nombre,
					"mimeType": "application/vnd.google-apps.folder",
				}
				if dentro := textoDe(args, "dentro"); dentro != "" {
					cuerpo["parents"] = []string{dentro}
				}
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/files?fields=id,name,webViewLink",
					Cuerpo: cuerpo,
					Resumen: func(datos []byte) string {
						var salida struct {
							Name string `json:"name"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.Name == "" {
							return "carpeta creada"
						}
						return "carpeta creada: " + salida.Name
					},
				}, nil
			},
		},
		{
			Nombre:      "renombrar_archivo",
			Descripcion: "Cambia el nombre de un archivo o carpeta. Necesita su id, que sale de listar_archivos.",
			Esquema: esquemaDe(map[string]any{
				"id":     campo("id del archivo"),
				"nombre": campo("nombre nuevo"),
			}, "id", "nombre"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id, nombre := textoDe(args, "id"), textoDe(args, "nombre")
				if id == "" || nombre == "" {
					return peticionDirecta{}, fmt.Errorf("hacen falta `id` y `nombre`")
				}
				return peticionDirecta{
					Metodo: http.MethodPatch,
					Ruta:   "/files/" + url.PathEscape(id) + "?fields=id,name",
					Cuerpo: map[string]any{"name": nombre},
					Resumen: func(datos []byte) string {
						var salida struct {
							Name string `json:"name"`
						}
						if json.Unmarshal(datos, &salida) != nil || salida.Name == "" {
							return "archivo renombrado"
						}
						return "archivo renombrado: " + salida.Name
					},
				}, nil
			},
		},
	}
}

func resumenDeArchivos(datos []byte) string {
	var salida struct {
		Files []struct {
			Name     string `json:"name"`
			MimeType string `json:"mimeType"`
			Modified string `json:"modifiedTime"`
		} `json:"files"`
	}
	if json.Unmarshal(datos, &salida) != nil || len(salida.Files) == 0 {
		return "no hay archivos a la vista (Drive solo muestra lo que Rous creó o lo que se le abrió)"
	}
	lineas := make([]string, 0, len(salida.Files))
	for _, f := range salida.Files {
		linea := "- " + f.Name
		if f.MimeType != "" {
			linea += " (" + tipoLegible(f.MimeType) + ")"
		}
		if len(f.Modified) >= 10 {
			linea += " · " + f.Modified[:10]
		}
		lineas = append(lineas, linea)
	}
	return strings.Join(lineas, "\n")
}

func tipoLegible(mime string) string {
	switch {
	case strings.Contains(mime, "folder"):
		return "carpeta"
	case strings.Contains(mime, "spreadsheet"):
		return "hoja"
	case strings.Contains(mime, "document"):
		return "documento"
	case strings.Contains(mime, "presentation"):
		return "presentación"
	case strings.Contains(mime, "pdf"):
		return "pdf"
	case strings.HasPrefix(mime, "image/"):
		return "imagen"
	}
	return mime
}

func escaparDeDrive(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `'`, `\'`)
}

func todoElDia(valor string) bool {
	return len(valor) == 10
}

func diaSiguiente(fecha string) string {
	d, err := time.Parse("2006-01-02", fecha)
	if err != nil {
		return fecha
	}
	return d.AddDate(0, 0, 1).Format("2006-01-02")
}

func unaHoraDespues(valor string) string {
	t, err := time.Parse(time.RFC3339, valor)
	if err != nil {
		return valor
	}
	return t.Add(time.Hour).Format(time.RFC3339)
}

func ahoraRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func cuantosDe(args map[string]any, porDefecto int) string {
	cuantos := porDefecto
	switch v := args["cuantos"].(type) {
	case float64:
		if int(v) > 0 {
			cuantos = int(v)
		}
	case int:
		if v > 0 {
			cuantos = v
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
			cuantos = n
		}
	}
	if cuantos > 100 {
		cuantos = 100
	}
	return strconv.Itoa(cuantos)
}
