package servicios

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"

	"ros/backend/interno/repositorios"
)

// La importación de contactos desde un CSV.
//
// El archivo se lee dos veces: primero para teachingle qué va a pasar (vista
// previa) y después para hacerlo. La vista previa es obligatoria: importar a
// ciegas une personas que no se parecen en nada, y el daño se ve después, cuando
// ya no se sabe qué fila fue la culpable.
//
// Las columnas se reconocen por nombre y da igual el orden. Los nombres
// admiten acentos: «número» y «numero» valen lo mismo.

var (
	ErrImportacionVacia   = errors.New("el archivo no tiene filas de datos")
	ErrImportacionColumna = errors.New("el archivo necesita al menos una columna de teléfono")
)

// FilaImportada es una fila del CSV ya interpretada.
type FilaImportada struct {
	Linea        int      `json:"linea"`
	Nombre       string   `json:"nombre"`
	Telefono     string   `json:"telefono"`
	Empresa      string   `json:"empresa"`
	Notas        string   `json:"notas"`
	Correo       string   `json:"correo"`
	Nuevo        bool     `json:"nuevo"`
	Duplicado    bool     `json:"duplicado"`
	Problema     string   `json:"problema"`
	Contacto     string   `json:"contacto"`
	Existente    string   `json:"existente"`
	Advertencias []string `json:"advertencias"`
}

// VistaImportacion es lo que se le enseña a la persona antes de importar.
type VistaImportacion struct {
	Columnas  []string        `json:"columnas"`
	Filas     []FilaImportada `json:"filas"`
	Nuevas    int             `json:"nuevas"`
	Repetidas int             `json:"repetidas"`
	ConError  int             `json:"conError"`
}

// ImportadorCSV lee contactos de un CSV y los pasa al repositorio.
type ImportadorCSV struct {
	Repo *repositorios.RepoContactos
}

// Vista previa: qué se importaría y qué está mal. No escribe nada.
func (i *ImportadorCSV) Vista(ctx context.Context, contenido []byte) (VistaImportacion, error) {
	tabla, columnas, err := leerCSV(contenido)
	if err != nil {
		return VistaImportacion{}, err
	}
	if len(tabla) == 0 {
		return VistaImportacion{}, ErrImportacionVacia
	}

	posiciones := mapearColumnas(columnas)
	if posiciones.telefono < 0 && posiciones.nombre < 0 {
		return VistaImportacion{}, ErrImportacionColumna
	}

	vista := VistaImportacion{Columnas: columnas, Filas: []FilaImportada{}}
	vistos := map[string]int{} // teléfono normalizado -> línea del archivo

	for indice, fila := range tabla {
		linea := indice + 2 // la línea 1 es el encabezado
		entrada := FilaImportada{
			Linea:    linea,
			Nombre:   strings.TrimSpace(celda(fila, posiciones.nombre)),
			Telefono: strings.TrimSpace(celda(fila, posiciones.telefono)),
			Empresa:  strings.TrimSpace(celda(fila, posiciones.empresa)),
			Notas:    strings.TrimSpace(celda(fila, posiciones.notas)),
			Correo:   strings.TrimSpace(celda(fila, posiciones.correo)),
		}
		if posiciones.telefono >= 0 && entrada.Telefono != "" {
			entrada.Telefono = normalizarTelefono(entrada.Telefono)
		}
		if entrada.Telefono == "" && entrada.Nombre == "" {
			entrada.Problema = "La fila no tiene nombre ni teléfono."
			vista.ConError++
			vista.Filas = append(vista.Filas, entrada)
			continue
		}
		if entrada.Telefono == "" {
			entrada.Problema = "Falta el teléfono."
			vista.ConError++
			vista.Filas = append(vista.Filas, entrada)
			continue
		}
		if !telefonoValido(entrada.Telefono) {
			entrada.Problema = "El teléfono no parece un número válido."
			vista.ConError++
			vista.Filas = append(vista.Filas, entrada)
			continue
		}

		// Duplicado dentro del mismo archivo.
		if anterior, ok := vistos[entrada.Telefono]; ok {
			entrada.Duplicado = true
			entrada.Existente = fmt.Sprintf("Línea %d", anterior)
			vista.Repetidas++
			vista.Filas = append(vista.Filas, entrada)
			continue
		}
		vistos[entrada.Telefono] = linea

		// Duplicado contra lo que ya hay en la base.
		existente, hay, err := i.Repo.PorTelefono(ctx, entrada.Telefono)
		if err != nil {
			return VistaImportacion{}, err
		}
		if hay {
			entrada.Duplicado = true
			entrada.Existente = existente.Nombre
			if existente.Nombre == "" {
				entrada.Existente = existente.Numero
			}
			vista.Repetidas++
		}
		if !entrada.Duplicado {
			entrada.Nuevo = true
			vista.Nuevas++
			if entrada.Empresa != "" {
				entrada.Advertencias = append(entrada.Advertencias,
					"La empresa se asigna después: primero hay que crearla.")
			}
		}
		vista.Filas = append(vista.Filas, entrada)
	}
	return vista, nil
}

