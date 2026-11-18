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

	if n := len(r.Definiciones()); n != 23 {
		// 23: las 20 base + history_search + buscar_herramientas +
		// conversation_list. web_search solo aparece cuando TAVILY_API_KEY
		// esta puesta y en CI no lo esta
		t.Errorf("el turno expone %d herramientas, esperaba 23", n)
	}

	// el turno real tiene que traer el indice de conversaciones: era la
	// herramienta que faltaba cuando el agente contesto «no tengo acceso a
	// la bandeja del CRM para contar tus conversaciones»
	encontrada := false
	for _, definicion := range r.Definiciones() {
		if definicion.Nombre == "conversation_list" {
			encontrada = true
		}
	}
	if !encontrada {
		t.Error("conversation_list no llega al turno")
	}
}
