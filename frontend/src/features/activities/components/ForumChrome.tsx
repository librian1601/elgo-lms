import { RefreshCw } from 'lucide-react'
import { Button, StatusIndicator, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { avatarSource } from '../../iam/utils/avatar.ts'
import type { ForumConnectionState } from '../forum/forumSocket.ts'
import type { ForumAuthor } from '../forum/types.ts'

export interface ForumLiveIndicatorProps {
  readonly state: ForumConnectionState
  readonly onRefresh: () => void
  readonly refreshing?: boolean
}

/** Subtle realtime connection status indicator with manual refresh fallback. */
export function ForumLiveIndicator({
  state,
  onRefresh,
  refreshing = false,
}: ForumLiveIndicatorProps) {
  const { t } = useI18n()

  if (state === 'stopped') {
    return null
  }

  const label =
    state === 'live'
      ? t('activity.forum.liveConnected')
      : state === 'offline'
        ? t('activity.forum.liveOffline')
        : state === 'reconnecting'
          ? t('activity.forum.liveReconnecting')
          : t('activity.forum.liveConnecting')

  const tone = state === 'live' ? 'success' : state === 'offline' ? 'warning' : 'neutral'

  return (
    <div aria-live="polite" className="inline-flex items-center gap-2">
      <StatusIndicator label={label} tone={tone} variant="quiet" />
      {(state === 'offline' || state === 'reconnecting') && (
        <Button
          variant="ghost"
          size="sm"
          disabled={refreshing}
          onClick={onRefresh}
          aria-label={t('common.refresh')}
          className="h-7 px-2 text-xs"
        >
          <RefreshCw
            className={cn('h-3.5 w-3.5', refreshing && 'animate-spin motion-reduce:animate-none')}
            aria-hidden="true"
          />
          <span>{t('common.refresh')}</span>
        </Button>
      )}
    </div>
  )
}

function initialsOf(name: string): string {
  const parts = name.trim().split(/\s+/).filter((part) => part !== '')
  if (parts.length === 0) {
    return '?'
  }
  const first = parts[0]?.charAt(0) ?? ''
  const last = parts.length > 1 ? (parts[parts.length - 1]?.charAt(0) ?? '') : ''
  return `${first}${last}`.toUpperCase()
}

export interface ForumAuthorAvatarProps {
  readonly author?: ForumAuthor
  readonly size?: 'sm' | 'md'
}

export function ForumAuthorAvatar({ author, size = 'md' }: ForumAuthorAvatarProps) {
  const src = avatarSource(author?.avatar_url)
  const name = author?.full_name ?? ''
  const boxClass = size === 'sm' ? 'h-7 w-7 text-xs' : 'h-9 w-9 text-xs'

  if (src !== undefined) {
    return (
      <img
        src={src}
        alt=""
        aria-hidden="true"
        className={cn('shrink-0 rounded-full border border-border object-cover', boxClass)}
      />
    )
  }

  return (
    <span
      aria-hidden="true"
      className={cn(
        'inline-flex shrink-0 items-center justify-center rounded-full bg-activity-forum-bg font-semibold text-activity-forum-fg',
        boxClass,
      )}
    >
      {initialsOf(name)}
    </span>
  )
}
