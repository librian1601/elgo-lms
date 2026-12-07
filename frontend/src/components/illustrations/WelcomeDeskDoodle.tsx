export interface WelcomeDeskDoodleProps {
  readonly className?: string
}

export function WelcomeDeskDoodle({ className }: WelcomeDeskDoodleProps) {
  return (
    <svg
      viewBox="0 0 220 120"
      fill="none"
      aria-hidden="true"
      focusable="false"
      className={className}
    >
      {/* Warm semicircular paper wash */}
      <path
        d="M94 106V58a52 52 0 0 1 104 0v48H94Z"
        fill="var(--color-accent-soft)"
      />

      {/* Quiet desk hairline */}
      <path
        d="M12 106h196"
        stroke="var(--color-border)"
        strokeWidth="1.5"
        strokeLinecap="round"
      />

      {/* Stacked textbooks on left */}
      <g strokeLinecap="round" strokeLinejoin="round">
        <rect
          x="22"
          y="88"
          width="66"
          height="18"
          rx="2.5"
          fill="var(--color-primary)"
        />
        <path
          d="M32 93v8M76 92h8v10h-8"
          stroke="var(--color-primary-foreground)"
          strokeWidth="1.3"
          opacity="0.75"
        />
        <rect
          x="28"
          y="72"
          width="56"
          height="16"
          rx="2.5"
          fill="var(--color-surface)"
          stroke="var(--color-text)"
          strokeWidth="1.4"
        />
        <rect x="28" y="72" width="11" height="16" rx="2" fill="var(--color-accent)" />
        <path d="M46 80h30" stroke="var(--color-border)" strokeWidth="1.4" />
      </g>

      {/* Resting pencil */}
      <g strokeLinecap="round" strokeLinejoin="round">
        <path
          d="M32 56h44l8 3-8 3H32a3 3 0 0 1 0-6Z"
          fill="var(--color-surface)"
          stroke="var(--color-text)"
          strokeWidth="1.4"
        />
        <path d="M41 56v6M72 56v6" stroke="var(--color-accent)" strokeWidth="1.8" />
      </g>

      {/* Open notebook */}
      <g strokeLinecap="round" strokeLinejoin="round">
        <path
          d="M100 44c14-4 32-3 44 4v58c-12-6-30-7-44-3V44Z"
          fill="var(--color-surface)"
          stroke="var(--color-text)"
          strokeWidth="1.4"
        />
        <path
          d="M188 44c-14-4-32-3-44 4v58c12-6 30-7 44-3V44Z"
          fill="var(--color-surface)"
          stroke="var(--color-text)"
          strokeWidth="1.4"
        />
        {/* Left page notes */}
        <rect x="108" y="54" width="26" height="6" rx="1.5" fill="var(--color-accent-soft)" />
        <path
          d="M109 68h25M109 77h22M109 86h18"
          stroke="var(--color-border)"
          strokeWidth="1.4"
        />
        {/* Right page study checks */}
        <path
          d="M153 60l3 3 6-6M153 74l3 3 6-6"
          stroke="var(--color-primary)"
          strokeWidth="1.5"
        />
        <path
          d="M167 60h13M167 74h13M153 87h24"
          stroke="var(--color-text-muted)"
          strokeWidth="1.4"
        />
        {/* Warm ribbon bookmark */}
        <path d="M141 48v28l3-3 3 3V48" fill="var(--color-accent)" />
      </g>

      {/* Subtle spark accent */}
      <circle cx="192" cy="30" r="4" fill="var(--color-accent)" />
      <circle cx="80" cy="34" r="2.5" fill="var(--color-primary)" opacity="0.65" />
    </svg>
  )
}
