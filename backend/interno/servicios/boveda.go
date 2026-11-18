package servicios

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

var ErrBovedaSinClave = errors.New("la boveda no tiene clave")

const TamanioClave = 32

type Boveda struct {
	clave []byte
}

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

func (b *Boveda) Configurada() bool {
	return b != nil && len(b.clave) == TamanioClave
}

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
	return gcm.Seal(nonce, nonce, claro, nil), nil
}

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
