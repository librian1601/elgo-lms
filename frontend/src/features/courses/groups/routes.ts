import { courseRoute } from '../utils/routes.ts'

/** Paths of the course group screens, with every id encoded. */

export function groupsRoute(courseId: string): string {
  return `${courseRoute(courseId)}/groups`
}

export function newGroupRoute(courseId: string): string {
  return `${groupsRoute(courseId)}/new`
}

export function editGroupRoute(courseId: string, groupId: string): string {
  return `${groupsRoute(courseId)}/${encodeURIComponent(groupId)}/edit`
}

export function groupMembersRoute(courseId: string, groupId: string): string {
  return `${groupsRoute(courseId)}/${encodeURIComponent(groupId)}/members`
}
