package controladores

import (
	"net/url"
	"testing"
)

func TestConsultaDeBusquedaSeCodifica(t *testing.T) {
	q := url.Values{"q": []string{"café sin azúcar"}}.Encode()
	if q != "q=caf%C3%A9+sin+az%C3%BAcar" {
		t.Fatalf("codificado: %q", q)
	}
}
