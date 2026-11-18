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

	salud := &controladores.ControladorSalud{
		VerificarBase: func() error { return pool.Ping(ctx) },
	}

	historial := servicios.NuevoGuardaHistorial(pool)

	bufferQR := canal.NuevoBufferQR()
	var alcanceMeta *controladores.ControladorWebhookMeta

	transportesArrancados := map[string]canal.Transporte{}

	meow := transportes.NuevaWhatsmeow(conf.URLBaseDatos, conf.NombreSesionWA,
		conf.NombreDispositivo, bufferQR.Guardar)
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

	if conf.MetaListo() {
		meta := transportes.NuevoWhatsAppMeta(transportes.ConfigMeta{
			TokenAcceso:  conf.MetaTokenAcceso,
			SecretoApp:   conf.MetaSecretoApp,
			IDNumero:     conf.MetaIDNumero,
			TokenWebhook: conf.MetaTokenWebhook,
			VersionGraph: conf.MetaVersionGraph,
		})
		if err := meta.Arrancar(ctx); err != nil {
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

	if guardadas, err := repositorios.NuevoRepoPreferencias(pool).Obtener(ctx); err == nil {
		if elegido, ok := guardadas["whatsappTransport"].(string); ok && elegido != "" {
			if err := conmutador.Elegir(elegido); err != nil {
				slog.Warn("el transporte guardado no esta disponible", "transporte", elegido, "error", err)
			}
		}
	}

	var wa canal.Transporte = conmutador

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

	difusor := servicios.NuevoDifusor()
	repoMensajes := repositorios.NuevoRepoMensajes(pool)

	servNombres := servicios.NuevoServicioNombres(repositorios.NuevoRepoNombres(pool), wa)

	servMedia := servicios.NuevoServicioMedia(repositorios.NuevoRepoMedia(pool), wa)

	modeloSvc := nuevoServicioModelos(conf, pool)

	servTurnos := armarAgente(conf, pool, wa, difusor, modeloSvc)
	if servTurnos != nil {
		go servTurnos.Correr(ctx)

		prog := &servicios.ServicioProgramaciones{
			Repo:      repositorios.NuevoRepoAgente(pool),
			Turnos:    servTurnos,
			Intervalo: 30 * time.Second,
			WA:        wa,
			ChatAviso: conf.AgenteAvisoChat,
		}
		go prog.Correr(ctx)
	} else {
		slog.Info("programaciones apagadas: sin agente no hay nada que despertar")
	}

	mensajes := &controladores.ControladorMensajes{
		WA: wa, Mensajes: repoMensajes, Difusor: difusor,
	}
	ingesta := &servicios.Ingesta{WA: wa, Mensajes: repoMensajes, Difusor: difusor,
		Nombres: servNombres, Media: servMedia, Turnos: servTurnos}
	go ingesta.Correr(ctx)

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
				if m, ok := wa.(*transportes.WhatsAppMeta); ok {
					m.Empujar(ev)
				}
			}
			return nil
		}
	}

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
			Repo:       repositorios.NuevoRepoAgente(pool),
			Turnos:     servTurnos,
			Difusor:    difusor,
			OwnerID:    conf.AgenteDueno,
			Token:      conf.TokenCRM,
			Proveedor:  proveedorVisible(conf.LLMBaseURL),
			Modelo:     conf.LLMModelo,
			LLMListo:   servTurnos != nil,
			ModelosSvc: modeloSvc,
			Prefs:      repositorios.NuevoRepoPreferencias(pool),
			Adjuntos:   repositorios.NuevoRepoAdjuntos(pool),
			Confianza:  repositorios.NuevoRepoConfianza(pool),
			ModoDev:    os.Getenv("ROS_MODO_DEV") == "true",
		},
		Voz: &controladores.ControladorVoz{
			Prefs: repositorios.NuevoRepoPreferencias(pool),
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
		WebhookMeta: alcanceMeta,
		Historial:   historialCtl,
		Lateral: &controladores.ControladorLateral{
			Repo:    repositorios.NuevoRepoAgente(pool),
			OwnerID: conf.AgenteDueno,
		},
		Habilidades: &controladores.ControladorHabilidades{
			Directorio: conf.DirectorioHabilidades,
		},
		Canales: &controladores.ControladorCanales{
			WA:            wa,
			Buffer:        bufferQR,
			Vincula:       vinculable,
			Repo:          repositorios.NuevoRepoCanales(pool),
			Transportes:   conmutador,
			MetaFaltantes: conf.MetaFaltantes(),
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

	corte, cancelar := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelar()
	if err := srv.Shutdown(corte); err != nil {
		slog.Error("apagado forzado", "error", err)
	}
}

func armarAgente(conf *configuracion.Configuracion, pool *pgxpool.Pool,
	wa canal.Transporte, difusor *servicios.Difusor,
	modeloSvc *servicios.ServicioModelos) *servicios.ServicioTurnos {

	if !conf.AgenteActivo {
		slog.Info("agente apagado (AGENTE_ACTIVO != true)")
		return nil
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
		return nil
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
			Tareas:                repo,
			Observaciones:         repo,
			Registrar:             registrar,
			Busqueda:              repo,
			Conversaciones:        repo,
			Adjuntos:              repositorios.NuevoRepoAdjuntos(pool),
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
	case "googlesheets", "googledocs", "googletasks", "googlecalendar", "googledrive":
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
