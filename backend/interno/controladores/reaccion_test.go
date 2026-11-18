package controladores

import "testing"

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
