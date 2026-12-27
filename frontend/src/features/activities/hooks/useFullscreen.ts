import { useEffect, useState } from 'react'
import type { RefObject } from 'react'

/** Whether the element fills the screen, and a way to change that. */
export function useFullscreen(target: RefObject<HTMLElement | null>) {
  const [active, setActive] = useState(false)
  useEffect(() => {
    const update = () =>
      setActive(document.fullscreenElement !== null && document.fullscreenElement === target.current)
    document.addEventListener('fullscreenchange', update)
    return () => document.removeEventListener('fullscreenchange', update)
  }, [target])

  const toggle = async () => {
    try {
      if (document.fullscreenElement === null) {
        await target.current?.requestFullscreen()
      } else {
        await document.exitFullscreen()
      }
    } catch {
      // The browser said no; the page stays readable as it is.
    }
  }
  // Safari on iPhone has no fullscreen for elements.
  return { active, supported: document.fullscreenEnabled, toggle }
}
