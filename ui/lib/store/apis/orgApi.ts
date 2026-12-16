import { baseApi } from "./baseApi";

export interface OrgRoleRef {
	id: number;
	name: string;
}

export interface OrgTeamRef {
	id: string;
	name: string;
}

export interface OrgUser {
	id: string;
	name: string;
	email: string;
	is_service_account: boolean;
	role_id?: number | null;
	role?: OrgRoleRef | null;
	teams?: OrgTeamRef[];
	created_at?: string;
	updated_at?: string;
}

export interface OrgUsersResponse {
	users: OrgUser[];
	count: number;
	total_count: number;
	limit: number;
	offset: number;
}

export interface OrgUsersParams {
	limit?: number;
	offset?: number;
	search?: string;
	role_id?: number;
	team_id?: string;
}

export interface CreateOrgUserRequest {
	name: string;
	email: string;
	role_id?: number | null;
	team_ids?: string[];
	is_service_account?: boolean;
}

export interface UpdateOrgUserRequest {
	name?: string;
	email?: string;
	is_service_account?: boolean;
}

export interface OrgPermissionsMap {
	permissions: Record<string, Record<string, boolean>>;
}

export interface OrgBusinessUnit {
	id: string;
	name: string;
	user_count?: number;
	customer_count?: number;
	budget?: unknown;
	rate_limit?: unknown;
	created_at?: string;
	updated_at?: string;
}

export interface OrgBusinessUnitsResponse {
	business_units: OrgBusinessUnit[];
	count: number;
	total_count: number;
	limit: number;
	offset: number;
}

export interface OrgBusinessUnitUser {
	user_id: string;
	name?: string;
	email?: string;
	source?: string;
}

export interface OrgProject {
	id: string;
	name: string;
	description?: string;
	is_active: boolean;
	expires_at?: string | null;
	access_rule?: string;
	membership_mode?: string;
	created_by_user_id?: string;
	created_at?: string;
	updated_at?: string;
	member_count?: number;
}

export interface OrgProjectsResponse {
	projects: OrgProject[];
	pagination: { total: number; limit: number; offset: number };
}

export interface OrgProjectMember {
	id: string;
	project_id: string;
	user_id: string;
	name?: string;
	email?: string;
	created_at?: string;
	updated_at?: string;
}

export interface CreateOrgProjectRequest {
	name: string;
	description?: string;
	access_rule?: string;
	membership_mode?: string;
	expires_at?: string | null;
}

export interface OrgRole {
	id: number;
	name: string;
	description?: string;
	is_system_role: boolean;
	dac?: string;
	created_by_user_id?: string;
	permissions?: OrgPermission[];
	created_at?: string;
	updated_at?: string;
}

export interface OrgPermission {
	id: number;
	resource: string;
	operation: string;
}

export interface OrgRolePermissionEntry {
	resource: string;
	operation: string;
}

