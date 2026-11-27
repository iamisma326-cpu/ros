package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Las plantillas de WhatsApp y la ventana de 24 horas.
//
// WhatsApp oficial deja escribir texto libre solo durante 24 horas desde el
// último mensaje del cliente. Pasado ese plazo hay que mandar una plantilla
// aprobada. Sin esto, el envío falla con un error de Meta que no explica nada.

// VentanaDeWhatsApp es el estado de la ventana de 24 h de un chat.
type VentanaDeWhatsApp struct {
	// Abierta = se puede escribir texto libre.
	Abierta bool `json:"abierta"`
	// CierraEn es cuándo se cierra (vacío si ya está cerrada o no aplica).
	CierraEn string `json:"cierraEn,omitempty"`
	// Motivo explica por qué está cerrada, para la interfaz.
	Motivo string `json:"motivo"`
	// Aplica es false en un canal donde la regla no existe (web, telegram).
	Aplica bool `json:"aplica"`
}

const horasDeVentana = 24 * time.Hour

// Ventana calcula la ventana de 24 h a partir del último mensaje del cliente.
//
// Si el último mensaje lo mandó el dueño o el agente, la ventana ya se había
// abierto con el mensaje del cliente anterior: por eso se mira el último
// mensaje **entrante**, no el último mensaje sin más.
func VentanaDe24Horas(canalDelChat string, ultimoEntrante time.Time, ahora time.Time) VentanaDeWhatsApp {
	if canalDelChat != modelos.CanalWhatsApp {
		return VentanaDeWhatsApp{
			Abierta: true,
			Aplica:  false,
			Motivo:  "en este canal no hay ventana de 24 horas",
		}
	}
	if ultimoEntrante.IsZero() {
		return VentanaDeWhatsApp{
			Abierta: false,
			Aplica:  true,
			Motivo:  "el cliente todavía no ha escrito: hay que empezar con una plantilla",
		}
	}
	cierra := ultimoEntrante.Add(horasDeVentana)
	if ahora.After(cierra) {
		return VentanaDeWhatsApp{
			Abierta: false,
			Aplica:  true,
			Motivo:  "pasaron más de 24 horas desde el último mensaje del cliente",
		}
	}
	return VentanaDeWhatsApp{
		Abierta:  true,
		Aplica:   true,
		CierraEn: cierra.UTC().Format(time.RFC3339),
		Motivo:   "el cliente escribió hace menos de 24 horas",
	}
}

// ErrorDeVentana explica por qué no se puede mandar texto libre.
var ErrorDeVentana = errors.New("la ventana de 24 horas está cerrada: hay que usar una plantilla")

type ServicioPlantillas struct {
	Repo     *repositorios.RepoPlantillas
	OwnerID  string
	WA       canal.Transporte
	Mensajes RegistroDeMensajes
}

func NuevoServicioPlantillas(repo *repositorios.RepoPlantillas, ownerID string) *ServicioPlantillas {
	if ownerID == "" {
		ownerID = "dueno"
	}
	return &ServicioPlantillas{Repo: repo, OwnerID: ownerID}
}

func (s *ServicioPlantillas) Listar(ctx context.Context) ([]modelos.PlantillaWhatsApp, error) {
	return s.Repo.Listar(ctx, s.OwnerID)
}

// Crear valida el cuerpo y cuenta las variables él mismo: si la interfaz se
// equivoca contando, la plantilla se rechaza al enviarla y el error llega
// tarde y mal.
func (s *ServicioPlantillas) Crear(ctx context.Context, nombre, cuerpo, categoria, estado string) (modelos.PlantillaWhatsApp, error) {
	nombre = strings.TrimSpace(nombre)
	cuerpo = strings.TrimSpace(cuerpo)
	if nombre == "" {
		return modelos.PlantillaWhatsApp{}, errors.New("la plantilla necesita un nombre")
	}
	if cuerpo == "" {
		return modelos.PlantillaWhatsApp{}, errors.New("la plantilla necesita un cuerpo")
	}
	if categoria == "" {
		categoria = "UTILITY"
	}
	if estado == "" {
		estado = "borrador"
	}
	return s.Repo.Crear(ctx, modelos.PlantillaWhatsApp{
		OwnerID: s.OwnerID, Nombre: nombre, Cuerpo: cuerpo,
		Categoria: categoria, Estado: estado, Variables: CuantasVariables(cuerpo),
	})
}

