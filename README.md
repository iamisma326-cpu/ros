# Ros✨

Agente personal que conversa por WhatsApp. Backend en Go e interfaz web en
React.

Ros es un agente que vive en tu WhatsApp: entiende pedidos en lenguaje natural,
recuerda contexto entre conversaciones, ejecuta tareas programadas y se conecta
a tus apps. Tú le escribes como a una persona; él actúa.

## Por qué existe

Un agente que corre en un servidor de 512 MB, sin navegador propio:

| | Ros |
|---|---|
| Servidor | Go, sin navegador |
| Memoria en reposo | **15 MB** |
| Canal | WhatsApp (whatsmeow) + API propia de Meta |
| Modelo | cualquiera: OpenAI, Anthropic, Gemini, Ollama |

La interfaz vive en el navegador y solo habla con el backend de Ros.

## Estructura

```
ros/
  backend/          Go: agente, herramientas, memoria, WhatsApp
    cmd/servidor/   punto de entrada
    interno/
      modelos/       el "modelo" del MVC: tipos y reglas de negocio
      repositorios/  acceso a Postgres, con las 9 migraciones
      servicios/     la logica: turnos, herramientas, memoria, canales
      controlador/   HTTP: rutas y validacion
      herramientas/  las 20 herramientas que el agente puede usar
      canales/       whatsmeow y la API de Meta
    habilidades/     30 habilidades en espanol (instrucciones del agente)
  web/              React + Vite: la interfaz
    src/pages/      las pantallas
    src/components/ los componentes
    src/shared/     tipos compartidos con el backend
```

El flujo es el de siempre: `controlador` recibe, `servicio` decide,
`repositorio` persiste, `modelo` define.

## Arrancar en local

Necesitas Go 1.25+, Node 22+ y Postgres 17.

```bash
# base de datos
createdb ros
export DATABASE_URL="postgres://localhost/ros?sslmode=disable"

# backend
cd backend
go run ./cmd/servidor          # escucha en :8080, aplica migraciones al arrancar

# web, en otra terminal
cd web
pnpm install
pnpm dev                       # escucha en :4310
```

La interfaz espera el backend en `/api`. En desarrollo Vite lo redirige; en
produccion `web/vercel.json` lo reenvia al backend de Railway (misma origen,
así la cookie de acceso viaja sin CORS).

### Variables de entorno

| Variable | Para que |
|---|---|
| `DATABASE_URL` | Postgres (Neon). Sin esto no arranca |
| `TOKEN_CRM` | el token de acceso. La pantalla "Connect to Ros" lo pide y deja la cookie |
| `BOVEDA_CLAVE` | 32 bytes en base64. Cifra los tokens de las apps conectadas |
| `TRANSPORTE_WA` | transporte inicial: `whatsmeow` (por defecto, QR) o `meta` (API oficial). La conexión oficial también se configura desde Canales |
| `AGENTE_ACTIVO` | `true` enciende el agente; sin esto solo hay bandeja |
| `AGENTE_GRUPOS` | `true` permite que el agente responda en grupos de WhatsApp. Por defecto está apagado: los mensajes se guardan, pero el agente no interviene |
| `OPENROUTER_API_KEY` | clave del modelo (o `LLM_API_KEY` / `NVIDIA_API_KEY`) |
| `LLM_MODELO` | por defecto `openai/gpt-4o-mini` con OpenRouter |
| `GROQ_API_KEY` | transcribe las notas de voz con Whisper. Sin esto, el audio se guarda como "Nota de voz" |
| `TRANSCRIPCION_MODELO` | por defecto `whisper-large-v3-turbo` |
| `TRANSCRIPCION_IDIOMA` | idioma de las notas de voz; por defecto `es` |
| `ORIGENES_PERMITIDOS` | dominios del frontend separados por coma, para CORS directo |

La API oficial de Meta se puede conectar desde **Canales → WhatsApp → API de WhatsApp (Meta)**:
se piden el ID del número, el ID de la cuenta WABA, el token de acceso y el secreto de la app. Ros
valida las credenciales contra Graph antes de guardarlas (cifradas con `BOVEDA_CLAVE`), activa el
transporte al instante y muestra la URL y el token que hay que pegar en el webhook de Meta. Las
variables `WHATSAPP_*` siguen sirviendo como respaldo para despliegues que ya las usaban.

## Despliegue

| Pieza | Donde | Como |
|---|---|---|
| Interfaz | Vercel | proyecto `ros`, root directory `web`, conectado a `main` |
| Backend | Railway | servicio desde `backend/Dockerfile`, healthcheck `/api/salud` |
| Base | Neon | proyecto `ros`; las migraciones se aplican al arrancar |

Cada push a `main` reconstruye la interfaz en Vercel y el backend en Railway.
La primera visita pide el token (`/api/access`) y a partir de ahi la cookie
`ros_token` mantiene la sesion.


## Tests

```bash
cd backend && DATABASE_URL=... go test -p 1 ./    # 277 tests
cd web && pnpm exec tsc --noEmit                  # tipos
cd web && pnpm exec vite build                    # construccion
```

`-p 1` no es opcional: los tests comparten la base de datos y crean las tablas.

## Estado

R0 (esqueleto) hecho: el backend compila y pasa sus tests, la interfaz compila
y construye. Falta conectar la interfaz con el backend: las 42 llamadas que
la UI ya hace contra los endpoints de Ros. Sin eso, la interfaz arranca y
muestra un error de red — es lo siguiente.

El detalle del plan, fase por fase, esta en `PLAN-ROS.md` del repositorio de
trabajo.

## Licencia

Apache-2.0. Ver `NOTICE` para las atribuciones de terceros.
