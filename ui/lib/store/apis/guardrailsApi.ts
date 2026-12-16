import { baseApi } from "./baseApi";

export interface GuardrailRule {
	id: number;
	name: string;
	description: string;
	enabled: boolean;
	phase: "input" | "output";
	action: "block" | "flag";
	pattern: string;
	is_regex: boolean;
	case_sensitive: boolean;
	created_at: string;
	updated_at: string;
}

export interface GuardrailRuleInput {
	name?: string;
	description?: string;
	enabled?: boolean;
	phase?: "input" | "output";
	action?: "block" | "flag";
	pattern?: string;
	is_regex?: boolean;
	case_sensitive?: boolean;
}

export interface GuardrailIncident {
	id: number;
	rule_id?: number;
	rule_name: string;
	phase: string;
	action: string;
	request_id: string;
	provider: string;
	model: string;
	matched_text: string;
	created_at: string;
}

export interface GuardrailIncidentsParams {
	phase?: string;
	action?: string;
	rule_id?: number;
	limit?: number;
	offset?: number;
}

export interface GuardrailStatus {
	plugin_active: boolean;
	rules_total: number;
	rules_enabled: number;
	incidents_total: number;
}

export const guardrailsApi = baseApi.injectEndpoints({
	endpoints: (builder) => ({
		getGuardrailRules: builder.query<{ rules: GuardrailRule[]; total_count: number }, void>({
			query: () => ({ url: "/guardrails/rules" }),
			providesTags: ["GuardrailRules"],
		}),
		createGuardrailRule: builder.mutation<{ rule: GuardrailRule }, GuardrailRuleInput>({
			query: (body) => ({ url: "/guardrails/rules", method: "POST", body }),
			invalidatesTags: ["GuardrailRules", "GuardrailIncidents"],
		}),
		updateGuardrailRule: builder.mutation<{ rule: GuardrailRule }, { id: number } & GuardrailRuleInput>({
			query: ({ id, ...body }) => ({ url: `/guardrails/rules/${id}`, method: "PUT", body }),
			invalidatesTags: ["GuardrailRules", "GuardrailIncidents"],
		}),
		deleteGuardrailRule: builder.mutation<{ status: string; id: number }, number>({
			query: (id) => ({ url: `/guardrails/rules/${id}`, method: "DELETE" }),
			invalidatesTags: ["GuardrailRules", "GuardrailIncidents"],
		}),
		getGuardrailIncidents: builder.query<
			{ incidents: GuardrailIncident[]; total_count: number; limit: number; offset: number },
			GuardrailIncidentsParams | void
		>({
			query: (params) => {
				const out: Record<string, string | number> = {};
				if (params) {
					for (const [k, v] of Object.entries(params)) {
						if (v !== undefined && v !== "") out[k] = v as string | number;
					}
				}
				return { url: "/guardrails/incidents", params: out };
			},
			providesTags: ["GuardrailIncidents"],
		}),
		getGuardrailStatus: builder.query<GuardrailStatus, void>({
			query: () => ({ url: "/guardrails/status" }),
			providesTags: ["GuardrailRules", "GuardrailIncidents"],
		}),
	}),
});

export const {
	useGetGuardrailRulesQuery,
	useCreateGuardrailRuleMutation,
	useUpdateGuardrailRuleMutation,
	useDeleteGuardrailRuleMutation,
	useGetGuardrailIncidentsQuery,
	useGetGuardrailStatusQuery,
} = guardrailsApi;
