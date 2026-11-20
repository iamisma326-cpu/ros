package servicios_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/canal"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// La fase 5 con base de verdad: los tres pasos salen en dias distintos dentro
// de la ventana, quedan guardados como mensajes de la conversacion, y el
// seguimiento se frena solo cuando el contacto contesta.
//
// El motor se conduce con un reloj de mentira (el mismo `Ahora` que usa en
// produccion) para no dormir ocho dias, pero todo lo demas es real: el
// repositorio, las migraciones, las transacciones y la ingesta.

// entornoDeSeguimiento arma el dueno, el contacto y los servicios de la fase 5
// contra la base de verdad.
type entorno struct {
	pool       *pgxpool.Pool
	repoVentas *repositorios.RepoVentas
	ventas     *servicios.ServicioVentas
	secuencias *servicios.ServicioSecuencias
	owner      string
	numero     string
	jid        string
}

func entornoDeSeguimiento(t *testing.T) (*entorno, func()) {
	t.Helper()
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)

	owner := "prueba-fase5-" + uuid.NewString()
	numero, jid := telefonoDePrueba()

	repoVentas := repositorios.NuevoRepoVentas(pool)
	repoContactos := repositorios.NuevoRepoContactos(pool)
	ventas := servicios.NuevoServicioVentas(repoVentas, owner)
	secuencias := servicios.NuevoServicioSecuencias(repoVentas, ventas,
		servicios.NuevoServicioContactos(repoContactos, repoVentas, repositorios.NuevoRepoMensajes(pool), owner),
		owner, "America/Lima")

	limpiar := func() {
		ctx := context.Background()
		pool.Exec(ctx, `delete from secuencias where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from negocios where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from embudos where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from messages where chat_jid = $1`, jid)
		pool.Exec(ctx, `delete from contacts where jid = $1`, jid)
	}
	return &entorno{pool: pool, repoVentas: repoVentas, ventas: ventas, secuencias: secuencias,
		owner: owner, numero: numero, jid: jid}, limpiar
}

// negocioAbiertoDeja inscribe un negocio nuevo en una secuencia de tres pasos.
func (e *entorno) negocioYSecuencia(t *testing.T) (referencia string, negocioID, secuenciaID int64) {
	t.Helper()
	ctx := context.Background()

	if _, err := e.ventas.Sembrar(ctx); err != nil {
		t.Fatalf("no pude sembrar el embudo: %v", err)
	}
	embudo, err := e.ventas.Embudos(ctx)
	if err != nil || len(embudo) == 0 {
		t.Fatalf("el embudo sembrado no aparece: %v", err)
	}

	negocio, err := e.ventas.Crear(ctx, servicios.EntradaNegocio{
		EmbudoID:    embudo[0].ID,
		ContactoJID: e.jid,
		Titulo:      e.numero,
		Origen:      "manual",
	})
	if err != nil {
		t.Fatalf("no pude crear el negocio: %v", err)
	}

	creada, err := e.secuencias.Crear(ctx, servicios.NuevaSecuencia{
		Nombre: "Seguimiento de 3 dias",
		Dias:   []string{"lun", "mar", "mie", "jue", "vie"},
		Pasos: []servicios.NuevoPaso{
			{EsperaHoras: 0, Texto: "¿Seguimos con la cotización?"},
			{EsperaHoras: 48, Texto: "Te dejo el precio por escrito."},
			{EsperaHoras: 72, Texto: "Lo dejamos para más adelante, sin problema."},
		},
	})
	if err != nil {
		t.Fatalf("no pude crear la secuencia: %v", err)
	}

	activa := true
	if _, err := e.secuencias.Editar(ctx, creada.ID, servicios.CambioSecuenciaEntrada{Activa: &activa}); err != nil {
		t.Fatalf("no pude encender la secuencia: %v", err)
	}

	return negocio.UUID.String(), negocio.ID, creada.ID
}

