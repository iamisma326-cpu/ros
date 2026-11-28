package servicios_test

import (
	"context"
	"errors"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Los agentes de punta a punta contra Postgres de verdad: se crea un agente,
// se le guardan versiones, se publica una, se vuelve atrás y se asigna a una
// conversación. Lo que no se puede comprobar con una base de datos es lo que
// no depende de ella: los nombres vacíos y los nombres repetidos.

// servicioDeAgentesDePrueba devuelve un servicio con un dueño propio, para
// no pisar los agentes de la cuenta real.
func servicioDeAgentesDePrueba(t *testing.T) (*servicios.ServicioAgentes, string, func()) {
	t.Helper()
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)
	owner := "prueba-agentes-" + t.Name()
	servicio := servicios.NuevoServicioAgentes(repositorios.NuevoRepoAgentes(pool), owner)
	limpiar := func() {
		_, _ = pool.Exec(context.Background(),
			`delete from agentes where owner_id = $1`, owner)
	}
	t.Cleanup(limpiar)
	return servicio, owner, limpiar
}

func TestElAgenteNaceConUnaVersionEnBorrador(t *testing.T) {
	servicio, owner, _ := servicioDeAgentesDePrueba(t)
	ctx := context.Background()

	agente, err := servicio.Crear(ctx, "Agente de ventas", "Vende Affordable", "#2f6f4f")
	if err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	if agente.Nombre != "Agente de ventas" {
		t.Errorf("el agente quedo con nombre %q", agente.Nombre)
	}
	if agente.Estado != modelos.AgenteActivo {
		t.Errorf("el agente quedo %q", agente.Estado)
	}

	versiones, err := servicio.Versiones(ctx, agente.ID)
	if err != nil {
		t.Fatalf("no pude leer las versiones: %v", err)
	}
	if len(versiones) != 1 {
		t.Fatalf("esperaba una version y hay %d", len(versiones))
	}
	if versiones[0].Estado != modelos.VersionBorrador {
		t.Errorf("la primera version quedo %q, deberia estar en borrador", versiones[0].Estado)
	}
	if versiones[0].Numero != 1 {
		t.Errorf("la primera version es la %d", versiones[0].Numero)
	}

	// Sin version publicada el agente todavía no atiende: el motor sigue
	// con el agente del entorno.
	perfil, err := servicio.PerfilDeConversacion(ctx, "51999998877@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil != nil {
		t.Errorf("un agente sin version published no deberia tener perfil: %+v", perfil)
	}

	_ = owner
}

func TestGuardarDejaEnUsoYDeshacerVuelveAtras(t *testing.T) {
	servicio, _, _ := servicioDeAgentesDePrueba(t)
	ctx := context.Background()

	agente, err := servicio.Crear(ctx, "Agente de soporte", "", "")
	if err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	// Sin asignacion, el que contesta es el agente por defecto.
	defecto := true
	if _, err := servicio.Actualizar(ctx, agente.ID, repositorios.CambioAgente{EsDefecto: &defecto}); err != nil {
		t.Fatalf("no pude marcarlo como agente por defecto: %v", err)
	}

	primera, err := servicio.GuardarVersion(ctx, agente.ID, servicios.VersionNueva{
		Prompt:   "Responde corto y en espanol.",
		Publicar: true,
	})
	if err != nil {
		t.Fatalf("no pude guardar la version: %v", err)
	}
	if primera.Numero != 2 {
		t.Errorf("la version nueva es la %d, deberia ser la 2", primera.Numero)
	}
	// Guardar deja en uso: no hay un paso de «publicar» que se pueda olvidar.
	if primera.Estado != modelos.VersionPublicada {
		t.Errorf("la version guardada quedo %q, deberia quedar publicada", primera.Estado)
	}

	perfil, err := servicio.PerfilDeConversacion(ctx, "51999998877@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil == nil {
		t.Fatal("un agente guardado deberia tener perfil")
	}
	if perfil.Version.Prompt != "Responde corto y en espanol." {
		t.Errorf("el perfil lleva otro prompt: %q", perfil.Version.Prompt)
	}
	if perfil.Nombre != "Agente de soporte" {
		t.Errorf("el perfil llama al agente %q", perfil.Nombre)
	}

	// Guardar otra vez cambia la que está en uso.
	segunda, err := servicio.GuardarVersion(ctx, agente.ID, servicios.VersionNueva{
		Prompt:   "Ahora soy mas formal.",
		Publicar: true,
	})
	if err != nil {
		t.Fatalf("no pude guardar la segunda version: %v", err)
	}
	perfil, err = servicio.PerfilDeConversacion(ctx, "51999998877@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil.Version.ID != segunda.ID {
		t.Errorf("el perfil no cambio a la version guardada: %d", perfil.Version.ID)
	}

	// Deshacer vuelve al cambio anterior.
	vuelta, err := servicio.Deshacer(ctx, agente.ID)
	if err != nil {
		t.Fatalf("no pude deshacer: %v", err)
	}
	if vuelta.ID != primera.ID {
		t.Errorf("deshacer publico otra version: %d", vuelta.ID)
	}
	perfil, err = servicio.PerfilDeConversacion(ctx, "51999998877@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil.Version.ID != primera.ID {
		t.Errorf("deshacer no devolvio la version viva: %d", perfil.Version.ID)
	}

	versiones, err := servicio.Versiones(ctx, agente.ID)
	if err != nil {
		t.Fatalf("no pude leer las versiones: %v", err)
	}
	// Quedan dos: la 2 y la 3. La 1 (la vacía que se creó al dar de alta el
	// agente) se borró al guardar, para que no queden medias verdades.
	if len(versiones) != 2 {
		t.Fatalf("esperaba dos versiones y hay %d", len(versiones))
	}
	// la ultima version guardada es la 3: el numero no se repite
	if versiones[0].Numero != 3 {
		t.Errorf("la version mas nueva es la %d", versiones[0].Numero)
	}
}

