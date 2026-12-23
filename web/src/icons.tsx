import type { SVGProps } from 'react'

type P = SVGProps<SVGSVGElement>

const base = (p: P) => ({
  width: 14,
  height: 14,
  viewBox: '0 0 16 16',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 1.4,
  strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const,
  'aria-hidden': true,
  ...p,
})

export const IconDashboard = (p: P) => (
  <svg {...base(p)}>
    <rect x="2" y="2" width="5" height="5" rx="1" />
    <rect x="9" y="2" width="5" height="5" rx="1" />
    <rect x="2" y="9" width="5" height="5" rx="1" />
    <rect x="9" y="9" width="5" height="5" rx="1" />
  </svg>
)

export const IconAlert = (p: P) => (
  <svg {...base(p)}>
    <path d="M8 2.2 14 13H2L8 2.2Z" />
    <path d="M8 6.5v3" />
    <path d="M8 11.3h.01" />
  </svg>
)

export const IconActivity = (p: P) => (
  <svg {...base(p)}>
    <path d="M1.8 8h2.6l1.4-4 3.2 8 1.4-4h3.8" />
  </svg>
)

export const IconRepo = (p: P) => (
  <svg {...base(p)}>
    <path d="M3 2.5h8.5a1.5 1.5 0 0 1 1.5 1.5v9.5H4.5A1.5 1.5 0 0 1 3 12V2.5Z" />
    <path d="M3 12a1.5 1.5 0 0 1 1.5-1.5H13" />
    <path d="M5.5 5h5" />
  </svg>
)

export const IconMine = (p: P) => (
  <svg {...base(p)}>
    <circle cx="8" cy="5.5" r="2.3" />
    <path d="M3.5 13.5c.4-2.3 2.2-3.5 4.5-3.5s4.1 1.2 4.5 3.5" />
  </svg>
)

export const IconTool = (p: P) => (
  <svg {...base(p)}>
    <path d="M10.8 2.4a3.2 3.2 0 0 0-3.6 4.2L2.6 11.2l2.2 2.2 4.6-4.6a3.2 3.2 0 0 0 4.2-3.6l-2 2-2.2-.6-.6-2.2 2-2Z" />
  </svg>
)

export const IconUpdates = (p: P) => (
  <svg {...base(p)}>
    <path d="M13.4 8a5.4 5.4 0 0 1-9.1 3.9" />
    <path d="M2.6 8a5.4 5.4 0 0 1 9.1-3.9" />
    <path d="M11.7 1.8v2.6H9.1" />
    <path d="M4.3 14.2v-2.6h2.6" />
  </svg>
)

export const IconSettings = (p: P) => (
  <svg {...base(p)}>
    <circle cx="8" cy="8" r="2.2" />
    <path d="M8 1.8v1.6M8 12.6v1.6M1.8 8h1.6M12.6 8h1.6M3.6 3.6l1.1 1.1M11.3 11.3l1.1 1.1M12.4 3.6l-1.1 1.1M4.7 11.3l-1.1 1.1" />
  </svg>
)

export const IconFetch = (p: P) => (
  <svg {...base(p)}>
    <path d="M8 2v8" />
    <path d="M4.8 7 8 10.2 11.2 7" />
    <path d="M2.5 13.5h11" />
  </svg>
)

export const IconSync = (p: P) => (
  <svg {...base(p)}>
    <path d="M13.4 8a5.4 5.4 0 0 1-9.1 3.9" />
    <path d="M2.6 8a5.4 5.4 0 0 1 9.1-3.9" />
    <path d="M11.7 1.8v2.6H9.1" />
    <path d="M4.3 14.2v-2.6h2.6" />
  </svg>
)

export const IconPull = (p: P) => (
  <svg {...base(p)}>
    <path d="M8 1.8v7.4" />
    <path d="M5 6.4 8 9.4l3-3" />
    <path d="M3 13.5h10" />
  </svg>
)

export const IconDiff = (p: P) => (
  <svg {...base(p)}>
    <path d="M5 2v12M11 2v12" />
    <path d="M2.5 5h5M8.5 11h5" />
  </svg>
)

export const IconLogs = (p: P) => (
  <svg {...base(p)}>
    <path d="M3 3h10v10H3z" />
    <path d="M5.2 6h5.6M5.2 8.3h5.6M5.2 10.6h3.4" />
  </svg>
)

export const IconRebuild = (p: P) => (
  <svg {...base(p)}>
    <path d="M9.7 2.8 6.2 9.4l3.4-.4-1.3 4.2 4.9-6.9-3.2.3 1.4-3.8Z" />
  </svg>
)

