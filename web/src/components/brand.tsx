// La marca de Ros: una cabeza de gato trazada con lineas, sin relleno, para
// que funcione igual a 16 px en una pestana que a 72 px en la pantalla de
// acceso. El rosa de la marca queda en la nariz y en el punto que respira.
export function CatMark({
  className,
  strokeWidth = 2.1,
}: {
  className?: string;
  strokeWidth?: number;
}) {
  return (
    <svg
      className={className}
      viewBox="0 0 32 32"
      fill="none"
      aria-hidden="true"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {/* orejas */}
      <path
        d="M7.7 12.7 6 5.4c-.16-.75.62-1.3 1.28-.94l5.85 3.17"
        stroke="currentColor"
        strokeWidth={strokeWidth}
      />
      <path
        d="M24.3 12.7 26 5.4c.16-.75-.62-1.3-1.28-.94l-5.85 3.17"
        stroke="currentColor"
        strokeWidth={strokeWidth}
      />
      {/* interior de las orejas: el rosa de la marca, sin el punto que antes
          parecia una notificacion sobre la oreja */}
      <path d="M8.26 10.85 7.32 6.83 11.18 8.15Z" fill="var(--brand-pink)" opacity="0.9" />
      <path d="M23.74 10.85 24.68 6.83 20.82 8.15Z" fill="var(--brand-pink)" opacity="0.9" />
      {/* cara */}
      <path
        d="M16 8.05c4.75 0 8.2 3.02 8.2 7.75 0 5-3.45 9.4-8.2 9.4s-8.2-4.4-8.2-9.4c0-4.73 3.45-7.75 8.2-7.75Z"
        stroke="currentColor"
        strokeWidth={strokeWidth}
      />
      {/* ojos */}
      <circle cx="12.8" cy="16" r="1.25" fill="currentColor" />
      <circle cx="19.2" cy="16" r="1.25" fill="currentColor" />
      {/* nariz */}
      <path d="M16 18.25l1.55 1.15h-3.1L16 18.25Z" fill="var(--brand-pink)" />
      {/* boca */}
      <path
        d="M13.1 22.15c.9.62 1.83.93 2.9.93s2-.31 2.9-.93"
        stroke="currentColor"
        strokeWidth={1.5}
        opacity="0.75"
      />
      {/* bigotes */}
      <path
        d="M8.6 19.5l-3.05.6M9 21.75l-2.85 1.2M23.4 19.5l3.05.6M23 21.75l2.85 1.2"
        stroke="currentColor"
        strokeWidth={1.3}
        opacity="0.45"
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
