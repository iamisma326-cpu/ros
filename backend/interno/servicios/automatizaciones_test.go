package servicios

import (
	"testing"
	"time"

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
	ahora := time.Now()
	vacias := []string(nil)

	if !AutomatizacionDisparada(precio, "Hola, ¿cuál es el PRECIO del rack?", vacias, ahora) {
		t.Error("«precio» tiene que disparar, aunque venga en mayúsculas")
	}
	if !AutomatizacionDisparada(precio, "me interesa el preció final", vacias, ahora) {
		t.Error("los acentos no pueden impedir el disparo")
	}
	if AutomatizacionDisparada(precio, "el apreciable detalle del mueble", vacias, ahora) {
		t.Error("«apreciable» no contiene la palabra «precio»: sería un falso positivo")
	}
	if AutomatizacionDisparada(precio, "solo quería saludar", vacias, ahora) {
		t.Error("sin la palabra no se dispara")
	}
}

// La regla también puede dispararse por la etiqueta que ya lleva el chat.
func TestLaAutomatizacionSeDisparaPorEtiqueta(t *testing.T) {
	regla := repositorios.Automatizacion{
		Nombre: "Morosos", Activo: true, Disparador: "mensaje",
		Etiquetas: []string{"moroso"}, Accion: "pausar",
	}
	ahora := time.Now()

	if !AutomatizacionDisparada(regla, "hola", []string{"moroso"}, ahora) {
		t.Error("con la etiqueta tiene que disparar, aunque el texto no diga nada")
	}
	if !AutomatizacionDisparada(regla, "hola", []string{"Moroso-2", "moroso"}, ahora) {
		t.Error("la etiqueta coincide aunque venga entre otras")
	}
	if AutomatizacionDisparada(regla, "hola", []string{"pagado"}, ahora) {
		t.Error("sin la etiqueta no se dispara")
	}
}

// Sin palabras ni etiquetas, la regla vale para cualquier mensaje: es la forma
// de decir «de 9 a 6, que una persona lo tome todo». Y fuera de la franja, no.
func TestLaReglaSinCondicionesValeSoloEnSuFranja(t *testing.T) {
	toda := repositorios.Automatizacion{
		Nombre: "Todo", Activo: true, Disparador: "mensaje",
		Desde: "09:00", Hasta: "18:00", Zona: "America/Lima",
		Palabras: []string{}, Accion: "abrir_caso",
	}
	lunesNueve := time.Date(2026, 11, 30, 9, 30, 0, 0, time.FixedZone("Lima", -5*3600))
	lunesNoche := time.Date(2026, 11, 30, 20, 0, 0, 0, time.FixedZone("Lima", -5*3600))

	if !AutomatizacionDisparada(toda, "lo que sea", nil, lunesNueve) {
		t.Error("dentro de la franja vale para cualquier mensaje")
	}
	if AutomatizacionDisparada(toda, "lo que sea", nil, lunesNoche) {
		t.Error("fuera de la franja no vale")
	}

	conDias := toda
	conDias.Dias = []int{2, 3, 4, 5, 6} // martes a sábado
	if !AutomatizacionDisparada(conDias, "x", nil, lunesNueve) {
		// 30 de noviembre de 2026 es lunes: con esos días no vale
		t.Error("fuera de los días de la regla no debe dispararse")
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

	if _, err := servicio.Crear(t.Context(), NuevaAutomatizacion{Nombre: "", Palabras: "precio", Accion: "etiquetar", Valor: "urgente"}); err == nil {
		t.Error("sin nombre no se puede crear")
	}
	if _, err := servicio.Crear(t.Context(), NuevaAutomatizacion{Nombre: "Urgentes", Accion: "etiquetar", Valor: "urgente"}); err == nil {
		t.Error("sin nada que la dispare no se dispara nunca: no tiene sentido crearla")
	}
	if _, err := servicio.Crear(t.Context(), NuevaAutomatizacion{Nombre: "Urgentes", Palabras: "precio", Accion: "inventada", Valor: "x"}); err == nil {
		t.Error("una acción que no existe no se puede guardar")
	}
	if _, err := servicio.Crear(t.Context(), NuevaAutomatizacion{Nombre: "Urgentes", Palabras: "precio", Accion: "etiquetar", Valor: "  "}); err == nil {
		t.Error("etiquetar sin etiqueta no puede pasar")
	}
	if _, err := servicio.Crear(t.Context(), NuevaAutomatizacion{Nombre: "A", Palabras: "x", Accion: "agente", Valor: ""}); err == nil {
		t.Error("«que conteste un agente» sin agente no puede pasar")
	}
	if _, err := servicio.Crear(t.Context(), NuevaAutomatizacion{Nombre: "A", Palabras: "x", Accion: "agente", Valor: "abc"}); err == nil {
		t.Error("el valor de «que conteste un agente» es el id del agente")
	}
	if _, err := servicio.Crear(t.Context(), NuevaAutomatizacion{
		Nombre: "A", Palabras: "x", Accion: "agente", Valor: "3",
	}); err != nil {
		t.Errorf("una regla de agente bien escrita debe poder crearse: %v", err)
	}
}
