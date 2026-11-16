import { SearchPicker } from './search-picker';

const timeZoneLabels = {
  choose: 'Elegir zona horaria',
  search: 'Buscar zonas horarias',
  placeholder: 'Buscar ciudad o zona horaria',
  clear: 'Limpiar la búsqueda de zona horaria',
  list: 'Zonas horarias',
  empty: 'No se encontraron zonas horarias.',
};

export function TimeZonePicker({
  zones,
  ...props
}: {
  value: string;
  zones: string[];
  disabled?: boolean;
  labelledBy: string;
  onChange(value: string): void;
}) {
  return (
    <SearchPicker
      {...props}
      options={zones.map((zone) => ({ value: zone, label: zone.replaceAll('_', ' ') }))}
      labels={timeZoneLabels}
    />
  );
}
