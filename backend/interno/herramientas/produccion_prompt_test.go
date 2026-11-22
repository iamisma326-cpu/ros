package herramientas_test

import (
	"strings"
	"testing"

	"ros/backend/interno/herramientas"
	"ros/backend/interno/servicios"
)

func TestElPromptDeProduccionTraeLasTreintaSkills(t *testing.T) {
	dir := "../../habilidades"
	registrar := herramientas.RegistrarParaTurno(dir)

	var respuesta, estado string
	r := registrar(servicios.ContextoHerramientas{
		ChatJID: "x@s.whatsapp.net", OwnerID: "dueno", HiloID: 1,
		Respuesta: &respuesta, Estado: &estado,
	})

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

	if n := len(r.Definiciones()); n != 36 {
		t.Errorf("el turno expone %d herramientas, esperaba 36", n)
	}

	// las de ventas tienen que llegar al turno: registrarlas y olvidarse de
	// exponerlas dejaria al agente ciego justo en la funcion nueva.
	for _, nombre := range []string{"deal_list", "deal_get", "deal_create", "deal_move", "deal_close",
		"contact_get", "contact_update", "sales_report", "followup_schedule", "campaign_preview"} {
		encontrada := false
		for _, definicion := range r.Definiciones() {
			if definicion.Nombre == nombre {
				encontrada = true
			}
		}
		if !encontrada {
			t.Errorf("%s no llega al turno", nombre)
		}
	}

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
