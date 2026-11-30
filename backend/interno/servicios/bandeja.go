package servicios

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"ros/backend/interno/repositorios"
)

var (
	ErrBandejaEstadoInvalido   = errors.New("el estado tiene que ser abierta, pendiente o cerrada")
	ErrBandejaNotaVacia        = errors.New("la nota no puede estar vacia")
	ErrBandejaNotaMuyLarga     = errors.New("la nota no puede pasar de 4000 caracteres")
	ErrBandejaEtiquetaInvalida = errors.New("las etiquetas no pueden pasar de 24 caracteres ni de 12 por conversacion")
	ErrBandejaFechaInvalida    = errors.New("la fecha de posposicion no es valida")
	ErrBandejaConversacion     = errors.New("hace falta el chat de la conversacion")
)

type BandejaFila struct {
	JID            string   `json:"jid"`
	Nombre         string   `json:"nombre"`
	Numero         string   `json:"numero"`
	Estado         string   `json:"estado"`
	NoLeidos       int      `json:"noLeidos"`
	UltimoTexto    string   `json:"ultimoTexto"`
	UltimoMomento  string   `json:"ultimoMomento"`
	UltimoDeMi     bool     `json:"ultimoDeMi"`
	Pausado        bool     `json:"pausado"`
	Fijada         bool     `json:"fijada"`
	PospuestoHasta *string  `json:"pospuestoHasta,omitempty"`
	Etiquetas      []string `json:"etiquetas"`
}

type PaginaBandeja struct {
	Conversaciones []BandejaFila  `json:"conversaciones"`
	HayMas         bool           `json:"hayMas"`
	Siguiente      *CursorBandeja `json:"siguiente,omitempty"`
}

type CursorBandeja struct {
	Fecha  string `json:"fecha"`
	JID    string `json:"jid"`
	Fijada bool   `json:"fijada"`
}

type ResumenBandeja struct {
	Abiertas   int `json:"abiertas"`
	Pendientes int `json:"pendientes"`
	Cerradas   int `json:"cerradas"`
	NoLeidos   int `json:"noLeidos"`
	Pospuestas int `json:"pospuestas"`
	// ConversacionesSinLeer son las conversaciones con mensajes sin leer.
	ConversacionesSinLeer int `json:"conversacionesSinLeer"`
}

type ContactoBandeja struct {
	JID       string   `json:"jid"`
	Nombre    string   `json:"nombre"`
	Numero    string   `json:"numero"`
	Alias     string   `json:"alias"`
	Notas     string   `json:"notas"`
	Bloqueado bool     `json:"bloqueado"`
	Recusa    *string  `json:"recusa,omitempty"`
	Etiquetas []string `json:"etiquetas"`
}

type ConversacionBandeja struct {
	JID            string   `json:"jid"`
	Nombre         string   `json:"nombre"`
	Numero         string   `json:"numero"`
	Estado         string   `json:"estado"`
	NoLeidos       int      `json:"noLeidos"`
	Pausado        bool     `json:"pausado"`
	Fijada         bool     `json:"fijada"`
	PausadoMotivo  string   `json:"pausadoMotivo"`
	PospuestoHasta *string  `json:"pospuestoHasta,omitempty"`
	Etiquetas      []string `json:"etiquetas"`
	UltimoTexto    string   `json:"ultimoTexto"`
	UltimoMomento  string   `json:"ultimoMomento"`
	UltimoDeMi     bool     `json:"ultimoDeMi"`
	// AgenteID y AgenteNombre: qué agente atiende esta conversación. Si no
	// hay ninguno asignado, atiende el agente por defecto.
	AgenteID     *int64 `json:"agenteId"`
	AgenteNombre string `json:"agenteNombre"`
}

type MediaBandeja struct {
	Tipo   string `json:"tipo"`
	MIME   string `json:"mime"`
	Nombre string `json:"nombre"`
	Tamano int64  `json:"tamano"`
}

