import { Search } from 'lucide-react'
import type { SubmitEvent } from 'react'
import { useNavigate } from 'react-router'
import { API_BASE_URL } from '../../../api/types.ts'
import { CampusStudyDoodle } from '../../../components/illustrations/index.ts'
import { Button, Input, buttonClassName, cn } from '../../../components/ui/index.ts'
import type { ButtonVariant } from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { HomepageLink } from '../components/HomepageLink.tsx'
import type { WidgetProps } from '../types.ts'
import { mediaSource } from '../utils/links.ts'

function CtaLink({
  label,
  href,
  variant,
  isPreview,
}: {
  readonly label: string
  readonly href: string
  readonly variant: ButtonVariant
  readonly isPreview: boolean
}) {
  const { t } = useI18n()
  const isSignedIn = useAuthStore((state) => state.status === 'authenticated')
  if (label === '' || href === '') {
    return null
  }
  // As on the built-in home page: who is signed in needs no sign-in button.
  const toDashboard = isSignedIn && !isPreview && href === '/login'
  return (
    <HomepageLink
      href={toDashboard ? '/dashboard' : href}
      className={buttonClassName(variant, 'md', 'h-10 px-5')}
    >
      {toDashboard ? t('home.openDashboard') : label}
    </HomepageLink>
  )
}

function CourseSearch({ centered }: { readonly centered: boolean }) {
  const { t } = useI18n()
  const navigate = useNavigate()

  const submit = (event: SubmitEvent<HTMLFormElement>): void => {
    event.preventDefault()
    const query = String(new FormData(event.currentTarget).get('q') ?? '').trim()
    void navigate(query === '' ? '/courses' : `/courses?${new URLSearchParams({ q: query })}`)
  }

  return (
    <form
      role="search"
      onSubmit={submit}
      className={cn('flex w-full max-w-md items-end gap-2', centered && 'mx-auto')}
    >
      <div className="min-w-0 flex-1 text-start">
        <Input
          label={t('catalog.searchLabel')}
          type="search"
          name="q"
          maxLength={100}
          autoComplete="off"
          placeholder={t('catalog.searchPlaceholder')}
        />
      </div>
      <Button type="submit" aria-label={t('catalog.searchLabel')}>
        <Search className="h-4 w-4" aria-hidden="true" />
      </Button>
    </form>
  )
}

export interface HeroBannerProps {
  readonly props: WidgetProps<'hero_banner'>
  readonly isPageHeading: boolean
  /** In the builder: shown as to visitors, whoever is signed in. */
  readonly isPreview: boolean
}

export function HeroBanner({ props, isPageHeading, isPreview }: HeroBannerProps) {
  const Heading = isPageHeading ? 'h1' : 'h2'
  const centered = props.alignment === 'center'
  const split = props.alignment === 'split'
  const image = mediaSource(props.media_url, API_BASE_URL)

  const text = (
    <div className={cn('space-y-6', centered && 'text-center')}>
      {props.eyebrow !== '' && (
        <p className="text-sm font-medium wrap-anywhere text-accent-foreground">{props.eyebrow}</p>
      )}
      {props.title !== '' && (
        <Heading
          className={cn(
            'max-w-2xl font-display text-3xl leading-[1.15] font-medium tracking-tight wrap-anywhere text-foreground @2xl:text-5xl',
            centered && 'mx-auto',
          )}
        >
          {props.title}
        </Heading>
      )}
      {props.subtitle !== '' && (
        <p
          className={cn(
            'max-w-xl text-base leading-relaxed whitespace-pre-line wrap-anywhere text-text-muted @2xl:text-lg',
            centered && 'mx-auto',
          )}
        >
          {props.subtitle}
        </p>
      )}
      {(props.primary_cta_label !== '' || props.secondary_cta_label !== '') && (
        <div className={cn('flex flex-wrap items-center gap-3', centered && 'justify-center')}>
          <CtaLink
            label={props.primary_cta_label}
            href={props.primary_cta_href}
            variant="primary"
            isPreview={isPreview}
          />
          <CtaLink
            label={props.secondary_cta_label}
            href={props.secondary_cta_href}
            variant="secondary"
            isPreview={isPreview}
          />
        </div>
      )}
      {props.show_search && <CourseSearch centered={centered} />}
    </div>
  )

  // The picture only decorates: it has no text of its own to read out.
  const picture =
    image !== null ? (
      <img
        src={image}
        alt=""
        decoding="async"
        referrerPolicy="no-referrer"
        className={cn(
          'w-full rounded-md border border-border object-cover',
          split ? 'aspect-4/3' : 'aspect-21/9',
        )}
      />
    ) : split ? (
      <CampusStudyDoodle className="mx-auto w-full max-w-md" />
    ) : null

  if (split) {
    return (
      <div className="grid grid-cols-1 items-center gap-10 py-2 @3xl:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] @3xl:gap-12">
        {text}
        <div className="min-w-0">{picture}</div>
      </div>
    )
  }
  return (
    <div className="space-y-8 py-2">
      {text}
      {picture}
    </div>
  )
}
