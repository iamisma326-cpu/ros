// la bóveda vista desde la interfaz: logins y tarjetas.
//
// reglas que no son obvias:
//
//   - la lista nunca lleva secretos. el contrato solo pide usuario, origen y
//     últimos cuatro dígitos; mandar más sería filtrar contraseñas a cada
//     carga de página
//   - el secreto se revela una vez, con POST y con el id del elemento: un GET
//     cacheable acabaría en el historial del navegador
//   - nada de esto se sirve sin token: son las credenciales del dueño
package controladores

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// ControladorBoveda sirve /api/vault.
type ControladorBoveda struct {
	Repo    *repositorios.RepoBoveda
	Boveda  *servicios.Boveda
	OwnerID string
}

// Rutas registra los endpoints de la bóveda.
func (c *ControladorBoveda) Rutas(r chi.Router) {
	r.Get("/api/vault", c.Lista)
	r.Post("/api/vault", c.Crear)
	r.Get("/api/vault/activity", c.Actividad)
	// importar un csv de otro gestor: la interfaz ya parsea el archivo, aquí
	// solo se valida y se guarda lo que falta
	r.Post("/api/vault/import", c.Importar)
	r.Get("/api/vault/sessions", c.Sesiones)
	r.Delete("/api/vault/sessions/{id}", c.CerrarSesion)
	// la interfaz pide los detalles con POST (lleva cuerpo vacío): se aceptan
	// los dos verbos para no romper el contrato portado
	r.Get("/api/vault/{id}/details", c.Detalles)
	r.Post("/api/vault/{id}/details", c.Detalles)
	r.Post("/api/vault/{id}/password", c.RevelarPassword)
	r.Post("/api/vault/{id}/card-number", c.RevelarTarjeta)
	r.Patch("/api/vault/{id}", c.Actualizar)
	r.Delete("/api/vault/{id}", c.Borrar)
}

func (c *ControladorBoveda) dueno() string {
	if c.OwnerID == "" {
		return "dueno"
	}
	return c.OwnerID
}

// entradaUI es la forma que pinta la lista. `kind` distingue login de tarjeta.
func entradaUI(e repositorios.EntradaBoveda) map[string]any {
	base := map[string]any{
		"kind":      e.Tipo,
		"id":        e.UUID,
		"label":     e.Etiqueta,
		"updatedAt": e.Actualizado.UTC().Format(time.RFC3339),
	}
	if e.Tipo == "card" {
		base["brand"] = e.Marca
		base["last4"] = e.Ultimos4
		base["expiryMonth"] = e.CaducaMes
		base["expiryYear"] = e.CaducaAno
		return base
	}
	base["origin"] = e.Origen
	base["usernameHint"] = e.Usuario
	base["username"] = e.Usuario
	// un login sin contraseña no es un error: se puede crear la ficha antes.
	// se mira TieneSecreto y no el blob: la lista no trae secretos
	if !e.TieneSecreto {
		base["unreadable"] = true
	}
	return base
}

func (c *ControladorBoveda) Lista(w http.ResponseWriter, r *http.Request) {
	lista, err := c.Repo.Listar(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la bóveda: "+err.Error())
		return
	}
	salida := make([]map[string]any, 0, len(lista))
	for _, e := range lista {
		salida = append(salida, entradaUI(e))
	}
	escribirJSON(w, http.StatusOK, salida)
}

