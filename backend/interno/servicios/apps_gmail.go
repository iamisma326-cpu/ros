package servicios

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Gmail por API REST con el cliente OAuth propio. Los scopes son restringidos:
// funcionan con la app en modo de prueba de Google Cloud (usuarios de prueba),
// pero Google exige verificación + auditoría CASA para publicarla.

func herramientasDeGmail() []HerramientaDirecta {
	return []HerramientaDirecta{
		{
			Nombre: "listar_correos",
			Descripcion: "Busca correos en Gmail y devuelve remitente, fecha, asunto e id de cada uno. " +
				"La consulta usa la sintaxis de Gmail (ej: «is:unread», «from:alguien@x.com», «subject:factura»).",
			Esquema: esquemaDe(map[string]any{
				"consulta": campo("búsqueda de Gmail; por defecto la bandeja de entrada"),
				"cuantos":  campo("cuántos correos como máximo, por defecto 10"),
			}),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				cuantos := cuantosDe(args, 10)
				maximo, _ := strconv.Atoi(cuantos)
				consulta := textoDe(args, "consulta")
				if consulta == "" {
					consulta = "in:inbox"
				}
				valores := url.Values{}
				valores.Set("maxResults", cuantos)
				valores.Set("q", consulta)

				pendientes := []string{}
				var siguiente func() *peticionDirecta
				siguiente = func() *peticionDirecta {
					if len(pendientes) == 0 {
						return nil
					}
					id := pendientes[0]
					pendientes = pendientes[1:]
					return &peticionDirecta{
						Metodo: http.MethodGet,
						Ruta: "/users/me/messages/" + url.PathEscape(id) +
							"?format=metadata&metadataHeaders=From&metadataHeaders=Subject&metadataHeaders=Date",
						Pasos:   maximo + 1,
						Resumen: resumenDeCorreo,
						Despues: func([]byte) (*peticionDirecta, error) {
							return siguiente(), nil
						},
					}
				}

				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/users/me/messages?" + valores.Encode(),
					Pasos:  maximo + 1,
					Resumen: func(datos []byte) string {
						var salida struct {
							Messages []struct {
								ID string `json:"id"`
							} `json:"messages"`
						}
						if json.Unmarshal(datos, &salida) != nil || len(salida.Messages) == 0 {
							return "no hay correos que coincidan con «" + consulta + "»"
						}
						for _, m := range salida.Messages {
							if m.ID != "" {
								pendientes = append(pendientes, m.ID)
							}
						}
						if len(pendientes) == 0 {
							return "no hay correos que coincidan con «" + consulta + "»"
						}
						return ""
					},
					Despues: func([]byte) (*peticionDirecta, error) {
						return siguiente(), nil
					},
				}, nil
			},
		},
		{
			Nombre: "leer_correo",
			Descripcion: "Devuelve remitente, destinatarios, fecha, asunto y cuerpo de un correo. " +
				"El id sale de listar_correos.",
			Esquema: esquemaDe(map[string]any{
				"id": campo("id del correo"),
			}, "id"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id := textoDe(args, "id")
				if id == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `id`")
				}
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta:   "/users/me/messages/" + url.PathEscape(id) + "?format=full",
					Resumen: func(datos []byte) string {
						msg, err := mensajeDeGmail(datos)
						if err != nil {
							return recortarTexto(string(datos), 500)
						}
						lineas := []string{
							"De: " + cabeceraDeGmail(msg.Payload.Headers, "From"),
							"Para: " + cabeceraDeGmail(msg.Payload.Headers, "To"),
							"Fecha: " + fechaDeGmail(msg),
							"Asunto: " + cabeceraDeGmail(msg.Payload.Headers, "Subject"),
						}
						cuerpo := cuerpoDeGmail(msg.Payload)
						if cuerpo == "" {
							cuerpo = msg.Snippet
						}
						if cuerpo == "" {
							cuerpo = "(sin cuerpo de texto)"
						}
						lineas = append(lineas, "", recortarTexto(cuerpo, 4000))
						return strings.Join(lineas, "\n")
					},
				}, nil
			},
		},
		{
			Nombre: "enviar_correo",
			Descripcion: "Envía un correo nuevo en texto plano. Si no das asunto, se saca del cuerpo. " +
				"Un correo de una sola palabra se rechaza: escribe saludo, motivo y despedida.",
			Esquema: esquemaDe(map[string]any{
				"para":   campo("dirección del destinatario"),
				"asunto": campo("asunto del correo; si falta, se genera a partir del cuerpo"),
				"cuerpo": campo("texto del correo, con saludo y despedida"),
				"cc":     campo("dirección en copia, opcional"),
			}, "para", "cuerpo"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				para, asunto, cuerpo, err := PrepararCorreoNuevo(
					textoDe(args, "para"), textoDe(args, "asunto"), textoDe(args, "cuerpo"))
				if err != nil {
					return peticionDirecta{}, err
				}
				cc := textoDe(args, "cc")
				if cc != "" {
					if err := ValidarDestinatarios(cc); err != nil {
						return peticionDirecta{}, err
					}
				}
				crudo := mensajeRFC822(para, asunto, cuerpo, cc, "", "")
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/users/me/messages/send",
					Cuerpo: map[string]any{"raw": crudo},
					Resumen: func(datos []byte) string {
						return resumenDeEnvio(datos, para)
					},
				}, nil
			},
		},
		{
			Nombre: "responder_correo",
			Descripcion: "Contesta a un correo manteniéndolo en el mismo hilo, con «Re:» y las cabeceras de respuesta. " +
				"El id sale de listar_correos.",
			Esquema: esquemaDe(map[string]any{
				"id":     campo("id del correo al que se responde"),
				"cuerpo": campo("texto de la respuesta"),
			}, "id", "cuerpo"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id, cuerpo := textoDe(args, "id"), textoDe(args, "cuerpo")
				if id == "" || cuerpo == "" {
					return peticionDirecta{}, fmt.Errorf("hacen falta `id` y `cuerpo`")
				}
				return peticionDirecta{
					Metodo: http.MethodGet,
					Ruta: "/users/me/messages/" + url.PathEscape(id) +
						"?format=metadata&metadataHeaders=From&metadataHeaders=Subject&metadataHeaders=Message-ID&metadataHeaders=References",
					Resumen: func([]byte) string { return "" },
					Despues: func(datos []byte) (*peticionDirecta, error) {
						msg, err := mensajeDeGmail(datos)
						if err != nil {
							return nil, fmt.Errorf("no pude leer el correo original: %w", err)
						}
						para := cabeceraDeGmail(msg.Payload.Headers, "From")
						if para == "" {
							return nil, fmt.Errorf("el correo original no dice de quién viene")
						}
						para, cuerpo, err := PrepararRespuesta(para, cuerpo)
						if err != nil {
							return nil, err
						}
						asunto := cabeceraDeGmail(msg.Payload.Headers, "Subject")
						if !strings.HasPrefix(strings.ToLower(asunto), "re:") {
							asunto = "Re: " + asunto
						}
						idUnico := cabeceraDeGmail(msg.Payload.Headers, "Message-ID")
						referencias := cabeceraDeGmail(msg.Payload.Headers, "References")
						if referencias != "" && idUnico != "" {
							referencias += " " + idUnico
						} else if idUnico != "" {
							referencias = idUnico
						}
						crudo := mensajeRFC822(para, asunto, cuerpo, "", idUnico, referencias)
						cuerpoEnvio := map[string]any{"raw": crudo}
						if msg.ThreadID != "" {
							cuerpoEnvio["threadId"] = msg.ThreadID
						}
						return &peticionDirecta{
							Metodo: http.MethodPost,
							Ruta:   "/users/me/messages/send",
							Cuerpo: cuerpoEnvio,
							Resumen: func(datos []byte) string {
								return resumenDeEnvio(datos, para)
							},
						}, nil
					},
				}, nil
			},
		},
		{
			Nombre:      "marcar_correo",
			Descripcion: "Cambia el estado de un correo: marcarlo como leído, devolverlo a no leído o archivarlo (quitarlo de la bandeja).",
			Esquema: esquemaDe(map[string]any{
				"id":     campo("id del correo"),
				"accion": campo("«leido», «no leido» o «archivar»"),
			}, "id", "accion"),
			Armar: func(args map[string]any) (peticionDirecta, error) {
				id := textoDe(args, "id")
				if id == "" {
					return peticionDirecta{}, fmt.Errorf("hace falta `id`")
				}
				accion := strings.ToLower(strings.TrimSpace(textoDe(args, "accion")))
				cuerpo := map[string]any{}
				var resumen string
				switch accion {
				case "leido", "leído":
					cuerpo["removeLabelIds"] = []string{"UNREAD"}
					resumen = "correo marcado como leído"
				case "no leido", "no leído", "noleido":
					cuerpo["addLabelIds"] = []string{"UNREAD"}
					resumen = "correo marcado como no leído"
				case "archivar", "archivado":
					cuerpo["removeLabelIds"] = []string{"INBOX"}
					resumen = "correo archivado"
				default:
					return peticionDirecta{}, fmt.Errorf("`accion` tiene que ser «leido», «no leido» o «archivar», no %q", accion)
				}
				return peticionDirecta{
					Metodo: http.MethodPost,
					Ruta:   "/users/me/messages/" + url.PathEscape(id) + "/modify",
					Cuerpo: cuerpo,
					Resumen: func([]byte) string {
						return resumen
					},
				}, nil
			},
		},
	}
}

