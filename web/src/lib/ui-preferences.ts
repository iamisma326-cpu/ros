type UiPreference =
  | 'nod.sidebar'
  // la conversación abierta: al recargar se vuelve a ella y no a la más nueva
  | 'nod.thread'
  | 'nod.chat-layout'
  | 'nod.artifact-width'
  | `nod.feedback.discovery.${string}`
  | `nod.feedback.report.${string}`;

export function readUiPreference(key: UiPreference) {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function writeUiPreference(key: UiPreference, value: string) {
  try {
    window.localStorage.setItem(key, value);
  } catch {}
}
