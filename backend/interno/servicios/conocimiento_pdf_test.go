package servicios

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// pdfConFuente arma un PDF mínimo, sin comprimir, con el texto que se le
// pase y el objeto de fuente que se le indique. Sirve para probar la
// extracción sin archivos de ejemplo en el repo.
func pdfConFuente(lineas []string, fuente string) []byte {
	var contenido bytes.Buffer
	contenido.WriteString("BT /F1 12 Tf\n")
	y := 720
	for _, linea := range lineas {
		fmt.Fprintf(&contenido, "1 0 0 1 72 %d Tm (%s) Tj\n", y, linea)
		y -= 20
	}
	contenido.WriteString("ET")
	secuencia := contenido.Bytes()

	objetos := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(secuencia), secuencia),
		fuente,
	}

	var salida bytes.Buffer
	salida.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objetos)+1)
	for i, objeto := range objetos {
		offsets[i+1] = salida.Len()
		fmt.Fprintf(&salida, "%d 0 obj\n%s\nendobj\n", i+1, objeto)
	}
	xref := salida.Len()
	salida.WriteString("xref\n0 6\n")
	salida.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objetos); i++ {
		fmt.Fprintf(&salida, "%010d 00000 n \n", offsets[i])
	}
	salida.WriteString("trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n")
	salida.WriteString(strconv.Itoa(xref))
	salida.WriteString("\n%%EOF\n")
	return salida.Bytes()
}

func pdfDePrueba(lineas ...string) []byte {
	return pdfConFuente(lineas,
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
}

func TestTextoDePdfSacaElTexto(t *testing.T) {
	datos := pdfDePrueba("Envio a Trujillo: 2 dias", "Costo del envio: S/ 15")
	texto, err := textoDePdf(datos)
	if err != nil {
		t.Fatalf("no pude leer el PDF de prueba: %v", err)
	}
	if !strings.Contains(texto, "Envio a Trujillo: 2 dias") {
		t.Fatalf("la primera linea no salio: %q", texto)
	}
	if !strings.Contains(texto, "Costo del envio: S/ 15") {
		t.Fatalf("la segunda linea no salio: %q", texto)
	}
}

// Un PDF de negocio de verdad suele llevar WinAnsiEncoding: los acentos
// llegan como un byte y hay que decodificarlos a UTF-8.
func TestTextoDePdfConAcentos(t *testing.T) {
	fuente := "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"
	datos := pdfConFuente([]string{"El env\xedo a Arequipa demora 3 d\xedas"}, fuente)
	texto, err := textoDePdf(datos)
	if err != nil {
		t.Fatalf("no pude leer el PDF de prueba: %v", err)
	}
	if !strings.Contains(texto, "El envío a Arequipa demora 3 días") {
		t.Fatalf("no salio la linea con acentos: %q", texto)
	}
}

func TestTextoDePdfRechazaBasura(t *testing.T) {
	datos := append([]byte("%PDF-1.4\n"), []byte("esto no es un pdf de verdad, es basura que parece pdf")...)
	if _, err := textoDePdf(datos); err == nil {
		t.Fatal("esperaba un error con un PDF que no existe de verdad")
	}
}
