package servicios_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// La fase 2 de punta a punta: un mensaje entrante de un numero nuevo abre
// exactamente un negocio, repetir mensajes no abre mas, un grupo o un bloqueado
// no abren ninguno, y el telefono y el estado de entrega quedan en la base.
//
// Corre contra Postgres de verdad y por el camino real (Ingesta.Correr), no
// llamando a los servicios a mano: lo que se prueba es el cableado, y un
// servicio correcto que nadie llama no sirve de nada.

type transporteConEventos struct {
	entrada chan canal.Evento
}

func nuevoTransporteConEventos() *transporteConEventos {
	return &transporteConEventos{entrada: make(chan canal.Evento, 64)}
}

func (f *transporteConEventos) Arrancar(context.Context) error { return nil }
func (f *transporteConEventos) Detener(context.Context) error  { return nil }
func (f *transporteConEventos) Eventos() <-chan canal.Evento   { return f.entrada }
func (f *transporteConEventos) Estado() canal.Estado           { return canal.Estado{} }

func (f *transporteConEventos) Enviar(context.Context, string, string) (string, error) {
	return "wamid.prueba", nil
}

func (f *transporteConEventos) NombreChat(context.Context, string) (string, error) {
	return "", nil
}

func (f *transporteConEventos) Reaccionar(context.Context, string, string, string) error {
	return nil
}

func (f *transporteConEventos) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}

// telefonoDePrueba da un numero valido y distinto en cada corrida, para que dos
// pruebas seguidas no se pisen en el indice unico de contacts.num.
func telefonoDePrueba() (numero, jid string) {
	soloDigitos := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, uuid.NewString())
	numero = "+519" + soloDigitos[:8]
	return numero, numero[1:] + "@s.whatsapp.net"
}

