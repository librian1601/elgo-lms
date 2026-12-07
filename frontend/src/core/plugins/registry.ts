import type { ReactNode } from 'react'

export type ExtensionSlotContext = Readonly<Record<string, unknown>>

export interface ExtensionSlotRenderProps {
  readonly slotName: string
  readonly context: ExtensionSlotContext
}

export interface ExtensionPluginRegistration {
  readonly id: string
  readonly slot: string
  readonly order?: number
  readonly render: (props: ExtensionSlotRenderProps) => ReactNode
}

export interface ExtensionRegistry {
  register(registration: ExtensionPluginRegistration): () => void
  unregister(slot: string, pluginId: string): void
  getRegistrations(slot: string): readonly ExtensionPluginRegistration[]
  subscribe(listener: () => void): () => void
  clear(): void
}

const EMPTY_REGISTRATIONS: readonly ExtensionPluginRegistration[] = Object.freeze([])

function sortRegistrations(
  entries: readonly ExtensionPluginRegistration[],
): readonly ExtensionPluginRegistration[] {
  return Object.freeze(
    [...entries].sort((left, right) => {
      const orderDiff = (left.order ?? 0) - (right.order ?? 0)
      if (orderDiff !== 0) {
        return orderDiff
      }
      return left.id.localeCompare(right.id)
    }),
  )
}

export function createExtensionRegistry(): ExtensionRegistry {
  const slots = new Map<string, readonly ExtensionPluginRegistration[]>()
  const listeners = new Set<() => void>()

  const notify = (): void => {
    for (const listener of listeners) {
      listener()
    }
  }

  const unregister = (slot: string, pluginId: string): void => {
    const existing = slots.get(slot)
    if (existing === undefined) {
      return
    }
    const next = existing.filter((entry) => entry.id !== pluginId)
    if (next.length === existing.length) {
      return
    }
    if (next.length === 0) {
      slots.delete(slot)
    } else {
      slots.set(slot, Object.freeze(next))
    }
    notify()
  }

  const register = (registration: ExtensionPluginRegistration): (() => void) => {
    const existing = slots.get(registration.slot) ?? EMPTY_REGISTRATIONS
    const filtered = existing.filter((entry) => entry.id !== registration.id)
    slots.set(registration.slot, sortRegistrations([...filtered, registration]))
    notify()
    return () => {
      unregister(registration.slot, registration.id)
    }
  }

  const getRegistrations = (slot: string): readonly ExtensionPluginRegistration[] => {
    return slots.get(slot) ?? EMPTY_REGISTRATIONS
  }

  const subscribe = (listener: () => void): (() => void) => {
    listeners.add(listener)
    return () => {
      listeners.delete(listener)
    }
  }

  const clear = (): void => {
    if (slots.size === 0) {
      return
    }
    slots.clear()
    notify()
  }

  return {
    register,
    unregister,
    getRegistrations,
    subscribe,
    clear,
  }
}

export const defaultExtensionRegistry: ExtensionRegistry = createExtensionRegistry()
