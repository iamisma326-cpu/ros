// share_file: lo que importa es que entregue el archivo por el transporte y
// que no deje al modelo leer rutas del disco del servidor.
package herramientas

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"ros/backend/interno/canal"
)

// transporteConArchivos simula whatsmeow: sabe mandar archivos.
type transporteConArchivos struct {
	envios []struct {
		nombre, mime, pie string
		datos             []byte
	}
	err error
}

func (t *transporteConArchivos) Arrancar(context.Context) error { return nil }
func (t *transporteConArchivos) Detener(context.Context) error  { return nil }
func (t *transporteConArchivos) Eventos() <-chan canal.Evento   { return nil }
func (t *transporteConArchivos) Enviar(context.Context, string, string) (string, error) {
	return "x", nil
}
func (t *transporteConArchivos) Reaccionar(context.Context, string, string, string) error { return nil }
func (t *transporteConArchivos) Estado() canal.Estado                                     { return canal.Estado{} }
func (t *transporteConArchivos) NombreChat(context.Context, string) (string, error)       { return "", nil }
func (t *transporteConArchivos) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}
func (t *transporteConArchivos) EnviarArchivo(_ context.Context, _ string, nombre, mime string, datos []byte, pie string) (string, error) {
	if t.err != nil {
		return "", t.err
	}
	t.envios = append(t.envios, struct {
		nombre, mime, pie string
		datos             []byte
	}{nombre, mime, pie, datos})
	return "wamid.archivo", nil
}

func contextoConArchivos(wa canal.EnviadorDeArchivos) (*Contexto, *Registro) {
	resp, estado := "", ""
	ctx := &Contexto{
		ChatJID:   "51999@s.whatsapp.net",
		WA:        wa.(canal.Transporte),
		Canal:     "whatsapp",
		Respuesta: &resp,
		Estado:    &estado,
	}
	reg := NuevoRegistro()
	RegistrarArchivos(reg, ctx)
	return ctx, reg
}

func TestShareFileEnviaElArchivo(t *testing.T) {
	wa := &transporteConArchivos{}
	_, reg := contextoConArchivos(wa)

	salida, err := reg.Ejecutar(context.Background(), "share_file",
		json.RawMessage(`{"nombre":"gastos.csv","contenido":"mes,total\nmarzo,120","pie":"tu csv"}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(wa.envios) != 1 {
		t.Fatalf("envios=%d", len(wa.envios))
	}
	e := wa.envios[0]
	if e.nombre != "gastos.csv" || e.mime != "text/csv" || e.pie != "tu csv" {
		t.Errorf("envio=%+v", e)
	}
	if string(e.datos) != "mes,total\nmarzo,120" {
		t.Errorf("datos=%q", e.datos)
	}
	if !strings.Contains(salida, "gastos.csv") {
		t.Errorf("salida=%q", salida)
	}
}

func TestShareFileRechazaBarras(t *testing.T) {
	wa := &transporteConArchivos{}
	_, reg := contextoConArchivos(wa)

	if _, err := reg.Ejecutar(context.Background(), "share_file",
		json.RawMessage(`{"nombre":"../../etc/passwd","contenido":"x"}`)); err == nil {
		t.Fatal("debia rechazar el nombre con ..")
	}
	if len(wa.envios) != 0 {
		t.Error("no debia enviar nada")
	}
}

func TestShareFileRechazaVacio(t *testing.T) {
	wa := &transporteConArchivos{}
	_, reg := contextoConArchivos(wa)

	if _, err := reg.Ejecutar(context.Background(), "share_file",
		json.RawMessage(`{"nombre":"a.txt","contenido":""}`)); err == nil {
		t.Fatal("debia rechazar el archivo vacio")
	}
}

func TestShareFilePropagaErrorDelTransporte(t *testing.T) {
	wa := &transporteConArchivos{err: canal.ErrSinConexion}
	_, reg := contextoConArchivos(wa)

	_, err := reg.Ejecutar(context.Background(), "share_file",
		json.RawMessage(`{"nombre":"a.txt","contenido":"hola"}`))
	if err == nil || !strings.Contains(err.Error(), "no pude enviar") {
		t.Errorf("error=%v", err)
	}
}

func TestShareFileNoSeRegistraEnElChatWeb(t *testing.T) {
	resp, estado := "", ""
	ctx := &Contexto{ChatJID: "web:dueno", Canal: "web", Respuesta: &resp, Estado: &estado}
	reg := NuevoRegistro()
	RegistrarArchivos(reg, ctx)
	if n := len(reg.Definiciones()); n != 0 {
		t.Fatalf("registro con %d definiciones; esperaba 0", n)
	}
}

func TestShareFileSinTransporteConArchivosNoSeRegistra(t *testing.T) {
	// un transporte que no implementa EnviadorDeArchivos (el doble comun)
	ctx := &Contexto{
		ChatJID: "51999@s.whatsapp.net", Canal: "whatsapp",
		WA:        &envios{},
		Respuesta: new(string), Estado: new(string),
	}
	reg := NuevoRegistro()
	RegistrarArchivos(reg, ctx)
	if n := len(reg.Definiciones()); n != 0 {
		t.Fatalf("registro con %d definiciones; esperaba 0", n)
	}
}
