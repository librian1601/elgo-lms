import { cn } from '../../../components/ui/index.ts'
import { HomepageLink } from '../components/HomepageLink.tsx'
import { WidgetHeader } from '../components/WidgetHeader.tsx'
import { FEATURE_ICONS } from '../components/featureIcons.ts'
import type { WidgetProps } from '../types.ts'
import { parseHref } from '../utils/links.ts'

export function FeatureCards({ props }: { readonly props: WidgetProps<'feature_cards'> }) {
  return (
    <div className="space-y-8">
      <WidgetHeader title={props.title} subtitle={props.subtitle} />
      <ul
        className={cn(
          'grid grid-cols-1 gap-5 @md:grid-cols-2',
          props.columns === 3 && '@3xl:grid-cols-3',
        )}
      >
        {props.items.map((item, index) => {
          const { icon: Icon, tintClass } = FEATURE_ICONS[item.icon]
          const isLink = parseHref(item.href) !== null
          return (
            // Cards have no identity but their place.
            <li
              key={index}
              className={cn(
                'relative space-y-3 rounded-md border border-border bg-surface p-5 shadow-card',
                isLink &&
                  'transition-[transform,box-shadow] duration-150 hover:-translate-y-0.5 hover:shadow-card-hover motion-reduce:transition-none',
              )}
            >
              <span
                aria-hidden="true"
                className={cn(
                  'inline-flex h-9 w-9 items-center justify-center rounded-sm',
                  tintClass,
                )}
              >
                <Icon className="h-4 w-4" />
              </span>
              <h3 className="text-base font-semibold wrap-anywhere text-foreground">
                {isLink ? (
                  <HomepageLink
                    href={item.href}
                    className="rounded-sm after:absolute after:inset-0 hover:text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                  >
                    {item.title}
                  </HomepageLink>
                ) : (
                  item.title
                )}
              </h3>
              {item.description !== '' && (
                <p className="text-sm leading-relaxed whitespace-pre-line wrap-anywhere text-text-muted">
                  {item.description}
                </p>
              )}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
