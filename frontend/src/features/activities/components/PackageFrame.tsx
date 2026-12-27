import type { Ref } from 'react'

export interface PackageFrameProps {
  readonly src: string
  readonly title: string
  readonly onLoad?: () => void
  readonly ref?: Ref<HTMLIFrameElement>
}

/**
 * Shows a page of an uploaded content package. Its scripts run without an
 * origin: they reach neither the application, nor its storage and cookies.
 * Never add `allow-same-origin` here; the server repeats this sandbox.
 */
export function PackageFrame({ src, title, onLoad, ref }: PackageFrameProps) {
  return (
    <iframe
      // Remounted per address, so that turning pages leaves no history entries
      // that only the frame would go back through.
      key={src}
      ref={ref}
      src={src}
      title={title}
      sandbox="allow-scripts allow-forms"
      referrerPolicy="no-referrer"
      allow="fullscreen"
      onLoad={onLoad}
      // Packages expect the white page of a browser, whatever the theme.
      className="block h-full w-full border-0 bg-package-canvas scheme-light"
    />
  )
}
