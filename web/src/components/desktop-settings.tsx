// En la web no hay ajustes de escritorio: nod guardaba zoom, tema y
// preferencias de la ventana Electron. Rous ✨ corre en un navegador, asi que
// el hook devuelve la misma forma pero siempre vacia y sin cargar nada.
import type { DesktopSettings as DesktopSettingsShape } from '../lib/desktop';

export function DesktopSettings() {
  return null;
}

export function useDesktopSettings(_enabled = true) {
  return {
    settings: null as DesktopSettingsShape | null,
    loading: false,
    busy: false,
    error: '',
    refresh: async () => {},
    save: async (_change?: unknown) => {},
  };
}
