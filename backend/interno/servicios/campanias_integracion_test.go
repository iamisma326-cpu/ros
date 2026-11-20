package servicios_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// La fase 6 con base de verdad: la previa cuenta lo mismo que despues se manda,
// la audiencia queda congelada en filas, y una recusa a mitad de campania
// detiene a esa persona sin parar a las demas.
//
// El motor se conduce con un reloj de mentira (el mismo `Ahora` que usa en
// produccion) para no dormir un minuto entre tandas; todo lo demas es real: las
// migraciones, el repositorio, las transacciones y los texos que se guardan.

type entornoDeCampania struct {
	pool       *pgxpool.Pool
	repoVentas *repositorios.RepoVentas
	contactos  *repositorios.RepoContactos
	campanias  *servicios.ServicioCampanias
	owner      string
	jids       []string
	limpiar    func()
}

func entornoDeCampanias(t *testing.T, cuantos int) *entornoDeCampania {
	t.Helper()
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)

	owner := "prueba-fase6-" + uuid.NewString()
	repoVentas := repositorios.NuevoRepoVentas(pool)
	repoContactos := repositorios.NuevoRepoContactos(pool)

	jids := make([]string, 0, cuantos)
	ctx := context.Background()
	for i := 0; i < cuantos; i++ {
		numero, jid := telefonoDePrueba()
		if _, err := repoContactos.Asegurar(ctx, jid); err != nil {
			t.Fatalf("no pude crear el contacto: %v", err)
		}
		// el telefono se fija como lo haria la ingesta: solo si esta vacio y si
		// nadie mas lo tiene
		if _, err := repoContactos.FijarTelefono(ctx, jid, numero); err != nil {
			t.Fatalf("no pude fijar el telefono: %v", err)
		}
		jids = append(jids, jid)
	}

	ent := &entornoDeCampania{
		pool:       pool,
		repoVentas: repoVentas,
		contactos:  repoContactos,
		campanias:  servicios.NuevoServicioCampanias(repoVentas, owner, "America/Lima"),
		owner:      owner,
		jids:       jids,
	}
	ent.limpiar = func() {
		ctx := context.Background()
		pool.Exec(ctx, `delete from envios where owner_id = $1`, owner)
		for _, jid := range jids {
			pool.Exec(ctx, `delete from messages where chat_jid = $1`, jid)
			pool.Exec(ctx, `delete from contacts where jid = $1`, jid)
		}
	}
	return ent
}

// campaniaDePrueba crea una campania para esos jids y devuelve la campania ya
// preparada.
func (e *entornoDeCampania) campaniaDePrueba(t *testing.T, plantilla string, porMinuto int,
	jids ...string) repositorios.Campania {
	t.Helper()
	ctx := context.Background()
	campania, err := e.campanias.Crear(ctx, servicios.NuevaCampania{
		Nombre:    "Liquidacion de racks",
		Plantilla: plantilla,
		Filtros:   repositorios.FiltrosDeAudiencia{Contactos: jids},
		PorMinuto: porMinuto,
	})
	if err != nil {
		t.Fatalf("no pude crear la campania: %v", err)
	}
	preparada, _, err := e.campanias.Preparar(ctx, campania.UUID)
	if err != nil {
		t.Fatalf("no pude preparar la campania: %v", err)
	}
	return preparada
}

