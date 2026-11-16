// prueba manual contra openrouter de verdad: el bucle completo con un modelo real.
//
// se salta sin clave para no hacer red en un `go test` normal.
package servicios

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgenteHablaConOpenRouter(t *testing.T) {
	clave := os.Getenv("OPENROUTER_API_KEY")
	if clave == "" {
		t.Skip("sin OPENROUTER_API_KEY")
	}

	cliente, err := NuevoClienteLLM(ConfigLLM{
		Clave: clave, BaseURL: "https://openrouter.ai/api/v1",
		Modelo: "openai/gpt-4o-mini", MaxTokens: 300,
		PrecioEntradaUSD: 0.15, PrecioSalidaUSD: 0.60,
	})
	if err != nil {
		t.Fatal(err)
	}

	wa := &transporteQueApista{}
	ejec := &ejecutorDePrueba{wa: wa}
	ag := &Agente{
		LLM: cliente, Repo: &repoFalso{}, Herramientas: ejec, LimiteVueltas: 5,
	}

	res, err := ag.Ejecutar(context.Background(), EntradaAgente{
		TurnoID: 1, ChatJID: "j@s.whatsapp.net", MsgID: "m1",
		Instruccion: "Usa send_message para saludar al cliente. Escribe solo el saludo.",
		OwnerID:     "dueno", HiloID: 1,
	}, wa)
	if err != nil {
		t.Fatalf("el modelo real fallo: %v", err)
	}

	t.Logf("vueltas=%d coste=%.6fUSD respuesta=%q enviados=%v",
		res.Vueltas, res.CosteUSD, res.Respuesta, wa.enviados)

	if res.Vueltas == 0 {
		t.Error("no hubo ninguna vuelta")
	}
	if res.CosteUSD <= 0 {
		t.Error("no se contabilizo el gasto")
	}
	if len(wa.enviados) == 0 {
		t.Error("el modelo no llego a mandar el mensaje")
	}
	for _, m := range wa.enviados {
		if strings.TrimSpace(m) == "" {
			t.Error("mando un mensaje vacio")
		}
	}
}

// prueba manual contra openrouter de verdad: el agente USA una skill.
//
// esta es la unica prueba que cierra el criterio 12.1 de verdad: que el modelo
// lea una skill del catalogo con la herramienta `skills` y luego la aplique.
// se salta sin clave, y sin el directorio de habilidades.
//
// OPENROUTER_API_KEY=... go test ./interno/servicios/ -run TestElAgenteUsaUnaSkill -v
func TestElAgenteUsaUnaSkill(t *testing.T) {
	clave := os.Getenv("OPENROUTER_API_KEY")
	if clave == "" {
		t.Skip("sin OPENROUTER_API_KEY")
	}
	dir := os.Getenv("DIR_HABILIDADES")
	if dir == "" {
		t.Skip("sin DIR_HABILIDADES")
	}

	cliente, err := NuevoClienteLLM(ConfigLLM{
		Clave: clave, BaseURL: "https://openrouter.ai/api/v1",
		Modelo: "openai/gpt-4o-mini", MaxTokens: 800,
		PrecioEntradaUSD: 0.15, PrecioSalidaUSD: 0.60,
	})
	if err != nil {
		t.Fatal(err)
	}

	wa := &transporteQueApista{}
	ejec := &ejecutorConSkills{dir: dir, wa: wa}
	ag := &Agente{
		LLM: cliente, Repo: &repoFalso{}, Herramientas: ejec, LimiteVueltas: 8,
	}

	res, err := ag.Ejecutar(context.Background(), EntradaAgente{
		TurnoID: 1, ChatJID: "j@s.whatsapp.net", MsgID: "m1",
		Instruccion: "Usa la herramienta `skills` para leer la skill `subscriptions-and-bills`. " +
			"Despues responde al cliente con `send_message`: en una frase, que tres cosas " +
			"revisas al buscar un cargo recurrente.",
		OwnerID: "dueno", HiloID: 1,
	}, wa)
	if err != nil {
		t.Fatalf("el modelo real fallo: %v", err)
	}

	t.Logf("vueltas=%d coste=%.6fUSD respuesta=%q", res.Vueltas, res.CosteUSD, res.Respuesta)
	t.Logf("skills leidas=%v", ejec.leidas)

	if len(ejec.leidas) == 0 {
		t.Fatal("el modelo no leyo ninguna skill")
	}
	found := false
	for _, l := range ejec.leidas {
		if strings.Contains(l, "subscriptions-and-bills") {
			found = true
		}
	}
	if !found {
		t.Errorf("no leyo la skill que se le pidio: %v", ejec.leidas)
	}
	if len(wa.enviados) == 0 {
		t.Error("no contesto al cliente")
	}
}

