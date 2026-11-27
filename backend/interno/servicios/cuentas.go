package servicios

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Las cuentas de canal.
//
// Cada conversación pertenece a la cuenta por la que entró. Con una sola
// sesión de WhatsApp parece un detalle; el día que hay dos números es lo único
// que permite saber de dónde salió un chat y por dónde hay que contestar.

// Proveedores que existen. Se repiten aquí y no se derivan del canal para que
// la validación falle al crear y no al mandar.
var ProveedoresDeCuenta = map[string]string{
	"whatsapp": "WhatsApp (QR)",
	"meta":     "WhatsApp oficial (Meta)",
	"telegram": "Telegram",
	"web":      "Web",
}

type ServicioCuentas struct {
	Repo    *repositorios.RepoCuentas
	OwnerID string
}

func NuevoServicioCuentas(repo *repositorios.RepoCuentas, ownerID string) *ServicioCuentas {
	return &ServicioCuentas{Repo: repo, OwnerID: ownerID}
}

func (s *ServicioCuentas) Listar(ctx context.Context) ([]repositorios.CuentaDeCanal, error) {
	if s == nil || s.Repo == nil {
		return nil, errors.New("no hay registro de cuentas")
	}
	return s.Repo.Listar(ctx, s.OwnerID)
}

func (s *ServicioCuentas) Crear(ctx context.Context, proveedor, nombre, telefono,
	identificador string) (repositorios.CuentaDeCanal, error) {

	proveedor = strings.ToLower(strings.TrimSpace(proveedor))
	if _, ok := ProveedoresDeCuenta[proveedor]; !ok {
		return repositorios.CuentaDeCanal{}, errors.New("ese proveedor no existe")
	}
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return repositorios.CuentaDeCanal{}, errors.New("la cuenta necesita un nombre")
	}
	if s == nil || s.Repo == nil {
		return repositorios.CuentaDeCanal{}, errors.New("no hay registro de cuentas")
	}
	return s.Repo.Crear(ctx, repositorios.CuentaDeCanal{
		OwnerID: s.OwnerID, Proveedor: proveedor, Nombre: nombre,
		Telefono:      strings.TrimSpace(telefono),
		Identificador: strings.TrimSpace(identificador), Estado: "conectada",
	})
}

func (s *ServicioCuentas) Borrar(ctx context.Context, id int64) error {
	return s.Repo.Borrar(ctx, s.OwnerID, id)
}

// Asignar liga el chat a la cuenta de su proveedor.
//
// Crea la cuenta si no existe, con el nombre del proveedor. Es a propósito: la
// alternativa es que el dueño tenga que dar de alta a mano el número por el que
// ya le están escribiendo, y una pantalla vacía no dice la verdad —ya hay una
// cuenta trabajando—.
func (s *ServicioCuentas) Asignar(ctx context.Context, chatJID string) error {
	if s == nil || s.Repo == nil {
		return nil
	}
	proveedor := proveedorDelChat(chatJID)
	if proveedor == "" {
		return nil
	}
	cuenta, err := s.Repo.PorProveedor(ctx, s.OwnerID, proveedor)
	if errors.Is(err, repositorios.ErrCuentaNoExiste) {
		cuenta, err = s.Repo.Crear(ctx, repositorios.CuentaDeCanal{
			OwnerID: s.OwnerID, Proveedor: proveedor,
			Nombre: ProveedoresDeCuenta[proveedor], Estado: "conectada",
		})
	}
	if err != nil {
		return err
	}
	if err := s.Repo.AsignarCuenta(ctx, chatJID, cuenta.ID); err != nil {
		slog.Warn("no pude ligar el chat a su cuenta", "chat", chatJID, "cuenta", cuenta.ID, "error", err)
		return err
	}
	return nil
}

// proveedorDelChat traduce el canal del jid al proveedor de cuenta.
func proveedorDelChat(chatJID string) string {
	switch repositorios.CanalDeJID(chatJID) {
	case modelos.CanalTelegram:
		return "telegram"
	case modelos.CanalWhatsApp:
		return "whatsapp"
	case modelos.CanalWeb:
		return "web"
	}
	return ""
}
