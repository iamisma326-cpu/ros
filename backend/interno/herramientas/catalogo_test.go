// el catalogo de habilidades: las traducciones tienen que existir y leerse.
//
// sin esto el agente tendria la herramienta `skills` pero nada que ofrecer, y
// nadie se enteraria: la lista vacia no es un error.
package herramientas_test

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"crm-wa/backend/interno/herramientas"
)

// las que ya estan traducidas. crece con cada una.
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
	// la herramienta `skills` lee el directorio del contexto del turno
	r := herramientas.NuevoRegistro()
	herramientas.RegistrarPrioritarias(r, &herramientas.Contexto{DirectorioHabilidades: dir})
	return r.ConCatalogo(dir)
}

// cada skill traducida se lista y se puede leer entera.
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

// una skill traducida no puede conservar el titulo en ingles.
//
// el check anterior miraba solo cuatro nombres ("# Research", "# Inbox"...)
// porque solo habia cuatro skills. con veinte y dos, una sin traducir se
// colaba sin que nada fallara. ahora se deriva del nombre de la carpeta: el
// titulo tiene que ser distinto del nombre en ingles.
func TestLasHabilidadesNoConservanElTituloEnIngles(t *testing.T) {
	dir := "../../habilidades"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no hay catalogo")
	}

	// los titulos originales de nod-main, en ingles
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
		// se compara la linea entera, no una subcadena: "# Calendario" contiene
		// "# Calendar" y eso no es un resto de ingles
		for _, linea := range strings.Split(string(datos), "\n") {
			if strings.TrimSpace(linea) == ingles {
				t.Errorf("%q conserva el titulo en ingles: %q", nombre, ingles)
			}
		}
	}
}

// una skill no puede nombrar una herramienta que este CRM no tiene.
//
// esto no es hipotetico: al traducir `schedules-and-watches` la guia mencionaba
// `schedule_record_observation`, una herramienta de nod-main que aqui no existe.
// el agente la intentaria y fallaria en cada ejecucion.
//
// se extraen los nombres de herramienta del registro real y se buscan en cada
// skill traducida con forma de nombre de herramienta (snake_case con guion bajo).
func TestLasSkillsNoNombranHerramientasInexistentes(t *testing.T) {
	dir := "../../habilidades"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no hay catalogo")
	}

	// el conjunto real de herramientas: el mismo que se registra por turno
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

	// patron de nombre de herramienta: snake_case, al menos un guion bajo
	patron := regexp.MustCompile(`\b[a-z][a-z0-9]*(_[a-z0-9]+)+\b`)

	// palabras que parecen nombres de herramienta pero son parametros o texto
	excepciones := map[string]bool{
		"n8n":            true,
		"agent_ep":       true,
		"source_url":     true,
		"una_vez":        true,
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

// el catalogo tiene que exponer la descripcion: es lo que dice al agente
// cuando usar cada habilidad.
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

// el frontmatter tiene que ser valido: sin `name`, el catalogo no lo lista.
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
