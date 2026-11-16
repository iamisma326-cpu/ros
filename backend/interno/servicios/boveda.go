// la boveda minima: cifrado aes-256-gcm, sin gestion.
//
// la usa la fase 7 para los tokens oauth. tarjetas, totp y el resto de la
// boveda siguen en la fase 5.7: aqui solo se guardan tokens de apps.
//
// el formato es nonce(12) || ciphertext || tag(16), el mismo que nod, para
// poder migrar blobs sin volver a cifrarlos.
package servicios

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

// ErrBovedaSinClave se devuelve cuando no hay clave configurada.
var ErrBovedaSinClave = errors.New("la boveda no tiene clave")

// TamanioClave es lo que exige aes-256.
const TamanioClave = 32

// Boveda cifra y descifra blobs con una clave de 32 bytes.
type Boveda struct {
	clave []byte
}

// NuevaBoveda arma la boveda desde una clave en base64.
//
// la clave sale de BOVEDA_CLAVE. si se pierde, todas las integraciones se
// reconectan: no hay recuperacion, y es mejor que el sistema arranque sin
// boveda a que se lo invente, por eso el error es explicito.
func NuevaBoveda(claveBase64 string) (*Boveda, error) {
	if claveBase64 == "" {
		return nil, ErrBovedaSinClave
	}
	clave, err := base64.StdEncoding.DecodeString(claveBase64)
	if err != nil {
		return nil, fmt.Errorf("BOVEDA_CLAVE no es base64 valido: %w", err)
	}
	if len(clave) != TamanioClave {
		return nil, fmt.Errorf("BOVEDA_CLAVE tiene %d bytes y hacen falta %d",
			len(clave), TamanioClave)
	}
	return &Boveda{clave: clave}, nil
}

// Configurada dice si se puede usar.
func (b *Boveda) Configurada() bool {
	return b != nil && len(b.clave) == TamanioClave
}

// Sellar cifra un texto claro.
//
// el nonce va delante del ciphertext porque es lo unico que hace falta para
// descifrar; guardarlo aparte obligaria a una columna mas sin ganar nada.
func (b *Boveda) Sellar(claro []byte) ([]byte, error) {
	if !b.Configurada() {
		return nil, ErrBovedaSinClave
	}
	bloque, err := aes.NewCipher(b.clave)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("no pude generar nonce: %w", err)
	}
	// Seal con dst=nonce deja el nonce delante del ciphertext
	return gcm.Seal(nonce, nonce, claro, nil), nil
}

// Abrir descifra lo que devolvio Sellar.
//
// un blob manipulado (o cifrado con otra clave) falla aqui: es lo que se
// quiere, porque el gcm detecta cualquier cambio de un solo byte.
func (b *Boveda) Abrir(blob []byte) ([]byte, error) {
	if !b.Configurada() {
		return nil, ErrBovedaSinClave
	}
	bloque, err := aes.NewCipher(b.clave)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, err
	}

	if len(blob) < gcm.NonceSize() {
		return nil, errors.New("el blob es mas corto que el nonce")
	}
	nonce, cifrado := blob[:gcm.NonceSize()], blob[gcm.NonceSize():]
	claro, err := gcm.Open(nil, nonce, cifrado, nil)
	if err != nil {
		return nil, fmt.Errorf("no pude descifrar (clave distinta o blob alterado): %w", err)
	}
	return claro, nil
}
