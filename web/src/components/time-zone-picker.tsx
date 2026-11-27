import { useMemo } from 'react';
import { SearchPicker } from './search-picker';
import { nombreDeZona, regionDeZona } from '../shared/zonas';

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
  // El selector ofrece cientos de zonas: se muestran por su ciudad («Lima»),
  // no por su código («America/Lima»). La búsqueda sigue aceptando el
  // código, por si alguien lo conoce.
  const options = useMemo(() => {
    const nombres = zones.map((zone) => ({ zone, nombre: nombreDeZona(zone) }));
    const repetidas = new Map<string, number>();
    for (const uno of nombres) repetidas.set(uno.nombre, (repetidas.get(uno.nombre) ?? 0) + 1);
    return nombres.map((uno) => ({
      value: uno.zone,
      label:
        (repetidas.get(uno.nombre) ?? 0) > 1
          ? `${uno.nombre} (${regionDeZona(uno.zone)})`
          : uno.nombre,
      keywords: uno.zone,
    }));
  }, [zones]);

  return <SearchPicker {...props} options={options} labels={timeZoneLabels} />;
}