// Importar escribe las filas que no están repetidas. Las repetidas se saltan y
// se avisa de ellas, para que nadie crea dos veces el mismo contacto.
func (i *ImportadorCSV) Importar(ctx context.Context, contenido []byte) (ImportacionResultado, error) {
	vista, err := i.Vista(ctx, contenido)
	if err != nil {
		return ImportacionResultado{}, err
	}
	resultado := ImportacionResultado{Vista: vista, Importados: []string{}, Saltados: []string{}}
	for _, fila := range vista.Filas {
		if fila.Problema != "" {
			resultado.Saltados = append(resultado.Saltados, fmt.Sprintf("Línea %d: %s", fila.Linea, fila.Problema))
			continue
		}
		if fila.Duplicado {
			resultado.Saltados = append(resultado.Saltados,
				fmt.Sprintf("Línea %d: ya existe (%s)", fila.Linea, fila.Existente))
			continue
		}
		campos := map[string]any{}
		if fila.Correo != "" {
			campos["correo"] = fila.Correo
		}
		if fila.Empresa != "" {
			campos["empresa"] = fila.Empresa
		}
		contacto, err := i.Repo.Asegurar(ctx, jidDeTelefono(fila.Telefono))
		if err != nil {
			resultado.Saltados = append(resultado.Saltados, fmt.Sprintf("Línea %d: %s", fila.Linea, err.Error()))
			continue
		}
		cambios := repositorios.CambioContacto{
			Nombre: &fila.Nombre,
			Numero: &fila.Telefono,
		}
		if fila.Notas != "" {
			cambios.Notas = &fila.Notas
		}
		if len(campos) > 0 {
			cambios.Campos = campos
		}
		if _, err := i.Repo.Actualizar(ctx, contacto.JID, cambios); err != nil {
			resultado.Saltados = append(resultado.Saltados, fmt.Sprintf("Línea %d: %s", fila.Linea, err.Error()))
			continue
		}
		resultado.Importados = append(resultado.Importados, fila.Nombre)
		if fila.Nombre == "" {
			resultado.Importados[len(resultado.Importados)-1] = fila.Telefono
		}
	}
	resultado.Total = len(resultado.Importados)
	return resultado, nil
}

// ImportacionResultado es lo que vuelve después de importar de verdad.
type ImportacionResultado struct {
	Vista      VistaImportacion `json:"vista"`
	Total      int              `json:"total"`
	Importados []string         `json:"importados"`
	Saltados   []string         `json:"saltados"`
}

// posiciones son los índices de cada columna reconocida.
type posiciones struct {
	nombre   int
	telefono int
	empresa  int
	notas    int
	correo   int
}

// mapearColumnas reconoce las cabeceras sin importar el orden ni los acentos.
//
// Las cabeceras se comparan por dentro, no enteras: en la vida real nadie
// escribe «telefono» cuando puede escribir «Número de teléfono» o «tel. de
// contacto». El orden de las comprobaciones importa: gana la más específica.
func mapearColumnas(columnas []string) posiciones {
	p := posiciones{nombre: -1, telefono: -1, empresa: -1, notas: -1, correo: -1}
	for indice, columna := range columnas {
		clave := sinAcentos(strings.ToLower(strings.TrimSpace(columna)))
		clave = strings.ReplaceAll(clave, " ", "_")
		clave = strings.ReplaceAll(clave, "-", "_")
		switch {
		case contieneAlguna(clave, "telefono", "numero", "phone", "whatsapp", "celular", "movil", "tel"):
			if p.telefono < 0 {
				p.telefono = indice
			}
		case contieneAlguna(clave, "correo", "email", "mail"):
			if p.correo < 0 {
				p.correo = indice
			}
		case contieneAlguna(clave, "nota", "notes"):
			if p.notas < 0 {
				p.notas = indice
			}
		case contieneAlguna(clave, "empresa", "company", "organizacion", "razon"):
			if p.empresa < 0 {
				p.empresa = indice
			}
		case contieneAlguna(clave, "nombre", "name", "contacto"):
			if p.nombre < 0 {
				p.nombre = indice
			}
		}
	}
	return p
}

