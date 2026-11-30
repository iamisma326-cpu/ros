package repositorios

import "testing"

// La búsqueda del conocimiento no puede exigir todas las palabras: una
// pregunta natural («¿cuánto cuesta el rack de 6 botellas?») rara vez repite
// las palabras exactas del documento.
func TestConsultaDeBusqueda(t *testing.T) {
	casos := map[string]string{
		"¿Cuánto cuesta el rack de 6 botellas?": "cuanto | cuesta | rack | botellas",
		"Garantía!":                             "garantia",
		"":                                      "",
		"a  de el":                              "",
		"rack, RACK":                            "rack",
	}
	for entrada, quiero := range casos {
		if salio := consultaDeBusqueda(entrada); salio != quiero {
			t.Errorf("consultaDeBusqueda(%q) = %q, quiero %q", entrada, salio, quiero)
		}
	}
}