// ejecutorConSkills expone `skills` (leer) y `send_message` (mandar).
type ejecutorConSkills struct {
	dir    string
	wa     *transporteQueApista
	leidas []string
}

func (e *ejecutorConSkills) Definiciones() []DefinicionHerramienta {
	return []DefinicionHerramienta{
		{
			Nombre: "skills", Descripcion: "lista las habilidades disponibles o lee una de ellas",
			Esquema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"nombre": map[string]any{"type": "string", "description": "la habilidad a leer; vacio para listarlas"},
				},
			},
		},
		{
			Nombre: "send_message", Descripcion: "manda un mensaje de texto al chat del cliente",
			Esquema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"texto": map[string]any{"type": "string", "description": "el texto a mandar"},
				},
				"required": []string{"texto"},
			},
		},
	}
}

func (e *ejecutorConSkills) Ejecutar(ctx context.Context, nombre string, args json.RawMessage) (string, error) {
	switch nombre {
	case "skills":
		var in struct {
			Nombre string `json:"nombre"`
		}
		_ = json.Unmarshal(args, &in)
		if in.Nombre == "" {
			return "skills disponibles: subscriptions-and-bills, calendar, travel", nil
		}
		ruta := filepath.Join(e.dir, in.Nombre, "SKILL.md")
		datos, err := os.ReadFile(ruta)
		if err != nil {
			return "no existe esa skill", nil
		}
		e.leidas = append(e.leidas, in.Nombre)
		return string(datos), nil
	case "send_message":
		var in struct {
			Texto string `json:"texto"`
		}
		_ = json.Unmarshal(args, &in)
		if _, err := e.wa.Enviar(ctx, "j@s.whatsapp.net", in.Texto); err != nil {
			return "", err
		}
		return "enviado", nil
	}
	return "esa herramienta no existe", nil
}

func (e *ejecutorConSkills) Catalogo() []Habilidad { return leerCatalogo(e.dir) }

// ejecutorDePrueba expone send_message y lo escribe en el transporte.
type ejecutorDePrueba struct {
	wa *transporteQueApista
}

func (e *ejecutorDePrueba) Definiciones() []DefinicionHerramienta {
	return []DefinicionHerramienta{{
		Nombre: "send_message", Descripcion: "manda un mensaje de texto al chat del cliente",
		Esquema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"texto": map[string]any{"type": "string", "description": "el texto a mandar"},
			},
			"required": []string{"texto"},
		},
	}}
}

