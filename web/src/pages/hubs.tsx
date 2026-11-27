import { Pestanas } from '../components/pestanas';
import { seccionesPorDestino } from '../lib/navigation';
import { Agentes } from './agentes';
import { Analitica } from './analitica';
import { Automatizaciones } from './automatizaciones';
import { Casos } from './casos';
import { Channels } from './channels';
import { Conocimiento } from './conocimiento';
import { Cuentas } from './cuentas';
import { Enrutadores } from './enrutadores';
import { Plantillas } from './plantillas';
import { Usage } from './usage';
import { VentasReportes } from './ventas-reportes';
import './hubs.css';

/**
 * Las áreas con pestañas.
 *
 * Un área es un conjunto de pantallas que se cuentan juntas: los agents que
 * responden, lo que saben, las reglas que los obligan y los casos que se
 * quedan a medias. Antes cada una era un icono en la barra; ahora son
 * pestañas de una sola entrada.
 *
 * La barra de pestañas va pegada arriba y se queda al hacer scroll (por eso
 * el `.hub-barra` es `sticky`): en el CRM hay cinco apartados y en los agentes
 * otros cinco, y sin esto habría que volver arriba para cambiar.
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

export type SeccionAgentes =
  | 'agentes'
  | 'conocimiento'
  | 'reglas'
  | 'enrutadores'
  | 'casos';

export function AgentesHub({ seccion, path }: { seccion: SeccionAgentes; path: string }) {
  return (
    <div className="hub">
      <Barra area="/agentes" actual={path} etiqueta="Apartados de los agentes" />
      {seccion === 'agentes' ? (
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

export type SeccionCanales = 'conexiones' | 'cuentas' | 'plantillas';

export function CanalesHub({ seccion, path }: { seccion: SeccionCanales; path: string }) {
  return (
    <div className="hub">
      <Barra area="/channels" actual={path} etiqueta="Apartados de los canales" />
      {seccion === 'conexiones' ? (
        <Channels />
      ) : seccion === 'cuentas' ? (
        <Cuentas />
      ) : (
        <Plantillas />
      )}
    </div>
  );
}
