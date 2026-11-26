import { sidebarItems } from '../lib/navigation';

// Ventas ya no vive en la navegacion, pero sus pantallas siguen accesibles
// mientras el CRM nuevo termina de reemplazarlas.
const legacyTitles = { '/ventas': 'Ventas' } as const;

export function PageTitle({
  path,
}: {
  path: (typeof sidebarItems)[number]['path'] | keyof typeof legacyTitles;
}) {
  const item = sidebarItems.find((entry) => entry.path === path);
  const label = item?.label ?? legacyTitles[path as keyof typeof legacyTitles];
  return (
    <div className="page-title-row">
      <h1 className="page-title">{label}</h1>
    </div>
  );
}
