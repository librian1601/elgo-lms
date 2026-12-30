import { buttonClassName, cn } from '../../../components/ui/index.ts'
import { HomepageLink } from '../components/HomepageLink.tsx'
import type { WidgetProps } from '../types.ts'

export function CtaBanner({ props }: { readonly props: WidgetProps<'cta_banner'> }) {
  const isPrimary = props.variant === 'primary'
  return (
    <div
      className={cn(
        'flex flex-col items-start gap-6 rounded-md border px-6 py-8 @2xl:flex-row @2xl:items-center @2xl:justify-between @2xl:px-10',
        isPrimary
          ? 'border-primary bg-primary text-primary-foreground'
          : 'border-border bg-surface text-foreground shadow-card',
      )}
    >
      <div className="max-w-xl min-w-0 space-y-2">
        <h2 className="font-display text-2xl font-medium tracking-tight wrap-anywhere">
          {props.title}
        </h2>
        {props.description !== '' && (
          <p
            className={cn(
              'text-sm leading-relaxed whitespace-pre-line wrap-anywhere @2xl:text-base',
              !isPrimary && 'text-text-muted',
            )}
          >
            {props.description}
          </p>
        )}
      </div>
      {props.button_label !== '' && (
        <HomepageLink
          href={props.button_href}
          className={buttonClassName(
            isPrimary ? 'secondary' : 'primary',
            'md',
            cn('h-10 shrink-0 px-5', isPrimary && 'focus-visible:outline-primary-foreground'),
          )}
        >
          {props.button_label}
        </HomepageLink>
      )}
    </div>
  )
}
