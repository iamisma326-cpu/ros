export type IntegrationService = string;

export interface IntegrationServiceInfo {
  slug: string;
  name: string;
  description: string;
  logoUrl?: string;
  categories?: string[];
}

export const integrationServices: Record<
  IntegrationService,
  { name: string; description: string }
> = {
  gmail: { name: 'Gmail', description: 'Encuentra correos y sigue las respuestas al día.' },
  googlecalendar: {
    name: 'Google Calendar',
    description: 'Organiza tu tiempo y sigue los cambios de tus reuniones.',
  },
  googledrive: {
    name: 'Google Drive',
    description: 'Encuentra archivos y ten tus documentos a mano.',
  },
  googleclassroom: {
    name: 'Google Classroom',
    description: 'Tus clases, avisos y tareas de Classroom a la mano.',
  },
  googlesheets: { name: 'Google Sheets', description: 'Lee y actualiza tus hojas de cálculo.' },
  googledocs: { name: 'Google Docs', description: 'Trabaja con tus notas y documentos.' },
  googletasks: { name: 'Google Tasks', description: 'Consulta y añade tus tareas del día a día.' },
  slack: { name: 'Slack', description: 'Encuentra conversaciones y sigue a tu equipo.' },
  notion: { name: 'Notion', description: 'Encuentra y trabaja con tus páginas y bases de datos.' },
  linear: { name: 'Linear', description: 'Encuentra y trabaja con tus proyectos e incidencias.' },
  outlook: { name: 'Outlook', description: 'Lee tu correo y organiza tu calendario.' },
};

export const integrationServiceIds = Object.keys(integrationServices);

export function integrationMetadata(
  slug: string,
  ...sources: Array<Partial<Pick<IntegrationServiceInfo, 'name' | 'description'>> | undefined>
): Pick<IntegrationServiceInfo, 'name' | 'description'> {
  const metadata = [
    Object.hasOwn(integrationServices, slug) ? integrationServices[slug] : undefined,
    ...sources,
  ];
  return {
    name: metadata.map((source) => source?.name?.trim()).find(Boolean) || slug.replaceAll('_', ' '),
    description: metadata.map((source) => source?.description?.trim()).find(Boolean) || '',
  };
}