func TestLosTresPasosSalenEnDiasDistintosYDentroDeLaVentana(t *testing.T) {
	ent, limpiar := entornoDeSeguimiento(t)
	defer limpiar()
	ctx := context.Background()

	referencia, _, secuenciaID := ent.negocioYSecuencia(t)

	// lunes 16 de noviembre de 2026, 10:00 en Lima. El reloj de mentira se pone
	// ANTES de inscribir: la inscripcion calcula su primer envio con el reloj
	// del servicio, y si se mueve despues nace con la fecha de verdad.
	loc, _ := time.LoadLocation("America/Lima")
	lunes := time.Date(2026, 11, 16, 10, 0, 0, 0, loc)
	ent.secuencias.Ahora = func() time.Time { return lunes }

	inscripcion, err := ent.secuencias.Inscribir(ctx, referencia, secuenciaID)
	if err != nil {
		t.Fatalf("no pude inscribir el negocio: %v", err)
	}
	if inscripcion.ProximoEnvio == nil {
		t.Fatal("la inscripcion nacio sin fecha de proximo envio")
	}

	enviador := &enviadorFalso{}
	motor := &servicios.MotorSecuencias{
		Secuencias: ent.secuencias,
		WA:         enviador,
		Mensajes:   repositorios.NuevoRepoMensajes(ent.pool),
	}
	// Revisar usa el reloj del servicio para reprogramar y el suyo para mirar;
	// se mueven los dos a la vez
	actual := lunes
	motor.Ahora = func() time.Time { return actual }
	ent.secuencias.Ahora = func() time.Time { return actual }

	// primer paso: vence en la misma ventana, sale ya
	motor.Revisar(ctx)
	if len(enviador.enviados) != 1 {
		t.Fatalf("salieron %d mensajes en la primera pasada, esperaba 1", len(enviador.enviados))
	}

	// 48 horas despues del lunes 10:00 es el miercoles 10:00
	actual = lunes.Add(49 * time.Hour)
	motor.Revisar(ctx)
	if len(enviador.enviados) != 2 {
		t.Fatalf("salieron %d mensajes tras 49 h, esperaba 2", len(enviador.enviados))
	}

	// y 72 horas despues del miercoles, el sabado 10:00: la ventana no abre, asi
	// que tiene que caer el lunes
	actual = lunes.Add(49*time.Hour + 73*time.Hour)
	motor.Revisar(ctx)
	if len(enviador.enviados) != 2 {
		t.Fatalf("escribio un sabado: salieron %d mensajes, esperaba 2", len(enviador.enviados))
	}

	actual = lunes.Add(49*time.Hour + 73*time.Hour + 50*time.Hour) // lunes siguiente
	motor.Revisar(ctx)
	if len(enviador.enviados) != 3 {
		t.Fatalf("el tercer paso no salio el lunes: %d mensajes", len(enviador.enviados))
	}

	// los tres textos son los que escribio el dueno, en orden
	esperados := []string{"¿Seguimos con la cotización?", "Te dejo el precio por escrito.",
		"Lo dejamos para más adelante, sin problema."}
	for i, texto := range esperados {
		if enviador.enviados[i] != texto {
			t.Errorf("el mensaje %d fue %q, esperaba %q", i+1, enviador.enviados[i], texto)
		}
	}

	// y los tres quedaron en la conversacion, no solo en el aire
	var guardados int
	if err := ent.pool.QueryRow(ctx,
		`select count(*) from messages where chat_jid = $1 and from_me and ingest_source = 'seguimiento'`,
		ent.jid).Scan(&guardados); err != nil {
		t.Fatalf("no pude contar los mensajes: %v", err)
	}
	if guardados != 3 {
		t.Errorf("quedaron %d mensajes en la conversacion, esperaba 3", guardados)
	}

	// y la inscripcion quedo cerrada por agotada, no activa para siempre
	final, err := ent.repoVentas.InscripcionPorID(ctx, ent.owner, inscripcion.ID)
	if err != nil {
		t.Fatalf("no pude leer la inscripcion: %v", err)
	}
	if final.Estado != repositorios.InscripcionTerminada || final.MotivoFin != "agotada" {
		t.Errorf("estado = %q motivo = %q, esperaba terminada/agotada", final.Estado, final.MotivoFin)
	}
}

