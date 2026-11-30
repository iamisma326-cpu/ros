package canal

import (
	"testing"
	"time"
)

func TestBufferQRRespetaLaVigenciaDeWhatsApp(t *testing.T) {
	casos := []struct {
		nombre   string
		vigencia time.Duration
		querido  time.Duration
	}{
		{"primer codigo", 60 * time.Second, 59 * time.Second},
		{"codigos siguientes", 20 * time.Second, 19 * time.Second},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			b := NuevoBufferQR()
			if err := b.Guardar("2@codigo", caso.vigencia); err != nil {
				t.Fatal(err)
			}
			codigo, momento, expira, hay := b.ObtenerDetalle()
			if !hay || codigo != "2@codigo" {
				t.Fatalf("codigo=%q hay=%v", codigo, hay)
			}
			// sin el margen de un segundo, la interfaz mostraria un codigo
			// que WhatsApp ya no acepta.
			if vida := expira.Sub(momento); vida != caso.querido {
				t.Fatalf("vida=%v, queria %v", vida, caso.querido)
			}
		})
	}
}

func TestBufferQRNoDevuelveUnCodigoVencido(t *testing.T) {
	b := NuevoBufferQR()
	if err := b.Guardar("2@viejo", 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	if codigo, _, _, hay := b.ObtenerDetalle(); hay || codigo != "" {
		t.Fatalf("devolvio un QR vencido: codigo=%q hay=%v", codigo, hay)
	}
}
