import { useEffect, useState } from 'react';

export interface SpritePack {
  id: string;
  name: string;
  clips: ImageBitmap[][];
}

interface Manifest {
  id?: unknown;
  displayName?: unknown;
  spritesheetPath?: unknown;
}

const CACHE_LIMIT = 3;
const cache = new Map<string, Promise<SpritePack>>();

function manifestUrlFor(url: string) {
  const clean = url.trim();
  if (/\.json(\?.*)?$/i.test(clean)) return clean;
  return `${clean.replace(/\/+$/, '')}/pet.json`;
}

function segments(occupied: boolean[]) {
  const out: Array<{ start: number; end: number }> = [];
  let start: number | null = null;
  for (let index = 0; index < occupied.length; index++) {
    if (occupied[index]) {
      if (start === null) start = index;
    } else if (start !== null) {
      out.push({ start, end: index });
      start = null;
    }
  }
  if (start !== null) out.push({ start, end: occupied.length });
  return out;
}

/**
 * Corta un spritesheet por los huecos transparentes, igual que AgentPet.
 *
 * No se asume una rejilla perfecta: las hojas generadas por IA suelen tener
 * filas con distinto número de fotogramas. Detectar el alfa permite aceptar
 * cualquier pack que respete "una fila por animación".
 */
async function slice(image: ImageBitmap): Promise<ImageBitmap[][]> {
  const width = image.width;
  const height = image.height;
  if (!width || !height) return [];

  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const context = canvas.getContext('2d', { willReadFrequently: true });
  if (!context) return [];
  context.drawImage(image, 0, 0);
  const { data } = context.getImageData(0, 0, width, height);

  const rowHas = new Array<boolean>(height).fill(false);
  for (let y = 0; y < height; y++) {
    const rowStart = y * width * 4;
    for (let x = 0; x < width; x++) {
      if (data[rowStart + x * 4 + 3]! > 16) {
        rowHas[y] = true;
        break;
      }
    }
  }

  const rows = segments(rowHas);
  const clips: ImageBitmap[][] = [];
  for (const row of rows) {
    const colHas = new Array<boolean>(width).fill(false);
    for (let y = row.start; y < row.end; y++) {
      const rowStart = y * width * 4;
      for (let x = 0; x < width; x++) {
        if (data[rowStart + x * 4 + 3]! > 16) colHas[x] = true;
      }
    }
    const frames: ImageBitmap[] = [];
    for (const col of segments(colHas)) {
      const frameWidth = col.end - col.start;
      const frameHeight = row.end - row.start;
      if (frameWidth < 2 || frameHeight < 2) continue;
      try {
        frames.push(await createImageBitmap(image, col.start, row.start, frameWidth, frameHeight));
      } catch {
        // Un fotograma ilegible no debería tirar el pack entero.
      }
    }
    if (frames.length) clips.push(frames);
  }
  return clips;
}

async function load(url: string): Promise<SpritePack> {
  const manifestUrl = new URL(manifestUrlFor(url), window.location.href).href;
  const manifestResponse = await fetch(manifestUrl, { credentials: 'omit' });
  if (!manifestResponse.ok)
    throw new Error(`No pude leer pet.json (${manifestResponse.status}).`);
  const manifest = (await manifestResponse.json()) as Manifest;
  if (typeof manifest.spritesheetPath !== 'string' || !manifest.spritesheetPath)
    throw new Error('El pet.json no dice dónde está el spritesheet.');

  const sheetUrl = new URL(manifest.spritesheetPath, manifestUrl).href;
  const sheetResponse = await fetch(sheetUrl, { credentials: 'omit' });
  if (!sheetResponse.ok)
    throw new Error(`No pude descargar el spritesheet (${sheetResponse.status}).`);
  const bitmap = await createImageBitmap(await sheetResponse.blob());
  try {
    const clips = await slice(bitmap);
    if (!clips.length) throw new Error('El spritesheet no tiene fotogramas visibles.');
    return {
      id: typeof manifest.id === 'string' ? manifest.id : 'imported',
      name: typeof manifest.displayName === 'string' ? manifest.displayName : 'Mascota',
      clips,
    };
  } finally {
    bitmap.close();
  }
}

export function loadSpritePack(url: string) {
  const existing = cache.get(url);
  if (existing) {
    // Mantiene el pack usado más recientemente al final de la cola.
    cache.delete(url);
    cache.set(url, existing);
    return existing;
  }
  const pending = load(url);
  cache.set(url, pending);
  if (cache.size > CACHE_LIMIT) {
    const oldest = cache.keys().next().value;
    if (oldest && oldest !== url) cache.delete(oldest);
  }
  pending.catch(() => cache.delete(url));
  return pending;
}

/** La fila de cada estado, con alternativas para packs de 7 u 8 filas. */
const MOOD_CLIPS: Record<string, number[]> = {
  idle: [0],
  working: [7, 1, 8, 0],
  waiting: [6, 3, 5, 2],
  done: [8, 3, 0],
  celebrate: [4, 3],
  sleepy: [0, 5],
  levelup: [4, 3, 8],
};

export function clipFor(pack: SpritePack, mood: string) {
  const choices = MOOD_CLIPS[mood] ?? [0];
  for (const index of choices) {
    const clip = pack.clips[index];
    if (clip?.length) return clip;
  }
  return pack.clips[0] ?? [];
}

export function useSpritePack(url: string | null) {
  const [state, setState] = useState<{ pack: SpritePack | null; error: string }>({
    pack: null,
    error: '',
  });
  useEffect(() => {
    let active = true;
    if (!url) {
      setState({ pack: null, error: '' });
      return;
    }
    loadSpritePack(url).then(
      (pack) => {
        if (active) setState({ pack, error: '' });
      },
      (cause: unknown) => {
        if (active) setState({ pack: null, error: cause instanceof Error ? cause.message : '' });
      },
    );
    return () => {
      active = false;
    };
  }, [url]);
  return state;
}
