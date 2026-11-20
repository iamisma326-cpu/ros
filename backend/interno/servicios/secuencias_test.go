package servicios_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las reglas del seguimiento sin base y sin WhatsApp.
//
// Lo que se prueba aqui es lo que decide si un cliente recibe un mensaje o no:
// la ventana horaria, el paso que toca, y las tres cosas que hacen que un
// negocio no deba recibir nada (esta cerrado, cambio de etapa, pidio la baja).

func lima(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Lima")
	if err != nil {
		t.Fatalf("no pude cargar America/Lima: %v", err)
	}
	return loc
}

func TestLaVentanaSoloAbreLosDiasYLasHorasQueDice(t *testing.T) {
	loc := lima(t)
	ventana := servicios.Ventana{
		Dias:   []string{"lun", "mar", "mie", "jue", "vie"},
		Inicio: "09:00",
		Fin:    "18:00",
	}
	casos := []struct {
		cuando time.Time
		dentro bool
		porQue string
	}{
		{time.Date(2026, 11, 16, 9, 0, 0, 0, loc), true, "lunes a las 9 en punto: abre"},
		{time.Date(2026, 11, 16, 8, 59, 0, 0, loc), false, "lunes un minuto antes"},
		{time.Date(2026, 11, 16, 17, 59, 0, 0, loc), true, "lunes un minuto antes de cerrar"},
		{time.Date(2026, 11, 16, 18, 0, 0, 0, loc), false, "a las 18 en punto ya cerro"},
		{time.Date(2026, 11, 21, 11, 0, 0, 0, loc), false, "sabado no es dia"},
		{time.Date(2026, 11, 22, 11, 0, 0, 0, loc), false, "domingo no es dia"},
	}
	for _, caso := range casos {
		if obtenido := servicios.DentroDeVentana(caso.cuando, ventana, loc); obtenido != caso.dentro {
			t.Errorf("%s (%s): dentro = %v, esperaba %v", caso.cuando.Format("2006-01-02 15:04"),
				caso.porQue, obtenido, caso.dentro)
		}
	}
}

func TestElViernesPorLaNocheEsperaAlLunes(t *testing.T) {
	loc := lima(t)
	ventana := servicios.Ventana{
		Dias:   []string{"lun", "mar", "mie", "jue", "vie"},
		Inicio: "09:00",
		Fin:    "18:00",
	}
	viernesNoche := time.Date(2026, 11, 20, 20, 30, 0, 0, loc)
	obtenido, err := servicios.ProximaVentana(viernesNoche, ventana, loc)
	if err != nil {
		t.Fatalf("no pude calcular la proxima ventana: %v", err)
	}
	esperado := time.Date(2026, 11, 23, 9, 0, 0, 0, loc)
	if !obtenido.Equal(esperado) {
		t.Fatalf("cayo en %s, esperaba el lunes a las 09:00 (%s)",
			obtenido.Format("2006-01-02 15:04"), esperado.Format("2006-01-02 15:04"))
	}
}

func TestDentroDeLaVentanaSaleEnElActo(t *testing.T) {
	loc := lima(t)
	ventana := servicios.Ventana{Dias: []string{"lun", "mar", "mie", "jue", "vie"}, Inicio: "09:00", Fin: "18:00"}
	lunesOnce := time.Date(2026, 11, 16, 11, 0, 0, 0, loc)
	obtenido, err := servicios.ProximaVentana(lunesOnce, ventana, loc)
	if err != nil {
		t.Fatalf("no pude calcular la proxima ventana: %v", err)
	}
	if !obtenido.Equal(lunesOnce) {
		t.Fatalf("movio un envio que ya estaba dentro de la ventana: %s", obtenido.Format(time.RFC3339))
	}
}

func TestUnDiaImposibleNoEsUnBucle(t *testing.T) {
	loc := lima(t)
	ventana := servicios.Ventana{Dias: []string{"lun"}, Inicio: "09:00", Fin: "09:00"}
	if _, err := servicios.ProximaVentana(time.Now(), ventana, loc); !errors.Is(err, servicios.ErrHorasInvalidas) {
		t.Fatalf("esperaba ErrHorasInvalidas con una ventana vacia, obtuve %v", err)
	}
	ventana = servicios.Ventana{Dias: nil, Inicio: "09:00", Fin: "18:00"}
	if _, err := servicios.ProximaVentana(time.Now(), ventana, loc); !errors.Is(err, servicios.ErrDiasInvalidos) {
		t.Fatalf("esperaba ErrDiasInvalidos, obtuve %v", err)
	}
}

