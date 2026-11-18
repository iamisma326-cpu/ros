package modelos

import "time"

type Media struct {
	ID         int64
	MsgID      string
	ChatJID    string
	Tipo       string
	MIME       string
	Nombre     string
	Tamano     int64
	Contenido  []byte
	Descargado *time.Time
	Creado     time.Time
}

func (m Media) DescargadoYa() bool { return m.Contenido != nil }
