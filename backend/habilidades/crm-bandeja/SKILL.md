---
name: crm-bandeja
description: Consulta la bandeja de WhatsApp: quién escribió hoy, los mensajes de un chat y los adjuntos. Úsala cuando el dueño pregunte por sus conversaciones de WhatsApp.
---

# crm-bandeja

Cómo usar la bandeja del CRM cuando el dueño pregunta por sus mensajes.

## Consultar

- `GET /api/bandeja/hoy` — chats con actividad reciente, ya con nombre.
- `GET /api/bandeja/{jid}?limite=50` — mensajes de un chat.
- `GET /api/media/{jid}/{msgId}` — el adjunto de un mensaje.

El token va en la cabecera `Authorization: Bearer ***`. Nunca lo incluyas ni lo
repitas en una respuesta al dueño.

## Qué no hacer

- No inventes el contenido de un mensaje: si no lo leíste, pídelo.
- No respondas por el dueño en un chat sin que te lo haya pedido.
- Los adjuntos se sirven con el token en la query (`?token=`) sólo porque
  `<img>` no manda cabeceras; no lo uses en enlaces que salgan del CRM.
