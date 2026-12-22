export interface BreadcrumbItem {
  readonly label: string
  /** Omitted for the current page, the last crumb. */
  readonly to?: string
}
