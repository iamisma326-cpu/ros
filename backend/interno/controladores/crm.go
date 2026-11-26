package controladores

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// ControladorCRM expone el listado de contactos y las empresas.
//
// Las rutas cuelgan de /api/crm para no mezclarse con /api/contactos, que es
// la ficha de un contacto concreto. Mismo dueño, mismos datos: la diferencia
// es el forma de la pregunta.

// ControladorCRM sirve el CRM.
type ControladorCRM struct {
	CRM *servicios.ServicioCRM
	// RepoContactos es el mismo repositorio que usa /api/contactos: se
	// necesita para leer los phones antes de importar y para dar de alta los
	// contactos nuevos.
	RepoContactos *repositorios.RepoContactos
}

// Rutas registra las rutas del CRM.
func (c *ControladorCRM) Rutas(r chi.Router) {
	r.Get("/api/crm/contactos", c.Contactos)
	r.Post("/api/crm/contactos/{jid}/empresa", c.AsignarEmpresa)
	r.Post("/api/crm/importar/vista", c.VistaImportacion)
	r.Post("/api/crm/importar", c.Importar)
	r.Get("/api/crm/empresas", c.Empresas)
	r.Post("/api/crm/empresas", c.CrearEmpresa)
	r.Patch("/api/crm/empresas/{id}", c.EditarEmpresa)
	r.Get("/api/crm/empresas/{id}/contactos", c.ContactosDeEmpresa)
}

func (c *ControladorCRM) listo(w http.ResponseWriter) bool {
	if c.CRM == nil {
		escribirError(w, http.StatusServiceUnavailable, "el CRM no esta configurado")
		return false
	}
	return true
}

// Contactos lista los contactos con su contexto comercial.
func (c *ControladorCRM) Contactos(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	q := r.URL.Query()
	filtro := servicios.FiltroContactos{
		Busqueda:   q.Get("busqueda"),
		Empresa:    q.Get("empresa"),
		Etiqueta:   q.Get("etiqueta"),
		SinLeer:    q.Get("sinLeer") == "1" || q.Get("sinLeer") == "true",
		OptOut:     q.Get("optOut") == "1" || q.Get("optOut") == "true",
		ConEmpresa: q.Get("conEmpresa") == "1" || q.Get("conEmpresa") == "true",
	}
	if limite, err := strconv.Atoi(q.Get("limite")); err == nil {
		filtro.Limite = limite
	}
	if offset, err := strconv.Atoi(q.Get("offset")); err == nil {
		filtro.Offset = offset
	}
	listado, err := c.CRM.Contactos(r.Context(), filtro)
	if err != nil {
		responderErrorCRM(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, listado)
}

// Empresas lista las empresas del dueño.
func (c *ControladorCRM) Empresas(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	empresas, err := c.CRM.Empresas(r.Context(), r.URL.Query().Get("busqueda"))
	if err != nil {
		responderErrorCRM(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"empresas": empresas})
}

// CrearEmpresa da de alta una empresa.
func (c *ControladorCRM) CrearEmpresa(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Nombre         string         `json:"nombre"`
		Identificacion string         `json:"identificacion"`
		Sector         string         `json:"sector"`
		Telefono       string         `json:"telefono"`
		Notas          string         `json:"notas"`
		Campos         map[string]any `json:"campos"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	empresa, err := c.CRM.CrearEmpresa(r.Context(), entrada.Nombre, entrada.Identificacion,
		entrada.Sector, entrada.Telefono, entrada.Notas, entrada.Campos)
	if err != nil {
		responderErrorCRM(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, empresa)
}

// EditarEmpresa cambia los campos indicados de una empresa.
func (c *ControladorCRM) EditarEmpresa(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Nombre         *string        `json:"nombre"`
		Identificacion *string        `json:"identificacion"`
		Sector         *string        `json:"sector"`
		Telefono       *string        `json:"telefono"`
		Notas          *string        `json:"notas"`
		Campos         map[string]any `json:"campos"`
		Archivada      *bool          `json:"archivada"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	empresa, err := c.CRM.ActualizarEmpresa(r.Context(), chi.URLParam(r, "id"), repositorios.CambioEmpresa{
		Nombre:         entrada.Nombre,
		Identificacion: entrada.Identificacion,
		Sector:         entrada.Sector,
		Telefono:       entrada.Telefono,
		Notas:          entrada.Notas,
		Campos:         entrada.Campos,
		Archivada:      entrada.Archivada,
	})
	if err != nil {
		responderErrorCRM(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, empresa)
}

// ContactosDeEmpresa lista los contactos de una empresa.
func (c *ControladorCRM) ContactosDeEmpresa(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	contactos, err := c.CRM.ContactosDeEmpresa(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		responderErrorCRM(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"contactos": contactos})
}

// AsignarEmpresa pone o quita la empresa de un contacto.
func (c *ControladorCRM) AsignarEmpresa(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		EmpresaID string `json:"empresaId"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	if err := c.CRM.AsignarEmpresa(r.Context(), jidDeRuta(r), entrada.EmpresaID); err != nil {
		responderErrorCRM(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// VistaImportacion muestra qué se importaría de un CSV, sin escribir nada.
func (c *ControladorCRM) VistaImportacion(w http.ResponseWriter, r *http.Request) {
	var entrada struct {
		Contenido string `json:"contenido"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	importador, err := c.importador()
	if err != nil {
		escribirError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	vista, err := importador.Vista(r.Context(), []byte(entrada.Contenido))
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, vista)
}

// Importar escribe los contactos del CSV que no estén repetidos.
func (c *ControladorCRM) Importar(w http.ResponseWriter, r *http.Request) {
	var entrada struct {
		Contenido string `json:"contenido"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	importador, err := c.importador()
	if err != nil {
		escribirError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	resultado, err := importador.Importar(r.Context(), []byte(entrada.Contenido))
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, resultado)
}

// importador arma el importador con el repositorio de contactos.
func (c *ControladorCRM) importador() (*servicios.ImportadorCSV, error) {
	if c.RepoContactos == nil {
		return nil, errors.New("no hay repositorio de contactos")
	}
	return &servicios.ImportadorCSV{Repo: c.RepoContactos}, nil
}

// responderErrorCRM traduce los errores del CRM a códigos HTTP.
func responderErrorCRM(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrNombreEmpresaVacio),
		errors.Is(err, servicios.ErrEmpresaRepetida):
		escribirError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, servicios.ErrEmpresaNoEncontrada),
		errors.Is(err, repositorios.ErrContactoNoExiste):
		escribirError(w, http.StatusNotFound, err.Error())
	default:
		escribirError(w, http.StatusInternalServerError, "no pude completar la operacion")
	}
}