func esperarA(t *testing.T, que string, condicion func() bool) {
	t.Helper()
	for intento := 0; intento < 300; intento++ {
		if condicion() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no se cumplio: %s", que)
}

func TestLaConversacionAbreUnSoloNegocio(t *testing.T) {
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)
	ctx := context.Background()

	owner := "prueba-fase2-" + uuid.NewString()
	numero, jid := telefonoDePrueba()
	defer func() {
		pool.Exec(ctx, `delete from negocios where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from embudos where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from messages where chat_jid = $1`, jid)
		pool.Exec(ctx, `delete from contacts where jid = $1`, jid)
	}()

	repoMensajes := repositorios.NuevoRepoMensajes(pool)
	repoContactos := repositorios.NuevoRepoContactos(pool)
	repoVentas := repositorios.NuevoRepoVentas(pool)

	ventas := servicios.NuevoServicioVentas(repoVentas, owner)
	if _, err := ventas.Sembrar(ctx); err != nil {
		t.Fatalf("no pude sembrar el embudo: %v", err)
	}

	transporte := nuevoTransporteConEventos()
	ingesta := &servicios.Ingesta{
		WA:        transporte,
		Mensajes:  repoMensajes,
		Difusor:   servicios.NuevoDifusor(),
		Contactos: repoContactos,
		Lid:       repositorios.NuevoRepoLid(pool),
		Alta:      servicios.NuevoServicioAlta(ventas, repoContactos, repoVentas),
	}

	corriendo, cortar := context.WithCancel(ctx)
	defer cortar()
	go ingesta.Correr(corriendo)

	decir := func(msgID, chat, texto string) {
		transporte.entrada <- canal.Evento{
			Tipo:      canal.EventoMensaje,
			MensajeID: msgID,
			ChatJID:   chat,
			AutorJID:  numero[1:],
			Texto:     texto,
		}
	}

	decir("msg-1", jid, "hola, cuanto cuesta?")
	esperarA(t, "el negocio del primer mensaje", func() bool {
		_, hay, err := repoVentas.NegocioAbiertoDe(ctx, owner, jid)
		return err == nil && hay
	})

	negocios, err := repoVentas.DelContacto(ctx, owner, jid)
	if err != nil {
		t.Fatalf("no pude leer los negocios: %v", err)
	}
	if len(negocios) != 1 {
		t.Fatalf("el primer mensaje abrio %d negocios, esperaba 1", len(negocios))
	}
	negocio := negocios[0]

	if negocio.Origen != "whatsapp" {
		t.Errorf("origen = %q, esperaba whatsapp", negocio.Origen)
	}
	if negocio.Estado != "abierto" {
		t.Errorf("estado = %q, esperaba abierto", negocio.Estado)
	}
	if negocio.ContactoJID != jid {
		t.Errorf("contacto = %q, esperaba %q", negocio.ContactoJID, jid)
	}
	if negocio.Titulo != numero {
		t.Errorf("titulo = %q, esperaba el telefono %q", negocio.Titulo, numero)
	}
	if negocio.Moneda != "PEN" {
		t.Errorf("moneda = %q, esperaba la del embudo (PEN)", negocio.Moneda)
	}

	// nace en la etapa de entrada: la de menor posicion, sin flag que lo diga
	embudo, err := repoVentas.EmbudoPorDefecto(ctx, owner)
	if err != nil {
		t.Fatalf("no pude leer el embudo: %v", err)
	}
	entrada, ok := embudo.EtapaDeEntrada()
	if !ok {
		t.Fatal("el embudo sembrado no tiene etapa de entrada")
	}
	if negocio.EtapaID != entrada.ID {
		t.Errorf("nacio en la etapa %d, esperaba la de entrada %d", negocio.EtapaID, entrada.ID)
	}

	// y el telefono queda en E.164 en la ficha
	contacto, err := repoContactos.PorJID(ctx, jid)
	if err != nil {
		t.Fatalf("no pude leer la ficha: %v", err)
	}
	if contacto.Numero != numero {
		t.Errorf("telefono guardado = %q, esperaba %q", contacto.Numero, numero)
	}

	// dos mensajes mas no abren mas negocios
	decir("msg-2", jid, "sigue ahi?")
	decir("msg-3", jid, "te paso mi correo")
	esperarA(t, "los tres mensajes guardados", func() bool {
		var cuantos int
		pool.QueryRow(ctx, `select count(*) from messages where chat_jid = $1`, jid).Scan(&cuantos)
		return cuantos == 3
	})
	time.Sleep(150 * time.Millisecond)

	negocios, err = repoVentas.DelContacto(ctx, owner, jid)
	if err != nil {
		t.Fatalf("no pude releer los negocios: %v", err)
	}
	if len(negocios) != 1 {
		t.Fatalf("tres mensajes dejaron %d negocios, esperaba 1", len(negocios))
	}

	// y el motivo del rechazo es explicito cuando se pregunta
	decision, err := ingesta.Alta.Ocuparse(ctx, jid)
	if err != nil {
		t.Fatalf("no pude aplicar la regla: %v", err)
	}
	if decision.Crear || decision.Motivo != servicios.MotivoYaAbierto {
		t.Errorf("con negocio abierto esperaba motivo %q, obtuve %+v", servicios.MotivoYaAbierto, decision)
	}

	// lo que entra queda como recibido, no como enviado
	var estado string
	if err := pool.QueryRow(ctx, `select estado from messages where msg_id = 'msg-1'`).Scan(&estado); err != nil {
		t.Fatalf("no pude leer el estado: %v", err)
	}
	if estado != canal.EstadoRecibido {
		t.Errorf("un mensaje entrante quedo como %q, esperaba %q", estado, canal.EstadoRecibido)
	}
}

