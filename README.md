# Ros✨

Agente personal que conversa por WhatsApp. Reimplementación en Go de
[nod](https://github.com/n8n-io/nod), con su interfaz web portada.

Ros es un agente que vive en tu WhatsApp: entiende pedidos en lenguaje natural,
recuerda contexto entre conversaciones, ejecuta tareas programadas y se conecta
a tus apps. Tú le escribes como a una persona; él actúa.

## Por qué existe

[nod](https://github.com/n8n-io/nod) es un agente de escritorio en TypeScript
que corre en Electron con un Chromium incluido. Ros toma lo mismo pero corre en
un servidor de 512 MB:

| | nod | Ros |
|---|---|---|
| Servidor | Electron + Chromium | Go, sin navegador |
| Memoria en reposo | ~2 GB | **15 MB** |
| Canal | escritorio | WhatsApp (whatsmeow) + API propia de Meta |
| Modelo | uno | cualquiera: OpenAI, Anthropic, Gemini, Ollama |

La interfaz es la de nod, portada sin reescribir: mismas pantallas, mismos
componentes, misma disposición. Solo habla con el backend de Ros.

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
  web/              React + Vite: interfaz portada de nod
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
| `TRANSPORTE_WA` | `whatsmeow` (por defecto, QR) o `meta` (API oficial) |
| `AGENTE_ACTIVO` | `true` enciende el agente; sin esto solo hay bandeja |
| `OPENROUTER_API_KEY` | clave del modelo (o `LLM_API_KEY` / `NVIDIA_API_KEY`) |
| `LLM_MODELO` | por defecto `openai/gpt-4o-mini` con OpenRouter |
| `ORIGENES_PERMITIDOS` | dominios del frontend separados por coma, para CORS directo |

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

Apache-2.0. La interfaz deriva de [nod](https://github.com/n8n-io/nod) de
n8n GmbH; ver `NOTICE`.
