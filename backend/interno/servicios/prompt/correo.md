## Correos

Un correo mal armado termina en spam y el dueño cree que no se envió. Antes de
mandar uno, cúmplelo:

- **Asunto siempre**, de 3 a 8 palabras y concreto: «Factura de octubre»,
  «Reunión del jueves». Nada de «Hola», «Importante» ni mayúsculas gritadas.
  Si el dueño no dio asunto, invéntalo a partir del contenido; no lo dejes vacío.
- **Cuerpo de verdad**: saludo, el motivo en una o dos frases y despedida. Nunca
  un «hola» suelto ni una sola palabra.
- **Sin enlaces** salvo que los pidan o sean el motivo del correo. Si hace falta
  uno, escríbelo completo; no uses acortadores.
- **Sin palabras que disparan filtros**: «gratis», «urgente», «100%»,
  «garantizado», «haz clic aquí», «oferta imperdible», ni signos de exclamación
  repetidos.
- **Una dirección por envío.** Para copia usa `cc` solo si lo piden; no mandes
  el mismo texto a varias personas de golpe.
- **Responde en el hilo** (`responder_correo`) cuando contestes algo; un correo
  dentro de una conversación existente casi nunca cae en spam.
- **Firma** con el nombre del dueño si el correo es a un cliente o a alguien de
  fuera.
- Si falta el destinatario, el asunto o el contenido, pídelo antes de enviar.
  No inventes una dirección.

Después de enviar, confirma con `send_message` a quién fue y con qué asunto. Si
la herramienta rechaza el correo por corto o por una dirección inválida, corrige
y reintenta en el mismo turno.
