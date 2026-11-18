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

func (b *BufferQR) Obtener(vigencia time.Duration) (string, bool) {
	codigo, _, listo := b.ObtenerDetalle(vigencia)
	return codigo, listo
}

func (b *BufferQR) ObtenerDetalle(vigencia time.Duration) (string, time.Time, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.codigo == "" {
		return "", time.Time{}, false
	}
	if time.Since(b.momento) > vigencia {
		return "", time.Time{}, false
	}
	return b.codigo, b.momento, true
}

func (b *BufferQR) Limpiar() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.codigo = ""
}
