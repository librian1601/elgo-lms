import { apiRequest } from '../../api/client.ts'
import { isAsyncJobAcceptedResponse } from '../completion/guards.ts'
import type { AsyncJobAcceptedResponse } from '../completion/types.ts'
import {
  isAvatarUploadResponse,
  isCreateUserResponse,
  isEmptyPayload,
  isInterestList,
  isMeResponse,
  isRoleAssignment,
  isRoleList,
  isSessionResponse,
  isUserDetail,
  isUserList,
} from '../../api/types.ts'
import {
  isUserImportExecuteResponse,
  isUserImportPreviewResponse,
} from './utils/csvImport.ts'
import type {
  AssignRoleRequest,
  AvatarUploadResponse,
  ChangePasswordRequest,
  CreateUserRequest,
  CreateUserResponse,
  InterestList,
  MeResponse,
  RoleAssignment,
  RoleList,
  SessionResponse,
  UpdateAccountProfileRequest,
  UpdateUserRequest,
  UserDetail,
  UserImportExecuteResponse,
  UserImportPreviewResponse,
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

export async function createUserApi(body: CreateUserRequest): Promise<CreateUserResponse> {
  return apiRequest<CreateUserResponse>('/api/v1/users', {
    method: 'POST',
    auth: true,
    jsonBody: body,
    acceptedStatuses: [201],
    validate: isCreateUserResponse,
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

/** The form field the server reads a picture from. */
const AVATAR_FIELD = 'file'

async function uploadAvatar(path: string, file: File): Promise<AvatarUploadResponse> {
  const form = new FormData()
  form.append(AVATAR_FIELD, file)
  return apiRequest<AvatarUploadResponse>(path, {
    method: 'POST',
    auth: true,
    body: form,
    acceptedStatuses: [201],
    validate: isAvatarUploadResponse,
  })
}

async function deleteAvatar(path: string): Promise<void> {
  await apiRequest<undefined>(path, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

export async function uploadUserAvatarApi(userId: string, file: File): Promise<AvatarUploadResponse> {
  return uploadAvatar(`/api/v1/users/${encodeURIComponent(userId)}/avatar`, file)
}

export async function deleteUserAvatarApi(userId: string): Promise<void> {
  await deleteAvatar(`/api/v1/users/${encodeURIComponent(userId)}/avatar`)
}

export async function getAccountProfileApi(signal?: AbortSignal): Promise<UserDetail> {
  return apiRequest<UserDetail>('/api/v1/account/profile', {
    method: 'GET',
    auth: true,
    signal,
    validate: isUserDetail,
  })
}

export async function updateAccountProfileApi(
  body: UpdateAccountProfileRequest,
): Promise<UserDetail> {
  return apiRequest<UserDetail>('/api/v1/account/profile', {
    method: 'PATCH',
    auth: true,
    jsonBody: body,
    acceptedStatuses: [200],
    validate: isUserDetail,
  })
}

export async function uploadAccountAvatarApi(file: File): Promise<AvatarUploadResponse> {
  return uploadAvatar('/api/v1/account/avatar', file)
}

export async function deleteAccountAvatarApi(): Promise<void> {
  await deleteAvatar('/api/v1/account/avatar')
}

/**
 * Changes the signed-in user's password. The server ends every session and
 * answers with a new one, whose refresh cookie the browser must accept.
 */
export async function changePasswordApi(body: ChangePasswordRequest): Promise<SessionResponse> {
  return apiRequest<SessionResponse>('/api/v1/account/password', {
    method: 'POST',
    auth: true,
    credentials: 'include',
    jsonBody: body,
    acceptedStatuses: [200],
    validate: isSessionResponse,
  })
}

export async function listInterestsApi(query: string, signal?: AbortSignal): Promise<InterestList> {
  const params = new URLSearchParams({ q: query })
  return apiRequest<InterestList>(`/api/v1/interests?${params.toString()}`, {
    method: 'GET',
    auth: true,
    signal,
    validate: isInterestList,
  })
}

const IMPORT_CSV_FIELD = 'file'

export async function previewUserImportApi(
  file: File,
  signal?: AbortSignal,
): Promise<UserImportPreviewResponse> {
  const form = new FormData()
  form.append(IMPORT_CSV_FIELD, file)
  return apiRequest<UserImportPreviewResponse>('/api/v1/users/import/preview', {
    method: 'POST',
    auth: true,
    body: form,
    signal,
    acceptedStatuses: [200],
    validate: isUserImportPreviewResponse,
  })
}

export async function executeUserImportApi(
  file: File,
  signal?: AbortSignal,
): Promise<UserImportExecuteResponse> {
  const form = new FormData()
  form.append(IMPORT_CSV_FIELD, file)
  return apiRequest<UserImportExecuteResponse>('/api/v1/users/import', {
    method: 'POST',
    auth: true,
    body: form,
    signal,
    acceptedStatuses: [200],
    validate: isUserImportExecuteResponse,
  })
}

export async function executeUserImportAsyncApi(
  file: File,
  signal?: AbortSignal,
): Promise<AsyncJobAcceptedResponse> {
  const form = new FormData()
  form.append(IMPORT_CSV_FIELD, file)
  return apiRequest<AsyncJobAcceptedResponse>('/api/v1/users/import/async', {
    method: 'POST',
    auth: true,
    body: form,
    signal,
    acceptedStatuses: [202],
    validate: isAsyncJobAcceptedResponse,
  })
}
