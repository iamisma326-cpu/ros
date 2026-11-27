import { Pestanas } from '../components/pestanas';
import { seccionesPorDestino } from '../lib/navigation';
import { Agentes } from './agentes';
import { Analitica } from './analitica';
import { Automatizaciones } from './automatizaciones';
import { Casos } from './casos';
import { Conocimiento } from './conocimiento';
import { Enrutadores } from './enrutadores';
import { Crm, type SeccionCrm } from './crm';
import { Plantillas } from './plantillas';
import { Usage } from './usage';
import { VentasReportes } from './ventas-reportes';
import './hubs.css';

/**
 * Las áreas con pestañas.
 *
 * Un área es un conjunto de pantallas que se cuentan juntas: las conversaciones
 * con tus clientes, sus datos, lo que le sabes a tu agente y lo que se quedó a
 * medias. Antes cada una era un icono en la barra y la barra llegó a tener
 * diecinueve; ahora hay cuatro entradas y las pantallas cuelgan de pestañas.
 *
 * La barra de pestañas va pegada arriba y se queda al hacer scroll (por eso
 * el `.hub-barra` es `sticky`): en Clientes hay siete apartados, y sin esto
 * habría que volver arriba para cambiar.
 */
function Barra({
  area,
  actual,
  etiqueta,
}: {
  area: string;
  actual: string;
  etiqueta: string;
}) {
  const secciones = seccionesPorDestino.get(area) ?? [];
  return (
    <div className="hub-barra">
      <Pestanas secciones={secciones} actual={actual} etiqueta={etiqueta} />
    </div>
  );
}

/* ------------------------------------------------------------------ */

export type SeccionPanel = 'resumen' | 'ventas' | 'consumo';

export function PanelHub({ seccion, path }: { seccion: SeccionPanel; path: string }) {
  return (
    <div className="hub">
      <Barra area="/panel" actual={path} etiqueta="Apartados del panel" />
      {seccion === 'resumen' ? (
        <Analitica />
      ) : seccion === 'ventas' ? (
        <VentasReportes />
      ) : (
        <Usage />
      )}
    </div>
  );
}

/* ------------------------------------------------------------------ */

/**
 * Clientes: todo lo que pasa con la gente que te escribe.
 *
 * Las conversaciones de WhatsApp, los contactos, las empresas, el embudo, el
 * seguimiento, las plantillas y las campañas viven en un solo apartado, que
 * es donde el dueño trabaja. La bandeja va primero porque es la pantalla que
 * se abre cien veces al día; el resto, en el orden en que se usa.
 */
export type SeccionClientes =
  | 'contactos'
  | 'empresas'
  | 'embudo'
  | 'seguimiento'
  | 'plantillas'
  | 'campanas';

const RUTA_DE_CLIENTES: Record<SeccionClientes, string> = {
  contactos: '/crm/contactos',
  empresas: '/crm/empresas',
  embudo: '/crm/embudo',
  seguimiento: '/crm/secuencias',
  plantillas: '/channels/plantillas',
  campanas: '/crm/campanas',
};

export function ClientesHub({ seccion, path }: { seccion: SeccionClientes; path: string }) {
  const ruta = RUTA_DE_CLIENTES[seccion];
  return (
    <div className="hub hub-clientes">
      <Barra area="/crm/contactos" actual={ruta} etiqueta="Apartados de clientes" />
      {seccion === 'plantillas' ? (
        <Plantillas />
      ) : (
        /* El CRM llama «secuencias» a lo que el dueño llama «seguimiento»:
         * se traduce aquí para que la pantalla de dentro no cambie de
         * nombre. Sin esta traducción, el seguimiento se pintaba como el
         * embudo. */
        <Crm seccion={(seccion === 'seguimiento' ? 'secuencias' : seccion) as SeccionCrm} />
      )}
    </div>
  );
}

/* ------------------------------------------------------------------ */

/**
 * El agente: cómo trabaja por ti.
 *
 * Lo que sabe, las reglas que obedece, a quién responde y lo que se quedó a
 * medias. Es configuración —se toca una vez y se olvida—, pero también es lo
 * que el dueño necesita encontrar cuando algo no sale como esperaba.
 */
export type SeccionAgente =
  | 'agente'
  | 'conocimiento'
  | 'reglas'
  | 'enrutadores'
  | 'casos';

export function AgenteHub({ seccion, path }: { seccion: SeccionAgente; path: string }) {
  return (
    <div className="hub">
      <Barra area="/agentes" actual={path} etiqueta="Apartados del agente" />
      {seccion === 'agente' ? (
        <Agentes />
      ) : seccion === 'conocimiento' ? (
        <Conocimiento />
      ) : seccion === 'reglas' ? (
        <Automatizaciones />
      ) : seccion === 'enrutadores' ? (
        <Enrutadores />
      ) : (
        <Casos />
      )}
    </div>
  );
}