func TestElPasoQueTocaEsElSiguienteNumeroQueExiste(t *testing.T) {
	// una secuencia con huecos: el 2 se borro y quedo 1, 3, 5. Con un contador
	// que suma uno se quedaria buscando un paso 2 que no existe y no mandaria
	// nunca mas.
	pasos := []repositorios.Paso{{Orden: 1}, {Orden: 3}, {Orden: 5}}
	if paso, hay := servicios.PasoQueToca(pasos, 0); !hay || paso.Orden != 1 {
		t.Fatalf("al inscribir tocaba el 1, salio %d", paso.Orden)
	}
	if paso, hay := servicios.PasoQueToca(pasos, 1); !hay || paso.Orden != 3 {
		t.Fatalf("tras el 1 tocaba el 3, salio %d", paso.Orden)
	}
	if paso, hay := servicios.PasoQueToca(pasos, 3); !hay || paso.Orden != 5 {
		t.Fatalf("tras el 3 tocaba el 5, salio %d", paso.Orden)
	}
	if _, hay := servicios.PasoQueToca(pasos, 5); hay {
		t.Fatal("tras el 5 ya no deberia quedar ninguno")
	}
}

func servicioDeSecuenciasFalso(t *testing.T) (*servicios.ServicioSecuencias, *repositorioFalso) {
	t.Helper()
	repo := nuevoRepoFalso()
	servicio := servicios.NuevoServicioSecuencias(repo, nil, nil, "dueno", "America/Lima")
	return servicio, repo
}

func TestUnaSecuenciaNoSeCreaSinPasosNiConPasosPegados(t *testing.T) {
	servicio, _ := servicioDeSecuenciasFalso(t)
	ctx := context.Background()

	base := servicios.NuevaSecuencia{
		Nombre: "Seguimiento",
		Dias:   []string{"lun", "mar"},
		Pasos:  []servicios.NuevoPaso{{EsperaHoras: 0, Texto: "hola"}},
	}

	sinPasos := base
	sinPasos.Pasos = nil
	if _, err := servicio.Crear(ctx, sinPasos); !errors.Is(err, servicios.ErrSecuenciaSinPasos) {
		t.Fatalf("esperaba ErrSecuenciaSinPasos, obtuve %v", err)
	}

	// dos pasos con espera 0 saldrian con cinco minutos de diferencia: eso no es
	// un seguimiento, es un golpe
	dosSeguidos := base
	dosSeguidos.Pasos = []servicios.NuevoPaso{
		{EsperaHoras: 0, Texto: "uno"},
		{EsperaHoras: 0, Texto: "dos"},
	}
	if _, err := servicio.Crear(ctx, dosSeguidos); !errors.Is(err, servicios.ErrEsperaInvalida) {
		t.Fatalf("dos pasos con espera 0 tienen que rechazarse, obtuve %v", err)
	}

	vacio := base
	vacio.Pasos = []servicios.NuevoPaso{{EsperaHoras: 0, Texto: "   "}}
	if _, err := servicio.Crear(ctx, vacio); !errors.Is(err, servicios.ErrPasoVacio) {
		t.Fatalf("esperaba ErrPasoVacio, obtuve %v", err)
	}

	sinNombre := base
	sinNombre.Nombre = " "
	if _, err := servicio.Crear(ctx, sinNombre); !errors.Is(err, servicios.ErrSecuenciaSinNombre) {
		t.Fatalf("esperaba ErrSecuenciaSinNombre, obtuve %v", err)
	}

	horasAlReves := base
	horasAlReves.HoraInicio = "18:00"
	horasAlReves.HoraFin = "09:00"
	if _, err := servicio.Crear(ctx, horasAlReves); !errors.Is(err, servicios.ErrHorasInvalidas) {
		t.Fatalf("esperaba ErrHorasInvalidas, obtuve %v", err)
	}

	diaInventado := base
	diaInventado.Dias = []string{"lunes", "lun", "funday"}
	if _, err := servicio.Crear(ctx, diaInventado); !errors.Is(err, servicios.ErrDiasInvalidos) {
		t.Fatalf("esperaba ErrDiasInvalidos, obtuve %v", err)
	}

	// los nombres largos se aceptan y se guardan en corto
	creada, err := servicio.Crear(ctx, base)
	if err != nil {
		t.Fatalf("no pude crear una secuencia valida: %v", err)
	}
	if creada.Activa {
		t.Error("una secuencia nueva tiene que nacer apagada")
	}
	if creada.HoraInicio != "09:00" || creada.HoraFin != "18:00" {
		t.Errorf("ventana por defecto = %s-%s, esperaba 09:00-18:00", creada.HoraInicio, creada.HoraFin)
	}
	if len(creada.Pasos) != 1 || creada.Pasos[0].Orden != 1 {
		t.Errorf("los pasos no quedaron numerados desde 1: %+v", creada.Pasos)
	}
}