// Crear acepta un login o una tarjeta. devuelve la entrada como la lista.
func (c *ControladorBoveda) Crear(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind             string `json:"kind"`
		Label            string `json:"label"`
		Origin           string `json:"origin"`
		Username         string `json:"username"`
		Password         string `json:"password"`
		AuthenticatorKey string `json:"authenticatorKey"`
		Brand            string `json:"brand"`
		Last4            string `json:"last4"`
		Cardholder       string `json:"cardholder"`
		ExpiryMonth      int    `json:"expiryMonth"`
		ExpiryYear       int    `json:"expiryYear"`
		CardNumber       string `json:"cardNumber"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	etiqueta := strings.TrimSpace(in.Label)
	if etiqueta == "" {
		escribirError(w, http.StatusBadRequest, "ponle un nombre")
		return
	}
	if utf8.RuneCountInString(etiqueta) > 120 {
		escribirError(w, http.StatusBadRequest, "el nombre es demasiado largo")
		return
	}

	e := repositorios.EntradaBoveda{
		OwnerID:  c.dueno(),
		Etiqueta: etiqueta,
		Origen:   normalizarOrigen(in.Origin),
	}

	switch in.Kind {
	case "login":
		e.Tipo = "login"
		e.Usuario = strings.TrimSpace(in.Username)
		if in.Password != "" {
			cifrado, err := c.sellar(in.Password)
			if err != nil {
				escribirError(w, http.StatusInternalServerError, err.Error())
				return
			}
			e.Secreto = cifrado
		}
		if in.AuthenticatorKey != "" {
			cifrado, err := c.sellar(in.AuthenticatorKey)
			if err != nil {
				escribirError(w, http.StatusInternalServerError, err.Error())
				return
			}
			e.TOTP = cifrado
			e.TieneTOTP = true
		}
	case "card":
		e.Tipo = "card"
		numero := soloDigitos(in.CardNumber)
		if in.CardNumber != "" && len(numero) < 12 {
			escribirError(w, http.StatusBadRequest, "el número de tarjeta no es válido")
			return
		}
		if numero != "" {
			cifrado, err := c.sellar(numero)
			if err != nil {
				escribirError(w, http.StatusInternalServerError, err.Error())
				return
			}
			e.Secreto = cifrado
			e.Ultimos4 = ultimos4(numero)
			e.Marca = in.Brand
			if e.Marca == "" {
				e.Marca = marcaDe(numero)
			}
		}
		e.Titular = strings.TrimSpace(in.Cardholder)
		e.CaducaMes = in.ExpiryMonth
		e.CaducaAno = in.ExpiryYear
	default:
		escribirError(w, http.StatusBadRequest, "tipo invalido: usa login o card")
		return
	}

	creada, err := c.Repo.Crear(r.Context(), e)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude guardar: "+err.Error())
		return
	}
	_ = c.Repo.Anotar(r.Context(), repositorios.ActividadBoveda{
		OwnerID:     c.dueno(),
		Accion:      "permission",
		Origen:      creada.Origen,
		EntradaID:   &creada.ID,
		TipoEntrada: creada.Tipo,
		Tarea:       "El dueño guardó " + creada.Etiqueta,
		Motivo:      "owner",
	})
	escribirJSON(w, http.StatusCreated, entradaUI(creada))
}

// Importar sirve POST /api/vault/import.
//
// la interfaz ya convirtió el CSV en logins; aquí se descartan los vacíos, se
// saltan los que ya existen (mismo origen y mismo usuario) y se cuenta lo que
// pasó. no se pisa nada: importar dos veces no duplica ni cambia contraseñas.
func (c *ControladorBoveda) Importar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Logins []struct {
			Label            string `json:"label"`
			Origin           string `json:"origin"`
			Username         string `json:"username"`
			Password         string `json:"password"`
			AuthenticatorKey string `json:"authenticatorKey"`
		} `json:"logins"`
	}
	// el archivo puede ser grande: 2000 logins de un export real no llegan a 2 MB
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	if len(in.Logins) == 0 {
		escribirError(w, http.StatusBadRequest, "el archivo no trae ningún acceso")
		return
	}

	existentes, err := c.Repo.Listar(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la bóveda: "+err.Error())
		return
	}
	yaEstan := map[string]bool{}
	for _, e := range existentes {
		if e.Tipo == "login" {
			yaEstan[claveDeImportacion(e.Origen, e.Usuario)] = true
		}
	}

	importados, repetidos, saltados, llaves := 0, 0, 0, 0
	for _, l := range in.Logins {
		origen := normalizarOrigen(l.Origin)
		usuario := strings.TrimSpace(l.Username)
		etiqueta := strings.TrimSpace(l.Label)
		if origen == "" || l.Password == "" {
			saltados++
			continue
		}
		if etiqueta == "" {
			etiqueta = origen
		}
		clave := claveDeImportacion(origen, usuario)
		if yaEstan[clave] {
			repetidos++
			continue
		}
		e := repositorios.EntradaBoveda{
			OwnerID:  c.dueno(),
			Tipo:     "login",
			Etiqueta: recortar(etiqueta, 120),
			Origen:   origen,
			Usuario:  usuario,
		}
		if cifrado, err := c.sellar(l.Password); err == nil {
			e.Secreto = cifrado
		} else {
			escribirError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if l.AuthenticatorKey != "" {
			if cifrado, err := c.sellar(l.AuthenticatorKey); err == nil {
				e.TOTP = cifrado
				e.TieneTOTP = true
			}
		}
		if _, err := c.Repo.Crear(r.Context(), e); err != nil {
			saltados++
			continue
		}
		yaEstan[clave] = true
		importados++
		if e.TieneTOTP {
			llaves++
		}
	}

	if importados > 0 {
		_ = c.Repo.Anotar(r.Context(), repositorios.ActividadBoveda{
			OwnerID:     c.dueno(),
			Accion:      "permission",
			TipoEntrada: "login",
			Tarea:       pluralDeImportacion(importados),
			Motivo:      "owner",
		})
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"imported":          importados,
		"existing":          repetidos,
		"skipped":           saltados,
		"authenticatorKeys": llaves,
	})
}

// claveDeImportacion unifica "ya está" por origen y usuario: dos logins del
// mismo sitio con usuarios distintos son dos accesos legítimos.
func claveDeImportacion(origen, usuario string) string {
	return origen + "\x00" + strings.ToLower(strings.TrimSpace(usuario))
}

func pluralDeImportacion(n int) string {
	if n == 1 {
		return "El dueño importó 1 acceso"
	}
	return "El dueño importó " + strconv.Itoa(n) + " accesos"
}

// recortar deja los nombres en un tamaño que la lista pueda pintar.
func recortar(texto string, maximo int) string {
	if utf8.RuneCountInString(texto) <= maximo {
		return texto
	}
	runas := []rune(texto)
	return string(runas[:maximo])
}

func (c *ControladorBoveda) Detalles(w http.ResponseWriter, r *http.Request) {
	e, ok := c.buscar(w, r)
	if !ok {
		return
	}
	salida := entradaUI(e)
	// los detalles no llevan el secreto, solo si lo hay
	salida["hasPassword"] = e.TieneSecreto
	salida["hasAuthenticator"] = e.TieneTOTP
	if e.Tipo == "card" {
		salida["cardholder"] = e.Titular
	}
	escribirJSON(w, http.StatusOK, salida)
}

func (c *ControladorBoveda) RevelarPassword(w http.ResponseWriter, r *http.Request) {
	e, ok := c.buscar(w, r)
	if !ok {
		return
	}
	if e.Secreto == nil {
		escribirError(w, http.StatusNotFound, "esa entrada no tiene contraseña guardada")
		return
	}
	claro, err := c.abrir(e.Secreto)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude descifrar la contraseña")
		return
	}
	c.anotarRevelacion(r, e, "contraseña")
	escribirJSON(w, http.StatusOK, map[string]any{"password": claro})
}

func (c *ControladorBoveda) RevelarTarjeta(w http.ResponseWriter, r *http.Request) {
	e, ok := c.buscar(w, r)
	if !ok {
		return
	}
	if e.Tipo != "card" || e.Secreto == nil {
		escribirError(w, http.StatusNotFound, "esa tarjeta no tiene número guardado")
		return
	}
	claro, err := c.abrir(e.Secreto)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude descifrar la tarjeta")
		return
	}
	c.anotarRevelacion(r, e, "tarjeta")
	escribirJSON(w, http.StatusOK, map[string]any{"cardNumber": claro})
}

func (c *ControladorBoveda) Actualizar(w http.ResponseWriter, r *http.Request) {
	e, ok := c.buscar(w, r)
	if !ok {
		return
	}
	var in struct {
		Label            *string `json:"label"`
		Origin           *string `json:"origin"`
		Username         *string `json:"username"`
		Password         *string `json:"password"`
		AuthenticatorKey *string `json:"authenticatorKey"`
		Brand            *string `json:"brand"`
		Cardholder       *string `json:"cardholder"`
		ExpiryMonth      *int    `json:"expiryMonth"`
		ExpiryYear       *int    `json:"expiryYear"`
		CardNumber       *string `json:"cardNumber"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}

	campos := repositorios.CamposBoveda{
		Etiqueta:  limpio(in.Label),
		Usuario:   limpio(in.Username),
		Marca:     limpio(in.Brand),
		Titular:   limpio(in.Cardholder),
		CaducaMes: in.ExpiryMonth,
		CaducaAno: in.ExpiryYear,
	}
	if in.Origin != nil {
		valor := normalizarOrigen(*in.Origin)
		campos.Origen = &valor
	}
	if in.Password != nil && *in.Password != "" {
		cifrado, err := c.sellar(*in.Password)
		if err != nil {
			escribirError(w, http.StatusInternalServerError, err.Error())
			return
		}
		campos.Secreto = cifrado
	}
	if in.AuthenticatorKey != nil {
		if *in.AuthenticatorKey == "" {
			si := false
			campos.TieneTOTP = &si
		} else {
			cifrado, err := c.sellar(*in.AuthenticatorKey)
			if err != nil {
				escribirError(w, http.StatusInternalServerError, err.Error())
				return
			}
			si := true
			campos.TOTP = cifrado
			campos.TieneTOTP = &si
		}
	}
	if in.CardNumber != nil && *in.CardNumber != "" {
		numero := soloDigitos(*in.CardNumber)
		if len(numero) < 12 {
			escribirError(w, http.StatusBadRequest, "el número de tarjeta no es válido")
			return
		}
		cifrado, err := c.sellar(numero)
		if err != nil {
			escribirError(w, http.StatusInternalServerError, err.Error())
			return
		}
		campos.Secreto = cifrado
		u4 := ultimos4(numero)
		campos.Ultimos4 = &u4
		if campos.Marca == nil {
			marca := marcaDe(numero)
			campos.Marca = &marca
		}
	}

	actualizada, err := c.Repo.Actualizar(r.Context(), c.dueno(), e.UUID, campos)
	if err != nil {
		if repositorios.EsNoEncontrado(err) {
			escribirError(w, http.StatusNotFound, "esa entrada no existe")
			return
		}
		escribirError(w, http.StatusInternalServerError, "no pude guardar: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, entradaUI(actualizada))
}

func (c *ControladorBoveda) Borrar(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ok, err := c.Repo.Borrar(r.Context(), c.dueno(), id)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude borrar: "+err.Error())
		return
	}
	if !ok {
		escribirError(w, http.StatusNotFound, "esa entrada no existe")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *ControladorBoveda) Actividad(w http.ResponseWriter, r *http.Request) {
	origen := r.URL.Query().Get("origin")
	entrada := r.URL.Query().Get("item")
	filas, err := c.Repo.Actividad(r.Context(), c.dueno(), origen, entrada, 50)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la actividad: "+err.Error())
		return
	}
	signIns, pagos, retenidos, err := c.Repo.ResumenSemana(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude resumir la semana: "+err.Error())
		return
	}

	entradas := make([]map[string]any, 0, len(filas))
	for _, a := range filas {
		fila := map[string]any{
			"id":     a.UUID,
			"at":     a.Momento.UTC().Format(time.RFC3339),
			"action": a.Accion,
			"origin": a.Origen,
			"task":   a.Tarea,
			"reason": a.Motivo,
		}
		if a.TipoEntrada != "" {
			fila["itemKind"] = a.TipoEntrada
		}
		if a.ImporteMinor != nil && a.Moneda != "" {
			fila["amount"] = map[string]any{"minor": *a.ImporteMinor, "currency": a.Moneda}
		}
		entradas = append(entradas, fila)
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"week": map[string]any{
			"signIns":  signIns,
			"payments": pagos,
			"held":     retenidos,
		},
		"entries": entradas,
	})
}

