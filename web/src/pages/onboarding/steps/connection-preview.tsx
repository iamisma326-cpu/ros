import type { RevealStep } from '../motion';

export const connectionSequence: RevealStep[] = [{ typing: 500 }, { wait: 200 }, { wait: 200 }];

export const emailCopy = {
  introduction:
    'Estoy aquí para quitarte trabajo de encima. Conecta tu correo y miraré tus mensajes recientes para proponerte unas cuantas tareas que puedo hacer por ti.',
  action: 'Conectar con Composio',
  note: 'Google o Microsoft te pedirán permitir Composio, el servicio que Rous ✨ usa para conectar tus apps.',
};

export function ComposioMark({ src = '/logos/composio.svg' }: { src?: string }) {
  return (
    <span
      className="ob-composio"
      aria-hidden="true"
      style={{ maskImage: `url(${src})`, WebkitMaskImage: `url(${src})` }}
    />
  );
}
