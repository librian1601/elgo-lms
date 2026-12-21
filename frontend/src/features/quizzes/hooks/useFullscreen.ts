import { useSyncExternalStore } from 'react'
import { isFullscreen } from '../utils/fullscreen.ts'

function subscribe(onChange: () => void): () => void {
  document.addEventListener('fullscreenchange', onChange)
  return () => document.removeEventListener('fullscreenchange', onChange)
}

const snapshot = (): boolean => isFullscreen()
const serverSnapshot = (): boolean => false

/** Whether the page is in fullscreen now; follows Esc and every other way out. */
export function useIsFullscreen(): boolean {
  return useSyncExternalStore(subscribe, snapshot, serverSnapshot)
}
