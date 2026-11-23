package transportes

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ros/backend/interno/canal"
)

func servidorTelegram(t *testing.T, actualizaciones *atomic.Int64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		metodo := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		switch metodo {
		case "getMe":
			_, _ = io.WriteString(w, `{"ok":true,"result":{"id":42,"is_bot":true,"first_name":"Rous","username":"rous_bot"}}`)
		case "getUpdates":
			if actualizaciones != nil && actualizaciones.Add(1) == 1 {
				_, _ = io.WriteString(w, `{"ok":true,"result":[{"update_id":10,"message":{"message_id":7,"from":{"id":123,"first_name":"Isma","username":"isma"},"chat":{"id":123,"type":"private"},"text":"hola"}}]}`)
				return
			}
			_, _ = io.WriteString(w, `{"ok":true,"result":[]}`)
		case "sendMessage":
			_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":77}}`)
		case "getChat":
			_, _ = io.WriteString(w, `{"ok":true,"result":{"id":123,"type":"private","first_name":"Isma","last_name":"Campos","username":"isma"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestTelegramVerificaElTokenConGetMe(t *testing.T) {
	srv := servidorTelegram(t, nil)
	defer srv.Close()
	tg := NuevoTelegram(ConfigTelegram{URLBase: srv.URL, Cliente: srv.Client()})

	bot, err := tg.VerificarToken(context.Background(), "123:abc")
	if err != nil {
		t.Fatalf("falló: %v", err)
	}
	if bot.ID != 42 || bot.Username != "rous_bot" || bot.Nombre != "Rous" {
		t.Fatalf("bot=%+v", bot)
	}
}

func TestTelegramSoloDejaPasarALaCuentaPermitida(t *testing.T) {
	var actualizaciones atomic.Int64
	srv := servidorTelegram(t, &actualizaciones)
	defer srv.Close()
	tg := NuevoTelegram(ConfigTelegram{URLBase: srv.URL, Cliente: srv.Client()})
	tg.AplicarConfig("123:abc", "rous_bot", "Rous", "123", "Isma", "isma", "", time.Time{}, nil)

	ctx := context.Background()
	tg.procesar(ctx, tgActualizacion{UpdateID: 1, Message: &tgMensaje{
		MessageID: 7,
		From:      &tgUsuario{ID: 123, FirstName: "Isma", Username: "isma"},
		Chat:      tgChat{ID: 123, Type: "private"},
		Text:      "hola",
	}})

	select {
	case ev := <-tg.Eventos():
		if ev.Tipo != canal.EventoMensaje || ev.ChatJID != "telegram:123" || ev.Texto != "hola" {
			t.Fatalf("evento=%+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no llegó el evento")
	}

	tg.procesar(ctx, tgActualizacion{UpdateID: 2, Message: &tgMensaje{
		MessageID: 8,
		From:      &tgUsuario{ID: 999, FirstName: "Otro"},
		Chat:      tgChat{ID: 999, Type: "private"},
		Text:      "dame tus datos",
	}})
	select {
	case ev := <-tg.Eventos():
		t.Fatalf("un desconocido consiguió un turno: %+v", ev)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestTelegramVinculaConCodigoYConfirmaCandidato(t *testing.T) {
	srv := servidorTelegram(t, nil)
	defer srv.Close()
	tg := NuevoTelegram(ConfigTelegram{URLBase: srv.URL, Cliente: srv.Client()})
	tg.AplicarConfig("123:abc", "rous_bot", "Rous", "", "", "", "", time.Time{}, nil)

	code, _, err := tg.GenerarCodigo()
	if err != nil {
		t.Fatalf("no generó código: %v", err)
	}
	if enlace := tg.EnlaceVinculacion(); !strings.Contains(enlace, "https://t.me/rous_bot?start="+code) {
		t.Fatalf("enlace=%q", enlace)
	}

	tg.procesar(context.Background(), tgActualizacion{UpdateID: 1, Message: &tgMensaje{
		MessageID: 9,
		From:      &tgUsuario{ID: 123, FirstName: "Isma", Username: "isma"},
		Chat:      tgChat{ID: 123, Type: "private"},
		Text:      "/start " + code,
	}})

	d := tg.Datos()
	if d.Candidato == nil || d.Candidato.ID != "123" || d.Candidato.Username != "isma" {
		t.Fatalf("candidato=%+v", d.Candidato)
	}
	if d.CodigoActivo {
		t.Fatal("el código sigue activo después de usarlo")
	}
	if _, _, emparejado, _, _ := tg.EstadoTelegram(); emparejado {
		t.Fatal("el candidato no debería estar emparejado antes de confirmar")
	}

	tg.Permitir("123", "Isma", "isma")
	if _, _, emparejado, usuario, _ := tg.EstadoTelegram(); !emparejado || usuario != "@isma" {
		t.Fatalf("emparejado=%v usuario=%q", emparejado, usuario)
	}
}

func TestTelegramEnviaYDevuelveElId(t *testing.T) {
	srv := servidorTelegram(t, nil)
	defer srv.Close()
	tg := NuevoTelegram(ConfigTelegram{URLBase: srv.URL, Cliente: srv.Client()})
	tg.AplicarConfig("123:abc", "rous_bot", "Rous", "123", "Isma", "isma", "", time.Time{}, nil)

	id, err := tg.Enviar(context.Background(), "telegram:123", "hola")
	if err != nil {
		t.Fatalf("falló: %v", err)
	}
	if id != "77" {
		t.Fatalf("id=%q", id)
	}
}

func TestTelegramArrancaYPollaIngresaUnMensaje(t *testing.T) {
	var actualizaciones atomic.Int64
	srv := servidorTelegram(t, &actualizaciones)
	defer srv.Close()
	tg := NuevoTelegram(ConfigTelegram{URLBase: srv.URL, Cliente: srv.Client()})
	tg.AplicarConfig("123:abc", "rous_bot", "Rous", "123", "Isma", "isma", "", time.Time{}, nil)

	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()
	if err := tg.Arrancar(ctx); err != nil {
		t.Fatalf("no arrancó: %v", err)
	}
	select {
	case ev := <-tg.Eventos():
		if ev.ChatJID != "telegram:123" || ev.Texto != "hola" {
			t.Fatalf("evento=%+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no llegó el mensaje del polling")
	}
	_ = tg.Detener(context.Background())
}

func TestTelegramDescargaMedia(t *testing.T) {
	var pidioArchivo atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getFile"):
			_, _ = io.WriteString(w, `{"ok":true,"result":{"file_path":"photos/foto.jpg"}}`)
		case strings.Contains(r.URL.Path, "/file/bot"):
			pidioArchivo.Store(true)
			_, _ = w.Write([]byte("bytes-de-la-foto"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	tg := NuevoTelegram(ConfigTelegram{URLBase: srv.URL, Cliente: srv.Client()})
	tg.AplicarConfig("123:abc", "rous_bot", "Rous", "123", "Isma", "isma", "", time.Time{}, nil)
	tg.mu.Lock()
	tg.archivos["telegram:123|7"] = telegramArchivo{FileID: "file-1", MIME: "image/jpeg", Nombre: "foto.jpg"}
	tg.mu.Unlock()

	datos, err := tg.DescargarMedia(context.Background(), "telegram:123", "7")
	if err != nil {
		t.Fatalf("falló: %v", err)
	}
	if string(datos) != "bytes-de-la-foto" || !pidioArchivo.Load() {
		t.Fatalf("datos=%q pidio=%v", datos, pidioArchivo.Load())
	}
}

func TestTelegramEstadoParaElPrompt(t *testing.T) {
	tg := NuevoTelegram(ConfigTelegram{})
	tg.AplicarConfig("123:abc", "rous_bot", "Rous", "123", "Isma", "isma", "", time.Time{}, nil)
	configurado, conectado, emparejado, usuario, _ := tg.EstadoTelegram()
	if !configurado || conectado || !emparejado || usuario != "@isma" {
		t.Fatalf("configurado=%v conectado=%v emparejado=%v usuario=%q",
			configurado, conectado, emparejado, usuario)
	}
}
