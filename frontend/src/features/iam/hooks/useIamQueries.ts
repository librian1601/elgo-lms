import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import type { UseMutationResult, UseQueryResult } from '@tanstack/react-query'
import type {
  AssignRoleRequest,
  CreateUserRequest,
  CreateUserResponse,
  InterestList,
  RoleAssignment,
  RoleList,
  UpdateUserRequest,
  UserApprovalResponse,
  UserDetail,
  UserImportExecuteResponse,
  UserImportPreviewResponse,
  UserList,
} from '../../../api/types.ts'
import type { AsyncJobAcceptedResponse } from '../../completion/types.ts'
import {
  approveUserApi,
  assignRoleApi,
  createUserApi,
  deleteUserApi,
  executeUserImportApi,
  executeUserImportAsyncApi,
  getAccountProfileApi,
  getUserApi,
  listInterestsApi,
  listRolesApi,
  listUsersApi,
  previewUserImportApi,
  rejectUserApi,
  revokeRoleApi,
  updateUserApi,
} from '../api.ts'
import type { ListUsersParams } from '../api.ts'

export const iamQueryKeys = {
  all: ['iam'] as const,
  users: () => [...iamQueryKeys.all, 'users'] as const,
  userList: (params: ListUsersParams) => [...iamQueryKeys.users(), 'list', params] as const,
  userDetail: (id: string) => [...iamQueryKeys.users(), 'detail', id] as const,
  roles: () => [...iamQueryKeys.all, 'roles'] as const,
  account: () => [...iamQueryKeys.all, 'account'] as const,
  interests: (query: string) => [...iamQueryKeys.all, 'interests', query] as const,
}

export function useUsersQuery(
  params: ListUsersParams,
): UseQueryResult<UserList, Error> {
  return useQuery<UserList, Error>({
    queryKey: iamQueryKeys.userList(params),
    queryFn: ({ signal }) => listUsersApi(params, signal),
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function useUserDetailQuery(
  userId: string | null,
  enabled: boolean,
): UseQueryResult<UserDetail, Error> {
  return useQuery<UserDetail, Error>({
    queryKey: iamQueryKeys.userDetail(userId ?? ''),
    queryFn: ({ signal }) => {
      if (userId === null) {
        return Promise.reject(new Error('No user selected.'))
      }
      return getUserApi(userId, signal)
    },
    enabled: enabled && userId !== null,
    retry: false,
  })
}

export function useRolesQuery(enabled: boolean): UseQueryResult<RoleList, Error> {
  return useQuery<RoleList, Error>({
    queryKey: iamQueryKeys.roles(),
    queryFn: ({ signal }) => listRolesApi(signal),
    enabled,
    staleTime: 60_000,
    retry: false,
  })
}

export function useCreateUserMutation(): UseMutationResult<
  CreateUserResponse,
  Error,
  CreateUserRequest
> {
  const client = useQueryClient()
  return useMutation<CreateUserResponse, Error, CreateUserRequest>({
    mutationFn: createUserApi,
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: iamQueryKeys.users() })
    },
  })
}

export interface UpdateUserVariables {
  readonly id: string
  readonly body: UpdateUserRequest
}

export function useUpdateUserMutation(): UseMutationResult<UserDetail, Error, UpdateUserVariables> {
  return useMutation<UserDetail, Error, UpdateUserVariables>({
    mutationFn: ({ id, body }) => updateUserApi(id, body),
  })
}

export function useDeleteUserMutation(): UseMutationResult<void, Error, string> {
  const client = useQueryClient()
  return useMutation<void, Error, string>({
    mutationFn: deleteUserApi,
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: iamQueryKeys.users() })
    },
  })
}

export interface ApproveUserVariables {
  readonly id: string
  readonly verifyEmail: boolean
}

/** A failed decision reloads the list too: another administrator may have been first. */
export function useApproveUserMutation(): UseMutationResult<
  UserApprovalResponse,
  Error,
  ApproveUserVariables
> {
  const client = useQueryClient()
  return useMutation<UserApprovalResponse, Error, ApproveUserVariables>({
    mutationFn: ({ id, verifyEmail }) => approveUserApi(id, verifyEmail),
    onSettled: () => {
      void client.invalidateQueries({ queryKey: iamQueryKeys.users() })
    },
  })
}

export interface RejectUserVariables {
  readonly id: string
  readonly reason: string
}

export function useRejectUserMutation(): UseMutationResult<
  UserApprovalResponse,
  Error,
  RejectUserVariables
> {
  const client = useQueryClient()
  return useMutation<UserApprovalResponse, Error, RejectUserVariables>({
    mutationFn: ({ id, reason }) => rejectUserApi(id, reason),
    onSettled: () => {
      void client.invalidateQueries({ queryKey: iamQueryKeys.users() })
    },
  })
}

export function useAssignRoleMutation(
  userId: string,
): UseMutationResult<RoleAssignment, Error, AssignRoleRequest> {
  const client = useQueryClient()
  return useMutation<RoleAssignment, Error, AssignRoleRequest>({
    mutationFn: (body) => assignRoleApi(userId, body),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: iamQueryKeys.userDetail(userId) })
    },
  })
}

export function useRevokeRoleMutation(
  userId: string,
): UseMutationResult<void, Error, string> {
  const client = useQueryClient()
  return useMutation<void, Error, string>({
    mutationFn: (assignmentId) => revokeRoleApi(userId, assignmentId),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: iamQueryKeys.userDetail(userId) })
    },
  })
}

export function useAccountProfileQuery(): UseQueryResult<UserDetail, Error> {
  return useQuery<UserDetail, Error>({
    queryKey: iamQueryKeys.account(),
    queryFn: ({ signal }) => getAccountProfileApi(signal),
    retry: false,
  })
}

/** Interests other people already use that begin with query. */
export function useInterestSuggestions(query: string): UseQueryResult<InterestList, Error> {
  const trimmed = query.trim()
  return useQuery<InterestList, Error>({
    queryKey: iamQueryKeys.interests(trimmed.toLowerCase()),
    queryFn: ({ signal }) => listInterestsApi(trimmed, signal),
    enabled: trimmed.length > 0,
    staleTime: 60_000,
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function usePreviewUserImportMutation(): UseMutationResult<
  UserImportPreviewResponse,
  Error,
  File
> {
  return useMutation<UserImportPreviewResponse, Error, File>({
    mutationFn: (file) => previewUserImportApi(file),
  })
}

export function useExecuteUserImportMutation(): UseMutationResult<
  UserImportExecuteResponse,
  Error,
  File
> {
  const client = useQueryClient()
  return useMutation<UserImportExecuteResponse, Error, File>({
    mutationFn: (file) => executeUserImportApi(file),
    onSuccess: (result) => {
      if (result.created_rows > 0) {
        void client.invalidateQueries({ queryKey: iamQueryKeys.users() })
      }
    },
  })
}

export function useExecuteUserImportAsyncMutation(): UseMutationResult<
  AsyncJobAcceptedResponse,
  Error,
  File
> {
  return useMutation<AsyncJobAcceptedResponse, Error, File>({
    mutationFn: (file) => executeUserImportAsyncApi(file),
  })
}
