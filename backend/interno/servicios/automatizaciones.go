package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Las automatizaciones: «si el cliente dice esto, haz lo otro».
//
// Se evalúan al entrar un mensaje y no gastan un token: son reglas, y una regla
// que depende del modelo deja de ser una regla.

// AccionesDeAutomatizacion son las que existen, con su nombre para la pantalla.
var AccionesDeAutomatizacion = map[string]string{
	"etiquetar":  "Poner una etiqueta",
	"pausar":     "Pausar la IA",
	"abrir_caso": "Pasar a una persona",
	"responder":  "Contestar con un texto fijo",
	// El reparto absorbido: con dos o más agentes, una regla puede decidir
	// quién contesta. El valor es el id del agente.
	"agente": "Que conteste un agente",
}

// NuevaAutomatizacion es lo que el dueño manda para crear una regla.
type NuevaAutomatizacion struct {
	Nombre    string
	Palabras  string
	Etiquetas string
	Desde     string
	Hasta     string
	Dias      []int
	Accion    string
	Valor     string
}

type ServicioAutomatizaciones struct {
	Repo    *repositorios.RepoAutomatizaciones
	OwnerID string
	// Etiquetas, Casos, Pausador y Respuesta son lo que las acciones necesitan.
	Etiquetas interface {
		GuardarEtiquetas(ctx context.Context, chatJID string, etiquetas []string) ([]string, error)
		EtiquetasDe(ctx context.Context, chatJID string) ([]string, error)
	}
	Casos interface {
		AbrirPorTraspaso(ctx context.Context, chatJID, motivo, resumen string, agenteID int64) error
	}
	Pausador interface {
		PausarDesdeRegla(ctx context.Context, chatJID, motivo string) error
	}
	Respuesta interface {
		Responder(ctx context.Context, chatJID, texto string) error
	}
}

func NuevoServicioAutomatizaciones(repo *repositorios.RepoAutomatizaciones,
	ownerID string) *ServicioAutomatizaciones {
	return &ServicioAutomatizaciones{Repo: repo, OwnerID: ownerID}
}

func (s *ServicioAutomatizaciones) Listar(ctx context.Context) ([]repositorios.Automatizacion, error) {
	return s.Repo.Listar(ctx, s.OwnerID)
}

func (s *ServicioAutomatizaciones) Crear(ctx context.Context, nueva NuevaAutomatizacion) (repositorios.Automatizacion, error) {

	nombre := strings.TrimSpace(nueva.Nombre)
	if nombre == "" {
		return repositorios.Automatizacion{}, errors.New("la automatización necesita un nombre")
	}
	accion := nueva.Accion
	if _, ok := AccionesDeAutomatizacion[accion]; !ok {
		return repositorios.Automatizacion{}, fmt.Errorf("la acción %q no existe", accion)
	}
	palabras := partirPalabras(nueva.Palabras)
	etiquetas := partirPalabras(nueva.Etiquetas)
	// La columna etiquetas no admite nulo: una regla que se dispara solo
	// por palabras lleva la lista vacía, no nula.
	if etiquetas == nil {
		etiquetas = []string{}
	}
	// Igual con los días de la franja horaria.
	dias := nueva.Dias
	if dias == nil {
		dias = []int{}
	}
	desde := strings.TrimSpace(nueva.Desde)
	hasta := strings.TrimSpace(nueva.Hasta)
	valor := strings.TrimSpace(nueva.Valor)

	// Tiene que haber algo que la dispare: palabras, etiqueta o una franja
	// horaria. Sin nada, dispararía con cada mensaje que entra.
	if len(palabras) == 0 && len(etiquetas) == 0 && desde == "" && hasta == "" && len(nueva.Dias) == 0 {
		return repositorios.Automatizacion{}, errors.New(
			"dime cuándo se dispara: palabras, etiqueta o un horario")
	}
	if accion == "agente" {
		if _, err := strconv.ParseInt(valor, 10, 64); err != nil || valor == "0" {
			return repositorios.Automatizacion{}, errors.New("elige el agente que contesta")
		}
	} else if valor == "" && accion != "pausar" && accion != "abrir_caso" {
		return repositorios.Automatizacion{}, errors.New("la acción necesita un valor")
	}
	return s.Repo.Crear(ctx, repositorios.Automatizacion{
		OwnerID: s.OwnerID, Nombre: nombre, Activo: true,
		Disparador: "mensaje", Palabras: palabras, Etiquetas: etiquetas,
		Desde: desde, Hasta: hasta, Dias: dias,
		Accion: accion, Valor: valor,
	})
}