func (c *ControladorBoveda) Sesiones(w http.ResponseWriter, r *http.Request) {
	lista, err := c.Repo.Sesiones(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las sesiones: "+err.Error())
		return
	}
	salida := make([]map[string]any, 0, len(lista))
	for _, s := range lista {
		salida = append(salida, map[string]any{
			"id":        s.UUID,
			"origin":    s.Origen,
			"label":     s.Etiqueta,
			"startedAt": s.Abierta.UTC().Format(time.RFC3339),
			"lastSeen":  s.Ultima.UTC().Format(time.RFC3339),
		})
	}
	escribirJSON(w, http.StatusOK, salida)
}

func (c *ControladorBoveda) CerrarSesion(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ok, err := c.Repo.CerrarSesion(r.Context(), c.dueno(), id)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude cerrar la sesión: "+err.Error())
		return
	}
	if !ok {
		escribirError(w, http.StatusNotFound, "esa sesión no existe")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- ayudas ---

func (c *ControladorBoveda) buscar(w http.ResponseWriter, r *http.Request) (repositorios.EntradaBoveda, bool) {
	id := chi.URLParam(r, "id")
	e, err := c.Repo.PorUUID(r.Context(), c.dueno(), id)
	if err != nil {
		if repositorios.EsNoEncontrado(err) {
			escribirError(w, http.StatusNotFound, "esa entrada no existe")
			return e, false
		}
		escribirError(w, http.StatusInternalServerError, "no pude leer la entrada: "+err.Error())
		return e, false
	}
	return e, true
}

func (c *ControladorBoveda) sellar(claro string) ([]byte, error) {
	if c.Boveda == nil || !c.Boveda.Configurada() {
		return nil, errors.New("la bóveda no está configurada: falta BOVEDA_CLAVE")
	}
	return c.Boveda.Sellar([]byte(claro))
}

func (c *ControladorBoveda) abrir(cifrado []byte) (string, error) {
	if c.Boveda == nil || !c.Boveda.Configurada() {
		return "", errors.New("la bóveda no está configurada")
	}
	claro, err := c.Boveda.Abrir(cifrado)
	if err != nil {
		return "", err
	}
	return string(claro), nil
}

// anotarRevelacion deja rastro de que el dueño abrió un secreto. no se anota
// el valor: el registro es para saber qué pasó, no otra copia del secreto.
func (c *ControladorBoveda) anotarRevelacion(r *http.Request, e repositorios.EntradaBoveda, que string) {
	_ = c.Repo.Anotar(r.Context(), repositorios.ActividadBoveda{
		OwnerID:     c.dueno(),
		Accion:      "reveal",
		Origen:      e.Origen,
		EntradaID:   &e.ID,
		TipoEntrada: e.Tipo,
		Tarea:       "El dueño abrió la " + que + " de " + e.Etiqueta,
		Motivo:      "owner",
	})
}

func limpio(valor *string) *string {
	if valor == nil {
		return nil
	}
	recortado := strings.TrimSpace(*valor)
	return &recortado
}

func ultimos4(numero string) string {
	if len(numero) <= 4 {
		return numero
	}
	return numero[len(numero)-4:]
}

// marcaDe adivina la marca por el prefijo. es solo para pintar el icono: si
// no coincide, el dueño puede corregirla.
func marcaDe(numero string) string {
	switch {
	case strings.HasPrefix(numero, "4"):
		return "Visa"
	case strings.HasPrefix(numero, "5"), strings.HasPrefix(numero, "2"):
		return "Mastercard"
	case strings.HasPrefix(numero, "3"):
		return "American Express"
	case strings.HasPrefix(numero, "6"):
		return "Discover"
	default:
		return "Tarjeta"
	}
}

// normalizarOrigen deja el origen como "ejemplo.com": sin esquema, sin barra
// final y en minúsculas, para que dos formas del mismo sitio agrupen juntas.
func normalizarOrigen(origen string) string {
	recortado := strings.ToLower(strings.TrimSpace(origen))
	recortado = strings.TrimPrefix(recortado, "https://")
	recortado = strings.TrimPrefix(recortado, "http://")
	recortado = strings.TrimSuffix(recortado, "/")
	if i := strings.Index(recortado, "/"); i > 0 {
		recortado = recortado[:i]
	}
	if utf8.RuneCountInString(recortado) > 200 {
		recortado = string([]rune(recortado)[:200])
	}
	return recortado
}