type correoGmail struct {
	ID           string `json:"id"`
	ThreadID     string `json:"threadId"`
	Snippet      string `json:"snippet"`
	InternalDate string `json:"internalDate"`
	Payload      struct {
		MimeType string `json:"mimeType"`
		Headers  []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"headers"`
		Body struct {
			Data string `json:"data"`
		} `json:"body"`
		Parts []parteGmail `json:"parts"`
	} `json:"payload"`
}

type parteGmail struct {
	MimeType string `json:"mimeType"`
	Headers  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"headers"`
	Body struct {
		Data string `json:"data"`
	} `json:"body"`
	Parts []parteGmail `json:"parts"`
}

func mensajeDeGmail(datos []byte) (correoGmail, error) {
	var msg correoGmail
	if err := json.Unmarshal(datos, &msg); err != nil {
		return correoGmail{}, err
	}
	return msg, nil
}

func cabeceraDeGmail(cabeceras []struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}, nombre string) string {
	for _, h := range cabeceras {
		if strings.EqualFold(h.Name, nombre) {
			return strings.TrimSpace(h.Value)
		}
	}
	return ""
}

func fechaDeGmail(msg correoGmail) string {
	if ms, err := strconv.ParseInt(strings.TrimSpace(msg.InternalDate), 10, 64); err == nil && ms > 0 {
		return time.UnixMilli(ms).Format("2006-01-02 15:04 -0700")
	}
	cruda := cabeceraDeGmail(msg.Payload.Headers, "Date")
	if fecha, err := mail.ParseDate(cruda); err == nil {
		return fecha.Format("2006-01-02 15:04 -0700")
	}
	return recortarTexto(cruda, 40)
}

