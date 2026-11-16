package herramientas_test

import (
	"strings"
	"testing"
)

// TestElCatalogoDelPromptHasLasTreinta comprueba el estado final de la fase 6.8b:
// las 30 skills del plan visibles en el prompt, cada una con su descripcion.
func TestElCatalogoDelPromptHasLasTreinta(t *testing.T) {
	r := registroConCatalogo(t)
	lista := r.Catalogo()

	if len(lista) != 30 {
		t.Errorf("esperaba 30 skills en el catalogo y hay %d", len(lista))
	}

	porNombre := map[string]string{}
	for _, h := range lista {
		porNombre[h.Nombre] = h.Descripcion
	}

	for _, obligada := range []string{
		"visual-replies", "connected-apps", "artifacts", "ecommerce-operations",
		"software-and-websites", "files-and-knowledge", "privacy-and-accounts",
	} {
		desc, ok := porNombre[obligada]
		if !ok {
			t.Errorf("el catalogo no trae %q", obligada)
			continue
		}
		// sin descripcion el agente ve un nombre y no la abre nunca
		if strings.TrimSpace(desc) == "" {
			t.Errorf("%q va sin descripcion", obligada)
		}
	}

	// el total de herramientas se comprueba en TestElTurnoRealLlevaLasHerramientas,
	// que arma el registro como el servidor. aqui basta con que el catalogo este entero.
}