func (s *ServicioAutomatizaciones) Borrar(ctx context.Context, id int64) error {
	return s.Repo.Borrar(ctx, s.OwnerID, id)
}

func (s *ServicioAutomatizaciones) CambiarActivo(ctx context.Context, id int64, activo bool) error {
	return s.Repo.CambiarActivo(ctx, s.OwnerID, id, activo)
}

// Editar corrige una regla que ya existe. El dueño se equivoca en las
// palabras o en la acción y no debería tener que borrar la regla y empezar
// de cero: eso perdería el historial de cuántas veces ha trabajado.
func (s *ServicioAutomatizaciones) Editar(ctx context.Context, id int64,
nueva NuevaAutomatizacion) (repositorios.Automatizacion, error) {

	// la regla tiene que existir antes de corregirla: si no, el error es
	// «no existe», no «no se pudo guardar».
	if _, err := s.Repo.PorID(ctx, s.OwnerID, id); err != nil {
		return repositorios.Automatizacion{}, err
	}
	accion := nueva.Accion
	if accion != "" {
		if _, ok := AccionesDeAutomatizacion[accion]; !ok {
			return repositorios.Automatizacion{}, fmt.Errorf("la acción %q no existe", accion)
		}
	}
	var lista []string
	if nueva.Palabras != "" {
		lista = partirPalabras(nueva.Palabras)
		if len(lista) == 0 {
			return repositorios.Automatizacion{}, errors.New("hace falta al menos una palabra que la dispare")
		}
	}
	var etiquetas []string
	if nueva.Etiquetas != "" {
		etiquetas = partirPalabras(nueva.Etiquetas)
	}
	// En la tabla ninguna de estas listas admite nulo: vacío es un array
	// vacío, no NULL.
	if etiquetas == nil {
		etiquetas = []string{}
	}
	if lista == nil {
		lista = []string{}
	}
	dias := nueva.Dias
	if dias == nil {
		dias = []int{}
	}
	valor := strings.TrimSpace(nueva.Valor)
	if accion == "agente" {
		if _, err := strconv.ParseInt(valor, 10, 64); err != nil || valor == "0" {
			return repositorios.Automatizacion{}, errors.New("elige el agente que contesta")
		}
	}
	if err := s.Repo.Editar(ctx, s.OwnerID, id, repositorios.CambioAutomatizacion{
		Nombre: strings.TrimSpace(nueva.Nombre), Palabras: lista,
		Etiquetas: etiquetas,
		Desde:     strings.TrimSpace(nueva.Desde), Hasta: strings.TrimSpace(nueva.Hasta),
		Dias:  dias,
		Accion: accion, Valor: valor,
	}); err != nil {
		return repositorios.Automatizacion{}, err
	}
	return s.Repo.PorID(ctx, s.OwnerID, id)
}

// partirPalabras acepta comas, espacios o saltos de línea: el dueño escribe
// como quiere y no tiene por qué aprender un formato.
func partirPalabras(texto string) []string {
	campos := strings.FieldsFunc(texto, func(r rune) bool {
		return r == ',' || r == '\n' || r == ';' || r == ' '
	})
	var lista []string
	for _, campo := range campos {
		campo = strings.TrimSpace(campo)
		if campo != "" {
			lista = append(lista, campo)
		}
	}
	return lista
}