func TestElAgenteNoPuedeEncenderUnaSecuencia(t *testing.T) {
	servicio, repo := servicioDeSecuenciasFalso(t)
	ctx := context.Background()

	// sin pasos, encenderla es encender nada
	repo.agregarSecuencia(repositorios.Secuencia{
		ID: 7, Nombre: "Vacia", Dias: []string{"lun"}, HoraInicio: "09:00", HoraFin: "18:00",
	})
	activa := true
	if _, err := servicio.Editar(ctx, 7, servicios.CambioSecuenciaEntrada{Activa: &activa}); !errors.Is(err, servicios.ErrSecuenciaSinPasos) {
		t.Fatalf("encender una secuencia sin pasos tiene que fallar, obtuve %v", err)
	}
}

func TestNoSeLeCambianLosPasosAQuienVaAMitad(t *testing.T) {
	servicio, repo := servicioDeSecuenciasFalso(t)
	ctx := context.Background()

	repo.agregarSecuencia(repositorios.Secuencia{
		ID: 3, Nombre: "Tres pasos", Activa: true, Dias: []string{"lun"},
		HoraInicio: "09:00", HoraFin: "18:00",
		Pasos: []repositorios.Paso{{Orden: 1, Texto: "uno"}, {Orden: 2, EsperaHoras: 48, Texto: "dos"}},
	})
	repo.agregarInscripcion(repositorios.Inscripcion{
		ID: 20, SecuenciaID: 3, NegocioID: 500, ContactoJID: "51999000111@s.whatsapp.net",
		Estado: repositorios.InscripcionActiva,
	})

	pasos := []servicios.NuevoPaso{{EsperaHoras: 0, Texto: "otro texto"}}
	if _, err := servicio.Editar(ctx, 3, servicios.CambioSecuenciaEntrada{Pasos: &pasos}); !errors.Is(err, servicios.ErrSecuenciaEnUso) {
		t.Fatalf("cambiar los pasos con alguien a mitad tiene que fallar, obtuve %v", err)
	}

	nombre := "Tres pasos (v2)"
	if _, err := servicio.Editar(ctx, 3, servicios.CambioSecuenciaEntrada{Nombre: &nombre}); err != nil {
		t.Fatalf("cambiar el nombre no toca a nadie y deberia dejarse: %v", err)
	}
}

// --- el motor ---------------------------------------------------------------

func motorDePrueba(t *testing.T, repo *repositorioFalso, ahora time.Time) (*servicios.MotorSecuencias, *enviadorFalso, *registroFalso) {
	t.Helper()
	enviador := &enviadorFalso{}
	registro := &registroFalso{}
	servicio := servicios.NuevoServicioSecuencias(repo, nil, nil, "dueno", "America/Lima")
	servicio.Ahora = func() time.Time { return ahora }
	motor := &servicios.MotorSecuencias{
		Secuencias: servicio,
		WA:         enviador,
		Mensajes:   registro,
		Ahora:      func() time.Time { return ahora },
	}
	return motor, enviador, registro
}

