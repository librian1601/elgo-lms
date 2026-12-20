import { X } from 'lucide-react'
import { useMemo } from 'react'
import { useAuthStore } from '../../core/auth/index.ts'
import { useI18n } from '../../core/i18n/index.ts'
import { ExtensionSlot } from '../../core/plugins/index.ts'
import { useTheme } from '../../core/theme/index.ts'
import {
  isWidgetVisibleForCapabilities,
  registerDefaultWidgets,
  useRegisteredWidgets,
} from '../../core/widgets/index.ts'
import { Button } from '../ui/index.ts'

registerDefaultWidgets()

export interface RightWidgetPanelContentProps {
  readonly pathname: string
  readonly showCloseButton?: boolean
  readonly onClose?: () => void
  readonly onNavigate?: () => void
}

const EMPTY_CAPABILITIES: readonly string[] = Object.freeze([])

export function RightWidgetPanelContent({
  pathname,
  showCloseButton = false,
  onClose,
  onNavigate,
}: RightWidgetPanelContentProps) {
  const user = useAuthStore((state) => state.user)
  const { mode } = useTheme()
  const { t } = useI18n()
  const allWidgets = useRegisteredWidgets()

  const capabilities = user?.capabilities ?? EMPTY_CAPABILITIES

  const visibleWidgets = useMemo(
    () =>
      allWidgets.filter((widget) => isWidgetVisibleForCapabilities(widget, capabilities)),
    [allWidgets, capabilities],
  )

  const extensionContext = useMemo(
    () => ({
      pathname,
      userId: user?.id ?? null,
      capabilities,
      themeMode: mode,
    }),
    [capabilities, mode, pathname, user?.id],
  )

  return (
    <div className="flex h-full flex-col">
      {showCloseButton && (
        <div className="flex h-14 shrink-0 items-center justify-between border-b border-border px-5">
          <span className="text-sm font-semibold text-foreground">{t('widgets.panelTitle')}</span>
          <Button
            variant="ghost"
            size="sm"
            onClick={onClose}
            aria-label={t('widgets.closePanel')}
            className="px-2"
          >
            <X className="h-4 w-4" aria-hidden="true" />
          </Button>
        </div>
      )}

      <div className="flex-1 divide-y divide-border overflow-y-auto overscroll-contain px-5 py-5">
        {visibleWidgets.map((widget) => {
          const WidgetComponent = widget.component
          return (
            <section
              key={widget.id}
              aria-labelledby={`widget-heading-${widget.id}`}
              className="py-5 first:pt-0 last:pb-0"
            >
              <h2
                id={`widget-heading-${widget.id}`}
                className="mb-3 text-sm font-semibold text-foreground"
              >
                {widget.titleKey !== undefined ? t(widget.titleKey) : widget.title}
              </h2>
              <WidgetComponent
                widgetId={widget.id}
                pathname={pathname}
                onNavigate={onNavigate}
              />
            </section>
          )
        })}

        <ExtensionSlot
          name="app.widgets.panel"
          context={extensionContext}
          className="space-y-5 pt-5"
        />
      </div>
    </div>
  )
}
