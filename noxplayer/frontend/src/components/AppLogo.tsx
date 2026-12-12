import React from 'react';

interface AppLogoProps {
  className?: string;
  size?: number;
}

/**
 * NoxPlayer minimalist geometric emblem:
 * Angular play-prism silhouette in dark obsidian & metallic silver
 * with a subtle cyan edge highlight.
 */
export const AppLogo: React.FC<AppLogoProps> = ({ className = '', size = 20 }) => {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={className}
      aria-hidden="true"
    >
      <defs>
        {/* Dark obsidian squircle backing */}
        <linearGradient id="nox-obsidian" x1="8" y1="6" x2="56" y2="58" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#161B26" />
          <stop offset="55%" stopColor="#0B0E14" />
          <stop offset="100%" stopColor="#06080C" />
        </linearGradient>

        {/* Metallic silver upper prism facet */}
        <linearGradient id="nox-silver-top" x1="20" y1="16" x2="46" y2="34" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#F1F5F9" />
          <stop offset="45%" stopColor="#CBD5E1" />
          <stop offset="100%" stopColor="#64748B" />
        </linearGradient>

        {/* Deep brushed slate lower prism facet */}
        <linearGradient id="nox-silver-bottom" x1="22" y1="32" x2="48" y2="48" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#475569" />
          <stop offset="60%" stopColor="#1E293B" />
          <stop offset="100%" stopColor="#0F172A" />
        </linearGradient>

        {/* Subtle cyan edge highlight */}
        <linearGradient id="nox-cyan-edge" x1="18" y1="14" x2="50" y2="34" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#67E8F9" stopOpacity="0.95" />
          <stop offset="55%" stopColor="#22D3EE" stopOpacity="0.65" />
          <stop offset="100%" stopColor="#06B6D4" stopOpacity="0.1" />
        </linearGradient>
      </defs>

      {/* Outer obsidian emblem housing */}
      <rect
        x="4"
        y="4"
        width="56"
        height="56"
        rx="14"
        fill="url(#nox-obsidian)"
        stroke="rgba(255,255,255,0.12)"
        strokeWidth="1.5"
      />

      {/* Inner subtle bevel */}
      <rect
        x="6"
        y="6"
        width="52"
        height="52"
        rx="12"
        stroke="rgba(34,211,238,0.12)"
        strokeWidth="1"
      />

      {/* Angular Play-Prism: Lower obsidian/slate facet */}
      <path
        d="M21 16L48 32L21 48L28.5 32L21 16Z"
        fill="url(#nox-silver-bottom)"
      />

      {/* Angular Play-Prism: Upper metallic silver facet */}
      <path
        d="M21 16L48 32L28.5 32L21 16Z"
        fill="url(#nox-silver-top)"
      />

      {/* Angular Play-Prism: Left spine shadow */}
      <path
        d="M21 16L28.5 32L21 48V16Z"
        fill="#0F172A"
        fillOpacity="0.55"
      />

      {/* Crisp cyan edge highlight along the leading prism ridge */}
      <path
        d="M21 16L48 32L28.5 32"
        stroke="url(#nox-cyan-edge)"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
};

export default AppLogo;