type MensajeBandeja struct {
	ID        int64         `json:"id"`
	MsgID     string        `json:"msgId"`
	ChatJID   string        `json:"chatJid"`
	AutorJID  string        `json:"autorJid"`
	DesdeMi   bool          `json:"desdeMi"`
	Momento   string        `json:"momento"`
	Tipo      string        `json:"tipo"`
	Texto     string        `json:"texto"`
	Caption   string        `json:"caption"`
	CitaMsgID string        `json:"citaMsgId,omitempty"`
	Reenviado bool          `json:"reenviado"`
	Efimero   bool          `json:"efimero"`
	Estado    string        `json:"estado"`
	Error     string        `json:"error,omitempty"`
	Media     *MediaBandeja `json:"media,omitempty"`
}

type NotaBandeja struct {
	ID     int64  `json:"id"`
	Texto  string `json:"texto"`
	Autor  string `json:"autor"`
	Creado string `json:"creado"`
}

type NegocioBandeja struct {
	ID            int64  `json:"id"`
	Titulo        string `json:"titulo"`
	ValorCentavos *int64 `json:"valorCentavos,omitempty"`
	Moneda        string `json:"moneda"`
	Estado        string `json:"estado"`
}

type DetalleBandeja struct {
	Conversacion   ConversacionBandeja `json:"conversacion"`
	Contacto       ContactoBandeja     `json:"contacto"`
	Mensajes       []MensajeBandeja    `json:"mensajes"`
	Notas          []NotaBandeja       `json:"notas"`
	Negocios       []NegocioBandeja    `json:"negocios"`
	HayMas         bool                `json:"hayMas"`
	PuedeResponder bool                `json:"puedeResponder"`
	MotivoDelVeto  string              `json:"motivoDelVeto"`
	// Ventana dice si se puede escribir texto libre en este chat o si hace
	// falta una plantilla (WhatsApp oficial, 24 horas).
	Ventana VentanaDeWhatsApp `json:"ventana"`
}

type EtiquetaBandeja struct {
	Nombre string `json:"nombre"`
	Total  int    `json:"total"`
}

type ServicioBandeja struct {
	Repo      *repositorios.RepoBandeja
	Contactos *ServicioContactos
	OwnerID   string
	// Mensajes y WA son para reenviar: leer el original y volver a mandarlo.
	Mensajes *repositorios.RepoMensajes
	WA       interface {
		Enviar(ctx context.Context, jid, texto string) (string, error)
	}
}

func NuevoServicioBandeja(repo *repositorios.RepoBandeja) *ServicioBandeja {
	return &ServicioBandeja{Repo: repo}
}

// Vaciar borra todo lo de la bandeja; el repo lo hace en una transacción.
// El servicio solo pasa la palabra: la confirmación («VACIAR») la exige el
// controlador, que es donde llega la petición del dueño.
func (s *ServicioBandeja) Vaciar(ctx context.Context, conContactos bool) (repositorios.ResumenLimpieza, error) {
	return s.Repo.Vaciar(ctx, conContactos)
}

