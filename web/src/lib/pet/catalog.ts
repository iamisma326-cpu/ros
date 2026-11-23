import type { PetSave } from './types';

export interface PetOption {
  id: string;
  name: string;
  kind: string;
  description: string;
  credit: string;
  /** `null` en el gato propio de Rous. */
  manifestUrl: string | null;
  /** `null` en el gato propio de Rous. */
  previewUrl: string | null;
}

/**
 * Los packs viven en `public/pets/<id>/` para que Rous no dependa del CDN de
 * AgentPet. Cada `pet.json` conserva la autoría del pack original.
 */
export const ROUS_PET: PetOption = {
  id: 'rous',
  name: 'Rous',
  kind: 'Gato de Rous',
  description: 'El gato original de Rous.',
  credit: 'Rous',
  manifestUrl: null,
  previewUrl: null,
};

export const PET_CATALOG: PetOption[] = [
  ROUS_PET,
  {
    id: 'natasha',
    name: 'Bellezi Beibey',
    kind: 'Muñeca',
    description: 'Una muñeca de goma con cabeza grande, gesto serio y pantalón rojo.',
    credit: 'wes0521',
    manifestUrl: '/pets/natasha/pet.json',
    previewUrl: '/pets/natasha/preview.png',
  },
  {
    id: 'snow-dragon',
    name: 'Snow Dragon',
    kind: 'Dragón',
    description: 'Un dragón de nieve pequeño y tranquilo.',
    credit: 'Z B.',
    manifestUrl: '/pets/snow-dragon/pet.json',
    previewUrl: '/pets/snow-dragon/preview.png',
  },
  {
    id: 'terminal-ghost-2',
    name: 'Terminal Ghost',
    kind: 'Fantasma',
    description: 'Un fantasma de terminal con ojos de cursor.',
    credit: 'indianoldturtledove',
    manifestUrl: '/pets/terminal-ghost-2/pet.json',
    previewUrl: '/pets/terminal-ghost-2/preview.png',
  },
  {
    id: 'mochi',
    name: 'Mochi',
    kind: 'Mochi',
    description: 'Un mochi suave que acompaña sin prisa.',
    credit: 'Aoi',
    manifestUrl: '/pets/mochi/pet.json',
    previewUrl: '/pets/mochi/preview.png',
  },
  {
    id: 'bucket-axolotl',
    name: 'Bucket Axolotl',
    kind: 'Ajolote',
    description: 'Un ajolote asomado desde su cubeta.',
    credit: 'chief-loong',
    manifestUrl: '/pets/bucket-axolotl/pet.json',
    previewUrl: '/pets/bucket-axolotl/preview.png',
  },
  {
    id: 'codex-frog',
    name: 'Codex Frog',
    kind: 'Rana',
    description: 'Una rana pixelada lista para saltar entre tareas.',
    credit: 'Maneesh K.',
    manifestUrl: '/pets/codex-frog/pet.json',
    previewUrl: '/pets/codex-frog/preview.png',
  },
  {
    id: 'prompt-penguin',
    name: 'Prompt Penguin',
    kind: 'Pingüino',
    description: 'Un pingüino que lleva su prompt enrollado.',
    credit: 'railly',
    manifestUrl: '/pets/prompt-penguin/pet.json',
    previewUrl: '/pets/prompt-penguin/preview.png',
  },
  {
    id: 'cache-capy',
    name: 'Cache Capy',
    kind: 'Capibara',
    description: 'Una capibara paciente que guarda lo importante.',
    credit: 'railly',
    manifestUrl: '/pets/cache-capy/pet.json',
    previewUrl: '/pets/cache-capy/preview.png',
  },
  {
    id: 'shiba-2',
    name: 'Shiba',
    kind: 'Shiba inu',
    description: 'Un shiba inu relajado con su portátil.',
    credit: 'yura a.',
    manifestUrl: '/pets/shiba-2/pet.json',
    previewUrl: '/pets/shiba-2/preview.png',
  },
  {
    id: 'boxcat',
    name: 'Boxcat',
    kind: 'Gato en caja',
    description: 'Un gato metido en una caja de cartón.',
    credit: 'railly',
    manifestUrl: '/pets/boxcat/pet.json',
    previewUrl: '/pets/boxcat/preview.png',
  },
  {
    id: 'pixel-silver-cat',
    name: 'Pixel Silver Cat',
    kind: 'Gata pixel',
    description: 'Una gata plateada de estilo pixel.',
    credit: 'Mark D.',
    manifestUrl: '/pets/pixel-silver-cat/pet.json',
    previewUrl: '/pets/pixel-silver-cat/preview.png',
  },
  {
    id: 'usagi',
    name: 'Usagi',
    kind: 'Conejo',
    description: 'Un conejo redondo y expresivo.',
    credit: 'koktlzz',
    manifestUrl: '/pets/usagi/pet.json',
    previewUrl: '/pets/usagi/preview.png',
  },
  {
    id: 'froge-openai-mascot',
    name: 'Froge',
    kind: 'Rana',
    description: 'La rana mascota de OpenAI, en versión pixel.',
    credit: 'solfistooshort',
    manifestUrl: '/pets/froge-openai-mascot/pet.json',
    previewUrl: '/pets/froge-openai-mascot/preview.png',
  },
  {
    id: 'boba',
    name: 'Boba',
    kind: 'Nutria con té',
    description: 'Una nutria tomando té de burbujas.',
    credit: 'railly',
    manifestUrl: '/pets/boba/pet.json',
    previewUrl: '/pets/boba/preview.png',
  },
  {
    id: 'otterumells',
    name: 'Otterumells',
    kind: 'Nutria',
    description: 'Una nutria tranquila de mirada curiosa.',
    credit: 'winkpist95',
    manifestUrl: '/pets/otterumells/pet.json',
    previewUrl: '/pets/otterumells/preview.png',
  },
];

const byId = new Map(PET_CATALOG.map((pet) => [pet.id, pet]));

export function petOption(id: string): PetOption {
  return byId.get(id) ?? ROUS_PET;
}

export function isKnownPet(id: string): boolean {
  return id === 'custom' || byId.has(id);
}

/** El pack que debe pintar la mascota flotante. `custom` gana si hay URL. */
export function spriteUrlFor(save: Pick<PetSave, 'petId' | 'spriteUrl'>): string | null {
  if (save.spriteUrl) return save.spriteUrl;
  return petOption(save.petId).manifestUrl;
}
