package servicios

import (
	"context"
	"encoding/json"
	"testing"

	"ros/backend/interno/modelos"
)

// Restringir las habilidades por agente no puede ser decorativo: el catálogo
// que ve el modelo tiene que ser el mismo que puede leer con `skills`.

type ejecutorDeCatalogo []Habilidad

func (e ejecutorDeCatalogo) Definiciones() []DefinicionHerramienta { return nil }
func (e ejecutorDeCatalogo) Ejecutar(context.Context, string, json.RawMessage) (string, error) {
	return "", nil
}
func (e ejecutorDeCatalogo) Catalogo() []Habilidad { return e }

func TestElCatalogoSeFiltraPorLasHabilidadesDelAgente(t *testing.T) {
	todas := ejecutorDeCatalogo{
		{Nombre: "calendar", Descripcion: "agenda"},
		{Nombre: "travel", Descripcion: "viajes"},
		{Nombre: "inbox", Descripcion: "bandeja"},
	}

	sinPerfil := &Agente{}
	if got := sinPerfil.catalogoDelPerfil(todas); len(got) != 3 {
		t.Fatalf("sin perfil tienen que verse las tres y se ven %d", len(got))
	}

	conPerfil := &Agente{Perfil: &PerfilAgente{
		Version: modelos.VersionAgente{Habilidades: []string{"calendar", "inbox"}},
	}}
	got := conPerfil.catalogoDelPerfil(todas)
	if len(got) != 2 {
		t.Fatalf("esperaba dos habilidades y hay %d", len(got))
	}
	if got[0].Nombre != "calendar" || got[1].Nombre != "inbox" {
		t.Fatalf("quedaron %v", got)
	}

	// una lista con solo espacios es «todas», no «ninguna»: un campo vacío no
	// puede dejar al agente sin ninguna guía.
	conEspacios := &Agente{Perfil: &PerfilAgente{
		Version: modelos.VersionAgente{Habilidades: []string{" ", ""}},
	}}
	if got := conEspacios.catalogoDelPerfil(todas); len(got) != 3 {
		t.Fatalf("esperaba las tres y hay %d", len(got))
	}
}

func TestLaListaBlancaDeHabilidades(t *testing.T) {
	if a := (&Agente{}).habilidadesDelPerfil(); a != nil {
		t.Fatalf("sin perfil la lista tiene que ser nil (todas): %v", a)
	}
	a := &Agente{Perfil: &PerfilAgente{
		Version: modelos.VersionAgente{Habilidades: []string{" travel ", "calendar"}},
	}}
	permitidas := a.habilidadesDelPerfil()
	if !permitidas["travel"] || !permitidas["calendar"] || len(permitidas) != 2 {
		t.Fatalf("la lista quedó %v", permitidas)
	}
}