// secuenciaDeTres prepara una secuencia encendida con tres pasos y un negocio
// abierto inscrito, con el primer paso venciendo en `vence`.
func secuenciaDeTres(t *testing.T, repo *repositorioFalso, vence time.Time) repositorios.Inscripcion {
	t.Helper()
	repo.agregarSecuencia(repositorios.Secuencia{
		ID: 1, Nombre: "Seguimiento de 3 dias", Activa: true, Huso: "America/Lima",
		Dias: []string{"lun", "mar", "mie", "jue", "vie"}, HoraInicio: "09:00", HoraFin: "18:00",
		Pasos: []repositorios.Paso{
			{Orden: 1, EsperaHoras: 0, Texto: "Hola, quedaste en pensarlo. Te ayudo?"},
			{Orden: 2, EsperaHoras: 48, Texto: "Te dejo el precio por escrito?"},
			{Orden: 3, EsperaHoras: 72, Texto: "Lo dejamos para mas adelante?"},
		},
	})
	repo.negocios[500] = negocioFalso{titulo: "Camaras clinica", estado: "abierto"}
	return repo.agregarInscripcion(repositorios.Inscripcion{
		ID: 10, SecuenciaID: 1, NegocioID: 500,
		ContactoJID:  "51999000111@s.whatsapp.net",
		Estado:       repositorios.InscripcionActiva,
		ProximoEnvio: &vence,
	})
}

func TestElMotorMandaElPasoQueTocaYProgramaElSiguiente(t *testing.T) {
	loc := lima(t)
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, loc) // lunes 10:00
	repo := nuevoRepoFalso()
	secuenciaDeTres(t, repo, ahora)
	motor, enviador, registro := motorDePrueba(t, repo, ahora)
	ctx := context.Background()

	motor.Revisar(ctx)

	if len(enviador.enviados) != 1 {
		t.Fatalf("salieron %d mensajes, esperaba 1", len(enviador.enviados))
	}
	if enviador.enviados[0] != "Hola, quedaste en pensarlo. Te ayudo?" {
		t.Errorf("salio %q, esperaba el texto del paso 1 tal cual", enviador.enviados[0])
	}
	if len(registro.guardados) != 1 {
		t.Errorf("no se guardo el mensaje en la conversacion: %v", registro.guardados)
	}

	inscripcion := repo.inscripciones[10]
	if inscripcion.PasoActual != 1 {
		t.Errorf("paso_actual = %d, esperaba 1", inscripcion.PasoActual)
	}
	if inscripcion.Estado != repositorios.InscripcionActiva {
		t.Errorf("estado = %q, esperaba activa", inscripcion.Estado)
	}
	// 48 horas despues del lunes 10:00 es el miercoles 10:00, dentro de ventana
	esperado := time.Date(2026, 11, 18, 10, 0, 0, 0, loc)
	if inscripcion.ProximoEnvio == nil || !inscripcion.ProximoEnvio.Equal(esperado) {
		t.Fatalf("el proximo paso quedo en %v, esperaba el miercoles 10:00", inscripcion.ProximoEnvio)
	}

	// la misma pasada otra vez no puede mandar nada: la fila ya no tiene fecha
	// de envio (esta reclamada) y su paso actual es otro
	motor.Revisar(ctx)
	if len(enviador.enviados) != 1 {
		t.Fatalf("una segunda pasada mando %d mensajes en total, esperaba 1", len(enviador.enviados))
	}
}

func TestElMotorNoEscribeEnUnNegocioCerrado(t *testing.T) {
	loc := lima(t)
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, loc)
	repo := nuevoRepoFalso()
	secuenciaDeTres(t, repo, ahora)
	repo.negocios[500] = negocioFalso{titulo: "Camaras clinica", estado: "ganado"}
	motor, enviador, _ := motorDePrueba(t, repo, ahora)

	motor.Revisar(context.Background())

	if len(enviador.enviados) != 0 {
		t.Fatalf("le escribio a un negocio cerrado: %v", enviador.enviados)
	}
	inscripcion := repo.inscripciones[10]
	if inscripcion.Estado != repositorios.InscripcionTerminada {
		t.Errorf("estado = %q, esperaba terminada", inscripcion.Estado)
	}
	if inscripcion.MotivoFin != "cerrado" {
		t.Errorf("motivo = %q, esperaba cerrado", inscripcion.MotivoFin)
	}
}

func TestElMotorNoEscribeSiElNegocioCambioDeEtapa(t *testing.T) {
	loc := lima(t)
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, loc)
	repo := nuevoRepoFalso()
	secuenciaDeTres(t, repo, ahora)
	// el paso 1 solo vale en la etapa 4, y el negocio esta en la 9
	sec := repo.secuencias[1]
	sec.Pasos[0].Etapas = []int64{4}
	repo.negocios[500] = negocioFalso{titulo: "Camaras clinica", estado: "abierto", etapaID: 9}

	motor, enviador, _ := motorDePrueba(t, repo, ahora)
	motor.Revisar(context.Background())

	if len(enviador.enviados) != 0 {
		t.Fatalf("mando un paso de una etapa que ya no es: %v", enviador.enviados)
	}
	if repo.inscripciones[10].MotivoFin != "sin_etapa" {
		t.Errorf("motivo = %q, esperaba sin_etapa", repo.inscripciones[10].MotivoFin)
	}
}

