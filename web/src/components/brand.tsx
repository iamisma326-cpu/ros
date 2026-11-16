// La marca de Ros: una cabeza de gato trazada con una sola silueta, para que
// se lea igual a 16 px en una pestana que a 72 px en la pantalla de acceso.
// El rosa de la marca vive en el interior de las orejas y en la nariz.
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
      {/* cara con orejas: una sola silueta, sin lineas que se crucen */}
      <path
        d="M16 7.2c-2.1 0-4 .55-5.6 1.45L6.9 5.9c-.7-.5-1.6.1-1.4 1l1.1 6.2c-.6 1.4-.9 2.8-.9 4.2 0 5.1 4.6 9.2 10.3 9.2s10.3-4.1 10.3-9.2c0-1.4-.3-2.8-.9-4.2l1.1-6.2c.2-.9-.7-1.5-1.4-1l-3.5 2.75C20 7.75 18.1 7.2 16 7.2Z"
        stroke="currentColor"
        strokeWidth={strokeWidth}
      />
      {/* interior de las orejas */}
      <path d="M7.3 11.6 6.45 7.7l4 2.5-.9 2Z" fill="var(--brand-pink)" />
      <path d="M24.7 11.6 25.55 7.7l-4 2.5.9 2Z" fill="var(--brand-pink)" />
      {/* ojos */}
      <circle cx="12.7" cy="16.3" r="1.3" fill="currentColor" />
      <circle cx="19.3" cy="16.3" r="1.3" fill="currentColor" />
      {/* nariz */}
      <path d="M16 18.55l1.55 1.15h-3.1L16 18.55Z" fill="var(--brand-pink)" />
      {/* boca */}
      <path
        d="M13.1 22.35c.9.62 1.83.93 2.9.93s2-.31 2.9-.93"
        stroke="currentColor"
        strokeWidth={1.5}
        opacity="0.75"
      />
      {/* bigotes */}
      <path
        d="M8.4 19.7l-3.05.6M8.8 21.95l-2.85 1.2M23.6 19.7l3.05.6M23.2 21.95l2.85 1.2"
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
