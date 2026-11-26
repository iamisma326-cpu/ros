package transportes

import (
	"encoding/binary"
	"testing"
)

func paginaOgg(granule uint64) []byte {
	pagina := make([]byte, 28)
	copy(pagina, "OggS")
	binary.LittleEndian.PutUint64(pagina[6:14], granule)
	pagina[26] = 1 // un segmento
	pagina[27] = 1 // de un byte
	return append(pagina, 0)
}

func TestLaDuracionSaleDelUltimoGranule(t *testing.T) {
	datos := append(paginaOgg(^uint64(0)), paginaOgg(96000)...)
	if segundos := segundosDeOgg(datos); segundos != 2 {
		t.Fatalf("esperaba 2 segundos, obtuve %d", segundos)
	}
}

func TestSinOggLaDuracionEsCero(t *testing.T) {
	if segundos := segundosDeOgg([]byte("no soy audio")); segundos != 0 {
		t.Fatalf("esperaba 0, obtuve %d", segundos)
	}
}
