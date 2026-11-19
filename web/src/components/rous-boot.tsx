import { useEffect, useState } from 'react';
import './rous-boot.css';

// Misma marca que CatMark, con el arte a escala para que se lea a 88 px.
function BootCat() {
  return (
    <svg viewBox="0 0 32 32" fill="none" aria-hidden="true">
      <circle cx="16" cy="16" r="15.2" fill="#f6c9d4" />
      <text
        x="16"
        y="10.4"
        textAnchor="middle"
        fontFamily="ui-monospace, 'SF Mono', Menlo, Consolas, monospace"
        fontWeight="800"
        fontSize="6.9"
        fill="#2e2a3b"
      >
        <tspan x="16"> /\_/\ </tspan>
        <tspan x="16" y="15.9">
          ( o.o )
        </tspan>
        <tspan x="16" y="21.4">
          {' > ^ <'}
        </tspan>
      </text>
    </svg>
  );
}

// Entrada y salida de Rous. Es la espera de la portada y también la de la
// interfaz: al abrir la app y al cerrar sesión. No reusa el arranque del
// espacio de trabajo («Abriendo Rous ✨…»), que lleva la nota de privacidad y
// es solo para lo que descarga, actualiza o falla.
// Si la espera real dura menos de 120 ms no se pinta nada: la pantalla
// siguiente entra directa, sin un fotograma de carga de por medio.
export function RousBoot({ label = 'Abriendo Rous ✨…' }: { label?: string }) {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setReady(true), 120);
    return () => window.clearTimeout(timer);
  }, []);
  return (
    <main className="rous-boot" data-ready={ready} aria-busy="true">
      <div className="rous-boot-stage">
        <span className="rous-boot-glow" aria-hidden="true" />
        <span className="rous-boot-orbit" aria-hidden="true" />
        <span className="rous-boot-cat" aria-hidden="true">
          <BootCat />
        </span>
      </div>
      <span className="rous-boot-word" aria-hidden="true">
        Rous <b>✨</b>
      </span>
      <span className="rous-boot-line" aria-hidden="true" />
      <span className="sr-only" role="status">
        {label}
      </span>
    </main>
  );
}
