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
  RoleAssignment,
  RoleList,
  UpdateUserRequest,
  UserDetail,
  UserList,
} from '../../../api/types.ts'
import {
  assignRoleApi,
  createUserApi,
  deleteUserApi,
  getUserApi,
  listRolesApi,
  listUsersApi,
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

export function useCreateUserMutation(): UseMutationResult<UserDetail, Error, CreateUserRequest> {
  const client = useQueryClient()
  return useMutation<UserDetail, Error, CreateUserRequest>({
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