// PorID lee una plantilla del catálogo. Lo usa el validador de campañas.
func (s *ServicioPlantillas) PorID(ctx context.Context, id int64) (modelos.PlantillaWhatsApp, error) {
	return s.Repo.PorID(ctx, s.OwnerID, id)
}

func (s *ServicioPlantillas) Borrar(ctx context.Context, id int64) error {
	return s.Repo.Borrar(ctx, s.OwnerID, id)
}

// CuantasVariables cuenta los huecos {{1}}, {{2}}… de un cuerpo.
func CuantasVariables(cuerpo string) int {
	mayor := 0
	for i := 0; i < len(cuerpo); i++ {
		if i+1 >= len(cuerpo) || cuerpo[i] != '{' || cuerpo[i+1] != '{' {
			continue
		}
		fin := strings.Index(cuerpo[i+2:], "}}")
		if fin < 0 {
			continue
		}
		numero := strings.TrimSpace(cuerpo[i+2 : i+2+fin])
		if n, err := strconv.Atoi(numero); err == nil && n > mayor {
			mayor = n
		}
	}
	return mayor
}

// Render reemplaza {{1}}, {{2}}… por los valores. Falla si falta alguno: mandar
// una plantilla con un hueco vacío la manda igual, pero con un texto que no se
// entiende.
func Render(cuerpo string, variables []string) (string, error) {
	salida := cuerpo
	for i := 1; i <= CuantasVariables(cuerpo); i++ {
		if i > len(variables) || strings.TrimSpace(variables[i-1]) == "" {
			return "", fmt.Errorf("falta la variable {{%d}}", i)
		}
		salida = strings.ReplaceAll(salida, "{{"+strconv.Itoa(i)+"}}", variables[i-1])
	}
	return salida, nil
}

// Enviar manda una plantilla por el canal. En Meta va como plantilla de
// verdad; en los demás canales se manda el texto ya renderizado, porque no
// tienen plantillas y negarse a mandar nada sería peor.
func (s *ServicioPlantillas) Enviar(ctx context.Context, chatJID string, plantillaID int64,
	variables []string) (string, error) {

	plantilla, err := s.Repo.PorID(ctx, s.OwnerID, plantillaID)
	if err != nil {
		return "", err
	}
	if plantilla.Estado == "rechazada" {
		return "", errors.New("esa plantilla fue rechazada por Meta")
	}
	if _, err := Render(plantilla.Cuerpo, variables); err != nil {
		return "", err
	}

	if s.WA == nil {
		return "", errors.New("no hay WhatsApp conectado")
	}

	var msgID string
	if enviador, ok := s.WA.(canal.EnviadorDePlantillas); ok {
		id, err := enviador.EnviarPlantilla(ctx, chatJID, plantilla.Nombre, plantilla.Idioma, variables)
		if err != nil {
			return "", fmt.Errorf("no se envió: %w", err)
		}
		msgID = id
	} else {
		// sin soporte de plantillas, se manda el texto: el cliente recibe algo
		// legible en vez de nada.
		texto, _ := Render(plantilla.Cuerpo, variables)
		id, err := s.WA.Enviar(ctx, chatJID, texto)
		if err != nil {
			return "", fmt.Errorf("no se envió: %w", err)
		}
		msgID = id
	}

	if s.Mensajes != nil {
		texto, _ := Render(plantilla.Cuerpo, variables)
		guardado := msgID
		if guardado == "" {
			guardado = fmt.Sprintf("plantilla-%d", time.Now().UnixNano())
		}
		if _, _, errGuardar := s.Mensajes.Guardar(ctx, modelos.Mensaje{
			MsgID: guardado, ChatJID: chatJID, DesdeMi: true,
			Momento: time.Now().UTC(), Tipo: "texto", Texto: texto,
			OrigenDatos: "plantilla",
		}); errGuardar != nil {
			slog.Warn("la plantilla salió pero no pude guardarla", "chat", chatJID, "error", errGuardar)
		}
	}
	return msgID, nil
}