func TestElGrupoYElBloqueadoNoAbrenNegocio(t *testing.T) {
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)
	ctx := context.Background()

	owner := "prueba-fase2-" + uuid.NewString()
	numero, jid := telefonoDePrueba()
	grupo := "120363" + strings.Repeat("1", 12) + "@g.us"
	defer func() {
		pool.Exec(ctx, `delete from negocios where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from embudos where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from messages where chat_jid = any($1)`, []string{jid, grupo})
		pool.Exec(ctx, `delete from contacts where jid = $1`, jid)
	}()

	repoMensajes := repositorios.NuevoRepoMensajes(pool)
	repoContactos := repositorios.NuevoRepoContactos(pool)
	repoVentas := repositorios.NuevoRepoVentas(pool)

	ventas := servicios.NuevoServicioVentas(repoVentas, owner)
	if _, err := ventas.Sembrar(ctx); err != nil {
		t.Fatalf("no pude sembrar el embudo: %v", err)
	}
	alta := servicios.NuevoServicioAlta(ventas, repoContactos, repoVentas)

	transporte := nuevoTransporteConEventos()
	ingesta := &servicios.Ingesta{
		WA:        transporte,
		Mensajes:  repoMensajes,
		Difusor:   servicios.NuevoDifusor(),
		Contactos: repoContactos,
		Lid:       repositorios.NuevoRepoLid(pool),
		Alta:      alta,
	}
	corriendo, cortar := context.WithCancel(ctx)
	defer cortar()
	go ingesta.Correr(corriendo)

	// un grupo: se guarda el mensaje, no se abre negocio
	transporte.entrada <- canal.Evento{
		Tipo:      canal.EventoMensaje,
		MensajeID: "msg-grupo",
		ChatJID:   grupo,
		AutorJID:  numero[1:],
		Texto:     "hola a todos",
	}
	esperarA(t, "el mensaje del grupo guardado", func() bool {
		var cuantos int
		pool.QueryRow(ctx, `select count(*) from messages where chat_jid = $1`, grupo).Scan(&cuantos)
		return cuantos == 1
	})
	time.Sleep(150 * time.Millisecond)

	if decision, err := alta.Ocuparse(ctx, grupo); err != nil {
		t.Fatalf("no pude aplicar la regla: %v", err)
	} else if decision.Crear || decision.Motivo != servicios.MotivoGrupo {
		t.Errorf("un grupo no abre negocio: %+v", decision)
	}

	// un contacto bloqueado tampoco
	if _, err := repoContactos.Asegurar(ctx, jid); err != nil {
		t.Fatalf("no pude crear el contacto: %v", err)
	}
	bloqueado := true
	if _, err := repoContactos.Actualizar(ctx, jid, repositorios.CambioContacto{Bloqueado: &bloqueado}); err != nil {
		t.Fatalf("no pude bloquear: %v", err)
	}

	transporte.entrada <- canal.Evento{
		Tipo:      canal.EventoMensaje,
		MensajeID: "msg-bloqueado",
		ChatJID:   jid,
		AutorJID:  numero[1:],
		Texto:     "hola de nuevo",
	}
	esperarA(t, "el mensaje del bloqueado guardado", func() bool {
		var cuantos int
		pool.QueryRow(ctx, `select count(*) from messages where chat_jid = $1`, jid).Scan(&cuantos)
		return cuantos == 1
	})
	time.Sleep(150 * time.Millisecond)

	if decision, err := alta.Ocuparse(ctx, jid); err != nil {
		t.Fatalf("no pude aplicar la regla: %v", err)
	} else if decision.Crear || decision.Motivo != servicios.MotivoOptout {
		t.Errorf("un bloqueado no abre negocio: %+v", decision)
	}

	if negocios, err := repoVentas.DelContacto(ctx, owner, jid); err != nil {
		t.Fatalf("no pude leer los negocios: %v", err)
	} else if len(negocios) != 0 {
		t.Errorf("se abrieron %d negocios donde no debia haber ninguno", len(negocios))
	}
}

func TestLaRecusaSeRegistraSinBloquear(t *testing.T) {
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)
	ctx := context.Background()

	owner := "prueba-fase2-" + uuid.NewString()
	numero, jid := telefonoDePrueba()
	defer func() {
		pool.Exec(ctx, `delete from negocios where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from embudos where owner_id = $1`, owner)
		pool.Exec(ctx, `delete from messages where chat_jid = $1`, jid)
		pool.Exec(ctx, `delete from contacts where jid = $1`, jid)
	}()

	repoContactos := repositorios.NuevoRepoContactos(pool)
	repoVentas := repositorios.NuevoRepoVentas(pool)
	ventas := servicios.NuevoServicioVentas(repoVentas, owner)
	if _, err := ventas.Sembrar(ctx); err != nil {
		t.Fatalf("no pude sembrar el embudo: %v", err)
	}

	transporte := nuevoTransporteConEventos()
	ingesta := &servicios.Ingesta{
		WA:        transporte,
		Mensajes:  repositorios.NuevoRepoMensajes(pool),
		Difusor:   servicios.NuevoDifusor(),
		Contactos: repoContactos,
		Lid:       repositorios.NuevoRepoLid(pool),
		Alta:      servicios.NuevoServicioAlta(ventas, repoContactos, repoVentas),
	}
	corriendo, cortar := context.WithCancel(ctx)
	defer cortar()
	go ingesta.Correr(corriendo)

	transporte.entrada <- canal.Evento{
		Tipo:      canal.EventoMensaje,
		MensajeID: "msg-baja",
		ChatJID:   jid,
		AutorJID:  numero[1:],
		Texto:     "Baja, por favor",
	}
	esperarA(t, "la recusa registrada", func() bool {
		c, err := repoContactos.PorJID(ctx, jid)
		return err == nil && c.Recusa != nil
	})

	contacto, err := repoContactos.PorJID(ctx, jid)
	if err != nil {
		t.Fatalf("no pude leer la ficha: %v", err)
	}
	if contacto.Bloqueado {
		t.Error("una recusa de marketing no es un bloqueo: se le puede seguir contestando")
	}
	if puede, motivo := servicios.PuedeRecibir(servicios.ContactoParaDecidir{
		JID: contacto.JID, Telefono: contacto.Numero, Bloqueado: contacto.Bloqueado, Recusa: contacto.Recusa,
	}); puede {
		t.Errorf("despues de la recusa no puede recibir campanias, pero dijo que si (%q)", motivo)
	}
}

