import { useCallback, useSyncExternalStore } from 'react'
import type { ComponentType } from 'react'
import type { TranslationKey } from '../i18n/index.ts'

export interface WidgetComponentProps {
  readonly widgetId: string
  readonly pathname: string
  readonly onNavigate?: () => void
}

export interface WidgetDefinition {
  readonly id: string
  readonly title: string
  readonly titleKey?: TranslationKey
  readonly enabledByDefault: boolean
  readonly order: number
  readonly requiredCapability?: string | readonly string[]
  readonly component: ComponentType<WidgetComponentProps>
  readonly isVisible?: (capabilities: readonly string[]) => boolean
}

export interface ResolvedWidgetDefinition extends WidgetDefinition {
  readonly enabled: boolean
  readonly effectiveOrder: number
}

export interface WidgetAdminOverride {
  readonly enabled?: boolean
  readonly order?: number
}

export interface WidgetRegistry {
  register(definition: WidgetDefinition): () => void
  unregister(widgetId: string): void
  setOverride(widgetId: string, override: WidgetAdminOverride): void
  resetOverrides(): void
  getWidgets(): readonly ResolvedWidgetDefinition[]
  subscribe(listener: () => void): () => void
  clear(): void
}

function sortWidgets(
  entries: readonly ResolvedWidgetDefinition[],
): readonly ResolvedWidgetDefinition[] {
  return Object.freeze(
    [...entries].sort((left, right) => {
      const orderDiff = left.effectiveOrder - right.effectiveOrder
      if (orderDiff !== 0) {
        return orderDiff
      }
      return left.id.localeCompare(right.id)
    }),
  )
}

export function isWidgetVisibleForCapabilities(
  widget: ResolvedWidgetDefinition,
  capabilities: readonly string[],
): boolean {
  if (!widget.enabled) {
    return false
  }
  if (widget.requiredCapability !== undefined) {
    const required =
      typeof widget.requiredCapability === 'string'
        ? [widget.requiredCapability]
        : widget.requiredCapability
    const allowed = required.some((capability) => capabilities.includes(capability))
    if (!allowed) {
      return false
    }
  }
  if (widget.isVisible !== undefined) {
    return widget.isVisible(capabilities)
  }
  return true
}

export function createWidgetRegistry(): WidgetRegistry {
  const definitions = new Map<string, WidgetDefinition>()
  const overrides = new Map<string, WidgetAdminOverride>()
  const listeners = new Set<() => void>()
  let snapshot: readonly ResolvedWidgetDefinition[] = Object.freeze([])

  const recomputeSnapshot = (): void => {
    const resolved: ResolvedWidgetDefinition[] = []
    for (const definition of definitions.values()) {
      const override = overrides.get(definition.id)
      resolved.push({
        ...definition,
        enabled: override?.enabled ?? definition.enabledByDefault,
        effectiveOrder: override?.order ?? definition.order,
      })
    }
    snapshot = sortWidgets(resolved)
  }

  const notify = (): void => {
    recomputeSnapshot()
    for (const listener of listeners) {
      listener()
    }
  }

  const unregister = (widgetId: string): void => {
    if (!definitions.delete(widgetId)) {
      return
    }
    notify()
  }

  const register = (definition: WidgetDefinition): (() => void) => {
    definitions.set(definition.id, definition)
    notify()
    return () => {
      unregister(definition.id)
    }
  }

  const setOverride = (widgetId: string, override: WidgetAdminOverride): void => {
    const current = overrides.get(widgetId) ?? {}
    overrides.set(widgetId, { ...current, ...override })
    notify()
  }

  const resetOverrides = (): void => {
    if (overrides.size === 0) {
      return
    }
    overrides.clear()
    notify()
  }

  const getWidgets = (): readonly ResolvedWidgetDefinition[] => snapshot

  const subscribe = (listener: () => void): (() => void) => {
    listeners.add(listener)
    return () => {
      listeners.delete(listener)
    }
  }

  const clear = (): void => {
    if (definitions.size === 0 && overrides.size === 0) {
      return
    }
    definitions.clear()
    overrides.clear()
    notify()
  }

  return {
    register,
    unregister,
    setOverride,
    resetOverrides,
    getWidgets,
    subscribe,
    clear,
  }
}

export const defaultWidgetRegistry: WidgetRegistry = createWidgetRegistry()

export function useRegisteredWidgets(
  registry: WidgetRegistry = defaultWidgetRegistry,
): readonly ResolvedWidgetDefinition[] {
  const subscribe = useCallback(
    (listener: () => void) => registry.subscribe(listener),
    [registry],
  )
  const getSnapshot = useCallback(() => registry.getWidgets(), [registry])
  return useSyncExternalStore(subscribe, getSnapshot, getSnapshot)
}
