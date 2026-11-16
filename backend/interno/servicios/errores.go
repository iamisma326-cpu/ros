// errores compartidos de la capa de servicios. se declaran aqui para que los
// controladores puedan compararlos sin importar la implementacion.
package servicios

import "errors"

// ErrSinTransporte lo devuelve un servicio que necesita whatsapp y no lo tiene.
var ErrSinTransporte = errors.New("este transporte no permite la operacion")
