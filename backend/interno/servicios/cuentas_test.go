package servicios

import (
	"context"
	"testing"

	"ros/backend/interno/repositorios"
)

// Las cuentas de canal: qué proveedor toca según por dónde entró el chat.

func TestElProveedorSaleDelChat(t *testing.T) {
	casos := map[string]string{
		"51999888777@s.whatsapp.net": "whatsapp",
		"123456@lid":                 "whatsapp",
		"telegram:555":               "telegram",
		"web:dueno":                  "web",
	}
	for chat, quiero := range casos {
		if got := proveedorDelChat(chat); got != quiero {
			t.Errorf("proveedorDelChat(%q) = %q, quiero %q", chat, got, quiero)
		}
	}
}

func TestCrearCuentaValidaLoMinimo(t *testing.T) {
	servicio := NuevoServicioCuentas(nil, "dueno")
	ctx := context.Background()

	if _, err := servicio.Crear(ctx, "inventado", "Prueba", "", ""); err == nil {
		t.Error("un proveedor que no existe no puede pasar")
	}
	if _, err := servicio.Crear(ctx, "whatsapp", "   ", "", ""); err == nil {
		t.Error("sin nombre no hay cuenta")
	}
	if _, err := servicio.Listar(ctx); err == nil {
		t.Error("sin repositorio la lista tiene que decirlo, no devolver vacío")
	}
}

func TestAsignarSinRepositorioNoRompe(t *testing.T) {
	// la ingesta llama a Asignar siempre; si no hay registro de cuentas, tiene
	// que ser un no-op y no un pánico
	var servicio *ServicioCuentas
	if err := servicio.Asignar(context.Background(), "51999@s.whatsapp.net"); err != nil {
		t.Errorf("un servicio nulo no puede fallar: %v", err)
	}
	servicio = NuevoServicioCuentas(nil, "dueno")
	if err := servicio.Asignar(context.Background(), "51999@s.whatsapp.net"); err != nil {
		t.Errorf("sin repositorio no se asigna nada y no se rompe: %v", err)
	}
}

var _ = repositorios.ErrCuentaNoExiste
