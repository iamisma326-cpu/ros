import type { Connection } from './contracts.ts';

export const onboardingSteps = ['welcome', 'email', 'about', 'brain', 'privacy', 'join'] as const;
export const onboardingEmailProviders = ['gmail', 'outlook'] as const;
export const onboardingCalendarProviders = ['googlecalendar', 'outlook'] as const;
export const onboardingVersion = 5;
export type OnboardingStep = (typeof onboardingSteps)[number];

export const profileScopes = [
  { id: 'work', label: 'Sobre todo trabajo' },
  { id: 'personal', label: 'Sobre todo vida personal' },
  { id: 'both', label: 'Las dos cosas' },
] as const;
export const profileRoles = [
  { id: 'owner', label: 'Tengo mi propio negocio' },
  { id: 'freelance', label: 'Freelance o consultoría' },
  { id: 'agency', label: 'Agencia' },
  { id: 'engineering', label: 'Ingeniería' },
  { id: 'product', label: 'Producto o diseño' },
  { id: 'gtm', label: 'Ventas, marketing u operaciones' },
  { id: 'manager', label: 'Manager o directivo' },
  { id: 'student', label: 'Estudiante', personal: true },
  { id: 'not_working', label: 'Ahora no trabajo', personal: true },
] as const;
export const profileWhoFor = [
  { id: 'me', label: 'Para mí' },
  { id: 'clients', label: 'Para mis clientes' },
  { id: 'both', label: 'Both' },
] as const;
export const profileCompanySizes = [
  { id: 'solo', label: 'Solo yo' },
  { id: '2_10', label: '2–10' },
  { id: '11_100', label: '11–100' },
  { id: '101_1000', label: '101–1,000' },
  { id: '1000_plus', label: 'Más de 1.000' },
] as const;
export const profileJobs = [
  { id: 'email', label: 'Tener el correo y Slack al día' },
  { id: 'calendar', label: 'Gestionar mi calendario' },
  { id: 'meetings', label: 'Preparar mis reuniones y mi día' },
  { id: 'errands', label: 'Resolver reservas y gestiones por internet' },
  { id: 'research', label: 'Investigarme cosas' },
  { id: 'routines', label: 'Encargarse de las tareas repetitivas' },
] as const;
export const profileTextChars = 200;
export type ProfileScope = (typeof profileScopes)[number]['id'];
export type ProfileRole = (typeof profileRoles)[number]['id'];
export type ProfileWhoFor = (typeof profileWhoFor)[number]['id'];
export type ProfileCompanySize = (typeof profileCompanySizes)[number]['id'];
export type ProfileJob = (typeof profileJobs)[number]['id'];
export const profileBusinessRoles: readonly ProfileRole[] = ['owner', 'freelance', 'agency'];
export type OnboardingProfile = {
  scope?: ProfileScope;
  roles: ProfileRole[];
  roleText?: string;
  whoFor?: ProfileWhoFor;
  companySize?: ProfileCompanySize;
  jobs: ProfileJob[];
  jobsText?: string;
};
export function profileAsksWhoFor(
  scope: ProfileScope | 'skipped' | undefined,
  roles: readonly string[],
) {
  return scope !== 'personal' && profileBusinessRoles.some((role) => roles.includes(role));
}
export const communityLinks = {
  discord: 'https://discord.gg/n8n',
  forum: 'https://community.n8n.io/c/n8n-labs/48',
} as const;
export const legalLinks = {
  terms: 'https://n8n.io/legal/nod-terms-of-use/',
  privacy: 'https://n8n.io/legal/privacy/',
} as const;
export const updatesEmailConsent = {
  version: 2,
  text: 'Acepto que n8n GmbH vincule mi correo con mis datos de uso de Rous ✨ y me escriba sobre Rous ✨ y otros productos de n8n.',
  privacyUrl: legalLinks.privacy,
} as const;
export function connectedGmail(connection: Connection) {
  return (
    connection.slug === 'gmail' &&
    connection.status === 'connected' &&
    Boolean(connection.connectionId && connection.accountId) &&
    !connection.disconnectPending
  );
}
export function reconnectable(connection: Connection) {
  return (
    Boolean(connection.connectionId && connection.accountId) &&
    !connection.disconnectPending &&
    Boolean(connection.canReconnect) &&
    (connection.status === 'disconnected' || Boolean(connection.reconnectRequired))
  );
}
export type SuggestedTask = {
  id: string;
  title: string;
  source: string;
  kind?: 'now' | 'ongoing';
  origin?: 'learned' | 'common';
};
export type TaskSuggestions = {
  intro: string;
  tasks: SuggestedTask[];
  apps?: string[];
};
