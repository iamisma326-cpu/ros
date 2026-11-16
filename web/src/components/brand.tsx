// La marca de Ros: una gatita acurrucada, guiñando un ojo, dentro de un
// círculo rosa. Es una ilustración completa (no solo una cara) para que la
// marca se sienta cercana sin perder el trazo limpio. Los colores son fijos:
// el logo se ve igual en tema claro y oscuro.
//
// El trazo base es 2.1; `strokeWidth` permite afinarlo donde se use pequeño.
export function CatMark({
  className,
  strokeWidth = 2.1,
}: {
  className?: string;
  strokeWidth?: number;
}) {
  const s = strokeWidth / 2.1;
  return (
    <svg className={className} viewBox="0 0 32 32" fill="none" aria-hidden="true">
      {/* fondo de la marca */}
      <circle cx="16" cy="16" r="15" fill="#f6c9d4" />

      {/* cola: un lazo que abraza el cuerpo */}
      <path
        d="M9.2 24.3C5.8 22.7 4.4 18.9 5.7 15.6c1.3-3.3 5.3-4.9 8.5-3.4"
        stroke="#2e2a3b"
        strokeWidth={2.7 * s}
        strokeLinecap="round"
      />
      <path
        d="M9.2 24.3C5.8 22.7 4.4 18.9 5.7 15.6c1.3-3.3 5.3-4.9 8.5-3.4"
        stroke="#fff"
        strokeWidth={1.1 * s}
        strokeLinecap="round"
      />

      {/* cuerpo acurrucado */}
      <ellipse
        cx="16.6"
        cy="20.2"
        rx="7.3"
        ry="5.5"
        transform="rotate(-14 16.6 20.2)"
        fill="#fff"
        stroke="#2e2a3b"
        strokeWidth={1.7 * s}
      />
      {/* patitas delanteras */}
      <path
        d="M12.6 24.4c.6-1.4 2-2.2 3.5-2.1M16.8 25.2c.7-1.3 2-2 3.4-1.9"
        stroke="#2e2a3b"
        strokeWidth={1.3 * s}
        strokeLinecap="round"
      />

      {/* cabeza */}
      <circle cx="21.2" cy="12.6" r="5.1" fill="#fff" stroke="#2e2a3b" strokeWidth={1.7 * s} />
      {/* orejas */}
      <path
        d="M17.4 8.9l-.4-3.4 3.1 2.1"
        fill="#2e2a3b"
        stroke="#2e2a3b"
        strokeWidth={1.6 * s}
        strokeLinejoin="round"
      />
      <path
        d="M23.3 7.4l3.4-2.3-.2 3.4"
        fill="#2e2a3b"
        stroke="#2e2a3b"
        strokeWidth={1.6 * s}
        strokeLinejoin="round"
      />
      {/* guiño y ojo abierto */}
      <path
        d="M18.6 12.1c.5-.7 1.5-.7 2 0"
        stroke="#2e2a3b"
        strokeWidth={1.3 * s}
        strokeLinecap="round"
      />
      <circle cx="23.6" cy="11.9" r={0.8 * s} fill="#2e2a3b" />
      {/* nariz y sonrisa */}
      <path d="M20.8 14.2l.8.7h-1.6l.8-.7Z" fill="#2e2a3b" />
      <path
        d="M19.9 15.5c.4.5 1 .8 1.6.8s1.2-.3 1.6-.8"
        stroke="#2e2a3b"
        strokeWidth={1 * s}
        strokeLinecap="round"
      />
      {/* bigotes */}
      <path
        d="M25.8 13.3l2.3.4M25.6 14.8l2.1 1"
        stroke="#2e2a3b"
        strokeWidth={0.9 * s}
        strokeLinecap="round"
      />
    </svg>
  );
}

export function BrandMark({ small = false }: { small?: boolean }) {
  return (
    <span className={`brand-glyph ${small ? 'brand-glyph-small' : ''}`} aria-hidden="true">
      <CatMark />
    </span>
  );
}
