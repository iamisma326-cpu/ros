package herramientas_test

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"ros/backend/interno/herramientas"
)

var traducidas = []string{
	"artifacts",
	"business-finance",
	"calendar",
	"connected-apps",
	"crm-bandeja",
	"customer-support",
	"data-and-spreadsheets",
	"documents-and-forms",
	"ecommerce-operations",
	"events-and-leisure",
	"family-admin",
	"files-and-knowledge",
	"food-and-groceries",
	"health-admin",
	"hiring-and-career",
	"home-services",
	"inbox",
	"learning-and-study",
	"personal-finance",
	"privacy-and-accounts",
	"project-operations",
	"research",
	"sales-and-crm",
	"schedules-and-watches",
	"shopping",
	"software-and-websites",
	"subscriptions-and-bills",
	"travel",
	"visual-replies",
	"writing-and-content",
}

func registroConCatalogo(t *testing.T) *herramientas.Registro {
	t.Helper()
	dir := "../../habilidades"
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("no hay catalogo en %s", dir)
	}
	r := herramientas.NuevoRegistro()
	herramientas.RegistrarPrioritarias(r, &herramientas.Contexto{DirectorioHabilidades: dir})
	return r.ConCatalogo(dir)
}

func TestLasHabilidadesTraducidasSeLeen(t *testing.T) {
	r := registroConCatalogo(t)

	listado, err := r.Ejecutar(context.Background(), "skills", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}

	for _, nombre := range traducidas {
		if !strings.Contains(listado, nombre) {
			t.Errorf("%q no aparece en el catalogo", nombre)
		}

		cuerpo, err := r.Ejecutar(context.Background(), "skills",
			json.RawMessage(`{"nombre":"`+nombre+`"}`))
		if err != nil {
			t.Errorf("no pude leer %q: %v", nombre, err)
			continue
		}
		if len(cuerpo) < 200 {
			t.Errorf("%q se leyo muy corto (%d bytes): quiza el archivo esta vacio", nombre, len(cuerpo))
		}
	}
}

func TestLasHabilidadesNoConservanElTituloEnIngles(t *testing.T) {
	dir := "../../habilidades"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no hay catalogo")
	}

	titulosIngleses := map[string]string{
		"business-finance":        "# Business finance",
		"calendar":                "# Calendar",
		"customer-support":        "# Customer support",
		"data-and-spreadsheets":   "# Data and spreadsheets",
		"documents-and-forms":     "# Documents and forms",
		"events-and-leisure":      "# Events and leisure",
		"family-admin":            "# Family administration",
		"food-and-groceries":      "# Food and groceries",
		"health-admin":            "# Health administration",
		"hiring-and-career":       "# Hiring and career",
		"home-services":           "# Home services",
		"inbox":                   "# Inbox",
		"learning-and-study":      "# Learning and study",
		"personal-finance":        "# Personal finance",
		"project-operations":      "# Project operations",
		"research":                "# Research",
		"sales-and-crm":           "# Sales and CRM",
		"shopping":                "# Shopping",
		"subscriptions-and-bills": "# Subscriptions and bills",
		"travel":                  "# Travel",
		"writing-and-content":     "# Writing and content",
	}

	for _, nombre := range traducidas {
		ingles, ok := titulosIngleses[nombre]
		if !ok {
			continue
		}
		datos, err := os.ReadFile(dir + "/" + nombre + "/SKILL.md")
		if err != nil {
			continue
		}
		for _, linea := range strings.Split(string(datos), "\n") {
			if strings.TrimSpace(linea) == ingles {
				t.Errorf("%q conserva el titulo en ingles: %q", nombre, ingles)
			}
		}
	}
}

func TestLasSkillsNoNombranHerramientasInexistentes(t *testing.T) {
	dir := "../../habilidades"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no hay catalogo")
	}

	reales := map[string]bool{}
	r := herramientas.NuevoRegistro()
	ctx := &herramientas.Contexto{DirectorioHabilidades: dir}
	herramientas.RegistrarPrioritarias(r, ctx)
	herramientas.RegistrarMemoria(r, ctx)
	herramientas.RegistrarProgramaciones(r, ctx)
	herramientas.RegistrarProactivas(r, ctx)
	herramientas.RegistrarApps(r, ctx)
	for _, d := range r.Definiciones() {
		reales[d.Nombre] = true
	}
	if len(reales) == 0 {
		t.Fatal("no hay herramientas registradas: el test no comprobaria nada")
	}

	patron := regexp.MustCompile(`\b[a-z][a-z0-9]*(_[a-z0-9]+)+\b`)

	excepciones := map[string]bool{
		"n8n":            true,
		"agent_ep":       true,
		"source_url":     true,
		"una_vez":        true,
		"en_minutos":     true,
		"ultimo_mensaje": true,
	}

	for _, nombre := range traducidas {
		datos, err := os.ReadFile(dir + "/" + nombre + "/SKILL.md")
		if err != nil {
			continue
		}
		for _, coincidencia := range patron.FindAllString(string(datos), -1) {
			if reales[coincidencia] || excepciones[coincidencia] {
				continue
			}
			t.Errorf("%q nombra la herramienta %q, que este CRM no tiene", nombre, coincidencia)
		}
	}
}

func TestElCatalogoTraeLaDescripcion(t *testing.T) {
	r := registroConCatalogo(t)

	for _, h := range r.Catalogo() {
		if h.Descripcion == "" {
			t.Errorf("%q no trae descripcion", h.Nombre)
		}
		if !strings.HasPrefix(h.Descripcion, strings.ToUpper(h.Descripcion[:1])) {
			t.Errorf("%q: la descripcion no empieza en mayuscula: %q", h.Nombre, h.Descripcion)
		}
	}
}

func TestElFrontmatterEsValido(t *testing.T) {
	dir := "../../habilidades"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no hay catalogo")
	}

	for _, nombre := range traducidas {
		datos, err := os.ReadFile(dir + "/" + nombre + "/SKILL.md")
		if err != nil {
			t.Errorf("%s: %v", nombre, err)
			continue
		}
		texto := string(datos)

		if !strings.HasPrefix(texto, "---\n") {
			t.Errorf("%s: no empieza por el frontmatter", nombre)
		}
		if !strings.Contains(texto, "name: "+nombre) {
			t.Errorf("%s: el frontmatter no declara name: %s", nombre, nombre)
		}
		if !strings.Contains(texto, "description: ") {
			t.Errorf("%s: falta la description (es lo que el agente ve para elegirla)", nombre)
		}
	}
}
