package herramientas

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"ros/backend/interno/servicios"
)

type Herramienta struct {
	Nombre      string
	Descripcion string
	Esquema     map[string]any
	Ejecutar    func(ctx context.Context, args json.RawMessage) (string, error)
}

type Registro struct {
	mu             sync.RWMutex
	porNombre      map[string]Herramienta
	orden          []string
	dirHabilidades string
}

func NuevoRegistro() *Registro {
	return &Registro{porNombre: make(map[string]Herramienta)}
}

func (r *Registro) ConCatalogo(dir string) *Registro {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dirHabilidades = dir
	return r
}

func (r *Registro) Registrar(h Herramienta) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, existe := r.porNombre[h.Nombre]; !existe {
		r.orden = append(r.orden, h.Nombre)
	}
	r.porNombre[h.Nombre] = h
}

func (r *Registro) Buscar(nombre string) (Herramienta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h, ok := r.porNombre[nombre]
	return h, ok
}

func (r *Registro) Definiciones() []servicios.DefinicionHerramienta {
	r.mu.RLock()
	defer r.mu.RUnlock()

	nombres := append([]string(nil), r.orden...)
	sort.Strings(nombres)

	salida := make([]servicios.DefinicionHerramienta, 0, len(nombres))
	for _, n := range nombres {
		h := r.porNombre[n]
		salida = append(salida, servicios.DefinicionHerramienta{
			Nombre:      h.Nombre,
			Descripcion: h.Descripcion,
			Esquema:     h.Esquema,
		})
	}
	return salida
}

func (r *Registro) Ejecutar(ctx context.Context, nombre string, args json.RawMessage) (string, error) {
	if nombre == "" {
		return "", fmt.Errorf("no hay herramienta que ejecutar")
	}
	h, ok := r.Buscar(nombre)
	if !ok {
		return "", fmt.Errorf("no tengo una herramienta llamada %q", nombre)
	}
	if h.Ejecutar == nil {
		return "", fmt.Errorf("la herramienta %q no esta implementada", nombre)
	}
	return h.Ejecutar(ctx, args)
}

func (r *Registro) Nombres() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	nombres := append([]string(nil), r.orden...)
	sort.Strings(nombres)
	return nombres
}