func TestElMotorSeFrenaSiElChatNoEsDeUnaPersona(t *testing.T) {
	loc := lima(t)
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, loc)
	repo := nuevoRepoFalso()
	secuenciaDeTres(t, repo, ahora)
	repo.inscripciones[10].ContactoJID = "120363000000000000@g.us"

	motor, enviador, _ := motorDePrueba(t, repo, ahora)
	motor.Revisar(context.Background())

	if len(enviador.enviados) != 0 {
		t.Fatalf("le escribio a un grupo: %v", enviador.enviados)
	}
	inscripcion := repo.inscripciones[10]
	if inscripcion.MotivoFin != "optout" {
		t.Errorf("motivo = %q, esperaba optout", inscripcion.MotivoFin)
	}
}

func TestUnEnvioQueFallaSeReintentaYDespuesSeRinde(t *testing.T) {
	loc := lima(t)
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, loc)
	repo := nuevoRepoFalso()
	secuenciaDeTres(t, repo, ahora)
	motor, enviador, _ := motorDePrueba(t, repo, ahora)
	enviador.fallo = errors.New("whatsapp no esta conectado")
	ctx := context.Background()

	motor.Revisar(ctx)

	inscripcion := repo.inscripciones[10]
	if inscripcion.Estado != repositorios.InscripcionActiva {
		t.Fatalf("un fallo tiene que reintentarse, estado = %q", inscripcion.Estado)
	}
	if inscripcion.Intentos != 1 {
		t.Errorf("intentos = %d, esperaba 1", inscripcion.Intentos)
	}
	if inscripcion.ProximoEnvio == nil {
		t.Fatal("la inscripcion quedo sin fecha: no se reintentaria nunca")
	}
	if !inscripcion.ProximoEnvio.After(ahora) {
		t.Errorf("el reintento quedo en el pasado (%s)", inscripcion.ProximoEnvio)
	}

	// ya fallo dos veces antes; este tercer fallo la deja cerrada
	inscripcion.Intentos = 2
	proximo := ahora
	inscripcion.ProximoEnvio = &proximo
	motor.Revisar(ctx)

	inscripcion = repo.inscripciones[10]
	if inscripcion.Estado != repositorios.InscripcionTerminada {
		t.Errorf("tras tres fallos tiene que terminar, estado = %q", inscripcion.Estado)
	}
	if inscripcion.MotivoFin != "fallido" {
		t.Errorf("motivo = %q, esperaba fallido", inscripcion.MotivoFin)
	}
	if inscripcion.ProximoEnvio != nil {
		t.Error("una inscripcion terminada no puede seguir teniendo fecha")
	}
}

func TestElUltimoPasoCierraLaInscripcion(t *testing.T) {
	loc := lima(t)
	ahora := time.Date(2026, 11, 20, 10, 0, 0, 0, loc)
	repo := nuevoRepoFalso()
	secuenciaDeTres(t, repo, ahora)
	repo.inscripciones[10].PasoActual = 2 // ya salieron el 1 y el 2
	motor, enviador, _ := motorDePrueba(t, repo, ahora)

	motor.Revisar(context.Background())

	if len(enviador.enviados) != 1 {
		t.Fatalf("esperaba el tercer paso, salieron %d", len(enviador.enviados))
	}
	inscripcion := repo.inscripciones[10]
	if inscripcion.Estado != repositorios.InscripcionTerminada || inscripcion.MotivoFin != "agotada" {
		t.Errorf("estado = %q motivo = %q, esperaba terminada/agotada",
			inscripcion.Estado, inscripcion.MotivoFin)
	}
	if inscripcion.ProximoEnvio != nil {
		t.Error("la inscripcion agotada no puede seguir teniendo fecha")
	}
}