func resumenDeCorreo(datos []byte) string {
	msg, err := mensajeDeGmail(datos)
	if err != nil {
		return recortarTexto(string(datos), 300)
	}
	de := cabeceraDeGmail(msg.Payload.Headers, "From")
	asunto := cabeceraDeGmail(msg.Payload.Headers, "Subject")
	if asunto == "" {
		asunto = "(sin asunto)"
	}
	linea := fmt.Sprintf("- %s · %s · %s", fechaDeGmail(msg), recortarTexto(de, 80), recortarTexto(asunto, 140))
	if msg.ID != "" {
		linea += " [id: " + msg.ID + "]"
	}
	return linea
}

func resumenDeEnvio(datos []byte, para string) string {
	var salida struct {
		ID       string `json:"id"`
		ThreadID string `json:"threadId"`
	}
	if json.Unmarshal(datos, &salida) != nil || salida.ID == "" {
		return "correo enviado a " + para
	}
	return fmt.Sprintf("correo enviado a %s (id %s, hilo %s)", para, salida.ID, salida.ThreadID)
}

func cuerpoDeGmail(p parteGmail) string {
	if texto := textoDeLaParte(p, "text/plain"); texto != "" {
		return texto
	}
	if html := textoDeLaParte(p, "text/html"); html != "" {
		return textoPlanoDeHTML(html)
	}
	return ""
}

