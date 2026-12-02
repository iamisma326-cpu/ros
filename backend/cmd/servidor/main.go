package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/canal"
	"ros/backend/interno/configuracion"
	"ros/backend/interno/controladores"
	"ros/backend/interno/herramientas"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
	"ros/backend/interno/transportes"

	"go.mau.fi/whatsmeow/types/events"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	conf, err := configuracion.Cargar()
	if err != nil {
		slog.Error("configuracion invalida", "error", err)
		os.Exit(1)
	}

	ctx, parar := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer parar()

	pool, err := repositorios.AbrirPool(ctx, conf.URLBaseDatos)
	if err != nil {
		slog.Error("no pude abrir la base", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := repositorios.Aplicar(ctx, pool); err != nil {
		slog.Error("no pude aplicar las migraciones", "error", err)
		os.Exit(1)
	}

	// el embudo de ventas: se siembra una vez y no vuelve a tocarse. si falla, el
	// resto de ros sigue funcionando; por eso solo se avisa.
	repoVentas := repositorios.NuevoRepoVentas(pool)
	servVentas := servicios.NuevoServicioVentas(repoVentas, conf.AgenteDueno)
	if creado, err := servVentas.Sembrar(ctx); err != nil {
		slog.Warn("no pude sembrar el embudo de ventas", "error", err)
	} else if creado {
		slog.Info("embudo de ventas creado", "etapas", 5)
	}

	salud := &controladores.ControladorSalud{
		VerificarBase: func() error { return pool.Ping(ctx) },
	}

	historial := servicios.NuevoGuardaHistorial(pool)

	bufferQR := canal.NuevoBufferQR()

	transportesArrancados := map[string]canal.Transporte{}

	meow := transportes.NuevaWhatsmeow(conf.URLBaseDatos, conf.NombreSesionWA,
		conf.NombreDispositivo, func(codigo string, vigencia time.Duration) error {
			return bufferQR.Guardar(codigo, vigencia)
		})
	if err := meow.Arrancar(ctx); err != nil {
		slog.Error("whatsapp no arranco", "error", err)
		os.Exit(1)
	}
	if err := repositorios.AsegurarIndicesWhatsmeow(ctx, pool); err != nil {
		slog.Warn("no pude crear los indices de whatsmeow", "error", err)
	}
	defer meow.Detener(context.Background())

	meow.AlHistorial(func(h *events.HistorySync) {
		historial.Procesar(ctx, transportes.ATrozos(h))
	})
	transportesArrancados["whatsmeow"] = meow

	conmutador := transportes.NuevoConmutador(conf.TransporteWA, transportesArrancados)

	vinculable := func(r *http.Request) error {
		if conmutador.Activo() != "whatsmeow" {
			return fmt.Errorf("el transporte meta no vincula por qr: configura el webhook en meta")
		}
		return meow.PedirQR(r.Context())
	}

	repoCanales := repositorios.NuevoRepoCanales(pool)
	telegram := transportes.NuevoTelegram(transportes.ConfigTelegram{})
	defer telegram.Detener(context.Background())
	canalesCtl := &controladores.ControladorCanales{
		WA:           conmutador,
		Buffer:       bufferQR,
		Vincula:      vinculable,
		Repo:         repoCanales,
		RepoTelegram: repoCanales,
		Telegram:     telegram,
		Transportes:  conmutador,
		Boveda:       bovedaDe(conf),
		MetaEntorno: transportes.ConfigMeta{
			TokenAcceso:  conf.MetaTokenAcceso,
			SecretoApp:   conf.MetaSecretoApp,
			IDNumero:     conf.MetaIDNumero,
			TokenWebhook: conf.MetaTokenWebhook,
			VersionGraph: conf.MetaVersionGraph,
		},
		GuardarTransporte: func(ctx context.Context, nombre string) error {
			_, err := repositorios.NuevoRepoPreferencias(pool).Actualizar(ctx, map[string]any{
				"whatsappTransport": nombre,
			})
			return err
		},
	}

	// La api oficial puede venir de la base (conectada desde la interfaz) o de
	// las variables de entorno de siempre. Solo se enciende si es el transporte
	// elegido; si no, queda lista para cuando el dueno la elija.
	deseado := conf.TransporteWA
	if guardadas, err := repositorios.NuevoRepoPreferencias(pool).Obtener(ctx); err == nil {
		if elegido, ok := guardadas["whatsappTransport"].(string); ok && elegido != "" {
			deseado = elegido
		}
	}
	if deseado == "meta" {
		canalesCtl.SincronizarMeta(ctx)
	}
	canalesCtl.SincronizarTelegram(ctx)
	if err := conmutador.Elegir(deseado); err != nil {
		slog.Warn("el transporte elegido no esta disponible", "transporte", deseado, "error", err)
	} else {
		modo := "linked"
		if deseado == "meta" {
			modo = "webhook"
		}
		if err := repoCanales.CambiarModo(ctx, "whatsapp", modo); err != nil {
			slog.Warn("no pude recordar el modo del canal", "error", err)
		}
	}

	webhookMeta := &controladores.ControladorWebhookMeta{
		Credenciales: canalesCtl.CredencialesWebhook,
		Procesar: func(cuerpo []byte) error {
			eventos, descartados, err := transportes.MensajesDelWebhook(cuerpo)
			if err != nil {
				return err
			}
			if descartados > 0 {
				slog.Info("webhook con mensajes no guardables", "descartados", descartados)
			}
			for _, ev := range eventos {
				if !conmutador.Empujar("meta", ev) {
					slog.Warn("el transporte meta no esta listo para recibir el webhook", "jid", ev.ChatJID)
				}
			}
			return nil
		},
	}

	var wa canal.Transporte = conmutador

	difusor := servicios.NuevoDifusor()
	repoMensajes := repositorios.NuevoRepoMensajes(pool)

	servNombres := servicios.NuevoServicioNombres(repositorios.NuevoRepoNombres(pool), wa)

	servMedia := servicios.NuevoServicioMedia(repositorios.NuevoRepoMedia(pool), wa)

	// fase 2: la ficha del contacto y la regla que abre negocios sola.
	repoContactos := repositorios.NuevoRepoContactos(pool)
	servContactos := servicios.NuevoServicioContactos(repoContactos, repoVentas, repoMensajes, conf.AgenteDueno)
	servAlta := servicios.NuevoServicioAlta(servVentas, repoContactos, repoVentas)
	servReportes := servicios.NuevoServicioReportes(repoVentas, servVentas, conf.AgenteDueno, conf.AgenteZona)

	// fase 4: las tareas del crm. El repositorio es el mismo que usa el agente
	// para su libreta: una tarea es una tarea, con negocio o sin el.
	repoAgente := repositorios.NuevoRepoAgente(pool)
	servTareas := servicios.NuevoServicioTareas(repoAgente, servVentas, conf.AgenteDueno, conf.AgenteZona)

	// fase 5: el seguimiento. El plan vive en `secuencias`, el estado de cada
	// negocio en `secuencia_inscripciones` y el envio lo hace el motor, no el
	// agente: el texto de cada paso lo escribio el dueno.
	// Los casos: lo que la IA deja a una persona. El motor de turnos los
	// abre al traspasar y al pausar por una regla.

	// los webhooks de salida: avisar a otros sistemas cuando pasa algo. Se
	// crean antes que la bandeja y los casos porque los tres publican en ellos.
	servWebhooks := servicios.NuevoServicioWebhooks(
		repositorios.NuevoRepoWebhooks(pool), conf.AgenteDueno)
	go entregarWebhooks(ctx, servWebhooks)

	servCasos := servicios.NuevoServicioCasos(repositorios.NuevoRepoCasos(pool), conf.AgenteDueno)
	servCasos.WA = wa
	servCasos.Mensajes = repoMensajes
	servCasos.Webhooks = servWebhooks
	servCasos.Difusor = difusor
	servCasos.Pausador = repositorios.NuevoRepoBandeja(pool)

	servSecuencias := servicios.NuevoServicioSecuencias(repoVentas, servVentas, servContactos,
		conf.AgenteDueno, conf.AgenteZona)

	// fase 6: las campanias. El agente puede verlas y pedir la previa, pero no
	// las manda: el texto lo escribio el dueno y el envio lo hace el motor.
	servCampanias := servicios.NuevoServicioCampanias(repoVentas, conf.AgenteDueno, conf.AgenteZona)

	modeloSvc := nuevoServicioModelos(conf, pool)

	servTurnos, armar, clienteDelAgente := armarAgente(conf, pool, wa, telegram, difusor, modeloSvc, servVentas, servContactos,
		servReportes, servTareas, servSecuencias, servCampanias)

	// Los agentes: varios agentes de IA, cada uno con su prompt, su modelo y
	// su presupuesto. El motor de turnos los busca por conversación.
	servAgentes := servicios.NuevoServicioAgentes(repositorios.NuevoRepoAgentes(pool), conf.AgenteDueno)
	servAgentes.Armar = armar
	servAgentes.Hitos = repoAgente

	// El conocimiento: las fuentes que el agente puede citar.
	servConocimiento := servicios.NuevoServicioConocimiento(
		repositorios.NuevoRepoConocimiento(pool), conf.AgenteDueno)
	servConocimiento.HTTP = servicios.ClienteDeConocimiento()
	servAgentes.Conocimiento = servConocimiento
	// el horario de atención manda sobre disparadores y enrutadores
	repoHorarios := repositorios.NuevoRepoHorarios(pool)
	servAgentes.Horarios = repoHorarios

	servBandeja := servicios.NuevoServicioBandeja(repositorios.NuevoRepoBandeja(pool))

	// las automatizaciones del dueño: etiquetar, pausar, abrir caso, contestar
	servAutomatizaciones := servicios.NuevoServicioAutomatizaciones(
		repositorios.NuevoRepoAutomatizaciones(pool), conf.AgenteDueno)
	servAutomatizaciones.Etiquetas = servBandeja
	servAutomatizaciones.Casos = servCasos
	servAutomatizaciones.Pausador = servBandeja
	servAutomatizaciones.Respuesta = &servicios.RespuestaDirecta{WA: wa, Mensajes: repoMensajes}
	servAgentes.Automatizaciones = servAutomatizaciones

	// El conocimiento tiene que llegar al agente que atiende turnos de verdad,
	// no solo al del panel de prueba: se envuelve el constructor una vez.
	if base := servAgentes.Armar; base != nil {
		armarCon := func() *servicios.Agente {
			a := base()
			if a != nil {
				a.Conocimiento = servConocimiento
			}
			return a
		}
		servAgentes.Armar = armarCon
		if servTurnos != nil {
			servTurnos.Armar = armarCon
		}
	}
	if servTurnos != nil {
		servTurnos.Agentes = servAgentes
		servTurnos.Webhooks = servWebhooks
		// El traspaso a una persona necesita guardar su aviso y dejar la
		// conversación callada. Sin estas dos piezas queda a medias.
		servTurnos.Mensajes = repoMensajes
		servTurnos.Pausador = repositorios.NuevoRepoBandeja(pool)
		servTurnos.Casos = servCasos
	}
	if servTurnos != nil {
		go servTurnos.Correr(ctx)

		prog := &servicios.ServicioProgramaciones{
			Repo:      repoAgente,
			Turnos:    servTurnos,
			Intervalo: 30 * time.Second,
			WA:        wa,
			ChatAviso: conf.AgenteAvisoChat,
			Mensajes:  repoMensajes,
			Contactos: servContactos,
			Difusor:   difusor,
		}
		go prog.Correr(ctx)

		// el recordatorio de tareas vencidas va por su lado: no es un cron, es
		// una comprobacion. Comparte el encolado y el indice de idempotencia de
		// las programaciones, no sus filas.
		recordador := &servicios.RecordadorDeTareas{
			Tareas: servTareas,
			Repo:   repoAgente,
			Chat:   conf.AgenteAvisoChat,
		}
		go recordador.Correr(ctx)
	} else {
		slog.Info("programaciones apagadas: sin agente no hay nada que despertar")
	}

	// las plantillas de Meta: lo único que se puede mandar pasadas 24 horas
	servPlantillas := servicios.NuevoServicioPlantillas(
		repositorios.NuevoRepoPlantillas(pool), conf.AgenteDueno)
	servPlantillas.WA = wa
	servPlantillas.Mensajes = repoMensajes
	// El agente propone los huecos de una plantilla leyendo la conversación;
	// el dueño los revisa y manda.
	servPlantillas.LLM = clienteDelAgente
	servPlantillas.Historial = repoMensajes
	// las campañas con plantilla se validan contra el catálogo
	servCampanias.Plantillas = servPlantillas

	mensajes := &controladores.ControladorMensajes{
		WA: wa, Mensajes: repoMensajes, Media: servMedia.Repo,
		Contactos: servContactos, Difusor: difusor,
	}
	ingesta := &servicios.Ingesta{WA: wa, Mensajes: repoMensajes, Difusor: difusor,
		Nombres: servNombres, Media: servMedia, Turnos: servTurnos, Webhooks: servWebhooks,
		Contactos: repoContactos, Lid: repositorios.NuevoRepoLid(pool), Alta: servAlta,
		Secuencias: servSecuencias, ResponderGrupos: conf.AgenteGrupos}
	go ingesta.Correr(ctx)

	// telegram tiene su propia ingesta: sus eventos no pasan por el conmutador
	// de whatsapp, para que un canal no pueda apagar al otro. comparte los
	// mismos repositorios y los mismos servicios de negocio.
	ingestaTelegram := &servicios.Ingesta{
		WA: telegram, Mensajes: repoMensajes, Difusor: difusor,
		Nombres: servicios.NuevoServicioNombres(repositorios.NuevoRepoNombres(pool), telegram),
		Media:   servicios.NuevoServicioMedia(repositorios.NuevoRepoMedia(pool), telegram),
		Turnos:  servTurnos, Contactos: repoContactos,
		Lid: repositorios.NuevoRepoLid(pool), Alta: servAlta, Secuencias: servSecuencias,
		Webhooks: servWebhooks,
	}
	go ingestaTelegram.Correr(ctx)

	// el motor de seguimiento no necesita agente: el texto de cada paso lo
	// escribio el dueno y el envio es deterministico. Arranca tambien con el
	// modelo apagado, que es justo cuando mas falta hace que algo siga los
	// negocios.
	motorSeguimiento := &servicios.MotorSecuencias{
		Secuencias: servSecuencias,
		WA:         wa,
		Mensajes:   repoMensajes,
	}
	go motorSeguimiento.Correr(ctx)

	// y el de campanias, por su lado: si las dos cosas compartieran bucle, un
	// seguimiento lento retrasaria la campania y el ritmo dejaria de ser el que
	// el dueno eligio.
	motorCampanias := &servicios.MotorCampanias{
		Campanias: servCampanias,
		WA:        wa,
		Mensajes:  repoMensajes,
		Webhooks:  servWebhooks,
	}
	go motorCampanias.Correr(ctx)

	go func() {
		puestos, err := servNombres.Rellenar(ctx)
		if err != nil {
			slog.Warn("no pude rellenar nombres al arrancar", "error", err)
			return
		}
		if puestos > 0 {
			slog.Info("nombres rellenados al arrancar", "cantidad", puestos)
		}
	}()

	historialCtl := &controladores.ControladorHistorial{}
	if meow, ok := wa.(*transportes.WhatsAppWhatsmeow); ok {
		historialCtl.Pedir = func(chatJID, msgID string, desdeMi bool, momento time.Time, cuantos int) error {
			return meow.PedirHistorial(ctx, chatJID, msgID, desdeMi, momento, cuantos)
		}
		historialCtl.Exportar = servicios.NuevoExportador(repoMensajes,
			func(c2 context.Context, chatJID, msgID string, desdeMi bool, momento time.Time, cuantos int) error {
				return meow.PedirHistorial(c2, chatJID, msgID, desdeMi, momento, cuantos)
			})
	}

	mediaCtl := &controladores.ControladorMedia{Media: servMedia}
	agenteCtl := &controladores.ControladorAgente{
		Repo:       repositorios.NuevoRepoAgente(pool),
		Activo:     servTurnos != nil,
		TopeDiario: conf.AgenteTopeDiario,
		Zona:       conf.AgenteZona,
		OwnerID:    conf.AgenteDueno,
	}

	servBandeja.Contactos = servContactos
	servBandeja.OwnerID = conf.AgenteDueno
	// la bandeja reenvía y sugiere: necesita mandar y leer el original
	servBandeja.Mensajes = repoMensajes
	servBandeja.WA = wa
	bandeja := &controladores.ControladorBandeja{
		Bandeja: servBandeja, Ventas: servVentas, Agentes: servAgentes,
	}

	transcripcion := servicios.NuevaTranscripcion(
		conf.GroqClave, conf.TranscripcionModelo, conf.TranscripcionIdioma)
	if transcripcion.Disponible() {
		slog.Info("transcripcion de voz activa", "modelo", conf.TranscripcionModelo)
	} else {
		slog.Info("transcripcion de voz apagada: falta GROQ_API_KEY")
	}

	appsCtl := nuevoControladorApps(conf, repositorios.NuevoRepoAgente(pool))

	r := controladores.NuevoEnrutador(controladores.Dependencias{
		Salud:       salud,
		Mensajes:    mensajes,
		Bandeja:     bandeja,
		Eventos:     &controladores.ControladorEventos{Difusor: difusor},
		Media:       mediaCtl,
		Agente:      agenteCtl,
		Apps:        appsCtl,
		Interfaz: &controladores.ControladorInterfaz{
			Repo:                repositorios.NuevoRepoAgente(pool),
			Turnos:              servTurnos,
			Difusor:             difusor,
			OwnerID:             conf.AgenteDueno,
			Token:               conf.TokenCRM,
			Proveedor:           proveedorVisible(conf.LLMBaseURL),
			Modelo:              conf.LLMModelo,
			LLMListo:            servTurnos != nil,
			ModelosSvc:          modeloSvc,
			Prefs:               repositorios.NuevoRepoPreferencias(pool),
			Adjuntos:            repositorios.NuevoRepoAdjuntos(pool),
			Confianza:           repositorios.NuevoRepoConfianza(pool),
			ModoDev:             os.Getenv("ROS_MODO_DEV") == "true",
			IntegracionesListas: appsCtl != nil,
			CRMSuite:            conf.CRMSuite,
			Transcripcion:       transcripcion,
		},
		Voz: &controladores.ControladorVoz{
			Prefs:         repositorios.NuevoRepoPreferencias(pool),
			Transcripcion: transcripcion,
		},
		Menores: &controladores.ControladorMenores{
			Prefs:     repositorios.NuevoRepoPreferencias(pool),
			OwnerID:   conf.AgenteDueno,
			LLMListo:  servTurnos != nil,
			Proveedor: proveedorVisible(conf.LLMBaseURL),
			Modelo:    conf.LLMModelo,
		},
		Comentarios: &controladores.ControladorComentarios{
			Prefs: repositorios.NuevoRepoPreferencias(pool),
		},
		Adjuntos: &controladores.ControladorAdjuntos{
			Repo:    repositorios.NuevoRepoAdjuntos(pool),
			OwnerID: conf.AgenteDueno,
		},
		WebhookMeta: webhookMeta,
		Ventas: &controladores.ControladorVentas{
			Ventas:     servVentas,
			Reportes:   servReportes,
			Tareas:     servTareas,
			Secuencias: servSecuencias,
		},
		Secuencias: &controladores.ControladorSecuencias{
			Secuencias: servSecuencias,
		},
		Campanias: &controladores.ControladorCampanias{
			Campanias: servCampanias,
		},
		Tareas: &controladores.ControladorTareas{
			Tareas:  servTareas,
			OwnerID: conf.AgenteDueno,
			Zona:    conf.AgenteZona,
		},
		Contactos: &controladores.ControladorContactos{
			Contactos: servContactos,
		},
		CRM: &controladores.ControladorCRM{
			CRM:           servicios.NuevoServicioCRM(repositorios.NuevoRepoCRM(pool)),
			RepoContactos: repoContactos,
		},
		Casos:        &controladores.ControladorCasos{Casos: servCasos},
		Conocimiento: &controladores.ControladorConocimiento{Conocimiento: servConocimiento},
		Plantillas:   &controladores.ControladorPlantillas{Plantillas: servPlantillas},
		Horario:      &controladores.ControladorHorario{Repo: repoHorarios, OwnerID: conf.AgenteDueno},
		Webhooks:     &controladores.ControladorWebhooks{Webhooks: servWebhooks},
		Automatizaciones: &controladores.ControladorAutomatizaciones{
			Automatizaciones: servAutomatizaciones,
		},
		Analitica: &controladores.ControladorAnalitica{
			Repo: repositorios.NuevoRepoAnalitica(pool), OwnerID: conf.AgenteDueno,
			Zona: conf.AgenteZona,
		},
		Enrutadores: &controladores.ControladorEnrutadores{
			Repo:  repositorios.NuevoRepoAgentes(pool),
			Owner: conf.AgenteDueno,
		},
		Agentes: &controladores.ControladorAgentes{
			Conocimiento: servConocimiento,
			Agentes:      servAgentes,
			Herramientas: func() []herramientas.CatalogoHerramienta {
				return herramientas.CatalogoDeHerramientas(conf.DirectorioHabilidades)
			},
			Probar: servAgentes.Probar,
		},
		Historial: historialCtl,
		Lateral: &controladores.ControladorLateral{
			Repo:    repositorios.NuevoRepoAgente(pool),
			OwnerID: conf.AgenteDueno,
			Ventas:  repoVentas,
		},
		Habilidades: &controladores.ControladorHabilidades{
			Directorio: conf.DirectorioHabilidades,
		},
		Canales: canalesCtl,
		Preferencias: &controladores.ControladorPreferencias{
			Repo: repositorios.NuevoRepoPreferencias(pool),
		},
		Token: conf.TokenCRM,
	}, strings.Split(conf.OrigenesPermitidos, ","))

	srv := &http.Server{
		Addr:              ":" + conf.Puerto,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("servidor escuchando", "puerto", conf.Puerto)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("el servidor murio", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("apagando")

	corte, cancelar := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelar()
	if err := srv.Shutdown(corte); err != nil {
		slog.Error("apagado forzado", "error", err)
	}
}

func armarAgente(conf *configuracion.Configuracion, pool *pgxpool.Pool,
	wa canal.Transporte, telegram *transportes.Telegram, difusor *servicios.Difusor,
	modeloSvc *servicios.ServicioModelos,
	servVentas *servicios.ServicioVentas,
	servContactos *servicios.ServicioContactos,
	servReportes *servicios.ServicioReportes,
	servTareas servicios.AlmacenTareas,
	servSecuencias *servicios.ServicioSecuencias,
	servCampanias *servicios.ServicioCampanias) (*servicios.ServicioTurnos, func() *servicios.Agente, servicios.ClienteLLM) {

	if !conf.AgenteActivo {
		slog.Info("agente apagado (AGENTE_ACTIVO != true)")
		return nil, nil, nil
	}

	var fijo servicios.ClienteLLM
	if conf.LLMClave != "" {
		clienteEntorno, err := servicios.NuevoClienteLLM(servicios.ConfigLLM{
			Clave:            conf.LLMClave,
			BaseURL:          conf.LLMBaseURL,
			Modelo:           conf.LLMModelo,
			MaxTokens:        conf.LLMMaxTokens,
			PrecioEntradaUSD: conf.LLMPrecioEntrada,
			PrecioSalidaUSD:  conf.LLMPrecioSalida,
		})
		if err != nil {
			slog.Error("la clave del modelo del entorno no sirve", "error", err)
		} else {
			fijo = clienteEntorno
		}
	}
	if fijo == nil && modeloSvc == nil {
		slog.Error("AGENTE_ACTIVO=true pero no hay clave del modelo ni bóveda; el agente queda apagado")
		return nil, nil, nil
	}

	var cliente servicios.ClienteLLM = fijo
	if modeloSvc != nil {
		cliente = &servicios.ClienteConSeleccion{Ruta: modeloSvc, Fijo: fijo}
	}

	repo := repositorios.NuevoRepoAgente(pool)

	registrar := herramientas.RegistrarParaTurno(conf.DirectorioHabilidades)

	var appsDelTurno servicios.AlmacenAppsAgente
	if adaptador := nuevoAdaptadorApps(conf, repo); adaptador != nil {
		appsDelTurno = adaptador
	}

	armar := func() *servicios.Agente {
		return &servicios.Agente{
			LLM:                   cliente,
			Repo:                  repo,
			Memoria:               repo,
			Programaciones:        repo,
			Tareas:                servTareas,
			Observaciones:         repo,
			Registrar:             registrar,
			Busqueda:              repo,
			Conversaciones:        repo,
			Ventas:                servVentas,
			Contactos:             servContactos,
			Reportes:              servReportes,
			Secuencias:            servSecuencias,
			Campanias:             servCampanias,
			Mensajes:              repositorios.NuevoRepoMensajes(pool),
			Difusor:               difusor,
			Adjuntos:              repositorios.NuevoRepoAdjuntos(pool),
			NombreDueno:           "",
			Zona:                  conf.AgenteZona,
			GastoMaximoUSD:        0.50,
			LimiteVueltas:         8,
			DirectorioHabilidades: conf.DirectorioHabilidades,
			DirectorioFuente:      conf.DirectorioFuente,
			Apps:                  appsDelTurno,
			Telegram:              telegram,
		}
	}

	slog.Info("agente activo", "modelo", conf.LLMModelo,
		"tope_diario_usd", conf.AgenteTopeDiario)

	return &servicios.ServicioTurnos{
		Repo:                 repo,
		WA:                   wa,
		Difusor:              difusor,
		Armar:                armar,
		OwnerID:              conf.AgenteDueno,
		GastoMaximoDiarioUSD: conf.AgenteTopeDiario,
		Zona:                 conf.AgenteZona,
		Aviso:                repo,
		ChatAviso:            conf.AgenteAvisoChat,
		Intervalo:            2 * time.Second,
	}, armar, cliente
} // el cliente del modelo sale también, para la sugerencia de huecos de plantillas

type credencialesDelEntorno struct{}

func (credencialesDelEntorno) CredencialesDe(slug string) (servicios.Credenciales, bool) {
	prefijo := strings.ToUpper(strings.ReplaceAll(slug, "-", "_"))
	id := os.Getenv(prefijo + "_CLIENT_ID")
	secreto := os.Getenv(prefijo + "_CLIENT_SECRET")
	if id == "" {
		if esAppDeGoogle(slug) {
			id = os.Getenv("GOOGLE_CLIENT_ID")
			secreto = os.Getenv("GOOGLE_CLIENT_SECRET")
		}
	}
	if id == "" {
		return servicios.Credenciales{}, false
	}
	return servicios.Credenciales{ClienteID: id, ClienteSecreto: secreto}, true
}

func esAppDeGoogle(slug string) bool {
	switch slug {
	case "gmail", "googlesheets", "googledocs", "googletasks", "googlecalendar", "googledrive", "googleclassroom":
		return true
	}
	return false
}

func proveedorVisible(baseURL string) string {
	switch {
	case strings.Contains(baseURL, "openrouter"):
		return "openrouter"
	case strings.Contains(baseURL, "nvidia"):
		return "nvidia"
	case strings.Contains(baseURL, "openai"):
		return "openai"
	}
	return "personalizado"
}

func nuevoControladorApps(conf *configuracion.Configuracion, repo *repositorios.RepoAgente) *controladores.ControladorApps {
	servicio := nuevoServicioApps(conf, repo)
	if servicio == nil {
		return nil
	}
	return &controladores.ControladorApps{
		Apps:    servicio,
		OwnerID: conf.AgenteDueno,
		WebURL:  primerOrigen(conf.OrigenesPermitidos),
	}
}

func primerOrigen(origenes string) string {
	for _, o := range strings.Split(origenes, ",") {
		if limpio := strings.TrimSpace(o); limpio != "" {
			return limpio
		}
	}
	return ""
}

func bovedaDe(conf *configuracion.Configuracion) *servicios.Boveda {
	bov, err := servicios.NuevaBoveda(conf.BovedaClave)
	if err != nil {
		slog.Warn("bóveda sin cifrado: falta BOVEDA_CLAVE", "error", err)
		return nil
	}
	return bov
}

func nuevoServicioApps(conf *configuracion.Configuracion, repo *repositorios.RepoAgente) *servicios.ServicioApps {
	bov, err := servicios.NuevaBoveda(conf.BovedaClave)
	if err != nil {
		slog.Warn("apps desconectadas: sin BOVEDA_CLAVE no se pueden guardar tokens",
			"error", err)
		return nil
	}

	clienteMCP := &servicios.ClienteMCP{}
	slog.Info("apps conectadas listas", "catalogo", len(servicios.Catalogo),
		"callback", conf.AppsCallback)

	return &servicios.ServicioApps{
		Almacen:      repo,
		Boveda:       bov,
		Creds:        credencialesDelEntorno{},
		CallbackURL:  conf.AppsCallback,
		MCP:          clienteMCP,
		Herramientas: clienteMCP.Herramientas,
	}
}

func nuevoAdaptadorApps(conf *configuracion.Configuracion, repo *repositorios.RepoAgente) *servicios.AdaptadorApps {
	servicio := nuevoServicioApps(conf, repo)
	if servicio == nil {
		return nil
	}

	clienteMCP := servicio.MCP
	return &servicios.AdaptadorApps{
		Servicio: servicio,
		Almacen:  repo,
		MCP:      clienteMCP,
	}
}

func nuevoServicioModelos(conf *configuracion.Configuracion, pool *pgxpool.Pool) *servicios.ServicioModelos {
	boveda, err := servicios.NuevaBoveda(conf.BovedaClave)
	if err != nil {
		slog.Warn("modelos desde la interfaz desactivados: sin BOVEDA_CLAVE no se puede guardar una clave",
			"error", err)
		return nil
	}
	return &servicios.ServicioModelos{
		Repo:    repositorios.NuevoRepoAgente(pool),
		Boveda:  boveda,
		OwnerID: conf.AgenteDueno,
		Entorno: servicios.ConfigLLM{
			Clave:            conf.LLMClave,
			BaseURL:          conf.LLMBaseURL,
			Modelo:           conf.LLMModelo,
			MaxTokens:        conf.LLMMaxTokens,
			PrecioEntradaUSD: conf.LLMPrecioEntrada,
			PrecioSalidaUSD:  conf.LLMPrecioSalida,
		},
		MaxTokens:        conf.LLMMaxTokens,
		PrecioEntradaUSD: conf.LLMPrecioEntrada,
		PrecioSalidaUSD:  conf.LLMPrecioSalida,
	}
}

// entregarWebhooks reintenta las entregas pendientes cada minuto. Un ticker y
// no una goroutine por evento: si el receptor está caído, cien goroutines
// esperando son cien conexiones abiertas para nada.
func entregarWebhooks(ctx context.Context, webhooks *servicios.ServicioWebhooks) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			webhooks.EntregarPendientes(ctx)
		}
	}
}
