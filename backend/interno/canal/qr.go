// buffer del QR en memoria. el frontend pide el codigo por JSON y lo dibuja;
// no hace falta guardarlo en la base porque vive segundos.
package canal

import (
	"sync"
	"time"
)

type BufferQR struct {
	mu      sync.RWMutex
	codigo  string
	momento time.Time
}

func NuevoBufferQR() *BufferQR { return &BufferQR{} }

func (b *BufferQR) Guardar(codigo string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.codigo = codigo
	b.momento = time.Now()
	return nil
}

// Obtener devuelve el codigo vigente y si sigue fresco.
func (b *BufferQR) Obtener(vigencia time.Duration) (string, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.codigo == "" {
		return "", false
	}
	if time.Since(b.momento) > vigencia {
		return "", false
	}
	return b.codigo, true
}

func (b *BufferQR) Limpiar() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.codigo = ""
}