func (s *ServicioBandeja) Listar(ctx context.Context, filtro repositorios.FiltroBandeja) (PaginaBandeja, error) {
	filtro.Estado = strings.ToLower(strings.TrimSpace(filtro.Estado))
	switch filtro.Estado {
	case "", "todas":
		// Sin filtro: la pestaña "Todas" incluye abiertas, pendientes y cerradas.
	case "abiertas":
		filtro.Estado = "abiertas"
	case "abierta", "pendiente", "cerrada":
	default:
		return PaginaBandeja{}, ErrBandejaEstadoInvalido
	}
	filtro.Busqueda = strings.TrimSpace(filtro.Busqueda)
	filtro.Etiqueta = normalizarEtiqueta(filtro.Etiqueta)

	pagina, err := s.Repo.Listar(ctx, filtro)
	if err != nil {
		return PaginaBandeja{}, err
	}
	salida := PaginaBandeja{
		Conversaciones: make([]BandejaFila, 0, len(pagina.Filas)),
		HayMas:         pagina.HayMas,
	}
	for _, fila := range pagina.Filas {
		salida.Conversaciones = append(salida.Conversaciones, BandejaFila{
			JID: fila.ChatJID, Nombre: fila.Nombre, Numero: fila.Numero,
			Estado: fila.Estado, NoLeidos: fila.NoLeidos,
			UltimoTexto: fila.UltimoTexto, UltimoMomento: fechaISO(fila.UltimoMomento),
			UltimoDeMi: fila.UltimoDeMi, Pausado: fila.Pausado, Fijada: fila.Fijada,
			PospuestoHasta: fechaOpcional(fila.PospuestoHasta),
			Etiquetas:      listaSegura(fila.Etiquetas),
		})
	}
	if pagina.SiguienteFecha != nil {
		salida.Siguiente = &CursorBandeja{
			Fecha: fechaISO(*pagina.SiguienteFecha), JID: pagina.SiguienteJID, Fijada: pagina.SiguienteFijada,
		}
	}
	return salida, nil
}

func (s *ServicioBandeja) Resumen(ctx context.Context) (ResumenBandeja, error) {
	r, err := s.Repo.Resumen(ctx)
	if err != nil {
		return ResumenBandeja{}, err
	}
	return ResumenBandeja{Abiertas: r.Abiertas, Pendientes: r.Pendientes, Cerradas: r.Cerradas, NoLeidos: r.NoLeidos, Pospuestas: r.Pospuestas, ConversacionesSinLeer: r.ConversacionesSinLeer}, nil
}

func mensajeBandeja(m repositorios.MensajeConversacion) MensajeBandeja {
	item := MensajeBandeja{
		ID: m.ID, MsgID: m.MsgID, ChatJID: m.ChatJID, AutorJID: m.AutorJID,
		DesdeMi: m.DesdeMi, Momento: fechaISO(m.Momento), Tipo: m.Tipo,
		Texto: m.Texto, Caption: m.Caption, CitaMsgID: m.CitaMsgID,
		Reenviado: m.Reenviado, Efimero: m.Efimero, Estado: m.Estado, Error: m.Error,
	}
	if m.Media != nil {
		item.Media = &MediaBandeja{Tipo: m.Media.Tipo, MIME: m.Media.MIME, Nombre: m.Media.Nombre, Tamano: m.Media.Tamano}
	}
	return item
}

func (s *ServicioBandeja) Exportar(ctx context.Context, chatJID string) ([]MensajeBandeja, error) {
	chatJID = strings.TrimSpace(chatJID)
	if chatJID == "" {
		return nil, ErrBandejaConversacion
	}
	if _, err := s.Repo.PorJID(ctx, chatJID); err != nil {
		return nil, err
	}
	filas, err := s.Repo.MensajesTodos(ctx, chatJID)
	if err != nil {
		return nil, err
	}
	salida := make([]MensajeBandeja, 0, len(filas))
	for _, m := range filas {
		salida = append(salida, mensajeBandeja(m))
	}
	return salida, nil
}

