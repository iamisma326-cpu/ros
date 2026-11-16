package controladores

import "testing"

// la lista tiene que ser la misma que web/src/lib/reactions.ts. si alguien
// añade un emoji en la interfaz y no aquí, el clic da 400.
func TestReaccionesPermitidas(t *testing.T) {
	for _, ok := range []string{"👍", "👎", "❤️", "😂", "🎉", "😮", "🙏"} {
		if !reaccionPermitida(ok) {
			t.Errorf("%q deberia estar permitida", ok)
		}
	}
	for _, mal := range []string{"", "hola", "🔥", "👍👍"} {
		if reaccionPermitida(mal) {
			t.Errorf("%q no deberia estar permitida", mal)
		}
	}
}