func TestLaPreviaCuentaLoMismoQueDespuesSeManda(t *testing.T) {
	ent := entornoDeCampanias(t, 3)
	defer ent.limpiar()
	ctx := context.Background()

	// uno de los tres pidio la baja: entra en el recuento como excluido
	si := true
	if _, err := ent.contactos.Actualizar(ctx, ent.jids[1], repositorios.CambioContacto{Recusa: &si}); err != nil {
		t.Fatalf("no pude registrar la recusa: %v", err)
	}

	campania, err := ent.campanias.Crear(ctx, servicios.NuevaCampania{
		Nombre:    "Liquidacion",
		Plantilla: "Hola {{nombre}}, quedan racks a mitad de precio",
		Filtros:   repositorios.FiltrosDeAudiencia{Contactos: ent.jids},
		PorMinuto: 20,
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}

	previa, err := ent.campanias.Previa(ctx, campania.Filtros, 20)
	if err != nil {
		t.Fatalf("la previa fallo: %v", err)
	}
	if previa.Entran != 2 || previa.Excluidos != 1 {
		t.Fatalf("la previa dice %d entran y %d fuera, esperaba 2 y 1", previa.Entran, previa.Excluidos)
	}
	if previa.PorMotivo[repositorios.MotivoOptout] != 1 {
		t.Fatalf("el motivo de la exclusion no es optout: %v", previa.PorMotivo)
	}

	preparada, previaGuardada, err := ent.campanias.Preparar(ctx, campania.UUID)
	if err != nil {
		t.Fatalf("no pude preparar: %v", err)
	}
	if previaGuardada.Entran != previa.Entran || previaGuardada.Excluidos != previa.Excluidos {
		t.Fatalf("preparar cuenta distinto que la previa: %+v vs %+v", previaGuardada, previa)
	}
	if preparada.Estado != repositorios.CampaniaListo {
		t.Fatalf("quedo en %s", preparada.Estado)
	}
	if cuentas := preparada.Cuentas; cuentas.Pendientes != 2 || cuentas.Excluidos != 1 {
		t.Fatalf("la audiencia congelada quedo %+v", cuentas)
	}

}

// TestLaRecusaAMitadDetieneASoloAEsaPersona es el criterio de aceptacion de la
// fase: una recusa registrada a mitad de campania detiene a esa persona, y las
// demas siguen recibiendo.
func TestLaRecusaAMitadDetieneASoloAEsaPersona(t *testing.T) {
	ent := entornoDeCampanias(t, 3)
	defer ent.limpiar()
	ctx := context.Background()

	preparada := ent.campaniaDePrueba(t, "Hola {{nombre}}, quedan racks", 2, ent.jids...)
	if _, err := ent.campanias.Iniciar(ctx, preparada.UUID); err != nil {
		t.Fatalf("no pude iniciar: %v", err)
	}

	enviador := &enviadorFalso{}
	motor := &servicios.MotorCampanias{
		Campanias: ent.campanias,
		WA:        enviador,
		Mensajes:  repositorios.NuevoRepoMensajes(ent.pool),
	}
	ahora := time.Now().UTC()
	motor.Ahora = func() time.Time { return ahora }
	ent.campanias.Ahora = func() time.Time { return ahora }

	// primera tanda: dos personas (las dos primeras por orden de alta)
	motor.Revisar(ctx)
	if len(enviador.enviados) != 2 {
		t.Fatalf("salieron %d, esperaba 2", len(enviador.enviados))
	}

	// y entonces el que falta pide la baja antes de que le toque. No se usa el
	// indice del slice: el orden de la audiencia es por jid, no por como llego
	// la lista.
	var pendiente string
	for _, jid := range ent.jids {
		yaRecibio := false
		for _, para := range enviador.para {
			if para == jid {
				yaRecibio = true
			}
		}
		if !yaRecibio {
			pendiente = jid
		}
	}
	if pendiente == "" {
		t.Fatal("los tres recibieron el mensaje en la primera tanda")
	}
	si := true
	if _, err := ent.contactos.Actualizar(ctx, pendiente, repositorios.CambioContacto{Recusa: &si}); err != nil {
		t.Fatalf("no pude registrar la recusa: %v", err)
	}

	despues := ahora.Add(90 * time.Second)
	motor.Ahora = func() time.Time { return despues }
	ent.campanias.Ahora = func() time.Time { return despues }
	motor.Revisar(ctx)

	if len(enviador.enviados) != 2 {
		t.Fatalf("no tenia que salir nada mas: %v", enviador.para)
	}
	for _, para := range enviador.para {
		if para == pendiente {
			t.Fatal("le llego el mensaje a quien acababa de pedir la baja")
		}
	}

	destinatarios, err := ent.campanias.Destinatarios(ctx, preparada.UUID, "")
	if err != nil {
		t.Fatalf("no pude leer los destinatarios: %v", err)
	}
	var excluido bool
	for _, d := range destinatarios {
		if d.ContactoJID == pendiente {
			excluido = d.Estado == repositorios.DestinatarioExcluido &&
				d.MotivoExclusion == repositorios.MotivoOptout
		}
	}
	if !excluido {
		t.Fatalf("el que pidio la baja tiene que quedar excluido por optout: %+v", destinatarios)
	}

	actual, _ := ent.campanias.PorID(ctx, preparada.UUID)
	if actual.Estado != repositorios.CampaniaTerminado {
		t.Fatalf("sin pendientes queda terminada, quedo en %s", actual.Estado)
	}
	// y no vuelve a correr
	if _, err := ent.campanias.Iniciar(ctx, preparada.UUID); !errors.Is(err, servicios.ErrCampaniaCerrada) {
		t.Fatalf("una campania terminada no se vuelve a arrancar, obtuve %v", err)
	}
}

// TestCancelarDesdeBorradorYDesdeEnCurso es el otro criterio de aceptacion.
func TestCancelarDesdeBorradorYDesdeEnCurso(t *testing.T) {
	ent := entornoDeCampanias(t, 2)
	defer ent.limpiar()
	ctx := context.Background()

	borrador, err := ent.campanias.Crear(ctx, servicios.NuevaCampania{
		Nombre: "Sin preparar", Plantilla: "hola",
		Filtros: repositorios.FiltrosDeAudiencia{Contactos: ent.jids},
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}
	if cancelada, err := ent.campanias.Cancelar(ctx, borrador.UUID); err != nil ||
		cancelada.Estado != repositorios.CampaniaCancelado {
		t.Fatalf("cancelar desde borrador tiene que funcionar: %v", err)
	}

	preparada := ent.campaniaDePrueba(t, "hola", 1, ent.jids...)
	if _, err := ent.campanias.Iniciar(ctx, preparada.UUID); err != nil {
		t.Fatalf("no pude iniciar: %v", err)
	}
	cancelada, err := ent.campanias.Cancelar(ctx, preparada.UUID)
	if err != nil {
		t.Fatalf("cancelar desde en curso tiene que funcionar: %v", err)
	}
	if cancelada.Estado != repositorios.CampaniaCancelado {
		t.Fatalf("quedo en %s", cancelada.Estado)
	}
	if cancelada.Cuentas.Pendientes != 0 {
		t.Fatalf("despues de cancelar no puede quedar nadie pendiente: %+v", cancelada.Cuentas)
	}
	if cancelada.Cuentas.Excluidos != 2 {
		t.Fatalf("los dos tienen que quedar excluidos por cancelacion: %+v", cancelada.Cuentas)
	}
	destinatarios, _ := ent.campanias.Destinatarios(ctx, preparada.UUID, repositorios.DestinatarioExcluido)
	for _, d := range destinatarios {
		if d.MotivoExclusion != repositorios.MotivoCancelado {
			t.Fatalf("%s quedo excluido por %q", d.ContactoJID, d.MotivoExclusion)
		}
	}
}

// TestLosMensajesDeLaCampaniaQuedanEnLaConversacion comprueba que lo que salio
// se puede leer despues: si no, el agente contesta "no le escribimos" a un
// cliente que recibio la campania.
func TestLosMensajesDeLaCampaniaQuedanEnLaConversacion(t *testing.T) {
	ent := entornoDeCampanias(t, 1)
	defer ent.limpiar()
	ctx := context.Background()

	preparada := ent.campaniaDePrueba(t, "Hola {{nombre}}, quedan racks", 6, ent.jids[0])
	if _, err := ent.campanias.Iniciar(ctx, preparada.UUID); err != nil {
		t.Fatalf("no pude iniciar: %v", err)
	}

	mensajes := repositorios.NuevoRepoMensajes(ent.pool)
	enviador := &enviadorFalso{}
	motor := &servicios.MotorCampanias{Campanias: ent.campanias, WA: enviador, Mensajes: mensajes}
	motor.Revisar(ctx)

	if len(enviador.enviados) != 1 {
		t.Fatalf("salieron %d mensajes, esperaba 1", len(enviador.enviados))
	}
	guardados, err := mensajes.Hilo(ctx, ent.jids[0], 10)
	if err != nil {
		t.Fatalf("no pude leer el historial: %v", err)
	}
	if len(guardados) != 1 {
		t.Fatalf("hay %d mensajes guardados, esperaba 1", len(guardados))
	}
	if guardados[0].OrigenDatos != "campania" {
		t.Errorf("el origen tiene que ser 'campania', es %q", guardados[0].OrigenDatos)
	}
	if !strings.Contains(guardados[0].Texto, "quedan racks") {
		t.Errorf("el texto guardado no es el que salio: %q", guardados[0].Texto)
	}
}
