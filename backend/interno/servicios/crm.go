package servicios

import (
	"context"
	"errors"
	"strings"
	"time"

	"ros/backend/interno/repositorios"
)

// El CRM: la lista de contactos con su contexto y las empresas a las que
// pertenecen.
//
// El servicio pone las reglas que no son de la base: que una empresa tenga
// nombre, que no se repitan dos empresas con el mismo nombre para el mismo
// dueño y que asignar una empresa a un contacto no rompa nada.

var (
	// ErrNombreEmpresaVacio = la empresa se creó sin nombre.
	ErrNombreEmpresaVacio = errors.New("la empresa necesita un nombre")
	// ErrEmpresaRepetida = ya hay una empresa con ese nombre.
	ErrEmpresaRepetida = errors.New("ya hay una empresa con ese nombre")
	// ErrEmpresaNoEncontrada = la empresa pedida no existe para este dueño.
	ErrEmpresaNoEncontrada = errors.New("la empresa no existe")
)

// ContactoCRM es como ve la interfaz un contacto del listado.
type ContactoCRM struct {
	JID              string         `json:"jid"`
	Numero           string         `json:"numero"`
	Nombre           string         `json:"nombre"`
	Alias            string         `json:"alias"`
	Notas            string         `json:"notas"`
	Bloqueado        bool           `json:"bloqueado"`
	Recusa           *time.Time     `json:"recusa"`
	Campos           map[string]any `json:"campos"`
	EmpresaID        *string        `json:"empresaId"`
	EmpresaNombre    string         `json:"empresaNombre"`
	Etiquetas        []string       `json:"etiquetas"`
	NoLeidos         int            `json:"noLeidos"`
	UltimoTexto      string         `json:"ultimoTexto"`
	UltimoAt         *time.Time     `json:"ultimoAt"`
	NegociosAbiertos int            `json:"negociosAbiertos"`
	Creado           time.Time      `json:"creado"`
	Actualizado      time.Time      `json:"actualizado"`
}

// Empresa es una empresa con la cuenta de contactos y negocios abiertos.
type Empresa struct {
	ID               string         `json:"id"`
	Nombre           string         `json:"nombre"`
	Identificacion   string         `json:"identificacion"`
	Sector           string         `json:"sector"`
	Telefono         string         `json:"telefono"`
	Notas            string         `json:"notas"`
	Campos           map[string]any `json:"campos"`
	Contactos        int            `json:"contactos"`
	NegociosAbiertos int            `json:"negociosAbiertos"`
	Creado           time.Time      `json:"creado"`
	Actualizado      time.Time      `json:"actualizado"`
}

// ListadoContactos es una página del listado con el total de la consulta.
type ListadoContactos struct {
	Contactos []ContactoCRM `json:"contactos"`
	Total     int           `json:"total"`
	Limite    int           `json:"limite"`
	Offset    int           `json:"offset"`
}

// FiltroContactos son los filtros del listado.
type FiltroContactos struct {
	Busqueda   string
	Empresa    string
	Etiqueta   string
	SinLeer    bool
	OptOut     bool
	ConEmpresa bool
	Limite     int
	Offset     int
}

type ServicioCRM struct {
	Repo *repositorios.RepoCRM
}

func NuevoServicioCRM(repo *repositorios.RepoCRM) *ServicioCRM {
	return &ServicioCRM{Repo: repo}
}

func (s *ServicioCRM) dueno() string { return "dueno" }

// Contactos devuelve una página del listado de contactos.
func (s *ServicioCRM) Contactos(ctx context.Context, filtro FiltroContactos) (ListadoContactos, error) {
	if filtro.Limite <= 0 || filtro.Limite > 200 {
		filtro.Limite = 50
	}
	if filtro.Offset < 0 {
		filtro.Offset = 0
	}
	contactos, total, err := s.Repo.ListarContactos(ctx, repositorios.FiltroContactos{
		Busqueda:   filtro.Busqueda,
		Empresa:    filtro.Empresa,
		Etiqueta:   filtro.Etiqueta,
		SinLeer:    filtro.SinLeer,
		OptOut:     filtro.OptOut,
		ConEmpresa: filtro.ConEmpresa,
		Limite:     filtro.Limite,
		Offset:     filtro.Offset,
	})
	if err != nil {
		return ListadoContactos{}, err
	}
	vista := make([]ContactoCRM, 0, len(contactos))
	for _, c := range contactos {
		vista = append(vista, ContactoCRM{
			JID:              c.JID,
			Numero:           c.Numero,
			Nombre:           c.Nombre,
			Alias:            c.Alias,
			Notas:            c.Notas,
			Bloqueado:        c.Bloqueado,
			Recusa:           c.Recusa,
			Campos:           c.Campos,
			EmpresaID:        c.EmpresaID,
			EmpresaNombre:    c.EmpresaNombre,
			Etiquetas:        c.Etiquetas,
			NoLeidos:         c.NoLeidos,
			UltimoTexto:      c.UltimoTexto,
			UltimoAt:         c.UltimoAt,
			NegociosAbiertos: c.NegociosAbiertos,
			Creado:           c.Creado,
			Actualizado:      c.Actualizado,
		})
	}
	return ListadoContactos{Contactos: vista, Total: total, Limite: filtro.Limite, Offset: filtro.Offset}, nil
}

