package herramientas_test

import (
	"strings"
	"testing"

	"ros/backend/interno/herramientas"
	"ros/backend/interno/servicios"
)

// TestElPromptDeProduccionTraeLasTreintaSkills y las 20 herramientas.
//
// arma las herramientas como el servidor (RegistrarParaTurno) y comprueba el
// catalogo que el agente recibe de verdad, no el del helper de pruebas.
func TestElPromptDeProduccionTraeLasTreintaSkills(t *testing.T) {
	dir := "../../habilidades"
	registrar := herramientas.RegistrarParaTurno(dir)

	var respuesta, estado string
	r := registrar(servicios.ContextoHerramientas{
		ChatJID: "x@s.whatsapp.net", OwnerID: "dueno", HiloID: 1,
		Respuesta: &respuesta, Estado: &estado,
	})

	// el catalogo se toma del ejecutor del turno: es la ruta de produccion
	catalogo, ok := r.(interface {
		Catalogo() []servicios.Habilidad
	})
	if !ok {
		t.Fatal("el ejecutor de produccion no expone el catalogo")
	}
	lista := catalogo.Catalogo()
	if len(lista) != 30 {
		t.Errorf("el prompt de produccion trae %d skills, esperaba 30", len(lista))
	}

	sinDescripcion := 0
	for _, h := range lista {
		if strings.TrimSpace(h.Descripcion) == "" {
			sinDescripcion++
		}
	}
	if sinDescripcion > 0 {
		t.Errorf("%d skills van sin descripcion", sinDescripcion)
	}

	if n := len(r.Definiciones()); n != 22 {
		// 22: las 20 base + history_search + buscar_herramientas. web_search
		// solo aparece cuando TAVILY_API_KEY esta puesta y en CI no lo esta
		t.Errorf("el turno expone %d herramientas, esperaba 22", n)
	}
}
