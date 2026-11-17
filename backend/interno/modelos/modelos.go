package modelos

import "time"

// ConexionDeModelo es un proveedor de modelo conectado desde la interfaz.
type ConexionDeModelo struct {
	ID         string
	OwnerID    string
	Provider   string
	Method     string
	Etiqueta   string
	BaseURL    string
	ClaveFinal string
	// Modelos es el catalogo ya resuelto, en el json que espera la interfaz
	Modelos     []byte
	BovedaID    string
	UltimoError string
	Creada      time.Time
}

// SeleccionDeModelo es la conexion y el modelo que usa el agente.
type SeleccionDeModelo struct {
	ConexionID string
	ModeloID   string
	Esfuerzo   string
}
