export interface CampusStudyDoodleProps {
  readonly className?: string
}

export function CampusStudyDoodle({ className }: CampusStudyDoodleProps) {
  return (
    <svg
      viewBox="0 0 360 260"
      fill="none"
      aria-hidden="true"
      focusable="false"
      className={className}
    >
      <path d="M84 224V116a98 98 0 0 1 196 0v108H84Z" fill="var(--color-accent-soft)" />
      <circle cx="268" cy="68" r="18" fill="var(--color-accent)" opacity="0.9" />
      <path
        d="M268 38v6M298 68h-6M289 47l-4 4M247 47l4 4"
        stroke="var(--color-accent)"
        strokeWidth="1.5"
        strokeLinecap="round"
        opacity="0.65"
      />
      <g transform="rotate(-4 106 86)" strokeWidth="1.5" strokeLinecap="round">
        <rect x="74" y="58" width="66" height="52" rx="4" fill="var(--color-surface)" stroke="var(--color-border)" />
        <circle cx="107" cy="65" r="3.5" fill="var(--color-accent)" />
        <path d="M84 79h34M84 89h44M84 99h28" stroke="var(--color-text-muted)" />
      </g>
      <path d="M20 224h320" stroke="var(--color-border)" strokeWidth="1.5" strokeLinecap="round" />
      <g strokeLinecap="round" strokeLinejoin="round" strokeWidth="1.5">
        <rect x="36" y="198" width="104" height="26" rx="3" fill="var(--color-primary)" />
        <path d="M48 205v12M54 205v12M122 204h14v14h-14" stroke="var(--color-primary-foreground)" strokeWidth="1.4" opacity="0.75" />
        <rect x="46" y="175" width="90" height="23" rx="3" fill="var(--color-surface)" stroke="var(--color-text)" />
        <rect x="46" y="175" width="16" height="23" rx="2" fill="var(--color-accent)" />
        <path d="M72 186h46" stroke="var(--color-border)" />
        <rect x="42" y="156" width="82" height="19" rx="3" fill="var(--color-surface-muted)" stroke="var(--color-text)" />
        <path d="M110 156v14l-5-4-5 4v-14" fill="var(--color-accent)" stroke="var(--color-text)" strokeWidth="1.2" />
      </g>
      <g transform="rotate(-11 94 138)" strokeLinecap="round" strokeLinejoin="round">
        <path d="M52 136h68l12 4-12 4H52a4 4 0 0 1 0-8Z" fill="var(--color-surface)" stroke="var(--color-text)" strokeWidth="1.5" />
        <path d="M64 136v8M112 136v8" stroke="var(--color-accent)" strokeWidth="2" />
        <path d="M126 140h6" stroke="var(--color-text)" strokeWidth="1.5" />
      </g>
      <g strokeLinecap="round" strokeLinejoin="round" strokeWidth="1.5">
        <path d="M138 220c18-6 44-6 64 2 20-8 46-8 64-2v4H138v-4Z" fill="var(--color-surface-muted)" stroke="var(--color-border)" strokeWidth="1.2" />
        <path d="M142 132c20-6 44-4 60 6v82c-16-8-40-10-60-4v-84Z" fill="var(--color-surface)" stroke="var(--color-text)" />
        <path d="M262 132c-20-6-44-4-60 6v82c16-8 40-10 60-4v-84Z" fill="var(--color-surface)" stroke="var(--color-text)" />
        <rect x="152" y="144" width="38" height="7" rx="2" fill="var(--color-accent-soft)" />
        <path d="M153 160h36M153 170h32M153 180h36M153 190h24" stroke="var(--color-border)" />
        <rect x="214" y="144" width="36" height="24" rx="2" fill="var(--color-surface-muted)" stroke="var(--color-border)" strokeWidth="1.2" />
        <path d="M220 162l7-8 6 5 11-11" stroke="var(--color-primary)" strokeWidth="1.6" />
        <circle cx="244" cy="148" r="2.5" fill="var(--color-accent)" />
        <path d="M214 180h34M214 190h28M214 200h22" stroke="var(--color-text-muted)" />
        <path d="M199 138v40l4-4 4 4v-40" fill="var(--color-accent)" />
      </g>
      <g strokeLinecap="round" strokeLinejoin="round" strokeWidth="1.5">
        <path d="M286 192h28v26a6 6 0 0 1-6 6h-16a6 6 0 0 1-6-6v-26Z" fill="var(--color-surface-muted)" stroke="var(--color-text)" />
        <path d="M314 198h6a6 6 0 0 1 0 12h-6" stroke="var(--color-text)" />
        <path d="M295 184c0-4 4-4 4-8M305 184c0-4 4-4 4-8" stroke="var(--color-text-muted)" strokeWidth="1.4" />
      </g>
    </svg>
  )
}
