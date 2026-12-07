import { apiRequest } from '../../api/client.ts'
import {
  isEmptyPayload,
  isMeResponse,
  isRoleAssignment,
  isRoleList,
  isUserDetail,
  isUserList,
} from '../../api/types.ts'
import type {
  AssignRoleRequest,
  CreateUserRequest,
  MeResponse,
  RoleAssignment,
  RoleList,
  UpdateUserRequest,
  UserDetail,
  UserList,
} from '../../api/types.ts'

export interface ListUsersParams {
  readonly search?: string
  readonly limit: number
  readonly offset: number
}

export async function getMeApi(signal?: AbortSignal): Promise<MeResponse> {
  return apiRequest<MeResponse>('/api/v1/auth/me', {
    method: 'GET',
    auth: true,
    signal,
    validate: isMeResponse,
  })
}

export async function listUsersApi(
  params: ListUsersParams,
  signal?: AbortSignal,
): Promise<UserList> {
  const searchParams = new URLSearchParams()
  searchParams.set('limit', String(params.limit))
  searchParams.set('offset', String(params.offset))
  const trimmedSearch = params.search?.trim()
  if (trimmedSearch !== undefined && trimmedSearch.length > 0) {
    searchParams.set('search', trimmedSearch)
  }

  return apiRequest<UserList>(`/api/v1/users?${searchParams.toString()}`, {
    method: 'GET',
    auth: true,
    signal,
    validate: isUserList,
  })
}

export async function getUserApi(id: string, signal?: AbortSignal): Promise<UserDetail> {
  return apiRequest<UserDetail>(`/api/v1/users/${encodeURIComponent(id)}`, {
    method: 'GET',
    auth: true,
    signal,
    validate: isUserDetail,
  })
}

export async function createUserApi(body: CreateUserRequest): Promise<UserDetail> {
  return apiRequest<UserDetail>('/api/v1/users', {
    method: 'POST',
    auth: true,
    jsonBody: body,
    acceptedStatuses: [201],
    validate: isUserDetail,
  })
}

export async function updateUserApi(id: string, body: UpdateUserRequest): Promise<UserDetail> {
  return apiRequest<UserDetail>(`/api/v1/users/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    auth: true,
    jsonBody: body,
    acceptedStatuses: [200],
    validate: isUserDetail,
  })
}

export async function deleteUserApi(id: string): Promise<void> {
  await apiRequest<undefined>(`/api/v1/users/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export async function listRolesApi(signal?: AbortSignal): Promise<RoleList> {
  return apiRequest<RoleList>('/api/v1/roles', {
    method: 'GET',
    auth: true,
    signal,
    validate: isRoleList,
  })
}

export async function assignRoleApi(
  userId: string,
  body: AssignRoleRequest,
): Promise<RoleAssignment> {
  return apiRequest<RoleAssignment>(`/api/v1/users/${encodeURIComponent(userId)}/roles`, {
    method: 'POST',
    auth: true,
    jsonBody: body,
    acceptedStatuses: [201],
    validate: isRoleAssignment,
  })
}

export async function revokeRoleApi(userId: string, assignmentId: string): Promise<void> {
  await apiRequest<undefined>(
    `/api/v1/users/${encodeURIComponent(userId)}/roles/${encodeURIComponent(assignmentId)}`,
    {
      method: 'DELETE',
      auth: true,
      acceptedStatuses: [204],
      validate: isEmptyPayload,
    },
  )
}
