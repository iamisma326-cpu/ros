package controladores

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
	"ros/backend/interno/transportes"
)

type repoTelegramFalso struct {
	mu    sync.Mutex
	canal repositorios.Canal
}

func (r *repoTelegramFalso) Obtener(context.Context, string) (repositorios.Canal, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.canal.Proveedor == "" {
		r.canal = repositorios.Canal{Proveedor: proveedorTelegram, Modo: "polling"}
	}
	return r.canal, nil
}

func (r *repoTelegramFalso) GuardarTelegram(_ context.Context, c repositorios.Canal) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canal = c
	return nil
}

func (r *repoTelegramFalso) Borrar(context.Context, string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canal = repositorios.Canal{Proveedor: proveedorTelegram, Modo: "polling"}
	return nil
}

func servidorBotTelegram(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		metodo := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		switch metodo {
		case "getMe":
			_, _ = io.WriteString(w, `{"ok":true,"result":{"id":42,"is_bot":true,"first_name":"Rous","username":"rous_bot"}}`)
		case "getUpdates":
			time.Sleep(10 * time.Millisecond)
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

func TestGuardarTelegramCifraElTokenYVinculaLaCuenta(t *testing.T) {
	srv := servidorBotTelegram(t)
	defer srv.Close()

	clave := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", servicios.TamanioClave)))
	boveda, err := servicios.NuevaBoveda(clave)
	if err != nil {
		t.Fatal(err)
	}
	repo := &repoTelegramFalso{}
	tg := transportes.NuevoTelegram(transportes.ConfigTelegram{URLBase: srv.URL, Cliente: srv.Client()})
	c := &ControladorCanales{RepoTelegram: repo, Telegram: tg, Boveda: boveda}
	defer func() { _ = tg.Detener(context.Background()) }()

	rec := httptest.NewRecorder()
	c.GuardarTelegram(rec, httptest.NewRequest(http.MethodPut, "/api/channel-settings/telegram",
		strings.NewReader(`{"botToken":"123:abc"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d cuerpo %s", rec.Code, rec.Body.String())
	}
	var guardado map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &guardado); err != nil {
		t.Fatal(err)
	}
	if guardado["pairingUrl"] == nil || !strings.Contains(guardado["pairingUrl"].(string), "https://t.me/rous_bot?start=") {
		t.Fatalf("pairingUrl=%v", guardado["pairingUrl"])
	}

	canal := repo.canal
	if !canal.Habilitado || canal.Modo != "polling" || len(canal.TelegramTokenCifrado) == 0 {
		t.Fatalf("canal guardado=%+v", canal)
	}
	claro, err := boveda.Abrir(canal.TelegramTokenCifrado)
	if err != nil || string(claro) != "123:abc" {
		t.Fatalf("token cifrado mal: %q %v", claro, err)
	}
	if canal.TelegramBotUsername != "rous_bot" || canal.TelegramPairingCode == "" ||
		canal.TelegramPairingExpires == nil {
		t.Fatalf("canal guardado=%+v", canal)
	}

	rec = httptest.NewRecorder()
	c.GuardarUsuarioTelegram(rec, httptest.NewRequest(http.MethodPost, "/api/channel-settings/telegram/user",
		strings.NewReader(`{"allowedUserId":"123"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d cuerpo %s", rec.Code, rec.Body.String())
	}
	canal = repo.canal
	if canal.TelegramAllowedUserID != "123" || canal.TelegramAllowedName != "Isma Campos" {
		t.Fatalf("cuenta permitida=%+v", canal)
	}
	if canal.TelegramPairingCode != "" || canal.TelegramPairingExpires != nil {
		t.Fatalf("el código debería quedar limpio: %+v", canal)
	}
	if _, _, emparejado, usuario, _ := tg.EstadoTelegram(); !emparejado || usuario != "@isma" {
		t.Fatalf("emparejado=%v usuario=%q", emparejado, usuario)
	}

	rec = httptest.NewRecorder()
	c.BorrarTelegram(rec, httptest.NewRequest(http.MethodDelete, "/api/channel-settings/telegram", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	if repo.canal.Habilitado || len(repo.canal.TelegramTokenCifrado) != 0 {
		t.Fatalf("no se borró: %+v", repo.canal)
	}
}

func TestConfirmarTelegramSinCandidatoNoInventaCuenta(t *testing.T) {
	tg := transportes.NuevoTelegram(transportes.ConfigTelegram{})
	c := &ControladorCanales{RepoTelegram: &repoTelegramFalso{}, Telegram: tg}
	rec := httptest.NewRecorder()
	c.ConfirmarTelegram(rec, httptest.NewRequest(http.MethodPost, "/api/channel-settings/telegram/confirm", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("codigo %d cuerpo %s", rec.Code, rec.Body.String())
	}
}
