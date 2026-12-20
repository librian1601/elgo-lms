import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type CourseGroup = Schemas['CourseGroup']
export type CourseGroupList = Schemas['CourseGroupList']
export type CourseGroupMode = Schemas['CourseGroupMode']
export type CourseGroupMember = Schemas['CourseGroupMember']
export type CourseGroupMemberList = Schemas['CourseGroupMemberList']
export type CreateCourseGroupRequest = Schemas['CreateCourseGroupRequest']
export type UpdateCourseGroupRequest = Schemas['UpdateCourseGroupRequest']
export type AddCourseGroupMembersRequest = Schemas['AddCourseGroupMembersRequest']
export type AutoAssignCourseGroupsRequest = Schemas['AutoAssignCourseGroupsRequest']
export type AutoAssignCourseGroupsResult = Schemas['AutoAssignCourseGroupsResult']
export type AutoAssignedCourseGroup = Schemas['AutoAssignedCourseGroup']
export type Participant = Schemas['Participant']