// Empresas lista las empresas del dueño.
func (s *ServicioCRM) Empresas(ctx context.Context, busqueda string) ([]Empresa, error) {
	lista, err := s.Repo.ListarEmpresas(ctx, s.dueno(), busqueda)
	if err != nil {
		return nil, err
	}
	vista := make([]Empresa, 0, len(lista))
	for _, e := range lista {
		vista = append(vista, Empresa{
			ID:               e.ID,
			Nombre:           e.Nombre,
			Identificacion:   e.Identificacion,
			Sector:           e.Sector,
			Telefono:         e.Telefono,
			Notas:            e.Notas,
			Campos:           e.Campos,
			Contactos:        e.Contactos,
			NegociosAbiertos: e.NegociosAbiertos,
			Creado:           e.Creado,
			Actualizado:      e.Actualizado,
		})
	}
	return vista, nil
}

// CrearEmpresa da de alta una empresa.
func (s *ServicioCRM) CrearEmpresa(ctx context.Context, nombre, identificacion, sector, telefono, notas string, campos map[string]any) (Empresa, error) {
	if strings.TrimSpace(nombre) == "" {
		return Empresa{}, ErrNombreEmpresaVacio
	}
	empresa, err := s.Repo.CrearEmpresa(ctx, s.dueno(), nombre, identificacion, sector, telefono, notas, campos)
	if err != nil {
		return Empresa{}, traducirErrorEmpresa(err)
	}
	return Empresa{
		ID:               empresa.ID,
		Nombre:           empresa.Nombre,
		Identificacion:   empresa.Identificacion,
		Sector:           empresa.Sector,
		Telefono:         empresa.Telefono,
		Notas:            empresa.Notas,
		Campos:           empresa.Campos,
		Contactos:        empresa.Contactos,
		NegociosAbiertos: empresa.NegociosAbiertos,
		Creado:           empresa.Creado,
		Actualizado:      empresa.Actualizado,
	}, nil
}

// ActualizarEmpresa cambia los campos indicados.
func (s *ServicioCRM) ActualizarEmpresa(ctx context.Context, id string, cambio repositorios.CambioEmpresa) (Empresa, error) {
	if cambio.Nombre != nil && strings.TrimSpace(*cambio.Nombre) == "" {
		return Empresa{}, ErrNombreEmpresaVacio
	}
	empresa, err := s.Repo.ActualizarEmpresa(ctx, s.dueno(), id, cambio)
	if err != nil {
		return Empresa{}, traducirErrorEmpresa(err)
	}
	return Empresa{
		ID:               empresa.ID,
		Nombre:           empresa.Nombre,
		Identificacion:   empresa.Identificacion,
		Sector:           empresa.Sector,
		Telefono:         empresa.Telefono,
		Notas:            empresa.Notas,
		Campos:           empresa.Campos,
		Contactos:        empresa.Contactos,
		NegociosAbiertos: empresa.NegociosAbiertos,
		Creado:           empresa.Creado,
		Actualizado:      empresa.Actualizado,
	}, nil
}

// AsignarEmpresa pone o quita la empresa de un contacto.
func (s *ServicioCRM) AsignarEmpresa(ctx context.Context, contactoJID, empresaID string) error {
	if err := s.Repo.AsignarEmpresa(ctx, contactoJID, empresaID); err != nil {
		switch {
		case errors.Is(err, repositorios.ErrContactoNoExiste):
			return repositorios.ErrContactoNoExiste
		case errors.Is(err, repositorios.ErrEmpresaNoExiste):
			return ErrEmpresaNoEncontrada
		}
		return err
	}
	return nil
}

// ContactosDeEmpresa lista los contactos de una empresa.
func (s *ServicioCRM) ContactosDeEmpresa(ctx context.Context, empresaID string) ([]ContactoCRM, error) {
	contactos, err := s.Repo.ContactosDeEmpresa(ctx, empresaID)
	if err != nil {
		return nil, err
	}
	vista := make([]ContactoCRM, 0, len(contactos))
	for _, c := range contactos {
		vista = append(vista, ContactoCRM{
			JID:              c.JID,
			Numero:           c.Numero,
			Nombre:           c.Nombre,
			Alias:            c.Alias,
			Notas:            c.Notas,
			Bloqueado:        c.Bloqueado,
			Recusa:           c.Recusa,
			Campos:           c.Campos,
			EmpresaID:        c.EmpresaID,
			EmpresaNombre:    c.EmpresaNombre,
			Etiquetas:        c.Etiquetas,
			NoLeidos:         c.NoLeidos,
			UltimoTexto:      c.UltimoTexto,
			UltimoAt:         c.UltimoAt,
			NegociosAbiertos: c.NegociosAbiertos,
			Creado:           c.Creado,
			Actualizado:      c.Actualizado,
		})
	}
	return vista, nil
}

// traducirErrorEmpresa convierte el error de la base en algo que la interfaz
// pueda mostrar sin traducir SQL.
func traducirErrorEmpresa(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, repositorios.ErrEmpresaNoExiste) {
		return ErrEmpresaNoEncontrada
	}
	texto := err.Error()
	if strings.Contains(texto, "empresas_owner_nombre") {
		return ErrEmpresaRepetida
	}
	return err
}