func TestElSeguimientoSeFrenaAlPrimerMensajeDelContacto(t *testing.T) {
	ent, limpiar := entornoDeSeguimiento(t)
	defer limpiar()
	ctx := context.Background()

	referencia, negocioID, secuenciaID := ent.negocioYSecuencia(t)
	if _, err := ent.secuencias.Inscribir(ctx, referencia, secuenciaID); err != nil {
		t.Fatalf("no pude inscribir: %v", err)
	}

	pool := ent.pool
	repoMensajes := repositorios.NuevoRepoMensajes(pool)
	repoContactos := repositorios.NuevoRepoContactos(pool)

	transporte := nuevoTransporteConEventos()
	ingesta := &servicios.Ingesta{
		WA:         transporte,
		Mensajes:   repoMensajes,
		Difusor:    servicios.NuevoDifusor(),
		Contactos:  repoContactos,
		Lid:        repositorios.NuevoRepoLid(pool),
		Alta:       servicios.NuevoServicioAlta(ent.ventas, repoContactos, ent.repoVentas),
		Secuencias: ent.secuencias,
	}
	corriendo, cortar := context.WithCancel(ctx)
	defer cortar()
	go ingesta.Correr(corriendo)

	// el cliente contesta: "me interesa, mandame el precio"
	transporte.entrada <- canal.Evento{
		Tipo:      canal.EventoMensaje,
		MensajeID: "msg-freno-" + uuid.NewString(),
		ChatJID:   ent.jid,
		AutorJID:  ent.numero[1:],
		Texto:     "me interesa, mandame el precio",
	}

	// se espera a la actividad y no a la inscripcion: el freno termina la fila
	// primero y anota despues, asi que mirar la inscripcion puede pasar un
	// instante antes de que la linea de tiempo tenga la linea
	esperarA(t, "el seguimiento frenado y anotado en la timeline", func() bool {
		vivos, err := ent.repoVentas.InscripcionesDelNegocio(ctx, negocioID)
		if err != nil || len(vivos) != 0 {
			return false
		}
		actividades, err := ent.repoVentas.Actividades(ctx, negocioID, 50)
		if err != nil {
			return false
		}
		for _, a := range actividades {
			if a.Tipo == "seguimiento_frenado" {
				return true
			}
		}
		return false
	})

	inscripciones, err := ent.repoVentas.Inscripciones(ctx, ent.owner, secuenciaID, "terminada", 10)
	if err != nil {
		t.Fatalf("no pude leer las inscripciones terminadas: %v", err)
	}
	if len(inscripciones) != 1 {
		t.Fatalf("hay %d inscripciones terminadas, esperaba 1", len(inscripciones))
	}
	if inscripciones[0].MotivoFin != "respondio" {
		t.Errorf("motivo = %q, esperaba respondio", inscripciones[0].MotivoFin)
	}

	// y quedo contado en la linea de tiempo del negocio
	actividades, err := ent.repoVentas.Actividades(ctx, negocioID, 50)
	if err != nil {
		t.Fatalf("no pude leer la timeline: %v", err)
	}
	var frenado bool
	for _, a := range actividades {
		if a.Tipo == "seguimiento_frenado" {
			frenado = true
			if texto, _ := a.Payload["texto"].(string); texto == "" {
				t.Error("la actividad de freno no dice por que")
			}
		}
	}
	if !frenado {
		t.Error("no quedo 'seguimiento_frenado' en la linea de tiempo del negocio")
	}
}
