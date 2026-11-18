import {
  areaLabels,
  memoryAreas,
  type MemoryArchived,
  type MemoryNote,
  type MemoryStatus,
  type MemoryView,
} from './memory.ts';

const statuses: Array<{ status: MemoryStatus; label: string; meaning: string }> = [
  {
    status: 'stated',
    label: 'Confirmado',
    meaning: 'Lo dijiste, lo escribiste o lo confirmaste. Rous ✨ lo usa.',
  },
  {
    status: 'observed',
    label: 'Aprendido',
    meaning: 'Rous ✨ lo oyó en dos o más mensajes tuyos. Rous ✨ lo usa.',
  },
  {
    status: 'tentative',
    label: 'Lo mencionaste una vez',
    meaning: 'Rous ✨ lo oyó una vez. Es una suposición hasta que lo confirmes o lo vuelvas a decir.',
  },
];
const reasons: Record<MemoryArchived['reason'], string> = {
  superseded: 'Reemplazado',
  merged: 'Fusionado',
  duplicate: 'Duplicado',
  expired: 'Caducado',
  stale: 'Sin volver a mencionarse',
  obsolete: 'Ya no es cierto',
  contradicted: 'Contradicho',
  manual: 'Archivado por ti',
};
const channels: Record<string, string> = {
  web: 'Rous ✨ web',
  telegram: 'Telegram',
  whatsapp: 'WhatsApp',
};

const day = (value: string) => value.slice(0, 10);
const text = (value: string) =>
  value
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/[\\`*_[\]<>|~#]/g, '\\$&');

function note(entry: MemoryNote) {
  return [
    `- ${text(entry.text)}${entry.expires ? ` (until ${entry.expires})` : ''}`,
    ...entry.sources.flatMap((source) =>
      source.text && source.at
        ? [
            `  - “${text(source.text)}” (${channels[source.channel ?? 'web'] ?? source.channel}, ${day(source.at)})`,
          ]
        : [],
    ),
    ...(entry.edited
      ? [`  - ${entry.sources.length ? 'Actualizado' : 'Escrito'} por ti el ${day(entry.edited)}`]
      : []),
  ].join('\n');
}

export function memoryFileName(exported: Date) {
  return `ros-memory-${day(exported.toISOString())}.md`;
}

export function memoryMarkdown(view: MemoryView, exported: Date) {
  const sections = statuses.flatMap(({ status, label }) => {
    const notes = view.notes.filter((entry) => entry.status === status);
    if (!notes.length) return [];
    const groups = memoryAreas.flatMap((area) => {
      const group = notes.filter((entry) => entry.area === area);
      return group.length ? [`### ${areaLabels[area]}\n\n${group.map(note).join('\n')}`] : [];
    });
    return [`## ${label}\n\n${groups.join('\n\n')}`];
  });
  return `${[
    '# What Rous ✨ remembers about you',
    `Exported on ${day(exported.toISOString())}.`,
    'Rous ✨ keeps short notes about you so it does not have to ask twice. Each note has a status:',
    [
      ...statuses.map(({ label, meaning }) => `- **${label}**: ${meaning}`),
      '- **Let go**: Archived by you, replaced or expired. Automatically learned plans and older guesses without fact details also move here after 60 days without repetition when they have fewer than two sources. You can bring them back while they remain in the archive.',
    ].join('\n'),
    `Saving new notes is ${view.saving ? 'on' : 'off'}. Sensitive topics (health, religion, politics and similar) are ${view.sensitive ? 'remembered' : 'learned only when you ask'}.`,
    ...sections,
    ...(view.archive.length
      ? [
          `## Let go\n\n${view.archive
            .map(
              (item) =>
                `- ~~${text(item.text)}~~ ${reasons[item.reason]} on ${day(item.archived)}.`,
            )
            .join('\n')}`,
        ]
      : []),
    ...(view.skills.length
      ? [
          `## Skills Rous ✨ learned\n\nHow Rous ✨ did a task, written by Rous ✨ so it can follow the same steps next time.\n\n${view.skills
            .map(
              (skill) =>
                `### ${text(skill.name)}\n\n${text(skill.description)} Updated on ${day(skill.updated)}.\n\n${skill.body
                  .split('\n')
                  .map((row) => `    ${row}`)
                  .join('\n')}`,
            )
            .join('\n\n')}`,
        ]
      : []),
    ...(view.notes.length || view.skills.length ? [] : ['Nothing yet.']),
  ].join('\n\n')}\n`;
}
