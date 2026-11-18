package controladores

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
)

type ControladorHabilidades struct {
	Directorio string
}

type habilidadUI struct {
	Nombre      string `json:"name"`
	Descripcion string `json:"description"`
	Categoria   string `json:"category,omitempty"`
	Caracteres  int    `json:"chars"`
}

func (c *ControladorHabilidades) Rutas(r chi.Router) {
	r.Get("/api/skills", c.Lista)
	r.Get("/api/skills/{nombre}", c.Detalle)
}

func (c *ControladorHabilidades) Lista(w http.ResponseWriter, r *http.Request) {
	salida, err := c.leerCatalogo()
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las habilidades: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, salida)
}

func (c *ControladorHabilidades) Detalle(w http.ResponseWriter, r *http.Request) {
	nombre := chi.URLParam(r, "nombre")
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

func categoriaDeSkill(nombre string) string {
	if i := strings.LastIndex(nombre, "-"); i > 0 {
		return nombre[:i]
	}
	return ""
}
