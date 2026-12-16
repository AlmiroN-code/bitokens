import { baseApi } from "./baseApi";

export interface CircuitBreakerRule {
	id: number;
	name: string;
	provider: string;
	model: string;
	enabled: boolean;
	failure_threshold: number;
	success_threshold: number;
	timeout_seconds: number;
	half_open_max_requests: number;
	window_seconds: number;
	auto_recover: boolean;
	description: string;
	state?: string;
	opened_at?: string;
	retry_after?: string;
	total_requests?: number;
	total_failures?: number;
	total_rejected?: number;
	last_state_change_at?: string;
	created_at: string;
	updated_at: string;
}

export interface CircuitBreakerRuleInput {
	name?: string;
	provider?: string;
	model?: string;
	enabled?: boolean;
	failure_threshold?: number;
	success_threshold?: number;
	timeout_seconds?: number;
	half_open_max_requests?: number;
	window_seconds?: number;
	auto_recover?: boolean;
	description?: string;
}

export interface CircuitBreakerState {
	rule_id: number;
	provider: string;
	model: string;
	state: string;
	opened_at?: string;
	retry_after?: string;
	last_failure_at?: string;
	last_success_at?: string;
	last_error?: string;
	total_requests?: number;
	total_failures?: number;
	total_rejected?: number;
}

export interface CircuitBreakerEvent {
	id: number;
	rule_id: number;
	rule_name?: string;
	provider: string;
	model: string;
	from_state: string;
	to_state: string;
	reason: string;
	error_message: string;
	timestamp: string;
}

export interface CircuitBreakerEventsParams {
	provider?: string;
	model?: string;
	to_state?: string;
	rule_id?: number;
	start_time?: string;
	end_time?: string;
	limit?: number;
	offset?: number;
}

export const circuitBreakerApi = baseApi.injectEndpoints({
	endpoints: (builder) => ({
		getCircuitBreakerRules: builder.query<{ rules: CircuitBreakerRule[]; total_count: number }, void>({
			query: () => ({ url: "/circuit-breaker/rules" }),
			providesTags: ["CircuitBreakerPolicies"],
		}),
		getCircuitBreakerRule: builder.query<{ rule: CircuitBreakerRule }, number>({
			query: (id) => ({ url: `/circuit-breaker/rules/${id}` }),
			providesTags: ["CircuitBreakerPolicies"],
		}),
		createCircuitBreakerRule: builder.mutation<{ rule: CircuitBreakerRule }, CircuitBreakerRuleInput>({
			query: (body) => ({ url: "/circuit-breaker/rules", method: "POST", body }),
			invalidatesTags: ["CircuitBreakerPolicies", "CircuitBreakerState"],
		}),
		updateCircuitBreakerRule: builder.mutation<{ rule: CircuitBreakerRule }, { id: number } & CircuitBreakerRuleInput>({
			query: ({ id, ...body }) => ({ url: `/circuit-breaker/rules/${id}`, method: "PUT", body }),
			invalidatesTags: ["CircuitBreakerPolicies", "CircuitBreakerState"],
		}),
		deleteCircuitBreakerRule: builder.mutation<{ status: string; id: number }, number>({
			query: (id) => ({ url: `/circuit-breaker/rules/${id}`, method: "DELETE" }),
			invalidatesTags: ["CircuitBreakerPolicies", "CircuitBreakerState"],
		}),
		resetCircuitBreakerRule: builder.mutation<{ status: string; id: number }, number>({
			query: (id) => ({ url: `/circuit-breaker/rules/${id}/reset`, method: "POST" }),
			invalidatesTags: ["CircuitBreakerPolicies", "CircuitBreakerState"],
		}),
		getCircuitBreakerStates: builder.query<{ states: CircuitBreakerState[]; total_count: number }, void>({
			query: () => ({ url: "/circuit-breaker/states" }),
			providesTags: ["CircuitBreakerState"],
		}),
		getCircuitBreakerEvents: builder.query<{ events: CircuitBreakerEvent[]; total_count: number; limit: number; offset: number }, CircuitBreakerEventsParams | void>({
			query: (params) => {
				const out: Record<string, string | number> = {};
				if (params) {
					for (const [k, v] of Object.entries(params)) {
						if (v !== undefined && v !== "") out[k] = v as string | number;
					}
				}
				return { url: "/circuit-breaker/events", params: out };
			},
			providesTags: ["CircuitBreakerState"],
		}),
		getCircuitBreakerStatus: builder.query<{ plugin_active: boolean; rules_total: number; rules_enabled: number; open_count: number; half_open_count: number }, void>({
			query: () => ({ url: "/circuit-breaker/status" }),
			providesTags: ["CircuitBreakerState"],
		}),
	}),
});

export const {
	useGetCircuitBreakerRulesQuery,
	useGetCircuitBreakerRuleQuery,
	useCreateCircuitBreakerRuleMutation,
	useUpdateCircuitBreakerRuleMutation,
	useDeleteCircuitBreakerRuleMutation,
	useResetCircuitBreakerRuleMutation,
	useGetCircuitBreakerStatesQuery,
	useGetCircuitBreakerEventsQuery,
	useGetCircuitBreakerStatusQuery,
} = circuitBreakerApi;
