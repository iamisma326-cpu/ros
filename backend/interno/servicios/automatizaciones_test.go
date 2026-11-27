package servicios

import (
	"testing"

	"ros/backend/interno/repositorios"
)

// Las automatizaciones del dueño: cuándo se disparan y qué aceptan.

func regla(palabras ...string) repositorios.Automatizacion {
	return repositorios.Automatizacion{
		Nombre: "Prueba", Activo: true, Disparador: "mensaje",
		Palabras: palabras, Accion: "etiquetar", Valor: "urgente",
	}
}

func TestLaAutomatizacionSeDisparaPorPalabraCompleta(t *testing.T) {
	precio := regla("precio")

	if !AutomatizacionDisparada(precio, "Hola, ¿cuál es el PRECIO del rack?") {
		t.Error("«precio» tiene que disparar, aunque venga en mayúsculas")
	}
	if !AutomatizacionDisparada(precio, "me interesa el preció final") {
		t.Error("los acentos no pueden impedir el disparo")
	}
	if AutomatizacionDisparada(precio, "el apreciable detalle del mueble") {
		t.Error("«apreciable» no contiene la palabra «precio»: sería un falso positivo")
	}
	if AutomatizacionDisparada(precio, "solo quería saludar") {
		t.Error("sin la palabra no se dispara")
	}
}

func TestPartirPalabrasAceptaComoEscribaElDueno(t *testing.T) {
	casos := map[string][]string{
		"precio, catálogo":       {"precio", "catálogo"},
		"precio catalogo":        {"precio", "catalogo"},
		"precio\ncatálogo":       {"precio", "catálogo"},
		"  precio ,, catálogo  ": {"precio", "catálogo"},
		"":                       nil,
	}
	for entrada, quiero := range casos {
		got := partirPalabras(entrada)
		if len(got) != len(quiero) {
			t.Errorf("partirPalabras(%q) = %v, quiero %v", entrada, got, quiero)
			continue
		}
		for i := range quiero {
			if got[i] != quiero[i] {
				t.Errorf("partirPalabras(%q) = %v, quiero %v", entrada, got, quiero)
			}
		}
	}
}

func TestLaAutomatizacionNecesitaLoMinimo(t *testing.T) {
	servicio := NuevoServicioAutomatizaciones(nil, "dueno")

	if _, err := servicio.Crear(t.Context(), "", "precio", "etiquetar", "urgente"); err == nil {
		t.Error("sin nombre no se puede crear")
	}
	if _, err := servicio.Crear(t.Context(), "Urgentes", "", "etiquetar", "urgente"); err == nil {
		t.Error("sin palabras no se dispara nunca: no tiene sentido crearla")
	}
	if _, err := servicio.Crear(t.Context(), "Urgentes", "precio", "inventada", "x"); err == nil {
		t.Error("una acción que no existe no se puede guardar")
	}
	if _, err := servicio.Crear(t.Context(), "Urgentes", "precio", "etiquetar", "  "); err == nil {
		t.Error("etiquetar sin etiqueta no puede pasar")
	}
}
