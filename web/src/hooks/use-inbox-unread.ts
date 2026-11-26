import { useEffect } from 'react';
import { usePageData } from './use-page-data';
import { subscribeInboxChanges } from '../lib/inbox-events';

interface ResumenBandeja {
  noLeidos: number;
  conversacionesSinLeer?: number;
}

export function useInboxUnread() {
  const { data, refresh } = usePageData<ResumenBandeja>('/api/bandeja/resumen');
  useEffect(() => subscribeInboxChanges(() => void refresh()), [refresh]);
  // El distintivo cuenta conversaciones sin leer, no mensajes sueltos.
  return data?.conversacionesSinLeer ?? data?.noLeidos ?? 0;
}