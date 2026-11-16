export type StartupStage = 'computer' | 'storage' | 'workspace' | 'browser' | 'ready';

export function startupMessage(stage?: StartupStage) {
  if (stage === 'ready') return 'Getting ready…';
  if (stage === 'storage') return 'Preparando tu base de datos…';
  if (stage === 'workspace') return 'Preparando tu espacio de trabajo…';
  if (stage === 'browser') return 'Preparando tu navegador…';
  return 'Arrancando tu ordenador privado…';
}
