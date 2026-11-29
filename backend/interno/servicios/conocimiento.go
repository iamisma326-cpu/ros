package servicios

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// El conocimiento de los agentes.
//
// Se indexa con full-text de Postgres, sin embeddings. El agente recibe los
// fragmentos que se parecen a lo que le preguntaron, numerados, y el prompt le
// dice que cite con ese número. Lo que no está en el conocimiento no se
// contesta «de memoria»: el prompt lo pide explícitamente.

var (
	// ErrFuenteVacia = una fuente sin texto no se puede indexar.
	ErrFuenteVacia = errors.New("la fuente no tiene contenido")
	// ErrFuenteMuyGrande = un texto enorme tarda y llena la base de fragmentos.
	ErrFuenteMuyGrande = errors.New("la fuente pasa del límite de 2 MB")
)

const (
	// Un fragmento de ~1200 caracteres entra en el prompt sin comerse el
	// presupuesto del historial, y es lo bastante largo para no cortar una
	// explicación por la mitad.
	tamanoFragmento = 1200
	// El solape evita que una respuesta quede partida entre dos fragmentos y
	// ninguno de los dos la contenga entera.
	solapeFragmento = 150
	limiteFuente    = 2 * 1024 * 1024
)

type ServicioConocimiento struct {
	Repo    *repositorios.RepoConocimiento
	OwnerID string
	// HTTP solo se usa para las fuentes de tipo url. nil = no se descargan.
	HTTP *http.Client
}

func NuevoServicioConocimiento(repo *repositorios.RepoConocimiento, ownerID string) *ServicioConocimiento {
	if ownerID == "" {
		ownerID = "dueno"
	}
	return &ServicioConocimiento{Repo: repo, OwnerID: ownerID}
}

// Listar devuelve las fuentes con su estado de indexación.
func (s *ServicioConocimiento) Listar(ctx context.Context) ([]modelos.FuenteDeConocimiento, error) {
	return s.Repo.Fuentes(ctx, s.OwnerID)
}

// Crear da de alta una fuente. No la indexa: eso es un paso aparte y visible,
// porque descargar una URL o trocear un PDF puede tardar y fallar.
func (s *ServicioConocimiento) Crear(ctx context.Context, nombre, tipo, url, contenido string) (modelos.FuenteDeConocimiento, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return modelos.FuenteDeConocimiento{}, errors.New("la fuente necesita un nombre")
	}
	switch tipo {
	case "", "texto", "faq":
		tipo = "texto"
	case "url":
		if strings.TrimSpace(url) == "" {
			return modelos.FuenteDeConocimiento{}, errors.New("una fuente de tipo url necesita la dirección")
		}
	default:
		return modelos.FuenteDeConocimiento{}, fmt.Errorf("%q no es un tipo de fuente", tipo)
	}
	return s.Repo.CrearFuente(ctx, modelos.FuenteDeConocimiento{
		OwnerID: s.OwnerID, Nombre: nombre, Tipo: tipo,
		URL: strings.TrimSpace(url), Contenido: contenido,
	})
}

// Indexar trocea la fuente y la deja citable. Es idempotente: si el contenido
// no cambió, no se vuelve a escribir.
func (s *ServicioConocimiento) Indexar(ctx context.Context, id int64) (modelos.FuenteDeConocimiento, error) {
	fuente, err := s.Repo.FuentePorID(ctx, s.OwnerID, id)
	if err != nil {
		return modelos.FuenteDeConocimiento{}, err
	}

	texto := fuente.Contenido
	if fuente.Tipo == "url" {
		descargado, err := s.descargar(ctx, fuente.URL)
		if err != nil {
			_ = s.Repo.MarcarFuente(ctx, id, modelos.FuenteConError, recortar(err.Error(), 300))
			return modelos.FuenteDeConocimiento{}, err
		}
		texto = descargado
		if _, err := s.Repo.ActualizarFuente(ctx, s.OwnerID, id, fuente.Nombre, texto, fuente.URL); err != nil {
			return modelos.FuenteDeConocimiento{}, err
		}
	}

	texto = limpiarTexto(texto)
	if strings.TrimSpace(texto) == "" {
		_ = s.Repo.MarcarFuente(ctx, id, modelos.FuenteConError, "no hay texto que indexar")
		return modelos.FuenteDeConocimiento{}, ErrFuenteVacia
	}
	if len(texto) > limiteFuente {
		_ = s.Repo.MarcarFuente(ctx, id, modelos.FuenteConError, "el texto pasa de 2 MB")
		return modelos.FuenteDeConocimiento{}, ErrFuenteMuyGrande
	}

	hash := hashDe(texto)
	existe, err := s.Repo.DocumentoExistente(ctx, id, hash)
	if err != nil {
		return modelos.FuenteDeConocimiento{}, err
	}
	if !existe {
		// se borra lo anterior: si el texto cambió, sus fragmentos ya no
		// corresponden a la fuente que el agente va a citar.
		if err := s.Repo.BorrarDocumentosDe(ctx, id); err != nil {
			return modelos.FuenteDeConocimiento{}, err
		}
		if err := s.Repo.GuardarDocumento(ctx, id, fuente.Nombre, hash, Trocear(texto)); err != nil {
			_ = s.Repo.MarcarFuente(ctx, id, modelos.FuenteConError, recortar(err.Error(), 300))
			return modelos.FuenteDeConocimiento{}, err
		}
	}
	if err := s.Repo.MarcarFuente(ctx, id, modelos.FuenteIndexada, ""); err != nil {
		return modelos.FuenteDeConocimiento{}, err
	}
	return s.Repo.FuentePorID(ctx, s.OwnerID, id)
}

