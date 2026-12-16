import { baseApi } from "./baseApi";

export interface SCIMEmail {
	value: string;
	primary?: boolean;
	type?: string;
}

export interface SCIMUserName {
	formatted?: string;
	givenName?: string;
	familyName?: string;
}

export interface SCIMUser {
	schemas?: string[];
	id?: string;
	externalId?: string;
	userName: string;
	name?: SCIMUserName;
	displayName?: string;
	emails?: SCIMEmail[];
	active?: boolean;
	meta?: Record<string, unknown>;
}

export interface SCIMUserInput {
	userName: string;
	displayName?: string;
	name?: SCIMUserName;
	emails?: SCIMEmail[];
	active?: boolean;
}

export interface SCIMGroupMember {
	value: string;
}

export interface SCIMGroup {
	schemas?: string[];
	id?: string;
	displayName: string;
	members?: SCIMGroupMember[];
	meta?: Record<string, unknown>;
}

export interface SCIMListResponse<T> {
	schemas: string[];
	totalResults: number;
	startIndex: number;
	itemsPerPage: number;
	Resources: T[];
}

export interface SCIMListParams {
	startIndex?: number;
	count?: number;
	filter?: string;
}

export const scimApi = baseApi.injectEndpoints({
	endpoints: (builder) => ({
		getSCIMUsers: builder.query<SCIMListResponse<SCIMUser>, SCIMListParams | void>({
			query: (params) => {
				const out: Record<string, string | number> = {};
				if (params) {
					for (const [k, v] of Object.entries(params)) {
						if (v !== undefined && v !== "") out[k] = v as string | number;
					}
				}
				return { url: "/scim/v2/Users", params: out };
			},
			providesTags: ["SCIMUsers"],
		}),
		createSCIMUser: builder.mutation<SCIMUser, SCIMUserInput>({
			query: (body) => ({ url: "/scim/v2/Users", method: "POST", body }),
			invalidatesTags: ["SCIMUsers"],
		}),
		updateSCIMUser: builder.mutation<SCIMUser, { id: string } & SCIMUserInput>({
			query: ({ id, ...body }) => ({ url: `/scim/v2/Users/${id}`, method: "PUT", body }),
			invalidatesTags: ["SCIMUsers"],
		}),
		deleteSCIMUser: builder.mutation<void, string>({
			query: (id) => ({ url: `/scim/v2/Users/${id}`, method: "DELETE" }),
			invalidatesTags: ["SCIMUsers"],
		}),
		getSCIMGroups: builder.query<SCIMListResponse<SCIMGroup>, SCIMListParams | void>({
			query: (params) => {
				const out: Record<string, string | number> = {};
				if (params) {
					for (const [k, v] of Object.entries(params)) {
						if (v !== undefined && v !== "") out[k] = v as string | number;
					}
				}
				return { url: "/scim/v2/Groups", params: out };
			},
			providesTags: ["SCIMGroups"],
		}),
		createSCIMGroup: builder.mutation<SCIMGroup, { displayName: string; members?: SCIMGroupMember[] }>({
			query: (body) => ({ url: "/scim/v2/Groups", method: "POST", body }),
			invalidatesTags: ["SCIMGroups"],
		}),
		updateSCIMGroup: builder.mutation<SCIMGroup, { id: string; displayName: string; members?: SCIMGroupMember[] }>({
			query: ({ id, ...body }) => ({ url: `/scim/v2/Groups/${id}`, method: "PUT", body }),
			invalidatesTags: ["SCIMGroups"],
		}),
		deleteSCIMGroup: builder.mutation<void, string>({
			query: (id) => ({ url: `/scim/v2/Groups/${id}`, method: "DELETE" }),
			invalidatesTags: ["SCIMGroups"],
		}),
	}),
});

export const {
	useGetSCIMUsersQuery,
	useCreateSCIMUserMutation,
	useUpdateSCIMUserMutation,
	useDeleteSCIMUserMutation,
	useGetSCIMGroupsQuery,
	useCreateSCIMGroupMutation,
	useUpdateSCIMGroupMutation,
	useDeleteSCIMGroupMutation,
} = scimApi;
