package servicios

import "sort"

// El vocabulario de la linea de tiempo: fuente UNICA, escritura y lectura.
//
// Es un mapa y no una lista de constantes sueltas por una razon concreta: la
// pantalla tiene que poder escribir "Cambio de etapa" sin conocer el codigo, y
// el codigo no puede inventar un tipo que la pantalla no sepa pintar. Un tipo
// nuevo sin etiqueta aqui lo caza el test (actividades_test.go), no el usuario.
//
// Deliberadamente SIN check en la base: un tipo viejo que no conocemos no debe
// reventar un insert. El vocabulario lo vigila Go, que ademas es el unico que
// escribe.

var TiposDeActividad = map[string]string{
	"negocio_creado":        "Negocio creado",
	"negocio_editado":       "Se editaron los datos",
	"etapa_cambiada":        "Cambio de etapa",
	"agente_corregido":      "Un humano deshizo un movimiento del agente",
	"nota":                  "Nota",
	"valor_cambiado":        "Cambio el valor",
	"contacto_vinculado":    "Se vinculo un contacto",
	"negocio_ganado":        "Se gano",
	"negocio_perdido":       "Se perdio",
	"mensaje_enviado":       "Mensaje enviado",
	"envio_vetado":          "Un envio se detuvo antes de salir",
	"seguimiento_iniciado":  "Empezo un seguimiento",
	"seguimiento_enviado":   "Salio un paso del seguimiento",
	"seguimiento_frenado":   "El seguimiento se detuvo solo",
	"seguimiento_pausado":   "Se pauso el seguimiento",
	"seguimiento_reanudado": "Se reanudo el seguimiento",
	"seguimiento_pospuesto": "Se pospuso el siguiente paso",
	"seguimiento_saltado":   "Se salto un paso del seguimiento",
	"seguimiento_terminado": "Se termino el seguimiento",
	"traspaso_humano":       "Se pidio intervencion humana",
}

// NombreDeActividad devuelve la etiqueta legible. Un tipo desconocido devuelve
// el codigo tal cual: es feo, pero decir la verdad es mejor que inventar un
// texto que oculte que algo escribio fuera del vocabulario.
func NombreDeActividad(tipo string) string {
	if etiqueta, ok := TiposDeActividad[tipo]; ok {
		return etiqueta
	}
	return tipo
}

func TipoDeActividadValido(tipo string) bool {
	_, ok := TiposDeActividad[tipo]
	return ok
}

// TiposDeActividadOrdenados sirve a la pantalla y al test: un orden estable
// evita que el mismo dato salga distinto en cada arranque.
func TiposDeActividadOrdenados() []string {
	salida := make([]string, 0, len(TiposDeActividad))
	for tipo := range TiposDeActividad {
		salida = append(salida, tipo)
	}
	sort.Strings(salida)
	return salida
}