// Borrar elimina la fuente con todo lo indexado.
func (s *ServicioConocimiento) Borrar(ctx context.Context, id int64) error {
	return s.Repo.BorrarFuente(ctx, s.OwnerID, id)
}

// Buscar es la prueba de la pantalla: qué fragmentos saldrían para una
// pregunta, sin gastar un turno ni un token.
func (s *ServicioConocimiento) Buscar(ctx context.Context, consulta string, fuenteIDs []int64) ([]modelos.FragmentoDeConocimiento, error) {
	return s.Repo.BuscarFragmentos(ctx, fuenteIDs, consulta, 5)
}

// BuscarEnVersion es lo que el motor llama en cada turno: busca solo en el
// conocimiento que esa versión tiene asignado.
func (s *ServicioConocimiento) BuscarEnVersion(ctx context.Context, versionID int64,
	consulta string, limite int) ([]modelos.FragmentoDeConocimiento, error) {

	if versionID == 0 || strings.TrimSpace(consulta) == "" {
		return nil, nil
	}
	fuentes, err := s.Repo.FuentesDeVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	return s.Repo.BuscarFragmentos(ctx, fuentes, consulta, limite)
}

// Asignar deja qué fuentes conoce una versión del agente.
func (s *ServicioConocimiento) Asignar(ctx context.Context, versionID int64, fuenteIDs []int64) error {
	return s.Repo.AsignarFuentes(ctx, s.OwnerID, versionID, fuenteIDs)
}

// FuentesDeVersion es lo que el motor de turnos necesita al armar el prompt.
func (s *ServicioConocimiento) FuentesDeVersion(ctx context.Context, versionID int64) ([]int64, error) {
	return s.Repo.FuentesDeVersion(ctx, versionID)
}

// descargar baja una URL pública. Reusa la validación SSRF de las apps: solo
// https y solo direcciones públicas.
// MagiaPdf es la firma de los PDF: todo empieza con «%PDF-». Da igual el
// Content-Type que diga el servidor, muchos los mandan mal etiquetados.
var MagiaPdf = []byte("%PDF-")

func (s *ServicioConocimiento) descargar(ctx context.Context, cruda string) (string, error) {
	if s.HTTP == nil {
		return "", errors.New("la descarga de fuentes está apagada")
	}
	destino, err := URLPublicaValida(ctx, cruda)
	if err != nil {
		return "", err
	}
	peticion, err := http.NewRequestWithContext(ctx, http.MethodGet, destino.String(), nil)
	if err != nil {
		return "", err
	}
	peticion.Header.Set("User-Agent", "Rous/1.0 (conocimiento)")
	respuesta, err := s.HTTP.Do(peticion)
	if err != nil {
		return "", fmt.Errorf("no pude descargar la fuente: %w", err)
	}
	defer respuesta.Body.Close()
	if respuesta.StatusCode < 200 || respuesta.StatusCode > 299 {
		return "", fmt.Errorf("la fuente respondió %d", respuesta.StatusCode)
	}
	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, limiteFuente))
	if err != nil {
		return "", fmt.Errorf("no pude leer la fuente: %w", err)
	}
	if bytes.HasPrefix(datos, MagiaPdf) {
		// Es un PDF: se saca su texto (si es un escaneo, no tiene texto que
		// sacar y el error lo dice).
		texto, err := TextoDePdf(datos)
		if err != nil {
			return "", err
		}
		return texto, nil
	}
	if !utf8.Valid(datos) {
		return "", errors.New("la fuente no es texto")
	}
	return htmlATexto(string(datos)), nil
}

// TextoDePdf saca el texto que trae escrito adentro un PDF. Los PDF hechos
// por computadora (catálogos, facturas, manuales) tienen esa capa de texto y
// aquí sale completa. Los escaneos son imágenes: no hay nada que extraer y el
// error lo dice en su idioma. También la usa el endpoint que sube PDFs desde
// la computadora.
func TextoDePdf(datos []byte) (string, error) {
	lector, err := pdf.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		return "", fmt.Errorf("el PDF no se pudo leer: %w", err)
	}
	plano, err := lector.GetPlainText()
	if err != nil {
		return "", fmt.Errorf("no pude leer el texto del PDF: %w", err)
	}
	contenido, err := io.ReadAll(plano)
	if err != nil {
		return "", fmt.Errorf("no pude leer el texto del PDF: %w", err)
	}
	return string(contenido), nil
}

