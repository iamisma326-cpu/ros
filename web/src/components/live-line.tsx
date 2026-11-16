import { useEffect, useState } from 'react';
import Markdown from 'react-markdown';
import type { Activity } from '../shared/contracts';

const quietMinutes = (since: string) => Math.floor((Date.now() - Date.parse(since)) / 60_000);

const idleWords = [
  'Asintiendo…',
  'Asintiendo con atención…',
  'Conectando los nodos…',
  'Armando el cableado…',
  'Desenredando los cables…',
  'Enchufando…',
  'Ordenando el flujo…',
  'Siguiendo el flujo…',
  'Siguiendo el hilo…',
  'Uniendo los puntos…',
  'Alineando las fichas de dominó…',
  'Poniendo las cosas en fila…',
  'Bosquejando un plan…',
  'Garabateando en una servilleta…',
  'Trazando el mapa…',
  'Eligiendo un camino…',
  'Rebuscando…',
  'Ordenando el montón…',
  'Barajando…',
  'Mirando los detalles con lupa…',
  'Leyendo entre líneas…',
  'Dándole vueltas…',
  'Sopesando…',
  'Siguiendo una corazonada…',
  'Atando cabos…',
  'Contando con los dedos…',
  'Arremangándome…',
  'Mirando bajo el capó…',
  'Desempolvando la caja de herramientas…',
  'Calentando los engranajes…',
  'Aceitando los piñones…',
  'Accionando interruptores…',
  'Sintonizando…',
  'Tarareando bajito…',
  'Deshaciendo nudos…',
  'Empujando las piezas…',
  'Puliendo el plan…',
  'Reuniendo los hilos…',
  'Buscando el cajón correcto…',
  'Encajando el rompecabezas…',
];

function useQuietMinutes(since: string, enabled: boolean) {
  const [minutes, setMinutes] = useState(() => quietMinutes(since));
  useEffect(() => {
    setMinutes(quietMinutes(since));
    if (!enabled) return;
    const timer = setInterval(() => setMinutes(quietMinutes(since)), 15_000);
    return () => clearInterval(timer);
  }, [since, enabled]);
  return enabled && minutes > 0 ? minutes : 0;
}

function useIdleWord(enabled: boolean) {
  const [order] = useState(() => {
    const words = [...idleWords];
    for (let index = words.length - 1; index > 0; index--) {
      const pick = Math.floor(Math.random() * (index + 1));
      [words[index], words[pick]] = [words[pick]!, words[index]!];
    }
    return words;
  });
  const [index, setIndex] = useState(0);
  useEffect(() => {
    if (!enabled) return;
    const timer = setInterval(() => setIndex((current) => (current + 1) % order.length), 2500);
    return () => clearInterval(timer);
  }, [enabled, order]);
  return order[index]!;
}

export function LiveLine({ item, quiet = true }: { item?: Activity; quiet?: boolean }) {
  const step = item?.step?.trim();
  const site = item?.doing === 'tool' ? item.site : null;
  const minutes = useQuietMinutes(item?.quietSince ?? '', quiet && Boolean(item));
  const work =
    item?.doing === 'tool'
      ? item.tool
      : item?.doing === 'model' && minutes && item.model
        ? `Esperando a ${item.model}`
        : undefined;
  const described = step || (site && `Usando ${site}`) || work;
  const queued = item?.doing === 'queued';
  const word = useIdleWord(!described && !queued);
  const meta = [step ? site || work : null, minutes ? `${minutes} min` : null]
    .filter(Boolean)
    .join(' · ');
  return (
    <span>
      {described ? (
        <Markdown allowedElements={[]} unwrapDisallowed>
          {described}
        </Markdown>
      ) : queued ? (
        'Trabajando…'
      ) : (
        <>
          <span className="sr-only">Trabajando…</span>
          <span aria-hidden="true">{word}</span>
        </>
      )}
      {meta && ` · ${meta}`}
    </span>
  );
}
