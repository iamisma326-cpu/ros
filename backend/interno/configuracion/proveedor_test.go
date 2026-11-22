package configuracion

import "testing"

func TestProveedorNVIDIA(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("TOKEN_CRM", "t")
	t.Setenv("NVIDIA_API_KEY", "nvapi-x")
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_MODELO", "")
	c, err := Cargar()
	if err != nil {
		t.Fatalf("cargar: %v", err)
	}
	if c.LLMBaseURL != "https://integrate.api.nvidia.com/v1" {
		t.Errorf("base=%q", c.LLMBaseURL)
	}
	if c.LLMModelo == "" || c.LLMModelo == "gpt-4o-mini" {
		t.Errorf("modelo=%q", c.LLMModelo)
	}
	if c.LLMClave != "nvapi-x" {
		t.Errorf("clave=%q", c.LLMClave)
	}
}
func TestLLMBaseURLGana(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("TOKEN_CRM", "t")
	t.Setenv("NVIDIA_API_KEY", "nvapi-x")
	t.Setenv("LLM_BASE_URL", "https://otro/v1")
	c, err := Cargar()
	if err != nil {
		t.Fatalf("cargar: %v", err)
	}
	if c.LLMBaseURL != "https://otro/v1" {
		t.Errorf("base=%q", c.LLMBaseURL)
	}
}

func TestOpenRouterGanaANvidia(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("TOKEN_CRM", "t")
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_MODELO", "")
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("OPENROUTER_API_KEY", "sk-or-x")
	t.Setenv("NVIDIA_API_KEY", "nvapi-x")

	c, err := Cargar()
	if err != nil {
		t.Fatalf("cargar: %v", err)
	}
	if c.LLMBaseURL != "https://openrouter.ai/api/v1" {
		t.Errorf("base=%q, openrouter deberia ganar", c.LLMBaseURL)
	}
	if c.LLMClave != "sk-or-x" {
		t.Errorf("clave=%q", c.LLMClave)
	}
}

func TestMetaSinVariablesDeEntornoNoFrenaElArranque(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("TOKEN_CRM", "t")
	t.Setenv("TRANSPORTE_WA", "meta")
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "")
	t.Setenv("WHATSAPP_APP_SECRET", "")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "")
	t.Setenv("WHATSAPP_VERIFY_TOKEN", "")
	c, err := Cargar()
	if err != nil {
		t.Fatalf("las credenciales pueden venir de la base, no deberia fallar: %v", err)
	}
	if c.TransporteWA != "meta" {
		t.Fatalf("transporte=%q", c.TransporteWA)
	}
}

func TestMetaConVariablesAMediasFalla(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x/y")
	t.Setenv("TOKEN_CRM", "t")
	t.Setenv("TRANSPORTE_WA", "meta")
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "token")
	t.Setenv("WHATSAPP_APP_SECRET", "")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "")
	t.Setenv("WHATSAPP_VERIFY_TOKEN", "")
	if _, err := Cargar(); err == nil {
		t.Fatal("una configuracion a medias deberia avisar")
	}
}
