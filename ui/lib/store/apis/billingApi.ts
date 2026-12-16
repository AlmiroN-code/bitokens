import { baseApi } from "./baseApi";

export interface Redemption {
	id: string;
	code: string;
	amount: number;
	status: "active" | "used" | "expired";
	redeemed_by?: string;
	redeemed_at?: string;
	expires_at?: string;
	note?: string;
	created_at: string;
}

export interface TopUp {
	id: string;
	customer_id: string;
	amount: number;
	method: "manual" | "redemption" | "subscription";
	redemption_id?: string;
	note?: string;
	created_at: string;
}

export interface SubscriptionPlan {
	id: string;
	name: string;
	amount: number;
	period: "day" | "month" | "year";
	quota_amount: number;
	enabled: boolean;
	created_at: string;
}

export interface SubscriptionOrder {
	id: string;
	customer_id: string;
	plan_id: string;
	status: "pending" | "active" | "expired";
	started_at?: string;
	expires_at?: string;
	created_at: string;
}

export const billingApi = baseApi.injectEndpoints({
	endpoints: (builder) => ({
		getRedemptions: builder.query<Redemption[], void>({
			query: () => ({ url: "/billing/redemptions" }),
			providesTags: ["Billing"],
		}),
		createRedemptions: builder.mutation<Redemption[], { amount: number; count: number; note?: string }>({
			query: (data) => ({ url: "/billing/redemptions", method: "POST", body: data }),
			invalidatesTags: ["Billing"],
		}),
		deleteRedemption: builder.mutation<{ ok: boolean }, string>({
			query: (id) => ({ url: `/billing/redemptions/${id}`, method: "DELETE" }),
			invalidatesTags: ["Billing"],
		}),
		redeem: builder.mutation<Redemption, { code: string; customer_id: string }>({
			query: (data) => ({ url: "/billing/redemptions/redeem", method: "POST", body: data }),
			invalidatesTags: ["Billing"],
		}),
		getTopUps: builder.query<TopUp[], { customer_id?: string } | void>({
			query: (args) => ({ url: "/billing/topups", params: args?.customer_id ? { customer_id: args.customer_id } : undefined }),
			providesTags: ["Billing"],
		}),
		createTopUp: builder.mutation<TopUp, { customer_id: string; amount: number; note?: string }>({
			query: (data) => ({ url: "/billing/topups", method: "POST", body: data }),
			invalidatesTags: ["Billing"],
		}),
		getPlans: builder.query<SubscriptionPlan[], void>({
			query: () => ({ url: "/billing/plans" }),
			providesTags: ["Billing"],
		}),
		createPlan: builder.mutation<SubscriptionPlan, Omit<SubscriptionPlan, "id" | "created_at">>({
			query: (data) => ({ url: "/billing/plans", method: "POST", body: data }),
			invalidatesTags: ["Billing"],
		}),
		deletePlan: builder.mutation<{ ok: boolean }, string>({
			query: (id) => ({ url: `/billing/plans/${id}`, method: "DELETE" }),
			invalidatesTags: ["Billing"],
		}),
		getSubscriptions: builder.query<SubscriptionOrder[], { customer_id?: string } | void>({
			query: (args) => ({ url: "/billing/subscriptions", params: args?.customer_id ? { customer_id: args.customer_id } : undefined }),
			providesTags: ["Billing"],
		}),
		createSubscription: builder.mutation<SubscriptionOrder, { customer_id: string; plan_id: string }>({
			query: (data) => ({ url: "/billing/subscriptions", method: "POST", body: data }),
			invalidatesTags: ["Billing"],
		}),
	}),
});

export const {
	useGetRedemptionsQuery,
	useCreateRedemptionsMutation,
	useDeleteRedemptionMutation,
	useRedeemMutation,
	useGetTopUpsQuery,
	useCreateTopUpMutation,
	useGetPlansQuery,
	useCreatePlanMutation,
	useDeletePlanMutation,
	useGetSubscriptionsQuery,
	useCreateSubscriptionMutation,
} = billingApi;
