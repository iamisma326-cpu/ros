import type { PetMood } from '../../lib/pet/types';

/**
 * El gato de Rous, dibujado como SVG y animado por CSS.
 *
 * No usa sprites externos: la mascota por defecto es la marca del proyecto, así
 * que no depende de licencias ni de descargar una imagen de dos megas al abrir
 * el chat. Los packs importados se pintan aparte, con `PetSprite`.
 */
export function RousCat({ mood, size = 104 }: { mood: PetMood; size?: number }) {
  return (
    <span
      className="pet-cat"
      data-mood={mood}
      style={{ width: size, height: size }}
      aria-hidden="true"
    >
      <svg className="pet-cat-svg" viewBox="0 0 64 64" focusable="false">
        <g className="cat-shadow">
          <ellipse cx="32" cy="59" rx="15" ry="3.2" />
        </g>

        <g className="cat-tail">
          <path d="M44 46 C 55 46, 61 36, 56 25" />
        </g>

        <g className="cat-body">
          <ellipse className="cat-body-fill" cx="32" cy="42" rx="19" ry="15" />
          <ellipse className="cat-belly" cx="32" cy="46" rx="11.5" ry="8.6" />
          <ellipse className="cat-paw" cx="22" cy="55" rx="5" ry="3" />
          <ellipse className="cat-paw" cx="42" cy="55" rx="5" ry="3" />
        </g>

        <g className="cat-head">
          <path className="cat-ear" d="M16 24 L13 9 L28 19 Z" />
          <path className="cat-ear" d="M48 24 L51 9 L36 19 Z" />
          <path className="cat-ear-inner" d="M17.5 21.5 L16 13.5 L25 19.5 Z" />
          <path className="cat-ear-inner" d="M46.5 21.5 L48 13.5 L39 19.5 Z" />
          <circle className="cat-face" cx="32" cy="28" r="17.5" />
          <ellipse className="cat-blush" cx="20.5" cy="33" rx="4" ry="2.4" />
          <ellipse className="cat-blush" cx="43.5" cy="33" rx="4" ry="2.4" />

          <g className="cat-eyes">
            <ellipse cx="25.5" cy="28" rx="2.6" ry="3.1" />
            <ellipse cx="38.5" cy="28" rx="2.6" ry="3.1" />
            <circle className="cat-glint" cx="26.4" cy="27" r="0.85" />
            <circle className="cat-glint" cx="39.4" cy="27" r="0.85" />
          </g>
          <g className="cat-sleep-eyes">
            <path d="M22 28 q3.5 2.6 7 0" />
            <path d="M35 28 q3.5 2.6 7 0" />
          </g>

          <path className="cat-nose" d="M32 33.1 l2 1.5 -2 1.4 -2 -1.4 Z" />
          <path className="cat-mouth" d="M32 36 q-2.2 2.2 -4.2 .6 M32 36 q2.2 2.2 4.2 .6" />
          <g className="cat-whiskers">
            <path d="M13 29.5 h6.2 M12.5 33.5 h6.5 M51 29.5 h-6.2 M51.5 33.5 h-6.5" />
          </g>
        </g>

        <g className="cat-wave">
          <ellipse cx="49" cy="37" rx="4.6" ry="3.2" transform="rotate(-32 49 37)" />
          <path d="M49 34 v-3 M52 35 l1.8 -2" />
        </g>

        <g className="cat-work">
          <rect x="23.5" y="43" width="17" height="10" rx="1.8" />
          <path d="M27 46.5 h4 M27 49 h7" />
          <text x="45" y="21">…</text>
        </g>

        <g className="cat-sparkles">
          <path d="M12 14 l1.2 3.6 3.6 1.2 -3.6 1.2 -1.2 3.6 -1.2 -3.6 -3.6 -1.2 3.6 -1.2 Z" />
          <path d="M52 11 l.9 2.7 2.7 .9 -2.7 .9 -.9 2.7 -.9 -2.7 -2.7 -.9 2.7 -.9 Z" />
          <circle cx="55" cy="47" r="1.4" />
        </g>

        <g className="cat-zzz">
          <text x="46" y="19">z</text>
          <text x="51" y="13">z</text>
        </g>
      </svg>
    </span>
  );
}
