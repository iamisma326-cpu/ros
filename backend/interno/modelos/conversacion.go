package modelos

import "time"

type Conversacion struct {
	ID            int64
	ChatJID       string
	Titulo        string
	Archivada     bool
	Fijada        bool
	UltimoMensaje *time.Time
	NoLeidos      int
}
