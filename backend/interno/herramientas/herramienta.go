// herramientas: lo que el agente puede hacer.
//
// una herramienta declara su esquema y su ejecutor. el bucle no sabe que hay
// detras de cada una, y añadir una no obliga a tocar el bucle.
package herramientas

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"crm-wa/backend/interno/servicios"
)

// Herramienta es una capacidad del agente.
type Herramienta struct {
	Nombre      string
	Descripcion string
	// esquema json de los parametros, en formato json-schema
	Esquema map[string]any
	// Ejecutar recibe los argumentos en crudo tal como los mando el modelo.
	// Devolver un error no rompe el turno: se le cuenta al modelo para que
	// decida otra cosa.
	Ejecutar func(ctx context.Context, args json.RawMessage) (string, error)
}

// Registro junta las herramientas disponibles.
type Registro struct {
	mu        sync.RWMutex
	porNombre map[string]Herramienta
	orden     []string
	// dirHabilidades es donde viven los SKILL.md
	dirHabilidades string
}

// NuevoRegistro crea un registro vacio.
func NuevoRegistro() *Registro {
	return &Registro{porNombre: make(map[string]Herramienta)}
}

// ConCatalogo fija el directorio de habilidades del registro.
func (r *Registro) ConCatalogo(dir string) *Registro {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dirHabilidades = dir
	return r
}

// Registrar añade una herramienta. registrar dos veces el mismo nombre gana
// la ultima: es lo que permite sobreescribir en tests.
func (r *Registro) Registrar(h Herramienta) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, existe := r.porNombre[h.Nombre]; !existe {
		r.orden = append(r.orden, h.Nombre)
	}
	r.porNombre[h.Nombre] = h
}

// Buscar devuelve una herramienta por nombre.
func (r *Registro) Buscar(nombre string) (Herramienta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h, ok := r.porNombre[nombre]
	return h, ok
}

// Definiciones devuelve lo que se le manda al modelo. van ordenadas por
// nombre para que dos turnos con las mismas herramientas manden el mismo
// prompt: un orden cambiante ensucia la cache del modelo.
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

// Ejecutar corre una herramienta por nombre y devuelve su texto.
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

// Nombres lista las herramientas que hay, para el arranque y para /api/estado.
func (r *Registro) Nombres() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	nombres := append([]string(nil), r.orden...)
	sort.Strings(nombres)
	return nombres
}
