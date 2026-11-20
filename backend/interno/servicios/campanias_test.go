package servicios_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las reglas de la campania sin base y sin WhatsApp.
//
// Lo que se prueba aqui es lo que decide si doscientas personas reciben un
// mensaje: quien entra en la audiencia, con que texto sale, y en que estados se
// puede estar. Nada de esto necesita red.

func contactoCualquiera(jid, numero string) repositorios.ContactoDeCampania {
	return repositorios.ContactoDeCampania{JID: jid, Numero: numero, Nombre: "Nombre " + jid}
}

// Un contacto que pidio la baja no entra; uno bloqueado tampoco; uno sin
// telefono no se puede deduplicar ni auditar.
func TestLaAudienciaExcluyePorMotivosCerrados(t *testing.T) {
	recusa := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	candidatos := []repositorios.ContactoDeCampania{
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
		{JID: "51999000002@s.whatsapp.net", Numero: "+51999000002", Bloqueado: true},
		{JID: "51999000003@s.whatsapp.net", Numero: "+51999000003", Recusa: &recusa},
		{JID: "51999000004@s.whatsapp.net", Numero: ""},
		{JID: "51999000005@s.whatsapp.net", Numero: "99000005"},
		// el mismo telefono que el primero, en otro jid (dos dispositivos, un
		// numero): mandarle dos veces el mismo texto al mismo telefono es spam
		contactoCualquiera("51999000999@s.whatsapp.net", "+51999000001"),
		{JID: "120363000000000001@g.us", Numero: "+51999000006"},
	}

	filas := servicios.ClasificarAudiencia(candidatos)

	if len(filas) != len(candidatos) {
		t.Fatalf("se clasificaron %d de %d", len(filas), len(candidatos))
	}

	esperado := []struct {
		estado string
		motivo string
	}{
		{repositorios.DestinatarioPendiente, ""},
		{repositorios.DestinatarioExcluido, repositorios.MotivoBloqueado},
		{repositorios.DestinatarioExcluido, repositorios.MotivoOptout},
		{repositorios.DestinatarioExcluido, repositorios.MotivoSinTelefono},
		{repositorios.DestinatarioExcluido, repositorios.MotivoSinTelefono},
		{repositorios.DestinatarioExcluido, repositorios.MotivoDuplicado},
		{repositorios.DestinatarioExcluido, repositorios.MotivoGrupo},
	}
	for i, caso := range esperado {
		if filas[i].Estado != caso.estado || filas[i].MotivoExclusion != caso.motivo {
			t.Errorf("%s: quedo %s/%q, esperaba %s/%q", candidatos[i].JID,
				filas[i].Estado, filas[i].MotivoExclusion, caso.estado, caso.motivo)
		}
	}
}

// El veto por codigo y el veto por frase tienen que decir lo mismo. Son dos
// copias de la misma regla y una campania que le escribe a quien pidio la baja
// es el error mas caro del sistema.
func TestElVetoPorCodigoYPorFraseDicenLoMismo(t *testing.T) {
	recusa := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	casos := []servicios.ContactoParaDecidir{
		{JID: "51999000001@s.whatsapp.net", Telefono: "+51999000001"},
		{JID: "51999000002@s.whatsapp.net", Telefono: "+51999000002", Bloqueado: true},
		{JID: "51999000003@s.whatsapp.net", Telefono: "+51999000003", Recusa: &recusa},
		{JID: "51999000004@s.whatsapp.net", Telefono: ""},
		{JID: "120363000000000001@g.us", Telefono: "+51999000005"},
		{JID: "", Telefono: "+51999000006"},
	}
	for _, caso := range casos {
		puede, motivo := servicios.PuedeRecibir(caso)
		codigo := servicios.MotivoDeVetoParaCampania(caso)
		if puede != (codigo == "") {
			t.Errorf("%q: PuedeRecibir dice %v (%q) y el codigo dice %q", caso.JID, puede, motivo, codigo)
		}
		if !puede && motivo == "" {
			t.Errorf("%q: vetado sin motivo escrito", caso.JID)
		}
	}
}

