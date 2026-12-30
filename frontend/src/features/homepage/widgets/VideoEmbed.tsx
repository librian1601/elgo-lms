import { useI18n } from '../../../core/i18n/index.ts'
import { WidgetHeader } from '../components/WidgetHeader.tsx'
import type { WidgetProps } from '../types.ts'
import { videoEmbedUrl } from '../utils/links.ts'

/**
 * `allow-same-origin` gives the player its own origin, that of YouTube or Vimeo,
 * never ours: without it neither of them starts. It would only undo the sandbox
 * for a page of this origin, which videoEmbedUrl rules out. The frame can
 * neither move this page to another address nor send forms.
 */
const SANDBOX = 'allow-scripts allow-same-origin allow-presentation allow-popups'

export function VideoEmbed({ props }: { readonly props: WidgetProps<'safe_video_embed'> }) {
  const { t } = useI18n()
  const player = videoEmbedUrl(props.embed_url)
  if (player === null) {
    return null
  }
  return (
    <div className="space-y-5">
      <WidgetHeader title={props.title} />
      <figure className="space-y-3">
        <iframe
          src={player}
          title={props.title !== '' ? props.title : t('homepage.video.frameTitle')}
          sandbox={SANDBOX}
          allow="encrypted-media; fullscreen; picture-in-picture"
          allowFullScreen
          loading="lazy"
          referrerPolicy="strict-origin-when-cross-origin"
          className="aspect-video w-full rounded-md border border-border bg-surface-muted"
        />
        {props.caption !== '' && (
          <figcaption className="text-sm whitespace-pre-line wrap-anywhere text-text-muted">
            {props.caption}
          </figcaption>
        )}
      </figure>
    </div>
  )
}