export const orgApi = baseApi.injectEndpoints({
	endpoints: (builder) => ({
		// Users
		getOrgUsers: builder.query<OrgUsersResponse, OrgUsersParams | void>({
			query: (params) => ({
				url: "/governance/users",
				params: {
					...(params?.limit && { limit: params.limit }),
					...(params?.offset !== undefined && { offset: params.offset }),
					...(params?.search && { search: params.search }),
					...(params?.role_id && { role_id: params.role_id }),
					...(params?.team_id && { team_id: params.team_id }),
				},
			}),
			providesTags: ["OrgUsers"],
		}),

		getOrgUser: builder.query<{ user: OrgUser }, string>({
			query: (id) => `/governance/users/${encodeURIComponent(id)}`,
			providesTags: (result, error, id) => [{ type: "OrgUsers", id }],
		}),

		getOrgUserByEmail: builder.query<{ user: OrgUser }, string>({
			query: (email) => `/governance/users/email/${encodeURIComponent(email)}`,
			providesTags: ["OrgUsers"],
		}),

		createOrgUser: builder.mutation<{ user: OrgUser }, CreateOrgUserRequest>({
			query: (data) => ({ url: "/governance/users", method: "POST", body: data }),
			invalidatesTags: ["OrgUsers"],
		}),

		updateOrgUser: builder.mutation<{ user: OrgUser }, { id: string; data: UpdateOrgUserRequest }>({
			query: ({ id, data }) => ({
				url: `/governance/users/${encodeURIComponent(id)}`,
				method: "PUT",
				body: data,
			}),
			invalidatesTags: (result, error, { id }) => ["OrgUsers", { type: "OrgUsers", id }],
		}),

		deleteOrgUser: builder.mutation<{ message: string; redivision_job_ids: string[] }, string>({
			query: (id) => ({ url: `/governance/users/${encodeURIComponent(id)}`, method: "DELETE" }),
			invalidatesTags: ["OrgUsers"],
		}),

		updateOrgUserRole: builder.mutation<{ user: OrgUser }, { id: string; role_id: number | null }>({
			query: ({ id, role_id }) => ({
				url: `/governance/users/${encodeURIComponent(id)}/role`,
				method: "PUT",
				body: { role_id },
			}),
			invalidatesTags: (result, error, { id }) => ["OrgUsers", { type: "OrgUsers", id }],
		}),

		updateOrgUserTeams: builder.mutation<{ user: OrgUser }, { id: string; team_ids: string[] }>({
			query: ({ id, team_ids }) => ({
				url: `/governance/users/${encodeURIComponent(id)}/teams`,
				method: "PUT",
				body: { team_ids },
			}),
			invalidatesTags: (result, error, { id }) => ["OrgUsers", { type: "OrgUsers", id }],
		}),

		getMyPermissions: builder.query<OrgPermissionsMap, void>({
			query: () => "/governance/users/me/permissions",
			providesTags: ["OrgUserPermissions"],
		}),

		// Business Units
		getBusinessUnits: builder.query<OrgBusinessUnitsResponse, OrgUsersParams | void>({
			query: (params) => ({
				url: "/governance/business-units",
				params: {
					...(params?.limit && { limit: params.limit }),
					...(params?.offset !== undefined && { offset: params.offset }),
					...(params?.search && { search: params.search }),
				},
			}),
			providesTags: ["OrgBusinessUnits"],
		}),

		getBusinessUnit: builder.query<OrgBusinessUnit, string>({
			query: (id) => `/governance/business-units/${encodeURIComponent(id)}`,
			providesTags: (result, error, id) => [{ type: "OrgBusinessUnits", id }],
		}),

		createBusinessUnit: builder.mutation<{ id: string; name: string }, { name: string }>({
			query: (data) => ({ url: "/governance/business-units", method: "POST", body: data }),
			invalidatesTags: ["OrgBusinessUnits"],
		}),

		updateBusinessUnit: builder.mutation<{ id: string; name: string }, { id: string; data: { name: string } }>({
			query: ({ id, data }) => ({
				url: `/governance/business-units/${encodeURIComponent(id)}`,
				method: "PUT",
				body: data,
			}),
			invalidatesTags: ["OrgBusinessUnits"],
		}),

		deleteBusinessUnit: builder.mutation<{ message: string }, string>({
			query: (id) => ({ url: `/governance/business-units/${encodeURIComponent(id)}`, method: "DELETE" }),
			invalidatesTags: ["OrgBusinessUnits"],
		}),

		getBusinessUnitUsers: builder.query<{ users: OrgBusinessUnitUser[] }, string>({
			query: (id) => `/governance/business-units/${encodeURIComponent(id)}/users`,
			providesTags: ["OrgBusinessUnits"],
		}),

		addBusinessUnitUsers: builder.mutation<{ message: string }, { id: string; user_ids: string[] }>({
			query: ({ id, user_ids }) => ({
				url: `/governance/business-units/${encodeURIComponent(id)}/users`,
				method: "POST",
				body: { user_ids },
			}),
			invalidatesTags: ["OrgBusinessUnits"],
		}),

		removeBusinessUnitUser: builder.mutation<{ message: string }, { id: string; userId: string }>({
			query: ({ id, userId }) => ({
				url: `/governance/business-units/${encodeURIComponent(id)}/users/${encodeURIComponent(userId)}`,
				method: "DELETE",
			}),
			invalidatesTags: ["OrgBusinessUnits"],
		}),

		// Projects
		getOrgProjects: builder.query<OrgProjectsResponse, OrgUsersParams | void>({
			query: (params) => ({
				url: "/governance/projects",
				params: {
					...(params?.limit && { limit: params.limit }),
					...(params?.offset !== undefined && { offset: params.offset }),
					...(params?.search && { search: params.search }),
				},
			}),
			providesTags: ["OrgProjects"],
		}),

		getOrgProject: builder.query<{ project: OrgProject }, string>({
			query: (id) => `/governance/projects/${encodeURIComponent(id)}`,
			providesTags: (result, error, id) => [{ type: "OrgProjects", id }],
		}),

		createOrgProject: builder.mutation<{ project: OrgProject }, CreateOrgProjectRequest>({
			query: (data) => ({ url: "/governance/projects", method: "POST", body: data }),
			invalidatesTags: ["OrgProjects"],
		}),

		updateOrgProject: builder.mutation<{ project: OrgProject; redivision_job_id: string | null }, { id: string; data: Partial<CreateOrgProjectRequest> & { is_active?: boolean } }>({
			query: ({ id, data }) => ({
				url: `/governance/projects/${encodeURIComponent(id)}`,
				method: "PUT",
				body: data,
			}),
			invalidatesTags: (result, error, { id }) => ["OrgProjects", { type: "OrgProjects", id }],
		}),

		deleteOrgProject: builder.mutation<{ message: string }, string>({
			query: (id) => ({ url: `/governance/projects/${encodeURIComponent(id)}`, method: "DELETE" }),
			invalidatesTags: ["OrgProjects"],
		}),

		getOrgProjectMembers: builder.query<{ members: OrgProjectMember[] }, string>({
			query: (id) => `/governance/projects/${encodeURIComponent(id)}/members`,
			providesTags: ["OrgProjectMembers"],
		}),

		addOrgProjectMembers: builder.mutation<{ message: string; redivision_job_id: string | null }, { id: string; user_ids: string[] }>({
			query: ({ id, user_ids }) => ({
				url: `/governance/projects/${encodeURIComponent(id)}/members`,
				method: "POST",
				body: { user_ids },
			}),
			invalidatesTags: ["OrgProjectMembers", "OrgProjects"],
		}),

		removeOrgProjectMember: builder.mutation<{ message: string }, { id: string; memberId: string }>({
			query: ({ id, memberId }) => ({
				url: `/governance/projects/${encodeURIComponent(id)}/members/${encodeURIComponent(memberId)}`,
				method: "DELETE",
			}),
			invalidatesTags: ["OrgProjectMembers", "OrgProjects"],
		}),

		// RBAC
		getOrgRoles: builder.query<{ roles: OrgRole[] }, void>({
			query: () => "/governance/rbac/roles",
			providesTags: ["OrgRoles"],
		}),

		getOrgRole: builder.query<{ role: OrgRole }, number>({
			query: (id) => `/governance/rbac/roles/${id}`,
			providesTags: (result, error, id) => [{ type: "OrgRoles", id: String(id) }],
		}),

		createOrgRole: builder.mutation<{ role: OrgRole }, { name: string; description?: string; dac?: string }>({
			query: (data) => ({ url: "/governance/rbac/roles", method: "POST", body: data }),
			invalidatesTags: ["OrgRoles"],
		}),

		updateOrgRole: builder.mutation<{ role: OrgRole }, { id: number; data: { name?: string; description?: string; dac?: string } }>({
			query: ({ id, data }) => ({
				url: `/governance/rbac/roles/${id}`,
				method: "PUT",
				body: data,
			}),
			invalidatesTags: ["OrgRoles"],
		}),

		deleteOrgRole: builder.mutation<{ message: string }, number>({
			query: (id) => ({ url: `/governance/rbac/roles/${id}`, method: "DELETE" }),
			invalidatesTags: ["OrgRoles"],
		}),

		getOrgRolePermissions: builder.query<{ permissions: OrgPermission[] }, number>({
			query: (id) => `/governance/rbac/roles/${id}/permissions`,
			providesTags: ["OrgPermissions"],
		}),

		updateOrgRolePermissions: builder.mutation<{ message: string }, { id: number; permissions: OrgRolePermissionEntry[] }>({
			query: ({ id, permissions }) => ({
				url: `/governance/rbac/roles/${id}/permissions`,
				method: "PUT",
				body: { permissions },
			}),
			invalidatesTags: ["OrgPermissions", "OrgRoles"],
		}),

		getOrgPermissions: builder.query<{ permissions: OrgPermission[] }, void>({
			query: () => "/governance/rbac/permissions",
			providesTags: ["OrgPermissions"],
		}),

		getOrgResources: builder.query<{ resources: string[] }, void>({
			query: () => "/governance/rbac/resources",
			providesTags: ["OrgPermissions"],
		}),

		getOrgOperations: builder.query<{ operations: string[] }, void>({
			query: () => "/governance/rbac/operations",
			providesTags: ["OrgPermissions"],
		}),
	}),
});

