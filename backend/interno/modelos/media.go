// modelo de un adjunto. sin dependencias: ni base ni whatsapp.
package modelos

import "time"

// Media es la metadata de un archivo que llego por whatsapp.
//
// Contenido va aparte y puede ser nil: significa "no descargado todavia". esa
// distincion es la que permite que una foto que nadie abre no ocupe espacio.
type Media struct {
	ID         int64
	MsgID      string
	ChatJID    string
	Tipo       string // imagen | video | audio | documento | sticker
	MIME       string
	Nombre     string
	Tamano     int64 // lo que dice whatsapp, sin descargar
	Contenido  []byte
	Descargado *time.Time
	Creado     time.Time
}

// DescargadoYa dice si los bytes ya estan en la base.
func (m Media) DescargadoYa() bool { return m.Contenido != nil }