// contieneAlguna dice si el texto tiene alguna de las palabras.
func contieneAlguna(texto string, palabras ...string) bool {
	for _, palabra := range palabras {
		if strings.Contains(texto, palabra) {
			return true
		}
	}
	return false
}

// leerCSV lee el archivo y acepta separador coma o punto y coma.
//
// El separador se decide mirando lo que dice la primera línea: un CSV con
// punto y coma leído como si fuera de comas da una sola columna, no un error,
// y sin fijarse en eso el archivo entraría entero como una columna llamada
// «nombre;telefono» y no se importaría nada.
func leerCSV(contenido []byte) ([][]string, []string, error) {
	texto := strings.TrimPrefix(string(contenido), "\xEF\xBB\xBF")
	separadores := []rune{',', ';'}
	if !strings.Contains(strings.SplitN(texto, "\n", 2)[0], ";") {
		separadores = []rune{','}
	}
	var ultimoError error
	for _, separador := range separadores {
		lector := csv.NewReader(strings.NewReader(texto))
		lector.Comma = separador
		lector.FieldsPerRecord = -1
		lector.TrimLeadingSpace = true
		tabla, err := lector.ReadAll()
		if err != nil {
			ultimoError = err
			continue
		}
		if len(tabla) == 0 {
			return nil, nil, ErrImportacionVacia
		}
		if len(tabla[0]) < 2 && separador == ',' && strings.Contains(texto, ";") {
			// El archivo apuntaba a punto y coma: se reintenta.
			ultimoError = nil
			continue
		}
		return tabla[1:], tabla[0], nil
	}
	if ultimoError != nil {
		return nil, nil, fmt.Errorf("no pude leer el CSV: %w", ultimoError)
	}
	return nil, nil, ErrImportacionVacia
}

// celda devuelve el valor de una columna, o vacío si no existe.
func celda(fila []string, indice int) string {
	if indice < 0 || indice >= len(fila) {
		return ""
	}
	return fila[indice]
}

// normalizarTelefono deja el número con dígitos y un «+» delante.
func normalizarTelefono(telefono string) string {
	digitos := ""
	for _, caracter := range telefono {
		if caracter >= '0' && caracter <= '9' {
			digitos += string(caracter)
		}
	}
	if digitos == "" {
		return ""
	}
	return "+" + digitos
}

// telefonoValido acepta entre 8 y 15 dígitos, que es lo que da WhatsApp.
func telefonoValido(telefono string) bool {
	digitos := strings.TrimPrefix(telefono, "+")
	if len(digitos) < 8 || len(digitos) > 15 {
		return false
	}
	for _, caracter := range digitos {
		if caracter < '0' || caracter > '9' {
			return false
		}
	}
	return true
}

// jidDeTelefono arma el jid que usa la base de contactos.
func jidDeTelefono(telefono string) string {
	return strings.TrimPrefix(telefono, "+") + "@s.whatsapp.net"
}

// sinAcentos quita los acentos para comparar cabeceras.
func sinAcentos(texto string) string {
	tabla := map[rune]rune{
		'á': 'a', 'é': 'e', 'í': 'i', 'ó': 'o', 'ú': 'u', 'ü': 'u',
		'Á': 'A', 'É': 'E', 'Í': 'I', 'Ó': 'O', 'Ú': 'U', 'Ü': 'U', 'ñ': 'n', 'Ñ': 'N',
	}
	salida := strings.Map(func(r rune) rune {
		if reemplazo, ok := tabla[r]; ok {
			return reemplazo
		}
		return r
	}, texto)
	return salida
}
