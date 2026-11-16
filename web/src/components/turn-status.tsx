import { CircleCheck, CircleDashed, LoaderCircle, MessageCircle, CircleAlert } from './icons';
import type { TurnStatus } from '../shared/contracts';

export const statusLabels: Record<TurnStatus, string> = {
  queued: 'En cola',
  running: 'Trabajando',
  waiting: 'Necesita tu respuesta',
  succeeded: 'Hecha',
  failed: 'No pudo terminar',
  cancelled: 'Detenida',
};

export function StatusIcon({ status }: { status: TurnStatus }) {
  if (status === 'running') return <LoaderCircle size={16} className="spin" aria-hidden="true" />;
  if (status === 'waiting') return <MessageCircle size={16} aria-hidden="true" />;
  if (status === 'succeeded') return <CircleCheck size={16} aria-hidden="true" />;
  if (status === 'failed') return <CircleAlert size={16} aria-hidden="true" />;
  return <CircleDashed size={16} aria-hidden="true" />;
}