// Trocear parte el texto en trozos citables, cortando por párrafo cuando se
// puede y por longitud cuando un párrafo no cabe.
func Trocear(texto string) []string {
	texto = limpiarTexto(texto)
	if texto == "" {
		return nil
	}

	var fragmentos []string
	var actual strings.Builder

	cerrar := func() {
		trozo := strings.TrimSpace(actual.String())
		if trozo != "" {
			fragmentos = append(fragmentos, trozo)
		}
		actual.Reset()
	}

	for _, parrafo := range strings.Split(texto, "\n\n") {
		parrafo = strings.TrimSpace(parrafo)
		if parrafo == "" {
			continue
		}
		for len(parrafo) > tamanoFragmento {
			corte := tamanoFragmento
			if i := strings.LastIndex(parrafo[:tamanoFragmento], " "); i > tamanoFragmento/2 {
				corte = i
			}
			actual.WriteString(parrafo[:corte])
			cerrar()
			// el solape mantiene el hilo entre un fragmento y el siguiente
			desde := corte - solapeFragmento
			if desde < 0 {
				desde = corte
			}
			parrafo = strings.TrimSpace(parrafo[desde:])
		}
		if actual.Len()+len(parrafo)+2 > tamanoFragmento {
			cerrar()
		}
		if actual.Len() > 0 {
			actual.WriteString("\n\n")
		}
		actual.WriteString(parrafo)
	}
	cerrar()
	return fragmentos
}

// limpiarTexto normaliza espacios para que el troceado sea estable: el mismo
// documento indexado dos veces tiene que dar el mismo hash.
func limpiarTexto(texto string) string {
	texto = strings.ReplaceAll(texto, "\r\n", "\n")
	texto = strings.ReplaceAll(texto, "\r", "\n")
	lineas := strings.Split(texto, "\n")
	for i, linea := range lineas {
		lineas[i] = strings.TrimRight(linea, " \t")
	}
	texto = strings.Join(lineas, "\n")
	for strings.Contains(texto, "\n\n\n") {
		texto = strings.ReplaceAll(texto, "\n\n\n", "\n\n")
	}
	return strings.TrimSpace(texto)
}

// htmlATexto deja el texto legible de una página sin traer un parser de HTML
// entero: quita las etiquetas y los bloques que nunca son contenido.
func htmlATexto(html string) string {
	bajo := strings.ToLower(html)
	for _, bloque := range []string{"script", "style", "noscript", "svg"} {
		for {
			inicio := strings.Index(bajo, "<"+bloque)
			if inicio < 0 {
				break
			}
			fin := strings.Index(bajo[inicio:], "</"+bloque+">")
			if fin < 0 {
				html = html[:inicio]
				bajo = bajo[:inicio]
				break
			}
			fin += inicio + len("</"+bloque+">")
			html = html[:inicio] + html[fin:]
			bajo = bajo[:inicio] + bajo[fin:]
		}
	}

	var salida strings.Builder
	dentro := false
	for _, r := range html {
		switch r {
		case '<':
			dentro = true
			salida.WriteRune(' ')
		case '>':
			dentro = false
		default:
			if !dentro {
				salida.WriteRune(r)
			}
		}
	}
	return decodificarEntidades(salida.String())
}

// decodificarEntidades resuelve las que aparecen en cualquier página.
func decodificarEntidades(texto string) string {
	reemplazos := map[string]string{
		"&nbsp;": " ", "&amp;": "&", "&lt;": "<", "&gt;": ">", "&quot;": "\"",
		"&#39;": "'", "&apos;": "'", "&mdash;": "—", "&ndash;": "–", "&hellip;": "…",
	}
	for entidad, valor := range reemplazos {
		texto = strings.ReplaceAll(texto, entidad, valor)
	}
	// los espacios de la maquetación no son contenido
	lineas := strings.Split(texto, "\n")
	for i, linea := range lineas {
		lineas[i] = strings.Join(strings.Fields(linea), " ")
	}
	return strings.TrimSpace(strings.Join(lineas, "\n"))
}

func hashDe(texto string) string {
	suma := sha256.Sum256([]byte(texto))
	return hex.EncodeToString(suma[:])
}

// ClienteDeConocimiento es el HTTP por defecto: con tiempo límite, porque una
// URL que no responde no puede colgar la petición del dueño.
func ClienteDeConocimiento() *http.Client {
	return &http.Client{Timeout: 20 * time.Second}
}
