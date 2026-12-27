import type { components } from '../../../api/generated/schema.d.ts'

export type H5pDetail = components['schemas']['H5pDetail']
export type H5pPackage = components['schemas']['H5pPackage']
export type H5pResult = components['schemas']['H5pResult']
export type H5pStatus = components['schemas']['H5pStatus']
export type H5pLaunch = components['schemas']['H5pLaunch']
export type H5pStatement = Readonly<components['schemas']['H5pStatement']>
export type H5pStatementResult = components['schemas']['H5pStatementResult']
export type H5pStatementScore = components['schemas']['H5pStatementScore']
export type H5pResultRow = components['schemas']['H5pResultRow']
export type H5pResultPage = components['schemas']['H5pResultPage']

/** The multipart fields of a new H5P activity. */
export interface NewH5p {
  readonly title: string
  readonly summary: string
  readonly is_visible: boolean
  /** Null leaves the activity open on that side. */
  readonly open_at: string | null
  readonly close_at: string | null
  readonly file: File
}

/** Without a file the current package stays, without a time the current time. */
export interface H5pChange extends Omit<NewH5p, 'file' | 'open_at' | 'close_at'> {
  readonly open_at?: string | null
  readonly close_at?: string | null
  readonly file?: File
}
