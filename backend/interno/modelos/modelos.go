package modelos

import "time"

type ConexionDeModelo struct {
	ID          string
	OwnerID     string
	Provider    string
	Method      string
	Etiqueta    string
	BaseURL     string
	ClaveFinal  string
	Modelos     []byte
	BovedaID    string
	UltimoError string
	Creada      time.Time
}

type SeleccionDeModelo struct {
	ConexionID string
	ModeloID   string
	Esfuerzo   string
}
