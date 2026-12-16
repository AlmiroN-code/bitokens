import { baseApi } from "./baseApi";

export interface AuditLogDetails {
	before?: unknown;
	after?: unknown;
	[key: string]: unknown;
}

export interface AuditLogEntry {
	id: number;
	timestamp: string;
	actor: string;
	actor_type: string;
	action: string;
	resource_type: string;
	resource_id: string;
	resource_name: string;
	status: string;
	details?: AuditLogDetails;
	method?: string;
	path?: string;
	status_code?: number;
	ip?: string;
	user_agent?: string;
}

export interface GetAuditLogsParams {
	q?: string;
	actor?: string;
	action?: string;
	action_prefix?: string;
	resource_type?: string;
	resource_id?: string;
	status?: string;
	start_time?: string;
	end_time?: string;
	limit?: number;
	offset?: number;
	sort_by?: "timestamp" | "actor" | "action" | "resource_type" | "status" | "id";
	order?: "asc" | "desc";
}

export interface GetAuditLogsResponse {
	logs: AuditLogEntry[];
	total_count: number;
	limit: number;
	offset: number;
}

export interface AuditLogFilterOptions {
	actions: string[];
	resource_types: string[];
	actors: string[];
	statuses: string[];
}

export const auditLogsApi = baseApi.injectEndpoints({
	endpoints: (builder) => ({
		getAuditLogs: builder.query<GetAuditLogsResponse, GetAuditLogsParams | void>({
			query: (params) => {
				const out: Record<string, string | number> = {};
				if (!params) return { url: "/audit-logs", params: out };
				if (params.q) out.q = params.q;
				if (params.actor) out.actor = params.actor;
				if (params.action) out.action = params.action;
				if (params.action_prefix) out.action_prefix = params.action_prefix;
				if (params.resource_type) out.resource_type = params.resource_type;
				if (params.resource_id) out.resource_id = params.resource_id;
				if (params.status) out.status = params.status;
				if (params.start_time) out.start_time = params.start_time;
				if (params.end_time) out.end_time = params.end_time;
				if (params.limit !== undefined) out.limit = params.limit;
				if (params.offset !== undefined) out.offset = params.offset;
				if (params.sort_by) out.sort_by = params.sort_by;
				if (params.order) out.order = params.order;
				return { url: "/audit-logs", params: out };
			},
			providesTags: ["AuditLogs"],
		}),
		getAuditLogFilterOptions: builder.query<AuditLogFilterOptions, void>({
			query: () => ({
				url: "/audit-logs/filters",
			}),
			providesTags: ["AuditLogs"],
		}),
	}),
});

export const { useGetAuditLogsQuery, useGetAuditLogFilterOptionsQuery } = auditLogsApi;
