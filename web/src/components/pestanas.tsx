import type { IconComponent } from './icons';
import { navigate } from '../lib/navigation';
import './pestanas.css';

/**
 * La barra de pestañas de un área.
 *
 * Antes cada área tenía su propia barra —la del CRM eran `<a>` con borde
 * redondeado, la de los agentes eran botones— y ninguna se parecía a la otra.
 * Esta es la única:underline, el mismo grosor, el mismo color y el mismo
 * comportamiento de foco.
 *
 * Son enlaces de verdad (`<a href>`), no botones: así el botón de atrás del
 * navegador funciona, la dirección se puede compartir y con clic derecho se
 * puede abrir en otra pestaña. El clic se intercepta para no recargar, que es
 * lo que hace el resto de la aplicación.
 */

export interface SeccionDePestana {
  path: string;
  label: string;
  icon?: IconComponent;
  /** Contador opcional que se muestra a la derecha de la etiqueta. */
  contador?: number;
}

export function Pestanas({
  secciones,
  actual,
  etiqueta,
}: {
  secciones: readonly SeccionDePestana[];
  actual: string;
  etiqueta: string;
}) {
  return (
    <nav className="pestanas" aria-label={etiqueta}>
      <div className="pestanas-lista">
        {secciones.map((seccion) => {
          const activa = seccion.path === actual;
          const Icon = seccion.icon;
          return (
            <a
              key={seccion.path}
              href={seccion.path}
              className={`pestana ${activa ? 'es-activa' : ''}`}
              aria-current={activa ? 'page' : undefined}
              onClick={(evento) => {
                if (
                  evento.metaKey ||
                  evento.ctrlKey ||
                  evento.shiftKey ||
                  evento.altKey ||
                  evento.button !== 0
                )
                  return;
                evento.preventDefault();
                navigate(seccion.path);
              }}
            >
              {Icon ? <Icon size={15} aria-hidden="true" /> : null}
              <span>{seccion.label}</span>
              {seccion.contador !== undefined ? (
                <span className="pestana-contador">{seccion.contador}</span>
              ) : null}
            </a>
          );
        })}
      </div>
    </nav>
  );
}
