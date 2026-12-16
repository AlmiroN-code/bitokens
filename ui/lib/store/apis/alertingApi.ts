import { baseApi } from "./baseApi";

export type AlertChannelType = "slack" | "discord" | "webhook" | "email" | "pagerduty" | "opsgenie";
export type AlertSeverity = "info" | "warning" | "critical";
export type AlertCondition = "gt" | "gte" | "lt" | "lte" | "eq";

export interface AlertChannel {
	id: number;
	name: string;
	type: AlertChannelType;
	enabled: boolean;
	config: Record<string, unknown>;
	min_severity: AlertSeverity;
	last_success_at?: string | null;
	last_failure_at?: string | null;
	last_error?: string;
	created_at: string;
	updated_at: string;
}

export interface AlertChannelInput {
	name: string;
	type: AlertChannelType;
	enabled?: boolean;
	config: Record<string, unknown>;
	min_severity?: AlertSeverity;
}

export interface AlertRule {
	id: number;
	name: string;
	description: string;
	metric: string;
	condition: AlertCondition;
	threshold: number;
	window_seconds: number;
	severity: AlertSeverity;
	enabled: boolean;
	cooldown_seconds: number;
	channel_ids: number[];
	provider: string;
	model: string;
	last_triggered_at?: string | null;
	last_state: string;
	last_value?: number | null;
	created_at: string;
	updated_at: string;
}

export interface AlertRuleInput {
	name?: string;
	description?: string;
	metric?: string;
	condition?: AlertCondition;
	threshold?: number;
	window_seconds?: number;
	severity?: AlertSeverity;
	enabled?: boolean;
	cooldown_seconds?: number;
	channel_ids?: number[];
	provider?: string;
	model?: string;
}

export interface AlertHistoryEntry {
	id: number;
	rule_id?: number | null;
	rule_name: string;
	channel_id?: number | null;
	channel_name: string;
	channel_type: string;
	severity: AlertSeverity;
	status: string;
	metric: string;
	value?: number | null;
	threshold?: number | null;
	title: string;
	message: string;
	provider: string;
	model: string;
	error: string;
	triggered_at: string;
	delivered_at?: string | null;
}

export interface AlertHistoryParams {
	severity?: string;
	status?: string;
	channel_type?: string;
	rule_id?: number;
	q?: string;
	start_time?: string;
	end_time?: string;
	limit?: number;
	offset?: number;
}

export const alertingApi = baseApi.injectEndpoints({
	endpoints: (builder) => ({
		getAlertChannels: builder.query<{ channels: AlertChannel[]; total_count: number }, void>({
			query: () => ({ url: "/alerting/channels" }),
			providesTags: ["AlertChannels"],
		}),
		createAlertChannel: builder.mutation<{ channel: AlertChannel }, AlertChannelInput>({
			query: (body) => ({ url: "/alerting/channels", method: "POST", body }),
			invalidatesTags: ["AlertChannels"],
		}),
		updateAlertChannel: builder.mutation<{ channel: AlertChannel }, { id: number } & Partial<AlertChannelInput>>({
			query: ({ id, ...body }) => ({ url: `/alerting/channels/${id}`, method: "PUT", body }),
			invalidatesTags: ["AlertChannels"],
		}),
		deleteAlertChannel: builder.mutation<{ status: string; id: number }, number>({
			query: (id) => ({ url: `/alerting/channels/${id}`, method: "DELETE" }),
			invalidatesTags: ["AlertChannels"],
		}),
		testAlertChannel: builder.mutation<{ success: boolean; error?: string }, number>({
			query: (id) => ({ url: `/alerting/channels/${id}/test`, method: "POST" }),
			invalidatesTags: ["AlertChannels"],
		}),

		getAlertRules: builder.query<{ rules: AlertRule[]; total_count: number }, void>({
			query: () => ({ url: "/alerting/rules" }),
			providesTags: ["AlertRules"],
		}),
		createAlertRule: builder.mutation<{ rule: AlertRule }, AlertRuleInput>({
			query: (body) => ({ url: "/alerting/rules", method: "POST", body }),
			invalidatesTags: ["AlertRules"],
		}),
		updateAlertRule: builder.mutation<{ rule: AlertRule }, { id: number } & AlertRuleInput>({
			query: ({ id, ...body }) => ({ url: `/alerting/rules/${id}`, method: "PUT", body }),
			invalidatesTags: ["AlertRules"],
		}),
		deleteAlertRule: builder.mutation<{ status: string; id: number }, number>({
			query: (id) => ({ url: `/alerting/rules/${id}`, method: "DELETE" }),
			invalidatesTags: ["AlertRules"],
		}),

		getAlertHistory: builder.query<{ history: AlertHistoryEntry[]; total_count: number; limit: number; offset: number }, AlertHistoryParams | void>({
			query: (params) => {
				const out: Record<string, string | number> = {};
				if (params) {
					for (const [k, v] of Object.entries(params)) {
						if (v !== undefined && v !== "") out[k] = v as string | number;
					}
				}
				return { url: "/alerting/history", params: out };
			},
			providesTags: ["AlertHistory"],
		}),
	}),
});

export const {
	useGetAlertChannelsQuery,
	useCreateAlertChannelMutation,
	useUpdateAlertChannelMutation,
	useDeleteAlertChannelMutation,
	useTestAlertChannelMutation,
	useGetAlertRulesQuery,
	useCreateAlertRuleMutation,
	useUpdateAlertRuleMutation,
	useDeleteAlertRuleMutation,
	useGetAlertHistoryQuery,
} = alertingApi;
