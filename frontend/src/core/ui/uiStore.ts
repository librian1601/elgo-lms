import { create } from 'zustand'
import { isRecord } from '../../api/types.ts'

const UI_STORAGE_KEY = 'elgo-lms:ui-preferences:v1'

interface PersistedUiPreferences {
  readonly sidebarCollapsed: boolean
  readonly widgetPanelOpen: boolean
}

const DEFAULT_PREFERENCES: PersistedUiPreferences = {
  sidebarCollapsed: false,
  widgetPanelOpen: true,
}

function readStoredUiPreferences(): PersistedUiPreferences {
  if (typeof window === 'undefined') {
    return DEFAULT_PREFERENCES
  }
  try {
    const raw = window.localStorage.getItem(UI_STORAGE_KEY)
    if (raw === null) {
      return DEFAULT_PREFERENCES
    }
    const parsed: unknown = JSON.parse(raw)
    if (!isRecord(parsed)) {
      return DEFAULT_PREFERENCES
    }
    return {
      sidebarCollapsed:
        typeof parsed['sidebarCollapsed'] === 'boolean'
          ? parsed['sidebarCollapsed']
          : DEFAULT_PREFERENCES.sidebarCollapsed,
      widgetPanelOpen:
        typeof parsed['widgetPanelOpen'] === 'boolean'
          ? parsed['widgetPanelOpen']
          : DEFAULT_PREFERENCES.widgetPanelOpen,
    }
  } catch {
    return DEFAULT_PREFERENCES
  }
}

function persistUiPreferences(prefs: PersistedUiPreferences): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.setItem(UI_STORAGE_KEY, JSON.stringify(prefs))
  } catch {
    // Ignore storage write errors in restricted browsing contexts.
  }
}

export interface UiStoreState {
  readonly sidebarCollapsed: boolean
  readonly widgetPanelOpen: boolean
  setSidebarCollapsed: (collapsed: boolean) => void
  toggleSidebarCollapsed: () => void
  setWidgetPanelOpen: (open: boolean) => void
  toggleWidgetPanelOpen: () => void
}

const initialPreferences = readStoredUiPreferences()

export const useUiStore = create<UiStoreState>((set, get) => ({
  sidebarCollapsed: initialPreferences.sidebarCollapsed,
  widgetPanelOpen: initialPreferences.widgetPanelOpen,

  setSidebarCollapsed: (collapsed) => {
    const next: PersistedUiPreferences = {
      sidebarCollapsed: collapsed,
      widgetPanelOpen: get().widgetPanelOpen,
    }
    set({ sidebarCollapsed: collapsed })
    persistUiPreferences(next)
  },

  toggleSidebarCollapsed: () => {
    const collapsed = !get().sidebarCollapsed
    get().setSidebarCollapsed(collapsed)
  },

  setWidgetPanelOpen: (open) => {
    const next: PersistedUiPreferences = {
      sidebarCollapsed: get().sidebarCollapsed,
      widgetPanelOpen: open,
    }
    set({ widgetPanelOpen: open })
    persistUiPreferences(next)
  },

  toggleWidgetPanelOpen: () => {
    const open = !get().widgetPanelOpen
    get().setWidgetPanelOpen(open)
  },
}))
