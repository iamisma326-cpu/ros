// modelo: solo datos, sin dependencias de la base ni de whatsapp
package modelos

import "time"

type Mensaje struct {
	ID          int64
	MsgID       string
	ChatJID     string
	AutorJID    string
	DesdeMi     bool
	Momento     time.Time
	Tipo        string
	Texto       string
	Caption     string
	CitaMsgID   string
	Reenviado   bool
	Efimero     bool
	OrigenDatos string
}
