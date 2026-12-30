import { API_BASE_URL } from '../../../api/types.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { cn } from '../../../components/ui/index.ts'
import { WidgetHeader } from '../components/WidgetHeader.tsx'
import type { WidgetProps } from '../types.ts'
import { mediaSource } from '../utils/links.ts'

export function RichTextMedia({ props }: { readonly props: WidgetProps<'rich_text_media'> }) {
  const image =
    props.media_position === 'none' ? null : mediaSource(props.media_url, API_BASE_URL)
  const beside = image !== null && props.media_position !== 'top'

  const text = (
    <div className="min-w-0 space-y-4">
      <WidgetHeader title={props.title} />
      {props.body_html !== '' && (
        <SafeContent
          content={props.body_html}
          format="html"
          className="max-w-prose text-base leading-relaxed text-foreground"
        />
      )}
    </div>
  )
  if (image === null) {
    return text
  }

  return (
    <div
      className={cn(
        'grid grid-cols-1 gap-6',
        beside && 'items-center @2xl:grid-cols-2 @2xl:gap-10',
      )}
    >
      <img
        src={image}
        alt={props.media_alt}
        loading="lazy"
        decoding="async"
        referrerPolicy="no-referrer"
        className={cn(
          'w-full rounded-md border border-border object-cover',
          beside ? 'aspect-4/3' : 'aspect-video',
          props.media_position === 'right' && '@2xl:order-last',
        )}
      />
      {text}
    </div>
  )
}
