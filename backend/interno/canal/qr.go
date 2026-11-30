package canal

import (
	"sync"
	"time"
)

// BufferQR guarda el ultimo codigo QR y hasta cuando sirve.
//
// No se inventa la vigencia: WhatsApp manda el primer codigo con 60 segundos y
// los siguientes con 20. Guardar un TTL fijo hacia que la interfaz escondiera
// codigos que todavia servian y mostrara otros ya vencidos.
type BufferQR struct {
	mu      sync.RWMutex
	codigo  string
	momento time.Time
	expira  time.Time
}

func NuevoBufferQR() *BufferQR { return &BufferQR{} }

func (b *BufferQR) Guardar(codigo string, vigencia time.Duration) error {
	if vigencia <= 0 {
		vigencia = 20 * time.Second
	}
	// un segundo de margen: el telefono tarda en leer y confirmar, y un
	// codigo vencido en la ultima decima se ve como «no funciona».
	if vigencia > time.Second {
		vigencia -= time.Second
	}
	ahora := time.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.codigo = codigo
	b.momento = ahora
	b.expira = ahora.Add(vigencia)
	return nil
}

// ObtenerDetalle devuelve el codigo vigente con cuando se genero y cuando
// vence. Si ya vencio no lo devuelve: escanearlo solo puede fallar.
func (b *BufferQR) ObtenerDetalle() (string, time.Time, time.Time, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.codigo == "" || !time.Now().Before(b.expira) {
		return "", time.Time{}, time.Time{}, false
	}
	return b.codigo, b.momento, b.expira, true
}

func (b *BufferQR) Limpiar() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.codigo = ""
	b.momento = time.Time{}
	b.expira = time.Time{}
}
