import { useEffect, useState } from 'react';
import './landing-boot.css';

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

// Entrada de la portada. No reusa el arranque del espacio de trabajo
// («Abriendo Rous ✨…»): ese es el de la app y lleva su nota de privacidad.
// Aquí solo se espera la respuesta sobre la sesión, así que la animación es
// corta y de marca: el gato en órbita, el nombre y una línea que corre.
// Si la respuesta llega antes de 120 ms no se pinta nada: la portada aparece
// directa, sin un fotograma de carga de por medio.
export function LandingBoot() {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setReady(true), 120);
    return () => window.clearTimeout(timer);
  }, []);
  return (
    <main className="landing-boot" data-ready={ready} aria-busy="true">
      <div className="landing-boot-stage">
        <span className="landing-boot-glow" aria-hidden="true" />
        <span className="landing-boot-orbit" aria-hidden="true" />
        <span className="landing-boot-cat" aria-hidden="true">
          <BootCat />
        </span>
      </div>
      <span className="landing-boot-word" aria-hidden="true">
        Rous <b>✨</b>
      </span>
      <span className="landing-boot-line" aria-hidden="true" />
      <span className="sr-only" role="status">
        Abriendo Rous ✨…
      </span>
    </main>
  );
}
