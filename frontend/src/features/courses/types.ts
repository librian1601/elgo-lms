import type { components } from '../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type Category = Schemas['Category']
export type CategoryList = Schemas['CategoryList']
export type CreateCategoryRequest = Schemas['CreateCategoryRequest']
export type UpdateCategoryRequest = Schemas['UpdateCategoryRequest']

export type Course = Schemas['Course']
export type CourseDetail = Schemas['CourseDetail']
export type CourseList = Schemas['CourseList']
export type CourseStatus = Schemas['CourseStatus']
export type CourseVisibility = Schemas['CourseVisibility']
export type CreateCourseRequest = Schemas['CreateCourseRequest']
export type UpdateCourseRequest = Schemas['UpdateCourseRequest']

export type Section = Schemas['Section']
export type SectionList = Schemas['SectionList']
export type CreateSectionRequest = Schemas['CreateSectionRequest']
export type UpdateSectionRequest = Schemas['UpdateSectionRequest']
export type ReorderSectionsRequest = Schemas['ReorderSectionsRequest']

export type CourseRole = Schemas['CourseRole']
export type EnrolMethod = Schemas['EnrolMethod']
export type EnrollmentStatus = Schemas['EnrollmentStatus']
export type Enrollment = Schemas['Enrollment']
export type EnrollmentList = Schemas['EnrollmentList']
export type CreateEnrollmentRequest = Schemas['CreateEnrollmentRequest']
export type UpdateEnrollmentRequest = Schemas['UpdateEnrollmentRequest']
export type SelfEnrolRequest = Schemas['SelfEnrolRequest']
export type UserCandidate = Schemas['UserCandidate']
export type UserCandidateList = Schemas['UserCandidateList']