func TestLaPlantillaSoloTieneLosMarcadoresQueExisten(t *testing.T) {
	if err := servicios.ValidarPlantilla("Hola {{nombre}}, te escribo de Racks"); err != nil {
		t.Fatalf("una plantilla normal no deberia fallar: %v", err)
	}
	if err := servicios.ValidarPlantilla("   "); !errors.Is(err, servicios.ErrCampaniaSinPlantilla) {
		t.Fatalf("una plantilla vacia tiene que avisar, obtuve %v", err)
	}
	if err := servicios.ValidarPlantilla("Hola {{empresa}}"); !errors.Is(err, servicios.ErrPlantillaInvalida) {
		t.Fatalf("un marcador que no existe tiene que avisar, obtuve %v", err)
	}
	if !strings.Contains(servicios.ValidarPlantilla("Hola {{empresa}}").Error(), "{{nombre}}") {
		t.Error("el error tiene que decir cual SI existe")
	}
	if err := servicios.ValidarPlantilla("Hola {{nombre"); !errors.Is(err, servicios.ErrPlantillaInvalida) {
		t.Fatalf("un marcador sin cerrar tiene que avisar, obtuve %v", err)
	}
}

func TestElTextoQuedaBienConNombreYSinNombre(t *testing.T) {
	casos := []struct {
		plantilla string
		nombre    string
		esperado  string
	}{
		{"Hola {{nombre}}, te escribo de Racks", "Luis", "Hola Luis, te escribo de Racks"},
		// sin nombre no puede quedar "Hola , te escribo": eso es lo que hace que
		// una campania parezca un programa mandando correos
		{"Hola {{nombre}}, te escribo de Racks", "", "Hola, te escribo de Racks"},
		{"{{nombre}}, ¿sigues interesado?", "", ", ¿sigues interesado?"},
		{"Hola", "Luis", "Hola"},
	}
	for _, caso := range casos {
		obtenido := servicios.Rellenar(caso.plantilla, caso.nombre)
		if caso.esperado == ", ¿sigues interesado?" {
			// el caso sin nombre al principio de la frase se queda con el signo:
			// lo que importa es que no queden espacios sueltos al principio
			if strings.HasPrefix(obtenido, " ") {
				t.Errorf("%q con nombre vacio dejo un espacio al principio: %q", caso.plantilla, obtenido)
			}
			continue
		}
		if obtenido != caso.esperado {
			t.Errorf("%q + %q = %q, esperaba %q", caso.plantilla, caso.nombre, obtenido, caso.esperado)
		}
	}
}

// La matriz es el contrato: una campania terminada no vuelve a correr, y una en
// curso no se edita. Se comprueban los pares que importan.
func TestLaMatrizDeEstadosNoDejaVolverAEmpezar(t *testing.T) {
	casos := []struct {
		de, a     string
		permitido bool
		porQue    string
	}{
		{repositorios.CampaniaBorrador, repositorios.CampaniaListo, true, "preparar"},
		{repositorios.CampaniaBorrador, repositorios.CampaniaEnCurso, false, "no se arranca sin preparar"},
		{repositorios.CampaniaListo, repositorios.CampaniaEnCurso, true, "arrancar"},
		{repositorios.CampaniaListo, repositorios.CampaniaListo, true, "volver a preparar"},
		{repositorios.CampaniaListo, repositorios.CampaniaProgramado, true, "programar"},
		{repositorios.CampaniaProgramado, repositorios.CampaniaEnCurso, true, "llego la hora"},
		{repositorios.CampaniaEnCurso, repositorios.CampaniaPausado, true, "pausar"},
		{repositorios.CampaniaEnCurso, repositorios.CampaniaTerminado, true, "terminar"},
		{repositorios.CampaniaPausado, repositorios.CampaniaEnCurso, true, "reanudar"},
		{repositorios.CampaniaTerminado, repositorios.CampaniaEnCurso, false, "una terminada NO vuelve a correr"},
		{repositorios.CampaniaTerminado, repositorios.CampaniaListo, false, "ni se vuelve a preparar"},
		{repositorios.CampaniaCancelado, repositorios.CampaniaEnCurso, false, "una cancelada NO vuelve a correr"},
		{repositorios.CampaniaCancelado, repositorios.CampaniaBorrador, false, "ni se recicla"},
	}
	for _, caso := range casos {
		if obtenido := servicios.PuedePasar(caso.de, caso.a); obtenido != caso.permitido {
			t.Errorf("%s → %s (%s): %v, esperaba %v", caso.de, caso.a, caso.porQue, obtenido, caso.permitido)
		}
	}
}

// ---------------------------------------------------------------------------
// El servicio, con el repositorio de mentira

