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

func TestPublicarMueveElPunteroYVolverAtrasNoRompe(t *testing.T) {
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
		Prompt: "Responde corto y en español.",
	})
	if err != nil {
		t.Fatalf("no pude guardar la version: %v", err)
	}
	if primera.Numero != 2 {
		t.Errorf("la version nueva es la %d, deberia ser la 2", primera.Numero)
	}

	publicada, err := servicio.Publicar(ctx, agente.ID, primera.ID)
	if err != nil {
		t.Fatalf("no pude publicar: %v", err)
	}
	if publicada.Estado != modelos.VersionPublicada {
		t.Errorf("la version publicada quedo %q", publicada.Estado)
	}

	perfil, err := servicio.PerfilDeConversacion(ctx, "51999998877@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil == nil {
		t.Fatal("un agente publicado deberia tener perfil")
	}
	if perfil.Version.Prompt != "Responde corto y en español." {
		t.Errorf("el perfil lleva otro prompt: %q", perfil.Version.Prompt)
	}
	if perfil.Nombre != "Agente de soporte" {
		t.Errorf("el perfil llama al agente %q", perfil.Nombre)
	}

	// Una version nueva no cambia la publicada hasta que se publique.
	segunda, err := servicio.GuardarVersion(ctx, agente.ID, servicios.VersionNueva{
		Prompt: "Ahora soy mas formal.",
	})
	if err != nil {
		t.Fatalf("no pude guardar la segunda version: %v", err)
	}
	perfil, err = servicio.PerfilDeConversacion(ctx, "51999998877@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil.Version.ID != primera.ID {
		t.Errorf("el perfil cambio de version sin publicar: %d", perfil.Version.ID)
	}

	if _, err := servicio.Publicar(ctx, agente.ID, segunda.ID); err != nil {
		t.Fatalf("no pude publicar la segunda: %v", err)
	}
	perfil, err = servicio.PerfilDeConversacion(ctx, "51999998877@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil.Version.ID != segunda.ID {
		t.Errorf("el perfil no cambio a la version publicada: %d", perfil.Version.ID)
	}

	// Volver atras: la version 1 vuelve a estar viva y la 2 queda archivada.
	vuelta, err := servicio.Rollback(ctx, agente.ID, primera.ID)
	if err != nil {
		t.Fatalf("no pude volver atras: %v", err)
	}
	if vuelta.ID != primera.ID {
		t.Errorf("el rollback publico otra version: %d", vuelta.ID)
	}
	perfil, err = servicio.PerfilDeConversacion(ctx, "51999998877@s.whatsapp.net")
	if err != nil {
		t.Fatalf("no pude resolver el perfil: %v", err)
	}
	if perfil.Version.ID != primera.ID {
		t.Errorf("el rollback no devolvio la version viva: %d", perfil.Version.ID)
	}

	versiones, err := servicio.Versiones(ctx, agente.ID)
	if err != nil {
		t.Fatalf("no pude leer las versiones: %v", err)
	}
	if len(versiones) != 3 {
		t.Fatalf("esperaba tres versiones y hay %d", len(versiones))
	}
	// la ultima version guardada es la 3 (borrador): el numero no se repite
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
	version, err := servicio.GuardarVersion(ctx, agente.ID, servicios.VersionNueva{
		Prompt: "Vende.",
	})
	if err != nil {
		t.Fatalf("no pude guardar la version: %v", err)
	}
	if _, err := servicio.Publicar(ctx, agente.ID, version.ID); err != nil {
		t.Fatalf("no pude publicar: %v", err)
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
	version, err := servicio.GuardarVersion(ctx, agente.ID, servicios.VersionNueva{Prompt: "Hola"})
	if err != nil {
		t.Fatalf("no pude guardar la version: %v", err)
	}
	if _, err := servicio.Publicar(ctx, agente.ID, version.ID); err != nil {
		t.Fatalf("no pude publicar: %v", err)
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
