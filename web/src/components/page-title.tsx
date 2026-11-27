import { titulosDePantalla } from '../lib/navigation';

/**
 * El título de una pantalla.
 *
 * Ya no sale del destino de la barra: una entrada de la barra es un ÁREA y el
 * área tiene varias pestañas, cada una con su propia pantalla y su propio
 * título. Por eso el título se busca en `titulosDePantalla` y, si no está, se
 * escribe explícitamente con `titulo`.
 */
export function PageTitle({ path, titulo }: { path: string; titulo?: string }) {
  const texto = titulo ?? titulosDePantalla[path] ?? path;
  return (
    <div className="page-title-row">
      <h1 className="page-title">{texto}</h1>
    </div>
  );
}
