import { ChevronDown } from 'lucide-react'
import { WidgetHeader } from '../components/WidgetHeader.tsx'
import type { WidgetProps } from '../types.ts'

/** Native disclosure elements: the browser's search also finds closed answers. */
export function FaqAccordion({ props }: { readonly props: WidgetProps<'faq_accordion'> }) {
  return (
    <div className="space-y-6">
      <WidgetHeader title={props.title} />
      <div className="divide-y divide-border border-y border-border">
        {props.items.map((item, index) => (
          // Questions have no identity but their place.
          <details key={index} className="group">
            <summary className="flex cursor-pointer list-none items-center justify-between gap-4 py-4 text-base font-medium text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary [&::-webkit-details-marker]:hidden">
              <span className="min-w-0 wrap-anywhere">{item.question}</span>
              <ChevronDown
                aria-hidden="true"
                className="h-4 w-4 shrink-0 text-text-muted transition-transform duration-150 group-open:rotate-180 motion-reduce:transition-none"
              />
            </summary>
            <p className="max-w-prose pb-5 text-sm leading-relaxed whitespace-pre-line wrap-anywhere text-text-muted">
              {item.answer}
            </p>
          </details>
        ))}
      </div>
    </div>
  )
}