// AutomatizacionDisparada dice si el mensaje del cliente activa la regla.
//
// Se compara palabra completa e ignorando acentos, igual que los disparadores
// de un agente: «precio» no puede disparar con «apreciable». Las etiquetas se
// comparan enteras. Sin palabras ni etiquetas la regla vale para cualquier
// mensaje — siempre que esté dentro de su franja horaria, si lleva una.
func AutomatizacionDisparada(a repositorios.Automatizacion, texto string,
	etiquetas []string, ahora time.Time) bool {

	if !automatizacionEnFranja(a, ahora) {
		return false
	}
	for _, palabra := range a.Palabras {
		if contienePalabra(texto, palabra) {
			return true
		}
	}
	for _, buscada := range a.Etiquetas {
		buscada = normalizar(buscada)
		for _, tiene := range etiquetas {
			if normalizar(tiene) == buscada {
				return true
			}
		}
	}
	// Sin condiciones de texto es una regla de «todo lo que no encaje antes»:
	// vale para cualquier mensaje dentro de su franja.
	return len(a.Palabras) == 0 && len(a.Etiquetas) == 0
}

// automatizacionEnFranja dice si «ahora» cae dentro de la franja de la regla.
// Sin franja, siempre. Es la misma idea de los enrutadores, pero leyendo los
// campos de la automatización.
func automatizacionEnFranja(a repositorios.Automatizacion, ahora time.Time) bool {
	momento := ahora
	if zona := strings.TrimSpace(a.Zona); zona != "" {
		if loc, err := time.LoadLocation(zona); err == nil {
			momento = ahora.In(loc)
		}
	}
	if len(a.Dias) > 0 {
		permitido := false
		for _, d := range a.Dias {
			if int(momento.Weekday()) == d {
				permitido = true
				break
			}
		}
		if !permitido {
			return false
		}
	}
	if a.Desde == "" && a.Hasta == "" {
		return true
	}
	minutos := momento.Hour()*60 + momento.Minute()
	apertura, hayApertura := horaDeLaRegla(a.Desde)
	cierre, hayCierre := horaDeLaRegla(a.Hasta)
	if hayApertura && minutos < apertura {
		return false
	}
	if hayCierre && minutos > cierre {
		return false
	}
	return true
}

func horaDeLaRegla(valor string) (int, bool) {
	partes := strings.Split(strings.TrimSpace(valor), ":")
	if len(partes) != 2 {
		return 0, false
	}
	hora, err1 := strconv.Atoi(strings.TrimSpace(partes[0]))
	minuto, err2 := strconv.Atoi(strings.TrimSpace(partes[1]))
	if err1 != nil || err2 != nil || hora < 0 || hora > 23 || minuto < 0 || minuto > 59 {
		return 0, false
	}
	return hora*60 + minuto, true
}

// Aplicar ejecuta la acción de una regla ya disparada y devuelve qué hizo, para
// poder anotarlo en la traza. Un error no frena las demás: si etiquetar falla,
// el caso se abre igual.
func (s *ServicioAutomatizaciones) Aplicar(ctx context.Context, a repositorios.Automatizacion,
	chatJID string) (string, error) {

	switch a.Accion {
	case "etiquetar":
		if s.Etiquetas == nil {
			return "", errors.New("no se pueden poner etiquetas ahora mismo")
		}
		actuales, err := s.Etiquetas.EtiquetasDe(ctx, chatJID)
		if err != nil {
			return "", err
		}
		if _, err := s.Etiquetas.GuardarEtiquetas(ctx, chatJID, sumaSinRepetir(actuales, a.Valor)); err != nil {
			return "", err
		}
		return "etiqueta " + a.Valor, nil

	case "pausar":
		if s.Pausador == nil {
			return "", errors.New("no se puede pausar ahora mismo")
		}
		if err := s.Pausador.PausarDesdeRegla(ctx, chatJID, "automatización: "+a.Nombre); err != nil {
			return "", err
		}
		return "pausada", nil

	case "abrir_caso":
		if s.Casos == nil {
			return "", errors.New("no se pueden abrir casos ahora mismo")
		}
		if err := s.Casos.AbrirPorTraspaso(ctx, chatJID, modelos.MotivoRegla,
			"automatización: "+a.Nombre, 0); err != nil {
			return "", err
		}
		return "caso abierto", nil

	case "responder":
		if s.Respuesta == nil {
			return "", errors.New("no se puede contestar ahora mismo")
		}
		if err := s.Respuesta.Responder(ctx, chatJID, a.Valor); err != nil {
			return "", err
		}
		return "respuesta enviada", nil
	}
	return "", errors.New("esa acción no existe")
}