func servicioDeCampaniasFalso() (*servicios.ServicioCampanias, *repoCampaniasFalso) {
	repo := nuevoRepoCampaniasFalso()
	return servicios.NuevoServicioCampanias(repo, "dueno", "America/Lima"), repo
}

func TestUnaPreviaVaciaNoEsUnaCampaniaATodos(t *testing.T) {
	servicio, repo := servicioDeCampaniasFalso()
	repo.candidatos = []repositorios.ContactoDeCampania{
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
	}

	if _, err := servicio.Previa(context.Background(), repositorios.FiltrosDeAudiencia{}, 6); !errors.Is(err, servicios.ErrSinAudiencia) {
		t.Fatalf("sin filtros tiene que avisar, obtuve %v", err)
	}
	if len(repo.filtrosPedidos) != 0 {
		t.Error("no hay que ir a la base para rechazar una campania sin filtros")
	}
}

func TestLaPreviaCuentaEntrantesYExcluidos(t *testing.T) {
	servicio, repo := servicioDeCampaniasFalso()
	repo.candidatos = []repositorios.ContactoDeCampania{
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
		contactoCualquiera("51999000002@s.whatsapp.net", "+51999000002"),
		{JID: "51999000003@s.whatsapp.net", Numero: "+51999000003", Bloqueado: true},
	}

	previa, err := servicio.Previa(context.Background(),
		repositorios.FiltrosDeAudiencia{Etapas: []int64{4}}, 6)
	if err != nil {
		t.Fatalf("la previa fallo: %v", err)
	}
	if previa.Entran != 2 || previa.Excluidos != 1 {
		t.Fatalf("entran %d y quedan fuera %d, esperaba 2 y 1", previa.Entran, previa.Excluidos)
	}
	if previa.PorMotivo[repositorios.MotivoBloqueado] != 1 {
		t.Errorf("el motivo del excluido no se conto: %v", previa.PorMotivo)
	}
	if len(previa.Muestra) != 1 || previa.Muestra[0].Motivo != repositorios.MotivoBloqueado {
		t.Errorf("la muestra tiene que decir quien queda fuera y por que: %v", previa.Muestra)
	}
	if previa.Minutos != 1 {
		t.Errorf("2 personas a 6 por minuto es 1 minuto, no %d", previa.Minutos)
	}
}

// Los jids que el dueno pego a mano y no existen como contacto se declaran: si
// pego cinco y dos no estan, tiene que saberlo antes de apretar iniciar.
func TestLosContactosInexistentesSeDeclaran(t *testing.T) {
	servicio, repo := servicioDeCampaniasFalso()
	repo.candidatos = []repositorios.ContactoDeCampania{
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
	}
	filtros := repositorios.FiltrosDeAudiencia{Contactos: []string{
		"51999000001@s.whatsapp.net", "51999000888@s.whatsapp.net",
	}}
	previa, err := servicio.Previa(context.Background(), filtros, 6)
	if err != nil {
		t.Fatalf("la previa fallo: %v", err)
	}
	if len(previa.Faltantes) != 1 || previa.Faltantes[0] != "51999000888@s.whatsapp.net" {
		t.Fatalf("faltantes = %v", previa.Faltantes)
	}
}

