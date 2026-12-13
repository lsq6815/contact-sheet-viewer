export function Logo({ className }: { className?: string }) {
  return (
    <svg
      viewBox="56 56 400 400"
      className={className}
      aria-hidden="true"
      focusable="false"
      xmlns="http://www.w3.org/2000/svg"
    >
      <g fill="none" stroke="#10b981" strokeWidth="20" strokeLinecap="round">
        <path d="M176 72 H104 Q72 72 72 104 V176" />
        <path d="M336 72 H408 Q440 72 440 104 V176" />
        <path d="M176 440 H104 Q72 440 72 408 V336" />
        <path d="M336 440 H408 Q440 440 440 408 V336" />
      </g>
      <rect x="168" y="168" width="80" height="80" rx="16" fill="#2c2c33" />
      <rect x="264" y="168" width="80" height="80" rx="16" fill="#2c2c33" />
      <rect x="168" y="264" width="80" height="80" rx="16" fill="#2c2c33" />
      <rect x="264" y="264" width="80" height="80" rx="16" fill="#10b981" />
      <path
        d="M290 284 L290 324 L324 304 Z"
        fill="#04140e"
        stroke="#04140e"
        strokeWidth="8"
        strokeLinejoin="round"
      />
    </svg>
  );
}
