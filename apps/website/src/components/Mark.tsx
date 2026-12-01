// Reel's mark, drawn from apps/reel/ui/brand/mark.svg: an ink ring around the red recording dot.
export function Mark({ size = 26, className }: { size?: number; className?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 40 40" aria-hidden="true" focusable="false" className={className}>
      <circle cx="20" cy="20" r="17.5" fill="none" stroke="#0A1418" strokeWidth="5" />
      <circle cx="20" cy="20" r="7.5" fill="#E11D48" />
    </svg>
  )
}
