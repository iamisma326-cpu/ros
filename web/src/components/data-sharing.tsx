import type { ReactNode } from 'react';
import {
  ArrowUpRight,
  ChartColumn,
  LockKeyhole,
  MessageSquareText,
  type IconComponent,
} from './icons';
import {
  Button,
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from './ui';

const detailsUrl = 'https://nod.n8n.io/docs/trust/privacy/#what-nod-shares-with-n8n';

function Item({
  icon: Icon,
  title,
  state,
  children,
}: {
  icon: IconComponent;
  title: string;
  state?: string;
  children: ReactNode;
}) {
  return (
    <li>
      <Icon size={20} aria-hidden="true" />
      <div>
        <p className="data-sharing-title">
          <strong>{title}</strong>
          {state && <span>{state}</span>}
        </p>
        <p>{children}</p>
      </div>
    </li>
  );
}

const state = (on: boolean) => (on ? 'On' : 'Off');

export function DataSharing({
  usage,
  traces,
  className,
}: {
  usage?: boolean;
  traces?: boolean;
  className?: string;
}) {
  return (
    <Dialog>
      <DialogTrigger asChild>
        <button type="button" className={className}>
          Cómo usa Rous ✨ tus datos
        </button>
      </DialogTrigger>
      <DialogContent className="data-sharing">
        <DialogTitle>Cómo usa Rous ✨ tus datos</DialogTitle>
        <DialogDescription>
          Un poco de datos le muestra al equipo de Rous ✨ en n8n dónde se atasca Rous ✨ para poder mejorarlo.
        </DialogDescription>
        <ul>
          {usage !== undefined && (
            <Item icon={ChartColumn} title="Datos de uso" state={state(usage)}>
              Qué pantallas y funciones usas, qué tipo de tareas pides, qué falla, tus respuestas de
              la introducción y las encuestas, y tu correo (si lo das). Nunca tus mensajes.
            </Item>
          )}
          {traces !== undefined && (
            <Item icon={MessageSquareText} title="Trazas de conversación" state={state(traces)}>
              Tus chats con Rous ✨, después de quitar los datos personales que reconoce. Puede que se
              le escape alguno. Se borran a los 14 días y nunca se usan para entrenar IA.
            </Item>
          )}
          <Item icon={LockKeyhole} title="Nunca se comparten">
            Contraseñas y tarjetas guardadas, tu memoria o las grabaciones de pantalla.
          </Item>
        </ul>
        <p>
          Se guardan en la UE. Si apagas un interruptor, dejan de recogerse datos nuevos de ese
          tipo; pídenos borrar los anteriores.
        </p>
        <div className="data-sharing-actions">
          <a href={detailsUrl} target="_blank" rel="noreferrer">
            Todos los detalles <ArrowUpRight size={14} aria-hidden="true" />
          </a>
          <DialogClose asChild>
            <Button>Entendido</Button>
          </DialogClose>
        </div>
      </DialogContent>
    </Dialog>
  );
}
