package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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

func (s *ServicioAutomatizaciones) Crear(ctx context.Context, nombre, palabras, accion,
	valor string) (repositorios.Automatizacion, error) {

	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return repositorios.Automatizacion{}, errors.New("la automatización necesita un nombre")
	}
	if _, ok := AccionesDeAutomatizacion[accion]; !ok {
		return repositorios.Automatizacion{}, fmt.Errorf("la acción %q no existe", accion)
	}
	lista := partirPalabras(palabras)
	if len(lista) == 0 {
		return repositorios.Automatizacion{}, errors.New("hace falta al menos una palabra que la dispare")
	}
	if strings.TrimSpace(valor) == "" {
		return repositorios.Automatizacion{}, errors.New("la acción necesita un valor")
	}
	return s.Repo.Crear(ctx, repositorios.Automatizacion{
		OwnerID: s.OwnerID, Nombre: nombre, Activo: true,
		Disparador: "mensaje", Palabras: lista, Accion: accion, Valor: strings.TrimSpace(valor),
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
func (s *ServicioAutomatizaciones) Editar(ctx context.Context, id int64, nombre, palabras,
	accion, valor string) (repositorios.Automatizacion, error) {

	// la regla tiene que existir antes de corregirla: si no, el error es
	// «no existe», no «no se pudo guardar».
	if _, err := s.Repo.PorID(ctx, s.OwnerID, id); err != nil {
		return repositorios.Automatizacion{}, err
	}
	if accion != "" {
		if _, ok := AccionesDeAutomatizacion[accion]; !ok {
			return repositorios.Automatizacion{}, fmt.Errorf("la acción %q no existe", accion)
		}
	}
	var lista []string
	if palabras != "" {
		lista = partirPalabras(palabras)
		if len(lista) == 0 {
			return repositorios.Automatizacion{}, errors.New("hace falta al menos una palabra que la dispare")
		}
	}
	if err := s.Repo.Editar(ctx, s.OwnerID, id, repositorios.CambioAutomatizacion{
		Nombre: strings.TrimSpace(nombre), Palabras: lista,
		Accion: accion, Valor: strings.TrimSpace(valor),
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

// AutomatizacionDisparada dice si el texto del cliente activa la regla.
//
// Se compara palabra completa e ignorando acentos, igual que los disparadores
// de un agente: «precio» no puede disparar con «apreciable».
func AutomatizacionDisparada(a repositorios.Automatizacion, texto string) bool {
	for _, palabra := range a.Palabras {
		if contienePalabra(texto, palabra) {
			return true
		}
	}
	return false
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

// Evaluar aplica todas las automatizaciones que el texto dispare.
//
// Devuelve lo que se hizo, ya en frases, para que el turno lo pueda guardar y
// el dueño pueda responder «¿por qué este chat está etiquetado así?».
func (s *ServicioAutomatizaciones) Evaluar(ctx context.Context, chatJID, texto string) []string {
	if s == nil || s.Repo == nil || strings.TrimSpace(texto) == "" {
		return nil
	}
	activas, err := s.Repo.Activas(ctx, s.OwnerID)
	if err != nil {
		slog.Error("no pude leer las automatizaciones", "error", err)
		return nil
	}
	var hechas []string
	for _, regla := range activas {
		if !AutomatizacionDisparada(regla, texto) {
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
	return hechas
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