func (s *ServicioBandeja) Detalle(ctx context.Context, chatJID string, limite int, antesID int64) (DetalleBandeja, error) {
	chatJID = strings.TrimSpace(chatJID)
	if chatJID == "" {
		return DetalleBandeja{}, ErrBandejaConversacion
	}
	if err := s.Repo.Asegurar(ctx, chatJID); err != nil {
		return DetalleBandeja{}, err
	}
	c, err := s.Repo.PorJID(ctx, chatJID)
	if err != nil {
		return DetalleBandeja{}, err
	}
	mensajes, hayMas, err := s.Repo.Mensajes(ctx, chatJID, limite, antesID)
	if err != nil {
		return DetalleBandeja{}, err
	}
	notas, err := s.Repo.Notas(ctx, chatJID)
	if err != nil {
		return DetalleBandeja{}, err
	}

	detalle := DetalleBandeja{
		Conversacion: ConversacionBandeja{
			JID: c.ChatJID, Nombre: c.Nombre, Numero: c.Numero, Estado: c.Estado,
			NoLeidos: c.NoLeidos, Pausado: c.Pausado, Fijada: c.Fijada, PausadoMotivo: c.PausadoMotivo,
			PospuestoHasta: fechaOpcional(c.PospuestoHasta), Etiquetas: listaSegura(c.Etiquetas),
			UltimoTexto: c.UltimoTexto, UltimoMomento: fechaISO(c.UltimoMomento), UltimoDeMi: c.UltimoDeMi,
			AgenteID: c.AgenteID, AgenteNombre: c.AgenteNombre,
		},
		Ventana: VentanaDe24Horas(canalDelChat(c.ChatJID), ultimoEntranteDe(c.UltimoEntrante), time.Now()),
		Contacto: ContactoBandeja{
			JID: c.ChatJID, Nombre: c.Nombre, Numero: c.Numero, Alias: c.Alias,
			Notas: c.NotasContacto, Bloqueado: c.Bloqueado, Recusa: fechaOpcional(c.Recusa),
			Etiquetas: listaSegura(c.Etiquetas),
		},
		Mensajes: make([]MensajeBandeja, 0, len(mensajes)),
		Notas:    make([]NotaBandeja, 0, len(notas)),
		HayMas:   hayMas, PuedeResponder: true,
	}
	for _, m := range mensajes {
		detalle.Mensajes = append(detalle.Mensajes, mensajeBandeja(m))
	}
	for _, n := range notas {
		detalle.Notas = append(detalle.Notas, NotaBandeja{ID: n.ID, Texto: n.Texto, Autor: n.Autor, Creado: fechaISO(n.Creado)})
	}
	if s.Contactos != nil {
		detalle.PuedeResponder, detalle.MotivoDelVeto = s.Contactos.PuedeEscribir(ctx, chatJID)
		if s.Contactos.Negocios != nil {
			negocios, err := s.Contactos.Negocios.DelContacto(ctx, s.OwnerID, chatJID)
			if err != nil {
				return DetalleBandeja{}, err
			}
			detalle.Negocios = make([]NegocioBandeja, 0, len(negocios))
			for _, n := range negocios {
				detalle.Negocios = append(detalle.Negocios, NegocioBandeja{
					ID: n.ID, Titulo: n.Titulo, ValorCentavos: n.ValorCentavos, Moneda: n.Moneda, Estado: n.Estado,
				})
			}
		}
	}
	return detalle, nil
}

func (s *ServicioBandeja) MarcarLeido(ctx context.Context, chatJID string) error {
	return s.Repo.MarcarLeido(ctx, strings.TrimSpace(chatJID))
}

func (s *ServicioBandeja) CambiarEstado(ctx context.Context, chatJID, estado string) error {
	estado = strings.ToLower(strings.TrimSpace(estado))
	if estado != "abierta" && estado != "pendiente" && estado != "cerrada" {
		return ErrBandejaEstadoInvalido
	}
	return s.Repo.CambiarEstado(ctx, strings.TrimSpace(chatJID), estado)
}

func (s *ServicioBandeja) Pausar(ctx context.Context, chatJID string, pausado bool, motivo string) error {
	motivo = strings.TrimSpace(motivo)
	if utf8.RuneCountInString(motivo) > 200 {
		motivo = string([]rune(motivo)[:200])
	}
	return s.Repo.Pausar(ctx, strings.TrimSpace(chatJID), s.OwnerID, pausado, motivo)
}

func (s *ServicioBandeja) Fijar(ctx context.Context, chatJID string, fijada bool) error {
	return s.Repo.Fijar(ctx, strings.TrimSpace(chatJID), fijada)
}

func (s *ServicioBandeja) Posponer(ctx context.Context, chatJID string, hasta *time.Time) error {
	if hasta != nil {
		if hasta.Before(time.Now().Add(-5 * time.Minute)) {
			return ErrBandejaFechaInvalida
		}
	}
	return s.Repo.Posponer(ctx, strings.TrimSpace(chatJID), hasta)
}

