import { UserRound } from 'lucide-react'
import { useCallback, useState } from 'react'
import { Button, Checkbox, FileDropzone, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { avatarSource } from '../utils/avatar.ts'
import type { DraftChange, UserDraft } from '../utils/userDraft.ts'

/** The largest picture the server takes (2 MiB). */
const MAX_PICTURE_BYTES = 2 * 1024 * 1024
const PICTURE_TYPES: ReadonlySet<string> = new Set(['image/png', 'image/jpeg', 'image/webp'])
const PICTURE_EXTENSION = /\.(png|jpe?g|webp)$/i
const SVG_FILE = /\.svgz?$/i
/** What the file chooser offers; the server checks the bytes again. */
const PICTURE_ACCEPT = '.png,.jpg,.jpeg,.webp,image/png,image/jpeg,image/webp'

/**
 * Why file cannot be a picture, or null. Only PNG, JPEG and WebP are taken:
 * an SVG can carry scripts, so it is refused by name.
 */
function pictureProblem(file: File): TranslationKey | null {
  if (SVG_FILE.test(file.name) || file.type === 'image/svg+xml') {
    return 'userForm.pictureSvgRejected'
  }
  if (!PICTURE_TYPES.has(file.type) || !PICTURE_EXTENSION.test(file.name)) {
    return 'userForm.pictureTypeRejected'
  }
  if (file.size > MAX_PICTURE_BYTES) {
    return 'userForm.pictureTooLarge'
  }
  return null
}

export interface AvatarFieldProps {
  readonly draft: UserDraft
  readonly change: DraftChange
  /** The picture the account has now. */
  readonly currentUrl: string | undefined
  readonly name: string
  readonly errors: Readonly<Record<string, string>>
}

/** The user's picture: what it is now, a new one to upload, or none. */
export function AvatarField({ draft, change, currentUrl, name, errors }: AvatarFieldProps) {
  const { t } = useI18n()
  const [problem, setProblem] = useState<TranslationKey | null>(null)
  const file = draft.avatarFile
  const showsCurrent = file === null && currentUrl !== undefined && !draft.deleteAvatar

  // Revoked when the file changes or the field goes, so no picture stays in memory.
  const previewRef = useCallback(
    (node: HTMLImageElement | null) => {
      if (node === null || file === null) {
        return
      }
      const objectUrl = URL.createObjectURL(file)
      node.src = objectUrl
      return () => {
        node.removeAttribute('src')
        URL.revokeObjectURL(objectUrl)
      }
    },
    [file],
  )

  const pick = (picked: File) => {
    const found = pictureProblem(picked)
    setProblem(found)
    if (found === null) {
      change({ avatarFile: picked, deleteAvatar: false })
    }
  }

  const preview =
    file !== null ? (
      <img ref={previewRef} alt={t('userForm.pictureAlt', { name })} className="h-full w-full object-cover" />
    ) : showsCurrent ? (
      <img
        src={avatarSource(currentUrl)}
        alt={draft.avatarDescription.trim() || t('userForm.pictureAlt', { name })}
        className="h-full w-full object-cover"
      />
    ) : (
      <UserRound className="h-10 w-10 text-text-muted" aria-hidden="true" />
    )

  return (
    <div className="space-y-4">
      <div className="flex flex-col gap-5 sm:flex-row sm:items-start">
        <div className="space-y-2 sm:w-32">
          <p className="text-sm font-medium text-foreground">
            {file !== null ? t('userForm.pictureNew') : t('userForm.pictureCurrent')}
          </p>
          <div className="flex h-28 w-28 items-center justify-center overflow-hidden rounded-md border border-border bg-surface-muted">
            {preview}
          </div>
          {file === null && !showsCurrent && (
            <p className="text-xs text-text-muted">{t('userForm.pictureNone')}</p>
          )}
        </div>

        <div className="min-w-0 flex-1 space-y-3">
          <FileDropzone
            label={t('userForm.pictureNew')}
            prompt={t('userForm.pictureDrop')}
            chooseLabel={t('userForm.pictureChoose')}
            accept={PICTURE_ACCEPT}
            hint={t('userForm.pictureHint')}
            error={problem !== null ? t(problem) : errors['file']}
            onFile={pick}
          />
          {file !== null && (
            <div className="flex flex-wrap items-center gap-3 text-sm text-text-muted">
              <span className="min-w-0 truncate">{t('userForm.pictureSelected', { name: file.name })}</span>
              <Button variant="ghost" size="sm" onClick={() => change({ avatarFile: null })}>
                {t('userForm.pictureClear')}
              </Button>
            </div>
          )}
          {currentUrl !== undefined && file === null && (
            <Checkbox
              label={t('userForm.pictureDelete')}
              hint={t('userForm.pictureDeleteHint')}
              checked={draft.deleteAvatar}
              onChange={(event) => change({ deleteAvatar: event.target.checked })}
            />
          )}
        </div>
      </div>

      <Input
        label={t('userForm.pictureDescription')}
        name="avatar_description"
        value={draft.avatarDescription}
        onChange={(event) => change({ avatarDescription: event.target.value })}
        hint={t('userForm.pictureDescriptionHint')}
        error={errors['avatar_description']}
        maxLength={255}
      />
    </div>
  )
}
