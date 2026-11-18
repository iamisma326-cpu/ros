package controladores

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"ros/backend/interno/repositorios"
)

const topeAdjuntoEnPrompt = 20_000

func esTexto(mime string) bool {
	return strings.HasPrefix(mime, "text/") ||
		mime == "application/json" ||
		mime == "application/xml" ||
		mime == "application/x-yaml" ||
		mime == "application/csv"
}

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
			// las imágenes viajan dentro del mensaje cuando el modelo las
			// puede ver. si no puede, este texto es lo único que le queda: se
			// lo decimos aquí en vez de afirmar que no las ve, que era mentira
			// en cuanto el modelo sí las miraba
			b.WriteString(" — es una imagen: está adjunta en este mensaje. " +
				"Si no puedes ver imágenes, dilo y no inventes lo que muestra")
		}
	}
	return b.String()
}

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
