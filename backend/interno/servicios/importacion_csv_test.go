package servicios

import (
	"testing"
)

// La importación de CSV tiene dos capas: entender el archivo (que no depende
// de la base) y escribir en la base (que sí). Aquí se prueba la primera, que
// es donde senico: el orden de las columnas, los acentos, los teléfono con
// espacios y las filas que no sirven.

func TestMapearColumnasEnCualquierOrden(t *testing.T) {
	posiciones := mapearColumnas([]string{"Correo", "Nombre", "Telefono", "Empresa"})
	if posiciones.telefono != 2 {
		t.Fatalf("el teléfono es la tercera columna: %v", posiciones)
	}
	if posiciones.nombre != 1 {
		t.Fatalf("el nombre es la segunda columna: %v", posiciones)
	}
	if posiciones.empresa != 3 {
		t.Fatalf("la empresa es la cuarta columna: %v", posiciones)
	}
	if posiciones.correo != 0 {
		t.Fatalf("el correo es la primera columna: %v", posiciones)
	}
}

func TestMapearColumnasConAcentosYVariantes(t *testing.T) {
	posiciones := mapearColumnas([]string{"Número de teléfono", "Nombre Completo", "Razón Social"})
	if posiciones.telefono != 0 {
		t.Fatalf("«número de teléfono» tiene que valer como teléfono: %v", posiciones)
	}
	if posiciones.nombre != 1 {
		t.Fatalf("«nombre completo» tiene que valer como nombre: %v", posiciones)
	}
	if posiciones.empresa != 2 {
		t.Fatalf("«razón social» tiene que valer como empresa: %v", posiciones)
	}
}

func TestNormalizarTelefonoQuitaEspaciosYSimbolos(t *testing.T) {
	casos := map[string]string{
		"51988776655":     "+51988776655",
		"+51 999 888 777": "+51999888777",
		"+51-999-888-777": "+51999888777",
		"  519 887 766  ": "+519887766",
	}
	for entrada, esperado := range casos {
		if salida := normalizarTelefono(entrada); salida != esperado {
			t.Fatalf("«%s» tiene que quedar en «%s» y no en «%s»", entrada, esperado, salida)
		}
	}
}

func TestTelefonoValido(t *testing.T) {
	validos := []string{"+51988776655", "+12345678", "+123456789012345"}
	invalidos := []string{"", "+1", "+1234567", "+1234567890123456", "abc"}
	for _, telefono := range validos {
		if !telefonoValido(telefono) {
			t.Fatalf("«%s» es un teléfono válido", telefono)
		}
	}
	for _, telefono := range invalidos {
		if telefonoValido(telefono) {
			t.Fatalf("«%s» no es un teléfono válido", telefono)
		}
	}
}

func TestJidDeTelefono(t *testing.T) {
	if jid := jidDeTelefono("+51988776655"); jid != "51988776655@s.whatsapp.net" {
		t.Fatalf("el jid quedó mal: %s", jid)
	}
}

func TestLeerCSVConPuntoYComa(t *testing.T) {
	filas, columnas, err := leerCSV([]byte("nombre;telefono\nAna;51988776655\n"))
	if err != nil {
		t.Fatalf("no pude leer el CSV: %v", err)
	}
	if len(columnas) != 2 || columnas[0] != "nombre" {
		t.Fatalf("columnas: %v", columnas)
	}
	if len(filas) != 1 || filas[0][1] != "51988776655" {
		t.Fatalf("filas: %v", filas)
	}
}

func TestLeerCSVQuitaElBOM(t *testing.T) {
	_, columnas, err := leerCSV([]byte("\xEF\xBB\xBFnombre,telefono\nAna,51988776655\n"))
	if err != nil {
		t.Fatalf("no pude leer el CSV: %v", err)
	}
	if columnas[0] != "nombre" {
		t.Fatalf("la primera columna tiene que quedar limpia: %q", columnas[0])
	}
}

func TestSinAcentos(t *testing.T) {
	if salida := sinAcentos("Número"); salida != "Numero" {
		t.Fatalf("«Número» tiene que quedar «Numero» y no «%s»", salida)
	}
}
