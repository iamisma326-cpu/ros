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
