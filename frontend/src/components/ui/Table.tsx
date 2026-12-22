import type { HTMLAttributes, ReactNode, TableHTMLAttributes, TdHTMLAttributes, ThHTMLAttributes } from 'react'
import { cn } from './cn.ts'

export interface TableProps extends TableHTMLAttributes<HTMLTableElement> {
  readonly children: ReactNode
}

export function Table({ className, children, ...props }: TableProps) {
  return (
    <div className="w-full overflow-x-auto border-y border-border">
      <table className={cn('w-full border-collapse text-left text-sm', className)} {...props}>
        {children}
      </table>
    </div>
  )
}

export function TableHead({ className, children, ...props }: HTMLAttributes<HTMLTableSectionElement>) {
  return (
    <thead className={cn('border-b border-border bg-surface-muted', className)} {...props}>
      {children}
    </thead>
  )
}

export function TableBody({ className, children, ...props }: HTMLAttributes<HTMLTableSectionElement>) {
  return (
    <tbody className={cn('divide-y divide-border bg-surface', className)} {...props}>
      {children}
    </tbody>
  )
}

export function TableRow({ className, children, ...props }: HTMLAttributes<HTMLTableRowElement>) {
  return (
    <tr className={cn('transition-colors hover:bg-surface-muted', className)} {...props}>
      {children}
    </tr>
  )
}

export interface TableHeaderCellProps extends ThHTMLAttributes<HTMLTableCellElement> {
  /** Narrower side padding, for wide tables that must fit a laptop screen. */
  readonly compact?: boolean
}

export function TableHeaderCell({ compact = false, className, children, ...props }: TableHeaderCellProps) {
  return (
    <th
      scope="col"
      className={cn(
        'py-2.5 text-xs font-semibold text-text-muted',
        compact ? 'px-3' : 'px-4',
        className,
      )}
      {...props}
    >
      {children}
    </th>
  )
}

export interface TableCellProps extends TdHTMLAttributes<HTMLTableCellElement> {
  readonly mono?: boolean
  /** Narrower side padding, for wide tables that must fit a laptop screen. */
  readonly compact?: boolean
}

export function TableCell({ mono = false, compact = false, className, children, ...props }: TableCellProps) {
  return (
    <td
      className={cn(
        'py-3 align-middle text-sm text-foreground',
        compact ? 'px-3' : 'px-4',
        mono && 'font-mono text-xs tabular-nums',
        className,
      )}
      {...props}
    >
      {children}
    </td>
  )
}

export interface TableEmptyProps {
  readonly colSpan: number
  readonly message: string
}

export function TableEmpty({ colSpan, message }: TableEmptyProps) {
  return (
    <tr>
      <td colSpan={colSpan} className="px-4 py-10 text-center text-sm text-text-muted">
        {message}
      </td>
    </tr>
  )
}
