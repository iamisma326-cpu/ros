// las habilidades (skills) vistas desde la interfaz.
//
// el agente ya las lleva en el prompt (RFC: catalogo de SKILL.md), pero el
// dueno no tenia donde ver que sabe hacer Rous ✨ ni que dice cada guia. estas dos
// rutas son de solo lectura: no editan ni activan nada, para que mirar no
// pueda romper el turno siguiente.
package controladores

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
)

// ControladorHabilidades sirve el catalogo de guias.
type ControladorHabilidades struct {
	// Directorio es la carpeta con una subcarpeta por habilidad con su
	// SKILL.md dentro. vacio = no hay catalogo que servir
	Directorio string
}

type habilidadUI struct {
	Nombre      string `json:"name"`
	Descripcion string `json:"description"`
	// Categoria es el prefijo del nombre cuando lo lleva ("data-and-spreadsheets"),
	// para poder agrupar en la interfaz sin inventar taxonomia
	Categoria string `json:"category,omitempty"`
	// Palabras es el conteo de caracteres de la guia: dice de un vistazo si
	// es una nota corta o un manual
	Caracteres int `json:"chars"`
}

// Rutas registra /api/skills y /api/skills/{nombre}.
func (c *ControladorHabilidades) Rutas(r chi.Router) {
	r.Get("/api/skills", c.Lista)
	r.Get("/api/skills/{nombre}", c.Detalle)
}

// Lista devuelve todas las habilidades ordenadas por nombre.
func (c *ControladorHabilidades) Lista(w http.ResponseWriter, r *http.Request) {
	salida, err := c.leerCatalogo()
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las habilidades: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, salida)
}

// Detalle devuelve el cuerpo de una guia, sin el frontmatter.
func (c *ControladorHabilidades) Detalle(w http.ResponseWriter, r *http.Request) {
	nombre := chi.URLParam(r, "nombre")
	// el nombre viene de la URL: solo se acepta lo que es un directorio
	// simple, nunca una ruta con .. o barra
	if nombre == "" || strings.ContainsAny(nombre, `/\`) || nombre == "." || nombre == ".." {
		escribirError(w, http.StatusBadRequest, "nombre de habilidad invalido")
		return
	}
	if c.Directorio == "" {
		escribirError(w, http.StatusNotFound, "no hay habilidades configuradas")
		return
	}

	ruta := filepath.Join(c.Directorio, nombre, "SKILL.md")
	datos, err := os.ReadFile(ruta)
	if err != nil {
		escribirError(w, http.StatusNotFound, "esa habilidad no existe")
		return
	}

	escribirJSON(w, http.StatusOK, map[string]any{
		"name":        nombre,
		"description": descripcionDeSkill(string(datos)),
		"markdown":    sinFrontmatter(string(datos)),
	})
}

func (c *ControladorHabilidades) leerCatalogo() ([]habilidadUI, error) {
	salida := []habilidadUI{}
	if c.Directorio == "" {
		return salida, nil
	}
	entradas, err := os.ReadDir(c.Directorio)
	if err != nil {
		if os.IsNotExist(err) {
			return salida, nil
		}
		return nil, err
	}
	for _, e := range entradas {
		if !e.IsDir() {
			continue
		}
		ruta := filepath.Join(c.Directorio, e.Name(), "SKILL.md")
		datos, err := os.ReadFile(ruta)
		if err != nil {
			continue
		}
		texto := string(datos)
		salida = append(salida, habilidadUI{
			Nombre:      e.Name(),
			Descripcion: descripcionDeSkill(texto),
			Categoria:   categoriaDeSkill(e.Name()),
			Caracteres:  len([]rune(texto)),
		})
	}
	sort.Slice(salida, func(i, j int) bool { return salida[i].Nombre < salida[j].Nombre })
	return salida, nil
}

// descripcionDeSkill saca el campo description del frontmatter. si no hay
// frontmatter devuelve la primera linea con texto, que al menos orienta.
func descripcionDeSkill(texto string) string {
	lineas := strings.Split(texto, "\n")
	dentro := false
	for _, linea := range lineas {
		recortada := strings.TrimSpace(linea)
		if recortada == "---" {
			if dentro {
				break
			}
			dentro = true
			continue
		}
		if dentro && strings.HasPrefix(recortada, "description:") {
			return strings.TrimSpace(strings.TrimPrefix(recortada, "description:"))
		}
	}
	for _, linea := range lineas {
		recortada := strings.TrimSpace(linea)
		if recortada == "" || recortada == "---" || strings.HasPrefix(recortada, "#") {
			continue
		}
		return recortada
	}
	return ""
}

// sinFrontmatter quita el bloque --- ... --- inicial.
func sinFrontmatter(texto string) string {
	if !strings.HasPrefix(strings.TrimSpace(texto), "---") {
		return texto
	}
	lineas := strings.Split(texto, "\n")
	inicio := -1
	for i, linea := range lineas {
		if strings.TrimSpace(linea) == "---" {
			if inicio < 0 {
				inicio = i
				continue
			}
			return strings.TrimSpace(strings.Join(lineas[i+1:], "\n"))
		}
	}
	if inicio >= 0 {
		return strings.TrimSpace(strings.Join(lineas[inicio+1:], "\n"))
	}
	return texto
}

// categoriaDeSkill agrupa por prefijo antes del primer guion, cuando el
// nombre lo lleva: "data-and-spreadsheets-csv" -> "data-and-spreadsheets".
// Los nombres de una sola palabra quedan sin categoria.
func categoriaDeSkill(nombre string) string {
	if i := strings.LastIndex(nombre, "-"); i > 0 {
		return nombre[:i]
	}
	return ""
}