func TestElEstadoDeEntregaAvanzaYNoRetrocede(t *testing.T) {
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)
	ctx := context.Background()

	numero, jid := telefonoDePrueba()
	defer func() {
		pool.Exec(ctx, `delete from messages where chat_jid = $1`, jid)
	}()

	repo := repositorios.NuevoRepoMensajes(pool)
	if err := repo.AsegurarConversacion(ctx, jid); err != nil {
		t.Fatalf("no pude asegurar la conversacion: %v", err)
	}

	propio := modelos.Mensaje{
		MsgID:    "msg-estado",
		ChatJID:  jid,
		AutorJID: numero[1:],
		DesdeMi:  true,
		Momento:  time.Now().UTC(),
		Tipo:     "texto",
		Texto:    "te mando la propuesta",
	}
	if _, _, err := repo.Guardar(ctx, propio); err != nil {
		t.Fatalf("no pude guardar el mensaje: %v", err)
	}

	estado := func() string {
		var e string
		pool.QueryRow(ctx, `select estado from messages where msg_id = 'msg-estado'`).Scan(&e)
		return e
	}

	if obtenido := estado(); obtenido != canal.EstadoEnviado {
		t.Fatalf("un mensaje propio nace como %q, esperaba enviado", obtenido)
	}

	// los recibos llegan desordenados a proposito: 'entregado' despues de
	// 'leido' no puede devolver el mensaje atras, o el reporte de leidos mentiria
	for _, paso := range []struct{ recibo, resultado string }{
		{canal.EstadoEntregado, canal.EstadoEntregado},
		{canal.EstadoLeido, canal.EstadoLeido},
		{canal.EstadoEntregado, canal.EstadoLeido},
		{canal.EstadoLeido, canal.EstadoLeido},
	} {
		if _, err := repo.ActualizarEstado(ctx, "msg-estado", jid, paso.recibo, ""); err != nil {
			t.Fatalf("no pude actualizar el estado: %v", err)
		}
		if obtenido := estado(); obtenido != paso.resultado {
			t.Errorf("tras un recibo %q el mensaje quedo en %q, esperaba %q", paso.recibo, obtenido, paso.resultado)
		}
	}

	// un recibo de un mensaje que no existe no es un error: llegan tarde y de
	// conversaciones viejas todo el tiempo
	filas, err := repo.ActualizarEstado(ctx, "no-existe", jid, canal.EstadoLeido, "")
	if err != nil {
		t.Fatalf("un recibo huerfano no deberia fallar: %v", err)
	}
	if filas != 0 {
		t.Errorf("el recibo huerfano toco %d filas", filas)
	}
}

func TestElTelefonoSeTraduceDesdeElLid(t *testing.T) {
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)
	ctx := context.Background()

	lid := "9" + strings.Repeat("7", 14)
	pn := "519" + strings.Repeat("8", 8)
	defer func() {
		pool.Exec(ctx, `delete from whatsmeow_lid_map where lid = $1`, lid)
	}()

	repo := repositorios.NuevoRepoLid(pool)
	if err := repo.Guardar(ctx, lid+"@lid", pn+"@s.whatsapp.net"); err != nil {
		t.Fatalf("no pude guardar el mapeo: %v", err)
	}

	casos := []struct {
		jid      string
		esperado string
	}{
		{lid + "@lid", "+" + pn},
		{pn + "@s.whatsapp.net", "+" + pn},
		{pn + ":12@s.whatsapp.net", "+" + pn},
		{"120363000000000000@g.us", ""},
		{"desconocido@lid", ""},
	}
	for _, caso := range casos {
		obtenido, err := repo.Numero(ctx, caso.jid)
		if err != nil {
			t.Fatalf("no pude traducir %q: %v", caso.jid, err)
		}
		if obtenido != caso.esperado {
			t.Errorf("Numero(%q) = %q, esperaba %q", caso.jid, obtenido, caso.esperado)
		}
	}
}
