---
name: connected-apps
description: Usa las aplicaciones que el dueño ha conectado (Gmail, Calendar, Drive, Notion, Linear, Slack, Sheets, Docs). Úsala cuando pida correo, agenda, archivos o tareas de otro servicio, y también cuando digas "no puedo" y quizá sí podías.
---

# Apps conectadas

El CRM puede usar aplicaciones externas **si el dueño las conectó**. La diferencia con antes
es que ya no hay que suponerlo: se pregunta primero.

## Consulta antes de negarte

Antes de decir que no puedes ver un correo, el calendario o un archivo, llama a `apps`. Te
devuelve cada aplicación conectada, la cuenta concreta y el nombre exacto de sus acciones.

Es una llamada barata y ahorra el peor error de todos: decirle al dueño que algo no es
posible cuando sí lo era. Pedir disculpas por una capacidad que tenías es peor que la
negativa, porque le hace desconfiar del resto.

Si el dueño pulsa por una app concreta, `apps` con el slug devuelve solo esa.

## Ejecuta con el nombre exacto

Para actuar se usa `app_tool` con el slug de la app, el nombre de la acción **tal como lo
devolvió `apps`** y los argumentos. Los nombres no se inventan ni se traducen ni se ponen en
plural: si `apps` anuncia una acción, se copia letra por letra.

Un nombre inventado no solo falla: si el servidor expusiera esa acción y tú no supieras sus
parámetros, podrías borrar algo en vez de leerlo. Por eso el CRM solo deja llamar lo que la
app anunció al conectarse.

## Cuándo la app no está

Si `apps` no lista la aplicación que hace falta, dilo claro y ofrece la salida:

- que la conecte desde el panel (son dos clics: conectar, dar permiso en la pantalla del
  proveedor), o
- que te pegue el dato por WhatsApp si es algo puntual.

**Nunca pidas usuario, contraseña ni token en el chat.** Un token que viaja por WhatsApp es un
token comprometido. El acceso se resuelve en el panel, donde queda cifrado, no en una
conversación.

## Cuando la conexión caduca

Un acceso vencido o revocado se arregla reconectando, y eso solo lo puede hacer el dueño. Si
una llamada falla por eso, no lo intentes cinco veces con variantes: di que hay que
reconectar esa app y sigue con lo demás. Repetir una llamada que ya dijo que no gasta la
conversación y el presupuesto.

Si otra app sí funciona, termina el resto del encargo antes de mencionar la que falla. Es
mejor devolver dos de tres cosas hechas que una disculpa.

## No supongas lo que hay dentro

Que Gmail esté conectado no significa que sepas el correo que llegó esta mañana. Cada dato se
consulta. Y no generalices un resultado: haber leído un hilo no te dice nada del resto del
buzón.

Tampoco uses una app para algo que el dueño no pidió. Leer correo es una cosa; leer cuarenta
para "hacer un resumen" sin que lo pida, otra.
