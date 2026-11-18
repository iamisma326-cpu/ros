type UiPreference =
  | 'ros.sidebar'
  | 'ros.thread'
  | 'ros.chat-layout'
  | 'ros.artifact-width'
  | `ros.feedback.discovery.${string}`
  | `ros.feedback.report.${string}`;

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