func textoDeLaParte(p parteGmail, tipo string) string {
	if strings.EqualFold(p.MimeType, tipo) && p.Body.Data != "" {
		return decodificarGmail(p.Body.Data)
	}
	for _, hija := range p.Parts {
		if texto := textoDeLaParte(hija, tipo); texto != "" {
			return texto
		}
	}
	return ""
}

func decodificarGmail(crudo string) string {
	limpio := strings.TrimSpace(crudo)
	if datos, err := base64.RawURLEncoding.DecodeString(limpio); err == nil {
		return string(datos)
	}
	if datos, err := base64.URLEncoding.DecodeString(limpio); err == nil {
		return string(datos)
	}
	return ""
}

func textoPlanoDeHTML(html string) string {
	var b strings.Builder
	dentroEtiqueta := false
	for _, r := range html {
		switch {
		case r == '<':
			dentroEtiqueta = true
		case r == '>':
			dentroEtiqueta = false
			b.WriteRune(' ')
		case !dentroEtiqueta:
			b.WriteRune(r)
		}
	}
	texto := b.String()
	reemplazos := map[string]string{
		"&nbsp;": " ",
		"&amp;":  "&",
		"&lt;":   "<",
		"&gt;":   ">",
		"&quot;": `"`,
		"&#39;":  "'",
		"&#x27;": "'",
	}
	for viejo, nuevo := range reemplazos {
		texto = strings.ReplaceAll(texto, viejo, nuevo)
	}
	return strings.TrimSpace(juntarEspacios(texto))
}

func juntarEspacios(s string) string {
	var b strings.Builder
	espacio := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			espacio = true
			continue
		}
		if espacio && b.Len() > 0 {
			b.WriteRune(' ')
		}
		espacio = false
		b.WriteRune(r)
	}
	return b.String()
}

func mensajeRFC822(para, asunto, cuerpo, cc, enRespuestaA, referencias string) string {
	lineas := []string{
		"To: " + sinSalto(para),
		"Subject: " + codificarAsuntoGmail(asunto),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		`Content-Type: text/plain; charset="UTF-8"`,
		"Content-Transfer-Encoding: base64",
	}
	if cc != "" {
		lineas = append(lineas, "Cc: "+sinSalto(cc))
	}
	if enRespuestaA != "" {
		lineas = append(lineas, "In-Reply-To: "+sinSalto(enRespuestaA))
	}
	if referencias != "" {
		lineas = append(lineas, "References: "+sinSalto(referencias))
	}
	mensaje := strings.Join(lineas, "\r\n") + "\r\n\r\n" + base64EnLineas(cuerpo)
	return base64.RawURLEncoding.EncodeToString([]byte(mensaje))
}

func codificarAsuntoGmail(asunto string) string {
	limpio := sinSalto(asunto)
	esASCII := true
	for _, r := range limpio {
		if r > 127 {
			esASCII = false
			break
		}
	}
	if esASCII {
		return limpio
	}
	return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(limpio)) + "?="
}

func sinSalto(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(s))
}

func base64EnLineas(texto string) string {
	crudo := base64.StdEncoding.EncodeToString([]byte(texto))
	var b strings.Builder
	for len(crudo) > 76 {
		b.WriteString(crudo[:76])
		b.WriteString("\r\n")
		crudo = crudo[76:]
	}
	b.WriteString(crudo)
	return b.String()
}