func (e *ejecutorDePrueba) Ejecutar(ctx context.Context, nombre string, args json.RawMessage) (string, error) {
	if nombre != "send_message" {
		return "esa herramienta no existe", nil
	}
	var in struct {
		Texto string `json:"texto"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", err
	}
	if _, err := e.wa.Enviar(ctx, "j@s.whatsapp.net", in.Texto); err != nil {
		return "", err
	}
	return "enviado", nil
}

func (e *ejecutorDePrueba) Catalogo() []Habilidad { return nil }

// TestElAgenteLeeSuPropioCodigo comprueba la herramienta read_source con un
// modelo de verdad: que la llame, que lea algo real y que lo use al responder.
//
// es la prueba de fase 6.9: el agente tiene que poder contestar "como
// funcionas" sin inventarse la respuesta.
func TestElAgenteLeeSuPropioCodigo(t *testing.T) {
	clave := os.Getenv("OPENROUTER_API_KEY")
	if clave == "" {
		t.Skip("sin OPENROUTER_API_KEY")
	}
	fuente := os.Getenv("FUENTE_DIR")
	if fuente == "" {
		t.Skip("sin FUENTE_DIR")
	}

	cliente, err := NuevoClienteLLM(ConfigLLM{
		Clave: clave, BaseURL: "https://openrouter.ai/api/v1",
		Modelo: "openai/gpt-4o-mini", MaxTokens: 400,
		PrecioEntradaUSD: 0.15, PrecioSalidaUSD: 0.60,
	})
	if err != nil {
		t.Fatal(err)
	}

	wa := &transporteQueApista{}
	ejec := &ejecutorConFuente{dir: fuente, wa: wa}
	ag := &Agente{
		LLM: cliente, Repo: &repoFalso{}, Herramientas: ejec, LimiteVueltas: 6,
	}

	res, err := ag.Ejecutar(context.Background(), EntradaAgente{
		TurnoID: 1, ChatJID: "j@s.whatsapp.net", MsgID: "m1",
		Instruccion: "Usa `read_source` para leer interno/herramientas/prioritarias.go. " +
			"Despues contesta con `send_message`: en una frase, cuantas herramientas " +
			"prioritarias registra el archivo y como se llama la funcion que las registra.",
		OwnerID: "dueno", HiloID: 1,
	}, wa)
	if err != nil {
		t.Fatalf("el modelo real fallo: %v", err)
	}

	t.Logf("vueltas=%d coste=%.6fUSD leidas=%v", res.Vueltas, res.CosteUSD, ejec.leidas)
	t.Logf("respuesta=%q", res.Respuesta)

	if len(ejec.leidas) == 0 {
		t.Fatal("el modelo no leyo ningun archivo: read_source no se uso")
	}
	encontroPrioritarias := false
	for _, l := range ejec.leidas {
		if strings.Contains(l, "prioritarias.go") {
			encontroPrioritarias = true
		}
	}
	if !encontroPrioritarias {
		t.Errorf("no leyo el archivo pedido; leyo %v", ejec.leidas)
	}
	if len(wa.enviados) == 0 {
		t.Error("no llego a responder por whatsapp")
	}
}

// ejecutorConFuente expone read_source (leer el propio codigo) y send_message.
type ejecutorConFuente struct {
	dir    string
	wa     *transporteQueApista
	leidas []string
}

func (e *ejecutorConFuente) Definiciones() []DefinicionHerramienta {
	return []DefinicionHerramienta{
		{
			Nombre: "read_source", Descripcion: "lee el codigo de este CRM cuando pregunten como funciona",
			Esquema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ruta": map[string]any{"type": "string", "description": "ruta relativa del codigo"},
				},
			},
		},
		{
			Nombre: "send_message", Descripcion: "manda un mensaje de texto al chat del cliente",
			Esquema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"texto": map[string]any{"type": "string", "description": "el texto a mandar"},
				},
				"required": []string{"texto"},
			},
		},
	}
}

func (e *ejecutorConFuente) Ejecutar(ctx context.Context, nombre string, args json.RawMessage) (string, error) {
	switch nombre {
	case "read_source":
		var in struct {
			Ruta string `json:"ruta"`
		}
		_ = json.Unmarshal(args, &in)
		datos, err := os.ReadFile(filepath.Join(e.dir, filepath.FromSlash(in.Ruta)))
		if err != nil {
			return "no encontre ese archivo", nil
		}
		e.leidas = append(e.leidas, in.Ruta)
		return string(datos), nil
	case "send_message":
		var in struct {
			Texto string `json:"texto"`
		}
		_ = json.Unmarshal(args, &in)
		if _, err := e.wa.Enviar(ctx, "j@s.whatsapp.net", in.Texto); err != nil {
			return "", err
		}
		return "enviado", nil
	}
	return "esa herramienta no existe", nil
}
