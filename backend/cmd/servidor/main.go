// arranque del backend. orden: configuracion, base de datos, rutas, servidor.
// ningun paso se salta en silencio: si algo falta, se para aqui.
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

	// el pool reintenta porque Neon puede estar dormido al arrancar
	pool, err := repositorios.AbrirPool(ctx, conf.URLBaseDatos)
	if err != nil {
		slog.Error("no pude abrir la base", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// las migraciones se aplican al arrancar. antes se aplicaban a mano, y eso
	// significa que un despliegue nuevo se encontraba la base vieja: el primer
	// insert con una columna nueva fallaba en caliente. es idempotente, asi que
	// arrancar diez veces no hace nada despues de la primera.
	if err := repositorios.Aplicar(ctx, pool); err != nil {
		slog.Error("no pude aplicar las migraciones", "error", err)
		os.Exit(1)
	}

	salud := &controladores.ControladorSalud{
		VerificarBase: func() error { return pool.Ping(ctx) },
	}

	// whatsapp. si no hay sesion vinculada arranca igual: el QR se pide despues
	// el historial se construye antes que el transporte: el gancho que lo
	// recibe se registra al arrancar whatsapp
	historial := servicios.NuevoGuardaHistorial(pool)

	bufferQR := canal.NuevoBufferQR()
	// solo se rellena cuando arranca el transporte meta: es la unica ruta
	// publica que no es /api/salud, y la protege la firma hmac, no el token
	var alcanceMeta *controladores.ControladorWebhookMeta

	// whatsmeow arranca siempre: es el que vincula por QR y no cuesta nada
	// tenerlo esperando. meta solo si estan sus cuatro variables, porque sin
	// ellas no hay con que hablarle a la cloud api.
	transportesArrancados := map[string]canal.Transporte{}

	meow := transportes.NuevaWhatsmeow(conf.URLBaseDatos, conf.NombreSesionWA,
		conf.NombreDispositivo, bufferQR.Guardar)
	if err := meow.Arrancar(ctx); err != nil {
		slog.Error("whatsapp no arranco", "error", err)
		os.Exit(1)
	}
	// sqlstore acaba de crear las tablas whatsmeow_*: recien ahora se
	// pueden crear sus indices (la migracion 0002 corre antes)
	if err := repositorios.AsegurarIndicesWhatsmeow(ctx, pool); err != nil {
		slog.Warn("no pude crear los indices de whatsmeow", "error", err)
	}
	defer meow.Detener(context.Background())

	meow.AlHistorial(func(h *events.HistorySync) {
		// la traduccion vive en transportes: servicios no ve whatsmeow
		historial.Procesar(ctx, transportes.ATrozos(h))
	})
	transportesArrancados["whatsmeow"] = meow

	if conf.MetaListo() {
		meta := transportes.NuevoWhatsAppMeta(transportes.ConfigMeta{
			TokenAcceso:  conf.MetaTokenAcceso,
			SecretoApp:   conf.MetaSecretoApp,
			IDNumero:     conf.MetaIDNumero,
			TokenWebhook: conf.MetaTokenWebhook,
			VersionGraph: conf.MetaVersionGraph,
		})
		if err := meta.Arrancar(ctx); err != nil {
			// no se cae el servidor por meta: whatsmeow sigue sirviendo
			slog.Warn("el transporte meta no arranco", "error", err)
		} else {
			defer meta.Detener(context.Background())
			transportesArrancados["meta"] = meta
			alcanceMeta = &controladores.ControladorWebhookMeta{
				TokenVerificacion: conf.MetaTokenWebhook,
				SecretoApp:        conf.MetaSecretoApp,
			}
		}
	}

	conmutador := transportes.NuevoConmutador(conf.TransporteWA, transportesArrancados)

	// lo que el dueño eligió en la pantalla de canales gana sobre la variable
	// de entorno: TRANSPORTE_WA pasa a ser solo el valor por defecto
	if guardadas, err := repositorios.NuevoRepoPreferencias(pool).Obtener(ctx); err == nil {
		if elegido, ok := guardadas["whatsappTransport"].(string); ok && elegido != "" {
			if err := conmutador.Elegir(elegido); err != nil {
				slog.Warn("el transporte guardado no esta disponible", "transporte", elegido, "error", err)
			}
		}
	}

	var wa canal.Transporte = conmutador

	// el QR solo tiene sentido con whatsmeow; meta se configura en su panel
	vinculable := func(r *http.Request) error {
		if conmutador.Activo() != "whatsmeow" {
			return fmt.Errorf("el transporte meta no vincula por qr: configura el webhook en meta")
		}
		return meow.PedirQR(r.Context())
	}

	vinculacion := &controladores.ControladorVinculacion{
		WA:      wa,
		Buffer:  bufferQR,
		Vincula: vinculable,
	}

	// persistencia: el difusor alimenta el SSE y la ingesta guarda en la base
	difusor := servicios.NuevoDifusor()
	repoMensajes := repositorios.NuevoRepoMensajes(pool)

	// los chats se llaman por su nombre, no por su jid. la fuente es
	// whatsmeow_contacts y, para grupos, una pregunta al servidor
	servNombres := servicios.NuevoServicioNombres(repositorios.NuevoRepoNombres(pool), wa)

	// adjuntos: la metadata se apunta al llegar, los bytes se bajan a demanda
	servMedia := servicios.NuevoServicioMedia(repositorios.NuevoRepoMedia(pool), wa)

	// modelos: los proveedores que el dueno conecta desde la pantalla. sin
	// BOVEDA_CLAVE no hay donde cifrar una clave y el servicio no se monta
	modeloSvc := nuevoServicioModelos(conf, pool)

	// el agente. es opcional: sin clave del modelo el CRM sigue siendo una
	// bandeja, y eso es mejor que no arrancar
	servTurnos := armarAgente(conf, pool, wa, difusor, modeloSvc)
	if servTurnos != nil {
		go servTurnos.Correr(ctx)

		// las programaciones despiertan turnos. van con el agente: sin
		// agente no hay nada que despertar
		prog := &servicios.ServicioProgramaciones{
			Repo:      repositorios.NuevoRepoAgente(pool),
			Turnos:    servTurnos,
			Intervalo: 30 * time.Second,
			WA:        wa,
			ChatAviso: conf.AgenteAvisoChat,
		}
		go prog.Correr(ctx)
	} else {
		// sin agente no hay turnos que despertar. se dice, porque si no
		// alguien crea una programacion y se queda esperando en silencio
		slog.Info("programaciones apagadas: sin agente no hay nada que despertar")
	}

	mensajes := &controladores.ControladorMensajes{
		WA: wa, Mensajes: repoMensajes, Difusor: difusor,
	}
	ingesta := &servicios.Ingesta{WA: wa, Mensajes: repoMensajes, Difusor: difusor,
		Nombres: servNombres, Media: servMedia, Turnos: servTurnos}
	go ingesta.Correr(ctx)

	// meta no tiene canal de eventos: el mensaje llega por webhook y hay que
	// empujarlo a la misma ingesta, para que se guarde y salga por sse igual
	// que uno de whatsmeow
	if alcanceMeta != nil {
		alcanceMeta.Procesar = func(cuerpo []byte) error {
			eventos, descartados, err := transportes.MensajesDelWebhook(cuerpo)
			if err != nil {
				return err
			}
			if descartados > 0 {
				slog.Info("webhook con mensajes no guardables", "descartados", descartados)
			}
			for _, ev := range eventos {
				// se empuja al canal del propio transporte: la ingesta ya
				// esta leyendo de ahi y no necesita un camino aparte
				if m, ok := wa.(*transportes.WhatsAppMeta); ok {
					m.Empujar(ev)
				}
			}
			return nil
		}
	}

	// los grupos que ya estaban en la base se rellenan al arrancar, sin
	// esperar a que llegue un mensaje nuevo. va en segundo plano para no
	// retrasar el primer deploy ni la vinculacion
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

	// pedir historial solo tiene sentido con whatsmeow: meta no lo permite
	historialCtl := &controladores.ControladorHistorial{}
	if meow, ok := wa.(*transportes.WhatsAppWhatsmeow); ok {
		historialCtl.Pedir = func(chatJID, msgID string, desdeMi bool, momento time.Time, cuantos int) error {
			return meow.PedirHistorial(ctx, chatJID, msgID, desdeMi, momento, cuantos)
		}
		// la exportacion masiva usa la misma llamada, chat por chat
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

	bandeja := &controladores.ControladorBandeja{
		Bandeja:  servicios.NuevoServicioBandeja(pool),
		Mensajes: repoMensajes,
		Nombres:  servNombres,
	}

	r := controladores.NuevoEnrutador(controladores.Dependencias{
		Salud:       salud,
		Vinculacion: vinculacion,
		Mensajes:    mensajes,
		Bandeja:     bandeja,
		Eventos:     &controladores.ControladorEventos{Difusor: difusor},
		Media:       mediaCtl,
		Agente:      agenteCtl,
		Apps:        nuevoControladorApps(conf, repositorios.NuevoRepoAgente(pool)),
		Interfaz: &controladores.ControladorInterfaz{
			Repo:      repositorios.NuevoRepoAgente(pool),
			Turnos:    servTurnos,
			Difusor:   difusor,
			OwnerID:   conf.AgenteDueno,
			Token:     conf.TokenCRM,
			Proveedor: proveedorVisible(conf.LLMBaseURL),
			Modelo:     conf.LLMModelo,
			LLMListo:   servTurnos != nil,
			ModelosSvc: modeloSvc,
			Prefs:      repositorios.NuevoRepoPreferencias(pool),
			Adjuntos:   repositorios.NuevoRepoAdjuntos(pool),
			Confianza:  repositorios.NuevoRepoConfianza(pool),
			ModoDev:   os.Getenv("ROS_MODO_DEV") == "true",
		},
		Voz: &controladores.ControladorVoz{
			Prefs: repositorios.NuevoRepoPreferencias(pool),
		},
		Menores: &controladores.ControladorMenores{
			Prefs:     repositorios.NuevoRepoPreferencias(pool),
			Boveda:    repositorios.NuevoRepoBoveda(pool),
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
		WebhookMeta: alcanceMeta,
		Historial:   historialCtl,
		Lateral: &controladores.ControladorLateral{
			Repo:    repositorios.NuevoRepoAgente(pool),
			OwnerID: conf.AgenteDueno,
		},
		Habilidades: &controladores.ControladorHabilidades{
			Directorio: conf.DirectorioHabilidades,
		},
		Boveda: &controladores.ControladorBoveda{
			Repo:    repositorios.NuevoRepoBoveda(pool),
			Boveda:  bovedaDe(conf),
			OwnerID: conf.AgenteDueno,
		},
		Canales: &controladores.ControladorCanales{
			WA:            wa,
			Buffer:        bufferQR,
			Vincula:       vinculable,
			Repo:          repositorios.NuevoRepoCanales(pool),
			Transportes:   conmutador,
			MetaFaltantes: conf.MetaFaltantes(),
			// la eleccion se guarda en preferencias y se relee al arrancar
			GuardarTransporte: func(ctx context.Context, nombre string) error {
				_, err := repositorios.NuevoRepoPreferencias(pool).Actualizar(ctx, map[string]any{
					"whatsappTransport": nombre,
				})
				return err
			},
		},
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

	// Railway mata a los 30 s si no se cierra
	corte, cancelar := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelar()
	if err := srv.Shutdown(corte); err != nil {
		slog.Error("apagado forzado", "error", err)
	}
}

// armarAgente prepara el agente si hay clave del modelo y AGENTE_ACTIVO=true.
//
// devuelve nil cuando el agente esta apagado. el llamador no debe tratarlo
// como error: un CRM sin agente funciona, y arrancar es lo primero.
func armarAgente(conf *configuracion.Configuracion, pool *pgxpool.Pool,
	wa canal.Transporte, difusor *servicios.Difusor,
	modeloSvc *servicios.ServicioModelos) *servicios.ServicioTurnos {

	if !conf.AgenteActivo {
		slog.Info("agente apagado (AGENTE_ACTIVO != true)")
		return nil
	}

	// el modelo del entorno es el que se usa si nadie ha elegido otro. puede no
	// haberlo: entonces manda lo que el dueno conecte desde la interfaz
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
		// se avisa fuerte: alguien puso AGENTE_ACTIVO=true y no hay ni clave en
		// el entorno ni donde guardar una desde la interfaz
		slog.Error("AGENTE_ACTIVO=true pero no hay clave del modelo ni bóveda; el agente queda apagado")
		return nil
	}

	// el cliente resuelve el modelo en cada llamada: cambiar de modelo desde la
	// interfaz no puede exigir reiniciar el servidor
	var cliente servicios.ClienteLLM = fijo
	if modeloSvc != nil {
		cliente = &servicios.ClienteConSeleccion{Ruta: modeloSvc, Fijo: fijo}
	}

	repo := repositorios.NuevoRepoAgente(pool)

	// el ejecutor se arma por turno, porque depende del chat y de donde
	// dejar la respuesta. las herramientas base viven vacias y se rellenan
	// en cada turno
	registrar := herramientas.RegistrarParaTurno(conf.DirectorioHabilidades)

	// el adaptador de apps se rellena mas abajo (necesita la boveda), pero
	// `armar` se define antes. la clausura lee la variable en cada turno, asi
	// que basta con que este puesta cuando llegue el primer mensaje
	// apps conectadas (fase 7). sin BOVEDA_CLAVE no hay apps: es mejor que
	// decir que si y guardar tokens en claro.
	//
	// ojo con la interfaz: un *AdaptadorApps nil guardado en una interface NO
	// es == nil, y las herramientas lo darian por bueno para reventar al
	// llamarlo. por eso se comprueba el puntero antes de asignar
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
			Tareas:                repo,
			Observaciones:         repo,
			Registrar:             registrar,
			Busqueda:              repo,
			NombreDueno:           "",
			Zona:                  conf.AgenteZona,
			GastoMaximoUSD:        0.50,
			LimiteVueltas:         8,
			DirectorioHabilidades: conf.DirectorioHabilidades,
			DirectorioFuente:      conf.DirectorioFuente,
			Apps:                  appsDelTurno,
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
	}
}

// credencialesDelEntorno lee los client_id/secret de las apps del entorno.
//
// nunca de la base: un client_secret en Neon es un secreto filtrado en el
// primer pg_dump. la convencion es <APP>_CLIENT_ID / <APP>_CLIENT_SECRET, con
// el slug en mayusculas y sin guiones.
type credencialesDelEntorno struct{}

func (credencialesDelEntorno) CredencialesDe(slug string) (servicios.Credenciales, bool) {
	prefijo := strings.ToUpper(strings.ReplaceAll(slug, "-", "_"))
	id := os.Getenv(prefijo + "_CLIENT_ID")
	secreto := os.Getenv(prefijo + "_CLIENT_SECRET")
	if id == "" {
		// las apps de google comparten un solo cliente oauth: sheets, docs y
		// tasks solo se diferencian en el scope. pedir tres pares de
		// credenciales es pedir que alguien pegue el secreto tres veces y se
		// equivoque en una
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

// esAppDeGoogle dice si la app usa el cliente oauth de google.
func esAppDeGoogle(slug string) bool {
	switch slug {
	case "googlesheets", "googledocs", "googletasks", "googlecalendar", "googledrive":
		return true
	}
	return false
}

// nuevoControladorApps arma el controlador de apps, o nil si falta la clave.
//
// sin BOVEDA_CLAVE no se puede cifrar un token, y guardarlo en claro no es una
// opcion. los endpoints responden "no configuradas" en vez de mentir.
// proveedorVisible saca de la url el nombre que espera ver el dueno:
// openrouter, nvidia, etc. la interfaz solo lo pinta.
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

// primerOrigen saca el primer origen permitido, que es a donde vuelve el
// navegador despues de autorizar una app.
func primerOrigen(origenes string) string {
	for _, o := range strings.Split(origenes, ",") {
		if limpio := strings.TrimSpace(o); limpio != "" {
			return limpio
		}
	}
	return ""
}

// bovedaDe arma la boveda de cifrado, o nil si no hay clave.
//
// nil es un estado válido: las rutas de la bóveda responden "falta
// BOVEDA_CLAVE" en vez de guardar secretos en claro.
func bovedaDe(conf *configuracion.Configuracion) *servicios.Boveda {
	bov, err := servicios.NuevaBoveda(conf.BovedaClave)
	if err != nil {
		slog.Warn("bóveda sin cifrado: falta BOVEDA_CLAVE", "error", err)
		return nil
	}
	return bov
}

// nuevoServicioApps arma el servicio de oauth, o nil si no hay clave.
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

// nuevoAdaptadorApps deja al agente usar las apps, o nil si no hay clave.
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

// nuevoServicioModelos arma el guardado de proveedores y claves, o nil.
//
// sin BOVEDA_CLAVE no hay donde cifrar una clave de api, y guardarla en claro
// no es una opcion: mejor no ofrecer la pantalla que ofrecerla a medias.
func nuevoServicioModelos(conf *configuracion.Configuracion, pool *pgxpool.Pool) *servicios.ServicioModelos {
	boveda, err := servicios.NuevaBoveda(conf.BovedaClave)
	if err != nil {
		slog.Warn("modelos desde la interfaz desactivados: sin BOVEDA_CLAVE no se puede guardar una clave",
			"error", err)
		return nil
	}
	return &servicios.ServicioModelos{
		Repo:     repositorios.NuevoRepoAgente(pool),
		Boveda:   boveda,
		OwnerID:  conf.AgenteDueno,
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