export const {
	useGetOrgUsersQuery,
	useGetOrgUserQuery,
	useGetOrgUserByEmailQuery,
	useCreateOrgUserMutation,
	useUpdateOrgUserMutation,
	useDeleteOrgUserMutation,
	useUpdateOrgUserRoleMutation,
	useUpdateOrgUserTeamsMutation,
	useGetMyPermissionsQuery,
	useGetBusinessUnitsQuery,
	useGetBusinessUnitQuery,
	useCreateBusinessUnitMutation,
	useUpdateBusinessUnitMutation,
	useDeleteBusinessUnitMutation,
	useGetBusinessUnitUsersQuery,
	useAddBusinessUnitUsersMutation,
	useRemoveBusinessUnitUserMutation,
	useGetOrgProjectsQuery,
	useGetOrgProjectQuery,
	useCreateOrgProjectMutation,
	useUpdateOrgProjectMutation,
	useDeleteOrgProjectMutation,
	useGetOrgProjectMembersQuery,
	useAddOrgProjectMembersMutation,
	useRemoveOrgProjectMemberMutation,
	useGetOrgRolesQuery,
	useGetOrgRoleQuery,
	useCreateOrgRoleMutation,
	useUpdateOrgRoleMutation,
	useDeleteOrgRoleMutation,
	useGetOrgRolePermissionsQuery,
	useUpdateOrgRolePermissionsMutation,
	useGetOrgPermissionsQuery,
	useGetOrgResourcesQuery,
	useGetOrgOperationsQuery,
} = orgApi;