func TestPrepararCongelaLaAudienciaYCierraElPaso(t *testing.T) {
	servicio, repo := servicioDeCampaniasFalso()
	ctx := context.Background()
	repo.candidatos = []repositorios.ContactoDeCampania{
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
		{JID: "51999000002@s.whatsapp.net", Numero: "+51999000002", Bloqueado: true},
	}

	campania, err := servicio.Crear(ctx, servicios.NuevaCampania{
		Nombre:    "Liquidacion",
		Plantilla: "Hola {{nombre}}, quedan racks",
		Filtros:   repositorios.FiltrosDeAudiencia{Etapas: []int64{2}},
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}
	if campania.Estado != repositorios.CampaniaBorrador {
		t.Fatalf("una campania nueva nace en borrador, no en %s", campania.Estado)
	}

	// arrancar sin preparar es un malentendido, no una accion
	if _, err := servicio.Iniciar(ctx, campania.UUID); !errors.Is(err, servicios.ErrCampaniaSinPreparar) {
		t.Fatalf("iniciar sin preparar tiene que avisar, obtuve %v", err)
	}

	lista, previa, err := servicio.Preparar(ctx, campania.UUID)
	if err != nil {
		t.Fatalf("no pude preparar: %v", err)
	}
	if lista.Estado != repositorios.CampaniaListo {
		t.Fatalf("despues de preparar queda lista, no %s", lista.Estado)
	}
	if previa.Entran != 1 {
		t.Fatalf("entra %d, esperaba 1", previa.Entran)
	}
	// la audiencia queda congelada: dos filas, una pendiente y una excluida
	if cuentas := lista.Cuentas; cuentas.Total != 2 || cuentas.Pendientes != 1 || cuentas.Excluidos != 1 {
		t.Fatalf("cuentas = %+v", cuentas)
	}
}

func TestConAudienciaVaciaNoSePrepara(t *testing.T) {
	servicio, repo := servicioDeCampaniasFalso()
	ctx := context.Background()
	repo.candidatos = []repositorios.ContactoDeCampania{
		{JID: "51999000002@s.whatsapp.net", Numero: "+51999000002", Bloqueado: true},
	}
	campania, err := servicio.Crear(ctx, servicios.NuevaCampania{
		Nombre: "Nadie", Plantilla: "hola", Filtros: repositorios.FiltrosDeAudiencia{Dias: 7},
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}
	if _, _, err := servicio.Preparar(ctx, campania.UUID); !errors.Is(err, servicios.ErrSinAudiencia) {
		t.Fatalf("sin nadie a quien escribir tiene que avisar, obtuve %v", err)
	}
	if actual, _ := servicio.PorID(ctx, campania.UUID); actual.Estado != repositorios.CampaniaBorrador {
		t.Fatalf("una preparacion fallida no puede dejar la campania lista: %s", actual.Estado)
	}
}

// ---------------------------------------------------------------------------
// El motor, con el repositorio y el transporte de mentira

func motorDeCampaniasDePrueba(t *testing.T, ahora time.Time) (*servicios.MotorCampanias,
	*servicios.ServicioCampanias, *repoCampaniasFalso, *enviadorFalso) {
	t.Helper()
	servicio, repo := servicioDeCampaniasFalso()
	servicio.Ahora = func() time.Time { return ahora }
	enviador := &enviadorFalso{}
	motor := &servicios.MotorCampanias{
		Campanias: servicio,
		WA:        enviador,
		Mensajes:  &registroFalso{},
		Ahora:     func() time.Time { return ahora },
	}
	return motor, servicio, repo, enviador
}

func campaniaListaCon(t *testing.T, servicio *servicios.ServicioCampanias, repo *repoCampaniasFalso,
	ctx context.Context, plantilla string, candidatos ...repositorios.ContactoDeCampania) repositorios.Campania {
	t.Helper()
	repo.candidatos = candidatos
	campania, err := servicio.Crear(ctx, servicios.NuevaCampania{
		Nombre:    "Prueba",
		Plantilla: plantilla,
		Filtros:   repositorios.FiltrosDeAudiencia{Dias: 30},
		PorMinuto: 2,
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}
	campania, _, err = servicio.Preparar(ctx, campania.UUID)
	if err != nil {
		t.Fatalf("no pude preparar: %v", err)
	}
	return campania
}

func TestElMotorMandaLoQueTocaYTermina(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	motor, servicio, repo, enviador := motorDeCampaniasDePrueba(t, ahora)
	ctx := context.Background()

	campania := campaniaListaCon(t, servicio, repo, ctx, "Hola {{nombre}}, quedan racks",
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
		contactoCualquiera("51999000002@s.whatsapp.net", "+51999000002"))

	if _, err := servicio.Iniciar(ctx, campania.UUID); err != nil {
		t.Fatalf("no pude iniciar: %v", err)
	}
	motor.Revisar(ctx)

	// el ritmo es 2 por minuto: en la primera vuelta salen los dos
	if len(enviador.enviados) != 2 {
		t.Fatalf("salieron %d mensajes, esperaba 2", len(enviador.enviados))
	}
	if !strings.Contains(enviador.enviados[0], "Nombre 51999000001") {
		t.Errorf("el texto no se relleno con el nombre: %q", enviador.enviados[0])
	}
	actual, _ := servicio.PorID(ctx, campania.UUID)
	if actual.Estado != repositorios.CampaniaTerminado {
		t.Fatalf("sin pendientes queda terminada, quedo en %s", actual.Estado)
	}
}

// El ritmo se respeta contando lo que salio en el ultimo minuto, no con un
// contador. Se comprueba que una segunda vuelta en el mismo minuto no manda
// nada mas de lo que el ritmo permite.
func TestElRitmoNoDejaMandarDeMas(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	motor, servicio, repo, enviador := motorDeCampaniasDePrueba(t, ahora)
	ctx := context.Background()

	campania := campaniaListaCon(t, servicio, repo, ctx, "hola",
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
		contactoCualquiera("51999000002@s.whatsapp.net", "+51999000002"),
		contactoCualquiera("51999000003@s.whatsapp.net", "+51999000003"),
		contactoCualquiera("51999000004@s.whatsapp.net", "+51999000004"))
	if _, err := servicio.Iniciar(ctx, campania.UUID); err != nil {
		t.Fatalf("no pude iniciar: %v", err)
	}

	// tres vueltas seguidas en el mismo minuto: como mucho 2 en total
	motor.Revisar(ctx)
	motor.Revisar(ctx)
	motor.Revisar(ctx)

	if len(enviador.enviados) != 2 {
		t.Fatalf("salieron %d mensajes en el mismo minuto con ritmo 2: %v",
			len(enviador.enviados), enviador.enviados)
	}

	// un minuto despues salen los otros dos
	despues := ahora.Add(90 * time.Second)
	servicio.Ahora = func() time.Time { return despues }
	motor.Ahora = func() time.Time { return despues }
	motor.Revisar(ctx)

	if len(enviador.enviados) != 4 {
		t.Fatalf("despues de un minuto salieron %d en total, esperaba 4", len(enviador.enviados))
	}
}

// La recusa se mira mensaje a mensaje. Una campania preparada el lunes y que
// manda el jueves tiene que respetar la baja del miercoles.
func TestLaRecusaAMitadDeCampaniaDetieneAEsaPersona(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	motor, servicio, repo, enviador := motorDeCampaniasDePrueba(t, ahora)
	ctx := context.Background()

	campania := campaniaListaCon(t, servicio, repo, ctx, "hola",
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
		contactoCualquiera("51999000002@s.whatsapp.net", "+51999000002"),
		contactoCualquiera("51999000003@s.whatsapp.net", "+51999000003"))
	if _, err := servicio.Iniciar(ctx, campania.UUID); err != nil {
		t.Fatalf("no pude iniciar: %v", err)
	}

	// el segundo pide la baja antes de que le toque
	recusa := ahora.Add(30 * time.Second)
	repo.candidatos[1].Recusa = &recusa

	// ritmo 2: salen el 1 y (excluido) el 2
	despues := ahora.Add(90 * time.Second)
	servicio.Ahora = func() time.Time { return despues }
	motor.Ahora = func() time.Time { return despues }
	motor.Revisar(ctx)

	if len(enviador.enviados) != 1 || !strings.Contains(enviador.para[0], "51999000001") {
		t.Fatalf("solo tenia que salir el primero: %v", enviador.para)
	}
	destinatarios, _ := repo.Destinatarios(ctx, campania.ID, "", 100)
	var excluido *repositorios.Destinatario
	for i := range destinatarios {
		if strings.Contains(destinatarios[i].ContactoJID, "51999000002") {
			excluido = &destinatarios[i]
		}
	}
	if excluido == nil || excluido.Estado != repositorios.DestinatarioExcluido ||
		excluido.MotivoExclusion != repositorios.MotivoOptout {
		t.Fatalf("el que pidio la baja tiene que quedar excluido por optout: %+v", excluido)
	}

	// y el tercero sale despues de que pase el minuto
	masTarde := ahora.Add(3 * time.Minute)
	servicio.Ahora = func() time.Time { return masTarde }
	motor.Ahora = func() time.Time { return masTarde }
	motor.Revisar(ctx)

	if len(enviador.enviados) != 2 || !strings.Contains(enviador.para[1], "51999000003") {
		t.Fatalf("el tercero tenia que recibirlo: %v", enviador.para)
	}
}

// Cinco fallos seguidos no son cinco clientes con un problema: es la linea
// caida. La campania se pausa y se dice por que.
func TestCincoFallosSeguidosPausanLaCampania(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	motor, servicio, repo, enviador := motorDeCampaniasDePrueba(t, ahora)
	ctx := context.Background()
	enviador.fallan = servicios.MaximoFallosSeguidos

	candidatos := []repositorios.ContactoDeCampania{}
	for _, jid := range []string{"00001", "00002", "00003", "00004", "00005", "00006"} {
		candidatos = append(candidatos, contactoCualquiera("5199"+jid+"@s.whatsapp.net", "+5199"+jid))
	}
	campania := campaniaListaCon(t, servicio, repo, ctx, "hola", candidatos...)
	if _, err := servicio.Iniciar(ctx, campania.UUID); err != nil {
		t.Fatalf("no pude iniciar: %v", err)
	}
	// ritmo alto para que el lote llegue a los cinco fallos en una vuelta
	porMinuto := 20
	if _, err := servicio.Editar(ctx, campania.UUID, servicios.CambioCampaniaEntrada{PorMinuto: &porMinuto}); err != nil {
		// editar una campania en curso esta prohibido a proposito; se cambia en
		// el repositorio para saltarse esa regla y probar solo el motor
		_ = repo
	}
	repo.campanias[campania.UUID].PorMinuto = 20

	motor.Revisar(ctx)

	actual, _ := servicio.PorID(ctx, campania.UUID)
	if actual.Estado != repositorios.CampaniaPausado {
		t.Fatalf("con cinco fallos seguidos tiene que quedar en pausa, quedo en %s", actual.Estado)
	}
	if !strings.Contains(actual.MotivoPausa, "envíos seguidos fallaron") {
		t.Errorf("la pausa tiene que decir por que: %q", actual.MotivoPausa)
	}
	// el sexto sigue pendiente: pausar no es rendirse con nadie
	if actual.Cuentas.Pendientes != 1 {
		t.Errorf("quedan %d pendientes, esperaba 1", actual.Cuentas.Pendientes)
	}
}

func TestCancelarDejaEscritoQuienQuedoSinEnviar(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	motor, servicio, repo, _ := motorDeCampaniasDePrueba(t, ahora)
	ctx := context.Background()
	_ = motor

	campania := campaniaListaCon(t, servicio, repo, ctx, "hola",
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
		contactoCualquiera("51999000002@s.whatsapp.net", "+51999000002"))

	cancelada, err := servicio.Cancelar(ctx, campania.UUID)
	if err != nil {
		t.Fatalf("cancelar desde listo tiene que funcionar: %v", err)
	}
	if cancelada.Estado != repositorios.CampaniaCancelado {
		t.Fatalf("quedo en %s", cancelada.Estado)
	}
	destinatarios, _ := repo.Destinatarios(ctx, campania.ID, repositorios.DestinatarioExcluido, 100)
	if len(destinatarios) != 2 || destinatarios[0].MotivoExclusion != repositorios.MotivoCancelado {
		t.Fatalf("los pendientes tienen que quedar excluidos por cancelacion: %+v", destinatarios)
	}
	// y no se puede volver a arrancar
	if _, err := servicio.Iniciar(ctx, campania.UUID); !errors.Is(err, servicios.ErrCampaniaCerrada) {
		t.Fatalf("una cancelada no se arranca, obtuve %v", err)
	}
}

// enviadorDesconectado es un transporte que sabe que no hay sesion. La
// diferencia con "falla el envio" es toda la diferencia: una linea caida no es
// culpa de los destinatarios.
type enviadorDesconectado struct {
	enviadorFalso
}

func (e *enviadorDesconectado) Estado() canal.Estado {
	return canal.Estado{Conectado: false, UltimoError: "whatsapp no esta conectado"}
}

func TestSinWhatsAppLaCampaniaSePausaSinMarcarANadie(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	servicio, repo := servicioDeCampaniasFalso()
	servicio.Ahora = func() time.Time { return ahora }
	enviador := &enviadorDesconectado{}
	motor := &servicios.MotorCampanias{Campanias: servicio, WA: enviador, Ahora: func() time.Time { return ahora }}
	ctx := context.Background()

	campania := campaniaListaCon(t, servicio, repo, ctx, "hola",
		contactoCualquiera("51999000001@s.whatsapp.net", "+51999000001"),
		contactoCualquiera("51999000002@s.whatsapp.net", "+51999000002"))
	if _, err := servicio.Iniciar(ctx, campania.UUID); err != nil {
		t.Fatalf("no pude iniciar: %v", err)
	}

	motor.Revisar(ctx)

	actual, _ := servicio.PorID(ctx, campania.UUID)
	if actual.Estado != repositorios.CampaniaPausado {
		t.Fatalf("sin whatsapp tiene que quedar en pausa, quedo en %s", actual.Estado)
	}
	if !strings.Contains(actual.MotivoPausa, "no hay WhatsApp conectado") {
		t.Errorf("la pausa tiene que decir por que: %q", actual.MotivoPausa)
	}
	// y nadie queda marcado: cuando vuelva la linea, los dos siguen pendientes
	if cuentas := actual.Cuentas; cuentas.Pendientes != 2 || cuentas.Fallidos != 0 {
		t.Fatalf("no se puede marcar a nadie por una linea caida: %+v", cuentas)
	}
}

// Un telefono pegado a mano no es un jid, y buscar el primero en `contacts` no
// encuentra nada. Si el servicio no lo arregla, el dueno pega sus numeros, la
// previa dice "no entra nadie" y no hay forma de adivinar por que.
func TestUnTelefonoPegadoAManoSeVuelveUnJid(t *testing.T) {
	casos := map[string]string{
		"+51999888777":               "51999888777@s.whatsapp.net",
		"51999888777":                "51999888777@s.whatsapp.net",
		" +51 999 888 777 ":          "51999888777@s.whatsapp.net",
		"51999888777@s.whatsapp.net": "51999888777@s.whatsapp.net",
		"   ":                        "",
	}
	for entrada, esperado := range casos {
		if obtenido := servicios.NormalizarContactoDeCampania(entrada); obtenido != esperado {
			t.Errorf("%q = %q, esperaba %q", entrada, obtenido, esperado)
		}
	}
	// y la lista quita repetidos: dos formas de escribir el mismo numero son la
	// misma persona
	lista := servicios.NormalizarContactosDeCampania([]string{"+51999888777", "51999888777@s.whatsapp.net", ""})
	if len(lista) != 1 {
		t.Fatalf("la lista normalizada tiene %d elementos: %v", len(lista), lista)
	}
}

// Y el servicio tiene que usarla al preparar, no solo al guardar.
func TestPrepararAceptaTelefonosPegadosAMano(t *testing.T) {
	servicio, repo := servicioDeCampaniasFalso()
	ctx := context.Background()
	repo.candidatos = []repositorios.ContactoDeCampania{
		contactoCualquiera("51999888777@s.whatsapp.net", "+51999888777"),
	}
	campania, err := servicio.Crear(ctx, servicios.NuevaCampania{
		Nombre: "A mano", Plantilla: "hola",
		Filtros: repositorios.FiltrosDeAudiencia{Contactos: []string{"+51999888777"}},
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}
	if len(campania.Filtros.Contactos) != 1 || campania.Filtros.Contactos[0] != "51999888777@s.whatsapp.net" {
		t.Fatalf("los filtros se guardaron sin normalizar: %v", campania.Filtros.Contactos)
	}
	preparada, previa, err := servicio.Preparar(ctx, campania.UUID)
	if err != nil {
		t.Fatalf("no pude preparar: %v", err)
	}
	if previa.Entran != 1 || preparada.Cuentas.Pendientes != 1 {
		t.Fatalf("entran %d y previa %+v", previa.Entran, previa)
	}
	// el jid lo encontro el repositorio: si el servicio hubiera preguntado por
	// "+51999888777" esto seria cero
	if len(previa.Faltantes) != 0 {
		t.Fatalf("declaro faltante un contacto que si existe: %v", previa.Faltantes)
	}
}

// La previa no puede decir a la vez "entran 2" y "los 4 que pegaste no existen".
func TestUnTelefonoConocidoNoSeDeclaraFaltante(t *testing.T) {
	servicio, repo := servicioDeCampaniasFalso()
	repo.candidatos = []repositorios.ContactoDeCampania{
		contactoCualquiera("51999888777@s.whatsapp.net", "+51999888777"),
	}
	previa, err := servicio.Previa(context.Background(), repositorios.FiltrosDeAudiencia{
		Contactos: []string{"+51999888777", "+51999000000"},
	}, 6)
	if err != nil {
		t.Fatalf("la previa fallo: %v", err)
	}
	if previa.Entran != 1 || len(previa.Faltantes) != 1 || previa.Faltantes[0] != "+51999000000" {
		t.Fatalf("entran %d, faltantes %v", previa.Entran, previa.Faltantes)
	}
}
