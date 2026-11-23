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
    name: 'Bellybeibi',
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
  {
    id: 'ximen',
    name: 'Ximena',
    kind: 'Personaje',
    description: 'Una versión Q de Ximena, con lentes, pijama y mirada tranquila.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/ximen/pet.json',
    previewUrl: '/pets/ximen/preview.png',
  },
  {
    id: 'night-neko',
    name: 'Gata Nocturna',
    kind: 'Neko',
    description: 'Una neko de pelo blanco con orejas y alas de murciélago.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/night-neko/pet.json',
    previewUrl: '/pets/night-neko/preview.png',
  },
  {
    id: 'psyduck',
    name: 'Psyduck',
    kind: 'Pokémon',
    description: 'Un Psyduck despistado, siempre con la mirada perdida.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/psyduck/pet.json',
    previewUrl: '/pets/psyduck/preview.png',
  },
  {
    id: 'slowpoke',
    name: 'Slowpoke',
    kind: 'Pokémon',
    description: 'Un Slowpoke rosa que se toma todo con mucha calma.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/slowpoke/pet.json',
    previewUrl: '/pets/slowpoke/preview.png',
  },
  {
    id: 'calico',
    name: 'Calico',
    kind: 'Gato',
    description: 'Una gata calicó de mirada tranquila y pelaje tricolor.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/calico/pet.json',
    previewUrl: '/pets/calico/preview.png',
  },
  {
    id: 'luffy-gear-5',
    name: 'Luffy Quinta Marcha',
    kind: 'Anime',
    description: 'Luffy en su forma Gear 5, con la sonrisa del Rey de los Piratas.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/luffy-gear-5/pet.json',
    previewUrl: '/pets/luffy-gear-5/preview.png',
  },
  {
    id: 'sudowoodo',
    name: 'Sudowoodo',
    kind: 'Pokémon',
    description: 'Un Sudowoodo que finge ser un árbol y saluda con sus ramas.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/sudowoodo/pet.json',
    previewUrl: '/pets/sudowoodo/preview.png',
  },
  {
    id: 'hu-tao',
    name: 'Directora Tao',
    kind: 'Anime',
    description: 'La directora de la funeraria Wangsheng, en versión pixel.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/hu-tao/pet.json',
    previewUrl: '/pets/hu-tao/preview.png',
  },
  {
    id: 'makima',
    name: 'Cazadora Makima',
    kind: 'Anime',
    description: 'La cazadora Makima, en miniatura.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/makima/pet.json',
    previewUrl: '/pets/makima/preview.png',
  },
  {
    id: 'frieren',
    name: 'Maga Frieren',
    kind: 'Anime',
    description: 'Una maga elfa que colecciona siglos de historias.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/frieren/pet.json',
    previewUrl: '/pets/frieren/preview.png',
  },
  {
    id: 'kaito-kid',
    name: 'Ladrón Fantasma',
    kind: 'Anime',
    description: 'El ladrón de guante blanco, con sombrero y monóculo.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/kaito-kid/pet.json',
    previewUrl: '/pets/kaito-kid/preview.png',
  },
  {
    id: 'rei-ayanami',
    name: 'Piloto Ayanami',
    kind: 'Anime',
    description: 'La piloto de Evangelion, seria y reservada.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/rei-ayanami/pet.json',
    previewUrl: '/pets/rei-ayanami/preview.png',
  },
  {
    id: 'xiao-hei',
    name: 'Gatito Negro',
    kind: 'Gato',
    description: 'Un gatito negro de ojos grandes y mirada curiosa.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/xiao-hei/pet.json',
    previewUrl: '/pets/xiao-hei/preview.png',
  },
  {
    id: 'super-nono',
    name: 'Super NONO',
    kind: 'Robot',
    description: 'Un pequeño robot con orejas de conejo y visor azul.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/super-nono/pet.json',
    previewUrl: '/pets/super-nono/preview.png',
  },
  {
    id: 'messi',
    name: 'Messi',
    kind: 'Futbolista',
    description: 'Lionel Messi con la camiseta de Argentina y su balón.',
    credit: '谦 张.',
    manifestUrl: '/pets/messi/pet.json',
    previewUrl: '/pets/messi/preview.png',
  },
  {
    id: 'cr7',
    name: 'CR7',
    kind: 'Futbolista',
    description: 'Cristiano Ronaldo con el uniforme de Portugal y el 7.',
    credit: 'dream-inception',
    manifestUrl: '/pets/cr7/pet.json',
    previewUrl: '/pets/cr7/preview.png',
  },
  {
    id: 'claude',
    name: 'Claude',
    kind: 'Pixel',
    description: 'El asistente de Anthropic convertido en una mascota naranja.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/claude/pet.json',
    previewUrl: '/pets/claude/preview.png',
  },
  {
    id: 'terminal-ghost',
    name: 'Terminal Ghost (blanco)',
    kind: 'Fantasma',
    description: 'Un fantasma de terminal blanco con ojos de cursor.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/terminal-ghost/pet.json',
    previewUrl: '/pets/terminal-ghost/preview.png',
  },
  {
    id: 'noir-webling',
    name: 'Noir Webling',
    kind: 'Criatura',
    description: 'Una criatura noir con sombrero, capa y mirada misteriosa.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/noir-webling/pet.json',
    previewUrl: '/pets/noir-webling/preview.png',
  },
  {
    id: 'rabbit',
    name: 'Rabbit',
    kind: 'Conejo',
    description: 'Un conejo blanco de orejas largas y mejillas rosadas.',
    credit: 'OpenPets community',
    manifestUrl: '/pets/rabbit/pet.json',
    previewUrl: '/pets/rabbit/preview.png',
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