export const IconBranch = (p: P) => (
  <svg {...base(p)}>
    <circle cx="4.2" cy="3.4" r="1.6" />
    <circle cx="4.2" cy="12.6" r="1.6" />
    <circle cx="11.8" cy="6" r="1.6" />
    <path d="M4.2 5v6" />
    <path d="M11.8 7.6c0 2.8-3.6 2.2-7.6 3.4" />
  </svg>
)

export const IconSearch = (p: P) => (
  <svg {...base(p)}>
    <circle cx="7" cy="7" r="4.2" />
    <path d="m10.4 10.4 3 3" />
  </svg>
)

export const IconClose = (p: P) => (
  <svg {...base(p)}>
    <path d="m3.5 3.5 9 9M12.5 3.5l-9 9" />
  </svg>
)

export const IconMenu = (p: P) => (
  <svg {...base(p)}>
    <path d="M2.5 4h11M2.5 8h11M2.5 12h11" />
  </svg>
)

export const IconChevron = (p: P) => (
  <svg {...base(p)}>
    <path d="m6 3.5 4.5 4.5L6 12.5" />
  </svg>
)

export const IconSun = (p: P) => (
  <svg {...base(p)}>
    <circle cx="8" cy="8" r="2.8" />
    <path d="M8 1.6v1.6M8 12.8v1.6M1.6 8h1.6M12.8 8h1.6M3.5 3.5l1.1 1.1M11.4 11.4l1.1 1.1M12.5 3.5l-1.1 1.1M4.6 11.4l-1.1 1.1" />
  </svg>
)

export const IconMoon = (p: P) => (
  <svg {...base(p)}>
    <path d="M13 9.6A5.5 5.5 0 0 1 6.4 3a5.5 5.5 0 1 0 6.6 6.6Z" />
  </svg>
)

export const IconExternal = (p: P) => (
  <svg {...base(p)}>
    <path d="M6.5 3.5H3v9.5h9.5V9.5" />
    <path d="M9 2.8h4.2V7" />
    <path d="M13 3 7.4 8.6" />
  </svg>
)

export const IconCheck = (p: P) => (
  <svg {...base(p)}>
    <path d="m3 8.3 3.2 3.2L13 4.5" />
  </svg>
)

export const IconGitHub = (p: P) => (
  <svg width={14} height={14} viewBox="0 0 16 16" fill="currentColor" aria-hidden {...p}>
    <path d="M8 1.2a6.8 6.8 0 0 0-2.1 13.3c.3.1.5-.1.5-.4v-1.1c-1.9.4-2.3-.8-2.3-.8-.3-.8-.8-.9-.8-.9-.6-.4.1-.4.1-.4.7 0 1.1.7 1.1.7.6 1.1 1.7.8 2.1.6.1-.5.2-.8.4-1-1.6-.2-3.2-.8-3.2-3.4 0-.7.3-1.4.7-1.9-.1-.2-.3-.9.1-1.9 0 0 .6-.2 1.9.7a6.5 6.5 0 0 1 3.5 0c1.3-.9 1.9-.7 1.9-.7.4 1 .2 1.7.1 1.9.4.5.7 1.2.7 1.9 0 2.6-1.6 3.2-3.2 3.4.3.2.5.6.5 1.3v1.9c0 .3.2.5.5.4A6.8 6.8 0 0 0 8 1.2Z" />
  </svg>
)

export const IconLock = (p: P) => (
  <svg {...base(p)} width={12} height={12}>
    <rect x="3.2" y="7" width="9.6" height="6.5" rx="1.4" />
    <path d="M5.2 7V5a2.8 2.8 0 0 1 5.6 0v2" />
  </svg>
)

export const IconRefresh = (p: P) => (
  <svg {...base(p)}>
    <path d="M13 8a5 5 0 1 1-1.5-3.6" />
    <path d="M13 2.5V5h-2.5" />
  </svg>
)

export const IconPush = (p: P) => (
  <svg {...base(p)}>
    <path d="M8 14V6" />
    <path d="M5 9 8 6l3 3" />
    <path d="M3 2.5h10" />
  </svg>
)

export const IconStash = (p: P) => (
  <svg {...base(p)}>
    <path d="M2.5 4.5h11v7h-11z" />
    <path d="M2.5 7h11" />
    <path d="M6 9.5h4" />
  </svg>
)

export const IconPin = (p: P) => (
  <svg {...base(p)}>
    <path d="M9.5 2.5 13.5 6.5 11 7.5l-2.6 2.6.4 2.4-1.2 1.2-2.6-4.2-3.2 3.2" />
    <path d="M7.2 4.4 11.6 8.8" />
  </svg>
)

export const IconCopy = (p: P) => (
  <svg {...base(p)}>
    <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
    <path d="M10.5 5.5V4a1.5 1.5 0 0 0-1.5-1.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5" />
  </svg>
)
