import type { Task, TaskStatus } from './contracts.ts';

export const taskLabels: Record<TaskStatus, string> = {
  queued: 'Queued',
  failed: 'Failed',
  working: 'Working',
  needs_you: 'Te necesita',
  waiting: 'Waiting',
  scheduled: 'Checking back',
  done: 'Done',
  cancelled: 'Stopped',
};

export function taskHeadline(task: Task) {
  if (task.status === 'done' || task.status === 'cancelled') return task.result || task.now;
  if (task.status === 'needs_you') return task.question ?? 'Responde para seguir con esta tarea.';
  if (task.status === 'failed') return 'Esta tarea falló. Responde para continuar o detén la tarea.';
  return task.now;
}