func (s *ServicioBandeja) AgregarNota(ctx context.Context, chatJID, texto, autor string) (NotaBandeja, error) {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return NotaBandeja{}, ErrBandejaNotaVacia
	}
	if utf8.RuneCountInString(texto) > 4000 {
		return NotaBandeja{}, ErrBandejaNotaMuyLarga
	}
	if strings.TrimSpace(autor) == "" {
		autor = "dueño"
	}
	n, err := s.Repo.AgregarNota(ctx, chatJID, texto, autor)
	if err != nil {
		return NotaBandeja{}, err
	}
	return NotaBandeja{ID: n.ID, Texto: n.Texto, Autor: n.Autor, Creado: fechaISO(n.Creado)}, nil
}

func (s *ServicioBandeja) BorrarNota(ctx context.Context, chatJID string, id int64) error {
	return s.Repo.BorrarNota(ctx, chatJID, id)
}

func (s *ServicioBandeja) GuardarEtiquetas(ctx context.Context, chatJID string, etiquetas []string) ([]string, error) {
	limpias, err := normalizarEtiquetas(etiquetas)
	if err != nil {
		return nil, err
	}
	return limpias, s.Repo.GuardarEtiquetas(ctx, chatJID, limpias)
}

func (s *ServicioBandeja) Etiquetas(ctx context.Context) ([]EtiquetaBandeja, error) {
	usos, err := s.Repo.Etiquetas(ctx)
	if err != nil {
		return nil, err
	}
	salida := make([]EtiquetaBandeja, 0, len(usos))
	for _, u := range usos {
		salida = append(salida, EtiquetaBandeja{Nombre: u.Nombre, Total: u.Total})
	}
	return salida, nil
}

func normalizarEtiquetas(etiquetas []string) ([]string, error) {
	vistas := make(map[string]bool, len(etiquetas))
	salida := make([]string, 0, len(etiquetas))
	for _, etiqueta := range etiquetas {
		etiqueta = normalizarEtiqueta(etiqueta)
		if etiqueta == "" || vistas[etiqueta] {
			continue
		}
		if utf8.RuneCountInString(etiqueta) > 24 {
			return nil, ErrBandejaEtiquetaInvalida
		}
		vistas[etiqueta] = true
		salida = append(salida, etiqueta)
	}
	if len(salida) > 12 {
		return nil, ErrBandejaEtiquetaInvalida
	}
	return salida, nil
}

func normalizarEtiqueta(etiqueta string) string {
	return strings.ToLower(strings.TrimSpace(etiqueta))
}

func fechaISO(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func fechaOpcional(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	fecha := fechaISO(*t)
	return &fecha
}

func listaSegura(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// canalDelChat deduce el canal del jid, igual que el repositorio.
func canalDelChat(chatJID string) string {
	return repositorios.CanalDeJID(chatJID)
}

// ultimoEntranteDe lee la fecha del último mensaje del cliente. El repositorio
// la manda ya en ISO; una fecha vacía significa que el cliente nunca escribió.
func ultimoEntranteDe(iso string) time.Time {
	if iso == "" {
		return time.Time{}
	}
	momento, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return time.Time{}
	}
	return momento
}

// EtiquetasDe y PausarParaAutomatizacion son el puente entre las
// automatizaciones y la bandeja: las reglas no tienen por qué saber que la
// bandeja existe, pero sí necesitan sus dos operaciones.
func (s *ServicioBandeja) EtiquetasDe(ctx context.Context, chatJID string) ([]string, error) {
	return s.Repo.EtiquetasDe(ctx, chatJID)
}

// PausarParaAutomatizacion pausa sin motivo explícito del dueño: el motivo es
// la automatización, y lo pone quien la aplica.
func (s *ServicioBandeja) PausarDesdeRegla(ctx context.Context, chatJID, motivo string) error {
	return s.Pausar(ctx, chatJID, true, motivo)
}
