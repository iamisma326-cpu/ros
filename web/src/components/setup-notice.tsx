import type { Configuration } from '../shared/contracts';
import { Notice } from './ui';

export function SetupNotice({ configuration }: { configuration: Configuration }) {
  if (configuration.integrationsReady) return null;
  return <Notice kind="info">Las conexiones de apps no están disponibles. Inténtalo más tarde.</Notice>;
}
