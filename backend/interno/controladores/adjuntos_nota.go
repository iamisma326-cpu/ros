// la nota que ve el modelo cuando el dueno manda archivos.
//
// el modelo no abre archivos: lo que no va en el texto, no lo ve. asi que los
// adjuntos se traducen a texto: los de tipo texto se pegan enteros (hasta un
// tope) y del resto se dice nombre, tipo y tamano. las imagenes se anuncian sin
// fingir que se ven: ros todavia no manda imagenes al modelo.
package controladores

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"ros/backend/interno/repositorios"
)

// topeAdjuntoEnPrompt es lo maximo que se pega de un archivo de texto. mas que
// eso no cabe en la ventana util y empuja fuera la conversacion.
const topeAdjuntoEnPrompt = 20_000

// esTexto dice si el archivo se puede pegar tal cual.
func esTexto(mime string) bool {
	return strings.HasPrefix(mime, "text/") ||
		mime == "application/json" ||
		mime == "application/xml" ||
		mime == "application/x-yaml" ||
		mime == "application/csv"
}

// notaDeAdjuntos arma el bloque que se añade a la instruccion del turno.
func (c *ControladorInterfaz) notaDeAdjuntos(ctx context.Context, adjuntos []repositorios.Adjunto) string {
	if len(adjuntos) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n[archivos que adjuntó el dueño en este mensaje]")
	for _, a := range adjuntos {
		fmt.Fprintf(&b, "\n- %s (%s, %s)", a.Nombre, a.MIME, tamanoLegible(a.Tamano))
		if esTexto(a.MIME) && a.Tamano <= 2<<20 && c.Adjuntos != nil {
			_, datos, err := c.Adjuntos.Datos(ctx, c.dueno(), a.UUID)
			if err != nil {
				b.WriteString(" — no pude leerlo")
				continue
			}
			texto := string(datos)
			if !utf8.ValidString(texto) {
				b.WriteString(" — no es texto válido")
				continue
			}
			if utf8.RuneCountInString(texto) > topeAdjuntoEnPrompt {
				texto = string([]rune(texto)[:topeAdjuntoEnPrompt]) + "\n…(recortado)"
			}
			b.WriteString(":\n```\n" + texto + "\n```")
			continue
		}
		if strings.HasPrefix(a.MIME, "image/") {
			b.WriteString(" — es una imagen y todavía no podés verla: decíselo al dueño")
		}
	}
	return b.String()
}

// tamanoLegible es el tamano como lo lee una persona, no en bytes.
func tamanoLegible(bytes int64) string {
	switch {
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
	case bytes >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(bytes)/(1<<10))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