func TestAsignarUnAgenteAUnaConversacion(t *testing.T) {
	servicio, _, _ := servicioDeAgentesDePrueba(t)
	ctx := context.Background()

	agente, err := servicio.Crear(ctx, "Agente de ventas", "", "")
	if err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	if _, err := servicio.GuardarVersion(ctx, agente.ID, servicios.VersionNueva{
		Prompt:   "Vende.",
		Publicar: true,
	}); err != nil {
		t.Fatalf("no pude guardar la version: %v", err)
	}

	chat := "51977776666@s.whatsapp.net"
	if err := servicio.Asignar(ctx, chat, agente.ID); err != nil {
		t.Fatalf("no pude asignar: %v", err)
	}
	perfil, err := servicio.PerfilDeConversacion(ctx, chat)
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil == nil || perfil.AgenteID != agente.ID {
		t.Fatalf("la conversacion no quedo con el agente asignado: %+v", perfil)
	}

	// Quitar la asignacion devuelve al agente por defecto (que no hay).
	if err := servicio.Asignar(ctx, chat, 0); err != nil {
		t.Fatalf("no pude quitar la asignacion: %v", err)
	}
	perfil, err = servicio.PerfilDeConversacion(ctx, chat)
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil != nil {
		t.Errorf("sin agente por defecto no deberia haber perfil: %+v", perfil)
	}
}

func TestUnAgentePausadoNoAtiende(t *testing.T) {
	servicio, _, _ := servicioDeAgentesDePrueba(t)
	ctx := context.Background()

	agente, err := servicio.Crear(ctx, "Agente en pausa", "", "")
	if err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	defecto := true
	if _, err := servicio.Actualizar(ctx, agente.ID, repositorios.CambioAgente{EsDefecto: &defecto}); err != nil {
		t.Fatalf("no pude marcarlo como agente por defecto: %v", err)
	}
	if _, err := servicio.GuardarVersion(ctx, agente.ID, servicios.VersionNueva{
		Prompt:   "Hola",
		Publicar: true,
	}); err != nil {
		t.Fatalf("no pude guardar la version: %v", err)
	}

	pausa := "pausado"
	if _, err := servicio.Actualizar(ctx, agente.ID, repositorios.CambioAgente{Estado: &pausa}); err != nil {
		t.Fatalf("no pude pausar: %v", err)
	}

	perfil, err := servicio.PerfilDeConversacion(ctx, "51955554444@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil == nil || !perfil.Detenido {
		t.Fatalf("un agente pausado deberia estar detenido: %+v", perfil)
	}
}

func TestElNombreDelAgenteNoSeRepite(t *testing.T) {
	servicio, _, _ := servicioDeAgentesDePrueba(t)
	ctx := context.Background()

	if _, err := servicio.Crear(ctx, "Agente de ventas", "", ""); err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	_, err := servicio.Crear(ctx, "Agente de ventas", "", "")
	if !errors.Is(err, servicios.ErrAgenteYaExiste) {
		t.Fatalf("crear dos agentes con el mismo nombre deberia fallar: %v", err)
	}
	_, err = servicio.Crear(ctx, "   ", "", "")
	if !errors.Is(err, servicios.ErrNombreAgenteVacio) {
		t.Fatalf("un agente sin nombre deberia fallar: %v", err)
	}
}

func TestEliminarBorraElAgenteYDejaUnoQueConteste(t *testing.T) {
	servicio, owner, _ := servicioDeAgentesDePrueba(t)
	ctx := context.Background()

	agente, err := servicio.Crear(ctx, "Agente que se va", "", "")
	if err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	if _, err := servicio.GuardarVersion(ctx, agente.ID, servicios.VersionNueva{
		Prompt:   "Se va.",
		Publicar: true,
	}); err != nil {
		t.Fatalf("no pude guardar la version: %v", err)
	}
	defecto := true
	if _, err := servicio.Actualizar(ctx, agente.ID, repositorios.CambioAgente{EsDefecto: &defecto}); err != nil {
		t.Fatalf("no pude marcarlo como agente por defecto: %v", err)
	}

	// Al borrar el que estaba por defecto, la cuenta no puede quedarse sin
	// quien conteste los chats: se crea uno nuevo.
	seCreoOtro, err := servicio.Eliminar(ctx, agente.ID)
	if err != nil {
		t.Fatalf("no pude eliminar el agente: %v", err)
	}
	if !seCreoOtro {
		t.Error("al borrar el único agente deberia quedar otro que conteste")
	}

	lista, err := servicio.Listar(ctx)
	if err != nil {
		t.Fatalf("no pude leer los agentes: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperaba un agente y hay %d", len(lista))
	}
	if lista[0].ID == agente.ID {
		t.Error("el agente borrado sigue en la lista")
	}
	if !lista[0].EsDefecto {
		t.Error("el agente que quedó no es el de por defecto")
	}
}
