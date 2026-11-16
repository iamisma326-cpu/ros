package controladores

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
)

func escribirSkill(t *testing.T, dir, nombre, contenido string) {
	t.Helper()
	ruta := filepath.Join(dir, nombre)
	if err := os.MkdirAll(ruta, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ruta, "SKILL.md"), []byte(contenido), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestListaDeHabilidadesLeeFrontmatter(t *testing.T) {
	dir := t.TempDir()
	escribirSkill(t, dir, "calendar", "---\nname: calendar\ndescription: Planifica tu día.\n---\n\n# Calendario\n\nCuerpo.\n")
	escribirSkill(t, dir, "data-and-spreadsheets-csv", "---\ndescription: Arma CSV.\n---\nCuerpo\n")

	c := &ControladorHabilidades{Directorio: dir}
	r := chi.NewRouter()
	c.Rutas(r)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/skills", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("estado %d: %s", w.Code, w.Body.String())
	}
	var lista []habilidadUI
	if err := json.Unmarshal(w.Body.Bytes(), &lista); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(lista) != 2 {
		t.Fatalf("items=%d", len(lista))
	}
	if lista[0].Nombre != "calendar" || lista[0].Descripcion != "Planifica tu día." {
		t.Errorf("primera=%+v", lista[0])
	}
	// la categoria se deduce del prefijo
	if lista[1].Categoria != "data-and-spreadsheets" {
		t.Errorf("categoria=%q", lista[1].Categoria)
	}
}

func TestDetalleDeHabilidadQuitaFrontmatter(t *testing.T) {
	dir := t.TempDir()
	escribirSkill(t, dir, "calendar", "---\nname: calendar\ndescription: Planifica.\n---\n\n# Calendario\n\nCuerpo útil.\n")
	c := &ControladorHabilidades{Directorio: dir}
	r := chi.NewRouter()
	c.Rutas(r)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/skills/calendar", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("estado %d", w.Code)
	}
	var cuerpo map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &cuerpo)
	md, _ := cuerpo["markdown"].(string)
	if md == "" || md[0] == '-' {
		t.Errorf("markdown=%q", md)
	}
	if cuerpo["description"] != "Planifica." {
		t.Errorf("description=%v", cuerpo["description"])
	}
}

func TestDetalleRechazaRutas(t *testing.T) {
	c := &ControladorHabilidades{Directorio: t.TempDir()}
	r := chi.NewRouter()
	c.Rutas(r)

	// chi no deja pasar ".." en un segmento, pero un nombre con barra sí
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/skills/..%2F..%2Fetc", nil))
	if w.Code == http.StatusOK {
		t.Errorf("debia rechazar la ruta: %s", w.Body.String())
	}
}

func TestSinDirectorioDevuelveListaVacia(t *testing.T) {
	c := &ControladorHabilidades{}
	r := chi.NewRouter()
	c.Rutas(r)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/skills", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("estado %d", w.Code)
	}
	if w.Body.String() != "[]\n" && w.Body.String() != "[]" {
		t.Errorf("cuerpo=%q", w.Body.String())
	}
}