// Evaluar aplica todas las automatizaciones que el mensaje dispare.
//
// Devuelve lo que se hizo, ya en frases, para que el turno lo pueda guardar y
// el dueño pueda responder «¿por qué este chat está etiquetado así?». Y
// devuelve también el agente que una regla haya elegido («que conteste un
// agente»): la primera regla que lo decida gana, las demás se ignoran.
func (s *ServicioAutomatizaciones) Evaluar(ctx context.Context, chatJID, texto string,
	etiquetas []string, ahora time.Time) (hechas []string, agenteElegido int64) {

	if s == nil || s.Repo == nil || strings.TrimSpace(texto) == "" {
		return nil, 0
	}
	activas, err := s.Repo.Activas(ctx, s.OwnerID)
	if err != nil {
		slog.Error("no pude leer las automatizaciones", "error", err)
		return nil, 0
	}
	for _, regla := range activas {
		if !AutomatizacionDisparada(regla, texto, etiquetas, ahora) {
			continue
		}
		if regla.Accion == "agente" {
			// La primera regla que elige agente gana; el resto de las de
			// agente se ignoran. Las demás acciones sí se acumulan.
			if agenteElegido != 0 {
				continue
			}
			id, err := strconv.ParseInt(regla.Valor, 10, 64)
			if err != nil || id == 0 {
				slog.Warn("la automatización pide un agente que no se entiende",
					"regla", regla.Nombre, "valor", regla.Valor)
				continue
			}
			agenteElegido = id
			hechas = append(hechas, regla.Nombre+": elegido el agente")
			if err := s.Repo.AnotarUso(ctx, regla.ID); err != nil {
				slog.Warn("no pude anotar el uso de la automatización", "regla", regla.Nombre)
			}
			continue
		}
		hecho, err := s.Aplicar(ctx, regla, chatJID)
		if err != nil {
			slog.Warn("la automatización falló", "regla", regla.Nombre, "chat", chatJID, "error", err)
			hechas = append(hechas, fmt.Sprintf("%s: falló (%s)", regla.Nombre, err.Error()))
			continue
		}
		if err := s.Repo.AnotarUso(ctx, regla.ID); err != nil {
			slog.Warn("no pude anotar el uso de la automatización", "regla", regla.Nombre)
		}
		hechas = append(hechas, regla.Nombre+": "+hecho)
		slog.Info("automatización aplicada", "regla", regla.Nombre, "chat", chatJID, "hecho", hecho)
	}
	return hechas, agenteElegido
}

// RespuestaDirecta manda un texto fijo y lo guarda en el hilo, como cualquier
// otro mensaje nuestro. Es lo que usa la acción «responder».
type RespuestaDirecta struct {
	WA interface {
		Enviar(ctx context.Context, jid, texto string) (string, error)
	}
	Mensajes RegistroDeMensajes
}

func (r *RespuestaDirecta) Responder(ctx context.Context, chatJID, texto string) error {
	if r.WA == nil {
		return errors.New("no hay WhatsApp conectado")
	}
	enviado, err := r.WA.Enviar(ctx, chatJID, texto)
	if err != nil {
		return err
	}
	if r.Mensajes != nil {
		msgID := enviado
		if msgID == "" {
			msgID = fmt.Sprintf("automatizacion-%d", time.Now().UnixNano())
		}
		if _, _, errGuardar := r.Mensajes.Guardar(ctx, modelos.Mensaje{
			MsgID: msgID, ChatJID: chatJID, DesdeMi: true, Momento: time.Now().UTC(),
			Tipo: "texto", Texto: texto, OrigenDatos: "automatizacion",
		}); errGuardar != nil {
			slog.Warn("la respuesta automática salió pero no pude guardarla", "chat", chatJID)
		}
	}
	return nil
}
