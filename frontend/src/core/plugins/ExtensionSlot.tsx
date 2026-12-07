import { Fragment, useCallback, useSyncExternalStore } from 'react'
import type { ReactNode } from 'react'
import { defaultExtensionRegistry } from './registry.ts'
import type { ExtensionRegistry, ExtensionSlotContext } from './registry.ts'

export interface ExtensionSlotProps {
  readonly name: string
  readonly context?: ExtensionSlotContext
  readonly registry?: ExtensionRegistry
  readonly className?: string
  readonly fallback?: ReactNode
}

const EMPTY_CONTEXT: ExtensionSlotContext = Object.freeze({})

export function ExtensionSlot({
  name,
  context = EMPTY_CONTEXT,
  registry = defaultExtensionRegistry,
  className,
  fallback = null,
}: ExtensionSlotProps) {
  const subscribe = useCallback(
    (listener: () => void) => registry.subscribe(listener),
    [registry],
  )
  const getSnapshot = useCallback(
    () => registry.getRegistrations(name),
    [registry, name],
  )
  const registrations = useSyncExternalStore(subscribe, getSnapshot, getSnapshot)

  if (registrations.length === 0) {
    return <>{fallback}</>
  }

  return (
    <div data-extension-slot={name} className={className}>
      {registrations.map((registration) => (
        <Fragment key={registration.id}>
          {registration.render({ slotName: name, context })}
        </Fragment>
      ))}
    </div>
  )
}
