import type { components } from '../../../api/generated/schema.d.ts'

export type ImscpDetail = components['schemas']['ImscpDetail']
export type ImscpPackage = components['schemas']['ImscpPackage']
export type ImscpProgress = components['schemas']['ImscpProgress']
export type PackageTocItem = components['schemas']['PackageTocItem']
export type PackageLaunch = components['schemas']['PackageLaunch']

/** The multipart fields of a new package activity. */
export interface NewImscp {
  readonly title: string
  readonly summary: string
  readonly is_visible: boolean
  readonly file: File
}

/** Without a file the current package stays. */
export interface ImscpChange extends Omit<NewImscp, 'file'> {
  readonly file?: File
}
