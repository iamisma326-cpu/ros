import type { AccountTheme, AccountUser } from '../shared/account';

export type AccountTab =
  | 'Cuentas y conexiones'
  | 'General'
  | 'Mascota'
  | 'Notificaciones'
  | 'Modelos'
  | 'Voz y audio'
  | 'Memoria'
  | 'Privacidad y datos'
  | 'Sesión';
export interface AccountControls {
  user: AccountUser;
  theme: AccountTheme;
  usageData: boolean;
  traces?: boolean;
  saving: boolean;
  onSettings(tab: AccountTab, trigger?: HTMLElement): void;
  onTheme(theme: AccountTheme): Promise<void>;
  onUsageData(usageData: boolean): Promise<void>;
  onTraces(traces: boolean): Promise<void>;
  // cierra la sesion del servidor y deja al dueno en la pantalla del token
  onLogout(): Promise<void>;
}
