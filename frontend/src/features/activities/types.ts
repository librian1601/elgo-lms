import type { components } from '../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type Activity = Schemas['Activity']
export type ActivityDetail = Schemas['ActivityDetail']
export type ActivityKind = Schemas['ActivityKind']
export type ActivityList = Schemas['ActivityList']
export type ActivityModule = Schemas['ActivityModule']
export type ActivityModuleCategory = Schemas['ActivityModuleCategory']
export type ActivityModuleList = Schemas['ActivityModuleList']
export type ActivityResource = Schemas['ActivityResource']
export type ActivityTextMedia = Schemas['ActivityTextMedia']
export type FolderFile = Schemas['FolderFile']
export type FolderFileList = Schemas['FolderFileList']
export type ReorderFolderFilesRequest = Schemas['ReorderFolderFilesRequest']
export type BookChapter = Schemas['BookChapter']
export type BookChapterList = Schemas['BookChapterList']
export type CreateBookChapterRequest = Schemas['CreateBookChapterRequest']
export type UpdateBookChapterRequest = Schemas['UpdateBookChapterRequest']
export type ReorderBookChaptersRequest = Schemas['ReorderBookChaptersRequest']
export type CourseMediaUpload = Schemas['CourseMediaUpload']
export type ContentFormat = Schemas['ContentFormat']
export type CreateActivityRequest = Schemas['CreateActivityRequest']
export type CreateFileActivityRequest = Schemas['CreateFileActivityRequest']
export type UpdateActivityRequest = Schemas['UpdateActivityRequest']
export type ReorderActivitiesRequest = Schemas['ReorderActivitiesRequest']

export type Assignment = Schemas['Assignment']
export type AssignmentDetail = Schemas['AssignmentDetail']
export type CreateAssignmentRequest = Schemas['CreateAssignmentRequest']
export type UpdateAssignmentRequest = Schemas['UpdateAssignmentRequest']
export type SubmissionType = Schemas['SubmissionType']
export type SubmissionStatus = Schemas['SubmissionStatus']
export type Submission = Schemas['Submission']
export type SubmissionList = Schemas['SubmissionList']
export type SubmitAssignmentRequest = Schemas['SubmitAssignmentRequest']
export type GradeSubmissionRequest = Schemas['GradeSubmissionRequest']

// In multipart requests the generated `file: string` is a binary part.
export type NewFileActivity = Omit<CreateFileActivityRequest, 'file'> & { readonly file: File }
export type NewSubmission = Omit<SubmitAssignmentRequest, 'file'> & { readonly file?: File }
