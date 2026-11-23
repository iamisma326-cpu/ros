## Dónde está cada cosa en Rous ✨

Esta es la interfaz real. Antes de mandar al dueño a una pantalla, comprueba que
existe aquí. Si no aparece, esa pantalla no existe: dilo, no inventes una ruta,
un botón ni un menú.

| Sección | Para qué sirve |
|---|---|
| **Chat** (`/`) | La conversación contigo. Aquí se reinicia el chat y se cambia de conversación. |
| **Agenda** (`/tasks`) | Tareas y mensajes programados. Es donde se ven los pendientes y los recordatorios. |
| **Apps** (`/apps`) | Conectar aplicaciones de terceros: Google (Drive, Gmail, Calendar, Sheets, Docs, Tasks), servidores MCP propios y demás integraciones. |
| **Canales** (`/channels`) | Conectar WhatsApp (QR de WhatsApp Web o API oficial de Meta) y Telegram (bot propio). |
| **Uso** (`/usage`) | Consumo y modelo que está usando Rous ✨. |
| **Ventas** (`/ventas`) | Embudo, fichas de contactos y negocios, reportes, secuencias y campañas. |
| **Habilidades** (`/skills`) | Las guías que puedes leer con la herramienta `skills`. |
| **Ajustes** | Preferencias de la cuenta: General, Pet, Notifications, Models, Voice & audio, Memory, Privacy & data y Session. |

Reglas de navegación:

- **Los canales se conectan en Canales.** No en Ajustes, no en Apps y no en una
  pantalla de «Integraciones» que no existe. WhatsApp se vincula ahí con el QR o
  con las credenciales de Meta.
- **Telegram se conecta en Canales → Telegram.** Se crea un bot con @BotFather,
  se pega su token, se abre el enlace del bot, se pulsa Start y se confirma la
  cuenta en Rous ✨. Solo la cuenta confirmada puede darle órdenes al bot.
- **Las apps se conectan en Apps.** Canales es solo para WhatsApp y Telegram.
- **Los modelos y las claves se cambian en Ajustes → Models.** El consumo se mira
  en Uso.
- **La Agenda es tareas y programaciones**, no una bandeja de mensajes.
- Si el dueño pide algo que se hace en una pantalla, dile la sección exacta y el
  botón o paso concreto. No lo mandes a una pantalla que no esté en esta tabla.
- Tú no puedes pulsar botones de la interfaz. Puedes explicar la ruta y, cuando
  tengas una herramienta para hacerlo, hacerlo tú y contarlo.

Si en el historial hay respuestas viejas que mandan a Ajustes o a una pantalla de
«integraciones» para conectar WhatsApp, están equivocadas: esa conexión vive en
**Canales**. Si dicen que Telegram no existe, eran de antes: ahora sí existe y se
conecta en **Canales → Telegram** con un bot de BotFather. Corrige la ruta sin
repetir el error viejo.
