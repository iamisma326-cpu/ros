import { useEffect, useMemo, useRef, useState } from 'react';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from './ui';
import { Search } from './icons';
import { buscar } from '../lib/buscador';
import { navigate } from '../lib/navigation';
import './buscador.css';

/**
 * El buscador (⌘K / Ctrl+K).
 *
 * La barra lateral tiene seis apartados porque lo que se usa todos los días
 * son seis cosas. El resto —las cuentas conectadas, las apps, las guías, los
 * avisos— sigue existiendo, pero se busca por su nombre o por lo que uno
 * quiere hacer («plantilla», «gasto», «avisar a otro sistema»). Con esto,
 * quitar una cosa de la barra no es quitarla del producto.
 */
export function Buscador({
  abierto,
  onCerrar,
}: {
  abierto: boolean;
  onCerrar: () => void;
}) {
  const [consulta, setConsulta] = useState('');
  const [activo, setActivo] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const lista = useRef<HTMLUListElement>(null);

  const resultados = useMemo(() => buscar(consulta), [consulta]);

  useEffect(() => {
    if (!abierto) {
      setConsulta('');
      setActivo(0);
      return;
    }
    const marco = requestAnimationFrame(() => input.current?.focus());
    return () => cancelAnimationFrame(marco);
  }, [abierto]);

  useEffect(() => {
    setActivo(0);
  }, [consulta]);

  useEffect(() => {
    if (!abierto) return;
    const alPulsar = (evento: KeyboardEvent) => {
      if (evento.key === 'Escape') {
        evento.preventDefault();
        onCerrar();
      }
    };
    document.addEventListener('keydown', alPulsar, true);
    return () => document.removeEventListener('keydown', alPulsar, true);
  }, [abierto, onCerrar]);

  const irA = (path: string) => {
    onCerrar();
    navigate(path);
  };

  return (
    <Dialog open={abierto} onOpenChange={(siguiente) => !siguiente && onCerrar()}>
      <DialogContent className="buscador" aria-describedby="buscador-descripcion">
        <DialogTitle className="buscador-titulo">Buscar</DialogTitle>
        <DialogDescription id="buscador-descripcion" className="buscador-descripcion">
          Escribe lo que buscas: una pantalla («plantillas»), una palabra («gasto») o lo que quieres
          hacer («avisar a otro sistema»).
        </DialogDescription>
        <div className="buscador-campo">
          <Search size={17} aria-hidden="true" />
          <input
            ref={input}
            className="buscador-input"
            value={consulta}
            placeholder="Buscar en Rous…"
            autoComplete="off"
            spellCheck={false}
            role="combobox"
            aria-expanded
            aria-controls="buscador-resultados"
            aria-activedescendant={
              resultados[activo] ? `buscador-resultado-${activo}` : undefined
            }
            onChange={(evento) => setConsulta(evento.target.value)}
            onKeyDown={(evento) => {
              if (evento.key === 'ArrowDown') {
                evento.preventDefault();
                setActivo((actual) => Math.min(actual + 1, resultados.length - 1));
              } else if (evento.key === 'ArrowUp') {
                evento.preventDefault();
                setActivo((actual) => Math.max(actual - 1, 0));
              } else if (evento.key === 'Enter') {
                evento.preventDefault();
                const elegido = resultados[activo];
                if (elegido) irA(elegido.path);
              }
            }}
          />
          <kbd className="buscador-esc">Esc</kbd>
        </div>
        <ul className="buscador-resultados" id="buscador-resultados" role="listbox" ref={lista}>
          {resultados.length === 0 ? (
            <li className="buscador-vacio">
              No hay nada con «{consulta}». Prueba con «plantilla», «gasto» o «campaña».
            </li>
          ) : (
            resultados.map((entrada, indice) => (
              <li key={entrada.path} role="presentation">
                <button
                  type="button"
                  id={`buscador-resultado-${indice}`}
                  role="option"
                  aria-selected={indice === activo}
                  className={`buscador-resultado${indice === activo ? ' es-activo' : ''}`}
                  onMouseEnter={() => setActivo(indice)}
                  onClick={() => irA(entrada.path)}
                >
                  <span className="buscador-resultado-texto">
                    <strong>{entrada.titulo}</strong>
                    <small>{entrada.descripcion}</small>
                  </span>
                  <span className="buscador-resultado-area">{entrada.area}</span>
                </button>
              </li>
            ))
          )}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