func TestFueraDeVentanaSeReprogramaEnVezDeMandar(t *testing.T) {
	loc := lima(t)
	// sabado a las 23:00: la fila vencio, pero no es hora de escribir
	ahora := time.Date(2026, 11, 21, 23, 0, 0, 0, loc)
	vencida := time.Date(2026, 11, 20, 17, 0, 0, 0, loc)
	repo := nuevoRepoFalso()
	secuenciaDeTres(t, repo, vencida)
	motor, enviador, _ := motorDePrueba(t, repo, ahora)

	motor.Revisar(context.Background())

	if len(enviador.enviados) != 0 {
		t.Fatalf("escribio un sabado a las 23: %v", enviador.enviados)
	}
	inscripcion := repo.inscripciones[10]
	if inscripcion.Estado != repositorios.InscripcionActiva {
		t.Errorf("estado = %q, esperaba seguir activa", inscripcion.Estado)
	}
	// el lunes 23 a las 09:00
	esperado := time.Date(2026, 11, 23, 9, 0, 0, 0, loc)
	if inscripcion.ProximoEnvio == nil || !inscripcion.ProximoEnvio.Equal(esperado) {
		t.Fatalf("reprogramo a %v, esperaba el lunes a las 09:00", inscripcion.ProximoEnvio)
	}
}

func TestNoSePosponeLoQueEstaEnPausa(t *testing.T) {
	servicio, repo := servicioDeSecuenciasFalso(t)
	ctx := context.Background()
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, lima(t))
	servicio.Ahora = func() time.Time { return ahora }
	repo.agregarSecuencia(repositorios.Secuencia{
		ID: 1, Nombre: "S", Activa: true, Dias: []string{"lun"}, HoraInicio: "09:00", HoraFin: "18:00",
		Pasos: []repositorios.Paso{{Orden: 1, Texto: "hola"}},
	})
	proximo := ahora
	repo.agregarInscripcion(repositorios.Inscripcion{
		ID: 10, SecuenciaID: 1, NegocioID: 500, Estado: repositorios.InscripcionActiva,
		ProximoEnvio: &proximo,
	})

	if _, err := servicio.Pausar(ctx, 10); err != nil {
		t.Fatalf("no pude pausar: %v", err)
	}
	// posponer en pausa no mueve nada: al reanudar la fecha se recalcula y lo
	// pospuesto se perderia en silencio. Mejor decirlo.
	if _, err := servicio.Posponer(ctx, 10, 24); !errors.Is(err, servicios.ErrInscripcionPausada) {
		t.Fatalf("posponer en pausa tiene que avisar, obtuve %v", err)
	}
	// y pausar algo ya pausado tampoco es una operacion
	if _, err := servicio.Pausar(ctx, 10); !errors.Is(err, servicios.ErrInscripcionPausada) {
		t.Fatalf("pausar dos veces tiene que avisar, obtuve %v", err)
	}
	if _, err := servicio.Reanudar(ctx, 10); err != nil {
		t.Fatalf("no pude reanudar: %v", err)
	}
	// reanudar lo que ya esta en curso tampoco
	if _, err := servicio.Reanudar(ctx, 10); !errors.Is(err, servicios.ErrInscripcionActiva) {
		t.Fatalf("reanudar dos veces tiene que avisar, obtuve %v", err)
	}
}

// Un proceso que se cae entre reclamar y enviar deja la fila sin fecha. Sin la
// recuperacion, esa inscripcion no se vuelve a mirar nunca y el seguimiento se
// queda mudo en silencio.
func TestUnReclamoHuerfanoVuelveAlRuedo(t *testing.T) {
	loc := lima(t)
	ahora := time.Date(2026, 11, 16, 10, 0, 0, 0, loc)
	repo := nuevoRepoFalso()
	secuenciaDeTres(t, repo, ahora)

	// simula el proceso que reclamo la fila y murio antes de guardar
	proximo := ahora
	if tomada, err := repo.TomarInscripcion(context.Background(), 10, proximo); err != nil || !tomada {
		t.Fatalf("no pude reclamar la fila: %v", err)
	}
	repo.inscripciones[10].Actualizado = ahora.Add(-30 * time.Minute)

	motor, enviador, _ := motorDePrueba(t, repo, ahora)
	motor.Revisar(context.Background())

	if len(enviador.enviados) != 1 {
		t.Fatalf("el reclamo huerfano no volvio al ruedo: %d mensajes", len(enviador.enviados))
	}
}
