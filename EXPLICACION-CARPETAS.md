# Estructura del proyecto Rous/Ros

El proyecto es un **monorepo con dos aplicaciones separadas** (un monorepo es un único repositorio de git que contiene varios proyectos, aquí el backend y el frontend, para versionarlos juntos): el backend en `ros/backend/` y el frontend en `ros/web/`, en lugar de un único directorio con todo mezclado. El backend sigue una arquitectura por **capas** (una variante de MVC adaptada a Go): tiene la capa de modelos (el "M" de MVC, las entidades de datos), los repositorios (acceso a base de datos), los servicios (lógica de negocio), y los controladores y transportes (el "C" y la "V" de MVC: reciben las peticiones HTTP y devuelven respuestas JSON). La web está afuera porque son dos cosas totalmente independientes: el backend corre en Railway como un binario Go y el frontend se despliega por separado en Vercel como una SPA (single-page application: una página que carga todo el código de una vez y luego navega sin recargar la página); así se pueden versionar, construir y desplegar uno sin tocar el otro, y se comunican únicamente por su API HTTP.

## Backend (`ros/backend/`)

Todo el backend está escrito en **Go**. Elegimos Go porque es rápido, consume muy poca memoria y es ideal para un servidor que atiende WhatsApp en tiempo real y corre como un único binario en producción.

**`cmd/`** contiene los puntos de entrada del programa, es decir, los distintos binarios que se pueden compilar. `cmd/servidor` es el principal: el servidor que arranca y atiende todo Rous. `cmd/sonda` es un pequeño comando para comprobar que el backend está vivo (una sonda de salud). `cmd/desvincular` sirve para desvincular un número de WhatsApp de forma manual.

**`habilidades/`** están todas las skills de Rous que el agente llama. Cada subcarpeta es una categoría de habilidad (crm-bandeja, shopping, travel, health-admin, etc.) y cada una tiene su archivo `SKILL.md` que describe qué hace y cuándo usarla. En total hay 30 categorías.

**`interno/`** es el corazón del backend: todo el código interno de la aplicación. Está organizado en capas: `modelos` (las entidades del dominio: mensajes, conversaciones, agentes, contacto), `repositorios` (el acceso a la base de datos PostgreSQL), `servicios` (la lógica de negocio: gestión de agentes, campañas, memoria, etc.), `controladores` y `transportes` (los endpoints HTTP que consume el frontend), `herramientas` (las herramientas que puede invocar el agente: archivos, contactos, campañas, búsqueda, etc.) y `canal` (la conexión con WhatsApp vía whatsmeow, incluyendo el emparejamiento por QR). El nombre "interno" en Go significa que este código no puede ser importado desde fuera del proyecto, es privado por diseño.

**`go.mod` y `go.sum`** son los archivos de dependencias de Go: declaran qué librerías externas usamos (como whatsmeow para WhatsApp y pgx para PostgreSQL) y con qué versiones exactas, para que las compilaciones sean reproducibles.

**`Dockerfile`** existe porque el backend está alojado en **Railway**: Railway construye el proyecto dentro de un contenedor Docker usando este archivo, empaqueta el binario y lo despliega.

## Frontend (`ros/web/`)

El frontend es una aplicación de **React + TypeScript** construida con **Vite**. React es la librería que usamos para construir la interfaz a partir de componentes reutilizables (técnicamente es una librería, no un framework: a diferencia de Angular, no nos impone estructura ni enrutado, solo nos da los componentes); TypeScript es JavaScript con tipos (detecta errores al compilar en vez de en producción); y Vite es nuestra herramienta de desarrollo y build: da un servidor de desarrollo con recarga instantánea y genera la versión optimizada de producción. Para el styling usamos **Tailwind CSS** y componentes de **Radix UI**; el editor de texto enriquecido del chat es **Tiptap**.

**`src/`** es donde está todo el código del frontend. Dentro, `pages/` contiene las pantallas principales (incluido el onboarding), `components/` tiene todos los componentes reutilizables de la interfaz (el composer del chat, las tarjetas de adjuntos, el drawer de artifacts, los menús de cuenta, etc.), `hooks/` los hooks de React compartidos, `lib/` la lógica de utilidades (incluida la del "pet", la mascota virtual de la interfaz) y `shared/` código común entre pantallas. Los estilos globales viven en `styles.css` y `theme.css`.

**`public/`** contiene los archivos estáticos que se sirven tal cual, sin procesar: el favicon, las fuentes, los logos y las imágenes de la mascota.

**`dist/`** es el resultado de compilar: cuando ejecutamos `pnpm build`, Vite genera ahí la versión final optimizada (HTML, JS minificado, CSS). No se edita a mano y es lo que Vercel sirve en producción.

**`node_modules/`** existe porque usamos **Node.js / pnpm** para gestionar el frontend: ahí se instalan todas las librerías de npm que declara el proyecto (React, Tiptap, Radix, etc.). Nunca se edita ni se sube a git; se regenera con `pnpm install`.

**`package.json`** declara el nombre del proyecto, los scripts (`dev`, `build`, `typecheck`) y las dependencias. **`pnpm-lock.yaml`** fija las versiones exactas de cada paquete para que todos instalemos lo mismo. **`tsconfig.json`** configura el compilador de TypeScript (con qué reglas y versiones de JS se transpila el código).

**`index.html`** es el punto de entrada de la página: el HTML único que Vite usa de plantilla y donde monta React. **`vite.config.ts`** configura Vite: los plugins de React y Tailwind, y el proxy al backend local (por defecto `http://127.0.0.1:8080`) para que las llamadas a la API funcionen en desarrollo.

**`vercel.json` y `.vercel/`** son la configuración del despliegue en **Vercel**, donde está alojado el frontend: reglas de rutas y cabeceras. **`.env.local`** guarda las variables de entorno locales (URLs del backend, claves) y no se sube a git. **`.gitignore`** le dice a git qué carpetas ignorar (node_modules, dist, .env.local).
