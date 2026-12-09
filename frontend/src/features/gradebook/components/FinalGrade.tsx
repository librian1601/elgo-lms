import type { GradeLetter } from '../types.ts'
import { formatPercent } from '../utils/format.ts'

export interface FinalGradeProps {
  readonly percentage: number | undefined
  readonly letter: GradeLetter | undefined
}

/** The final grade: the figure in mono, its letter in the display serif. */
export function FinalGrade({ percentage, letter }: FinalGradeProps) {
  return (
    <dl className="flex items-end gap-8">
      <div className="space-y-1">
        <dt className="text-sm text-text-muted">Nilai akhir</dt>
        <dd className="font-mono text-5xl leading-none font-medium text-foreground tabular-nums">
          {percentage === undefined ? (
            <span className="text-text-muted">—</span>
          ) : (
            <>
              {formatPercent(percentage)}
              <span className="ml-1 text-2xl text-text-muted">%</span>
            </>
          )}
        </dd>
      </div>
      <div className="space-y-1 border-l border-border pl-8">
        <dt className="text-sm text-text-muted">Huruf</dt>
        <dd className="font-display text-5xl leading-none font-medium text-foreground">
          {letter ?? <span className="text-text-muted">—</span>}
        </dd>
      </div>
    </dl>
  )
}
