import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useGetLogsHistogramQuery, useGetLogsModelHistogramQuery, useGetLogsStatsQuery, useGetVirtualKeysQuery } from "@/lib/store";
import type { LogFilters } from "@/lib/types/logs";
import { Link } from "@tanstack/react-router";
import { Activity, AlertTriangle, CheckCircle2, Coins, Cpu, KeyRound, RefreshCw, XCircle } from "lucide-react";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";

const RANGES = [
	{ id: "24h", hours: 24 },
	{ id: "7d", hours: 24 * 7 },
	{ id: "30d", hours: 24 * 30 },
] as const;

type RangeId = (typeof RANGES)[number]["id"];

function formatNumber(n: number): string {
	return new Intl.NumberFormat(undefined, { maximumFractionDigits: 0 }).format(n || 0);
}

function formatMoney(n: number): string {
	const v = n || 0;
	return `$${v.toFixed(v !== 0 && Math.abs(v) < 0.01 ? 4 : 2)}`;
}

function formatPct(n: number): string {
	return `${(n || 0).toFixed(1)}%`;
}

function StatCard({
	title,
	value,
	sub,
	icon,
	loading,
}: {
	title: string;
	value: string;
	sub?: string;
	icon: React.ReactNode;
	loading: boolean;
}) {
	return (
		<Card>
			<CardContent className="flex items-start justify-between gap-3 p-4">
				<div className="space-y-1">
					<div className="text-muted-foreground text-xs">{title}</div>
					{loading ? <Skeleton className="h-7 w-24" /> : <div className="text-2xl font-semibold tabular-nums">{value}</div>}
					{sub ? <div className="text-muted-foreground text-xs">{sub}</div> : null}
				</div>
				<div className="text-muted-foreground rounded-md bg-muted/50 p-2">{icon}</div>
			</CardContent>
		</Card>
	);
}

export default function HomeView() {
	const { t } = useTranslation("shell");
	const [range, setRange] = useState<RangeId>("24h");
	const [refreshing, setRefreshing] = useState(false);

	const filters: LogFilters = useMemo(() => {
		const hours = RANGES.find((r) => r.id === range)?.hours ?? 24;
		const now = new Date();
		return {
			start_time: new Date(now.getTime() - hours * 3600 * 1000).toISOString(),
			end_time: now.toISOString(),
		};
	}, [range]);

	const statsQuery = useGetLogsStatsQuery({ filters }, { pollingInterval: 30000 });
	const histQuery = useGetLogsHistogramQuery({ filters }, { pollingInterval: 30000 });
	const modelsQuery = useGetLogsModelHistogramQuery({ filters }, { pollingInterval: 30000 });
	const vkQuery = useGetVirtualKeysQuery({ limit: 1 }, { pollingInterval: 30000 });

	const stats = statsQuery.data;
	const loading = statsQuery.isLoading;

	const buckets = histQuery.data?.buckets ?? [];
	const successSeries = buckets.map((b) => b.success);
	const errorSeries = buckets.map((b) => b.error);
	const peak = Math.max(1, ...successSeries, ...errorSeries);
	const points = (series: number[]) =>
		series
			.map((v, i) => {
				const x = (i / Math.max(1, series.length - 1)) * 100;
				const y = 40 - (v / peak) * 38;
				return `${x.toFixed(2)},${y.toFixed(2)}`;
			})
			.join(" ");

	const models = useMemo(() => {
		const agg: Record<string, { total: number; error: number }> = {};
		for (const b of modelsQuery.data?.buckets ?? []) {
			for (const [name, st] of Object.entries(b.by_model ?? {})) {
				agg[name] = agg[name] || { total: 0, error: 0 };
				agg[name].total += st.total ?? 0;
				agg[name].error += st.error ?? 0;
			}
		}
		return Object.entries(agg)
			.map(([model, v]) => ({ model, ...v }))
			.sort((a, b) => b.total - a.total)
			.slice(0, 6);
	}, [modelsQuery.data]);
	const successRate = stats?.success_rate ?? 0;
	const errorCount = stats ? Math.max(0, stats.total_requests - Math.round((stats.user_facing_success_rate ?? successRate) * stats.total_requests / 100)) : 0;
	const vkTotal = vkQuery.data?.total_count ?? 0;

	const onRefresh = () => {
		setRefreshing(true);
		Promise.all([statsQuery.refetch(), histQuery.refetch(), modelsQuery.refetch(), vkQuery.refetch()]).finally(() => setRefreshing(false));
	};

	return (
		<div className="mx-auto w-full max-w-6xl space-y-6" data-testid="home-dashboard">
			<div className="flex flex-wrap items-center justify-between gap-3">
				<div>
					<h1 className="text-2xl font-semibold">{t("home.title")}</h1>
					<p className="text-muted-foreground text-sm">{t("home.subtitle")}</p>
				</div>
				<div className="flex items-center gap-2">
					<div className="flex rounded-md border p-0.5">
						{RANGES.map((r) => (
							<Button
								key={r.id}
								size="sm"
								variant={range === r.id ? "secondary" : "ghost"}
								className="h-7 px-2.5"
								onClick={() => setRange(r.id)}
							>
								{t(`home.range.${r.id}`)}
							</Button>
						))}
					</div>
					<Button size="sm" variant="outline" onClick={onRefresh} disabled={refreshing}>
						<RefreshCw className={`size-3.5 ${refreshing ? "animate-spin" : ""}`} />
						{t("home.refresh")}
					</Button>
				</div>
			</div>

			<div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
				<StatCard
					title={t("home.stats.requests")}
					value={formatNumber(stats?.total_requests ?? 0)}
					sub={t("home.stats.requestsSub", { count: formatNumber(stats?.user_facing_total_requests ?? 0) })}
					icon={<Activity className="size-4" />}
					loading={loading}
				/>
				<StatCard
					title={t("home.stats.successRate")}
					value={formatPct(successRate)}
					sub={t("home.stats.errorsSub", { count: formatNumber(errorCount) })}
					icon={successRate >= 99 || stats?.total_requests === 0 ? <CheckCircle2 className="size-4" /> : <AlertTriangle className="size-4" />}
					loading={loading}
				/>
				<StatCard
					title={t("home.stats.tokens")}
					value={formatNumber(stats?.total_tokens ?? 0)}
					sub={t("home.stats.tokensSub", {
						in: formatNumber(stats?.prompt_tokens ?? 0),
						out: formatNumber(stats?.completion_tokens ?? 0),
					})}
					icon={<Cpu className="size-4" />}
					loading={loading}
				/>
				<StatCard
					title={t("home.stats.cost")}
					value={formatMoney(stats?.total_cost ?? 0)}
					sub={t("home.stats.latencySub", { ms: Math.round(stats?.average_latency ?? 0) })}
					icon={<Coins className="size-4" />}
					loading={loading}
				/>
			</div>

			<div className="grid gap-4 lg:grid-cols-3">
				<Card className="lg:col-span-2">
					<CardHeader className="pb-2">
						<CardTitle className="text-sm font-medium">{t("home.trafficTitle")}</CardTitle>
					</CardHeader>
					<CardContent>
						{loading ? (
							<Skeleton className="h-40 w-full" />
						) : buckets.length === 0 ? (
							<div className="text-muted-foreground flex h-40 items-center justify-center text-sm">{t("home.noTraffic")}</div>
						) : (
							<>
								<svg viewBox="0 0 100 40" preserveAspectRatio="none" className="h-40 w-full overflow-visible">
									<polyline points={points(successSeries)} fill="none" stroke="rgb(16 185 129)" strokeWidth="0.6" vectorEffect="non-scaling-stroke" />
									<polyline points={points(errorSeries)} fill="none" stroke="rgb(239 68 68)" strokeWidth="0.6" vectorEffect="non-scaling-stroke" />
								</svg>
								<div className="text-muted-foreground mt-2 flex items-center gap-4 text-xs">
									<span className="flex items-center gap-1"><span className="size-2 rounded-full bg-emerald-500" />{t("home.success")}</span>
									<span className="flex items-center gap-1"><span className="size-2 rounded-full bg-red-500" />{t("home.errors")}</span>
								</div>
							</>
						)}
					</CardContent>
				</Card>

				<Card>
					<CardHeader className="flex flex-row items-center justify-between pb-2">
						<CardTitle className="text-sm font-medium">{t("home.keysTitle")}</CardTitle>
						<KeyRound className="text-muted-foreground size-4" />
					</CardHeader>
					<CardContent className="space-y-4">
						<div>
							<div className="text-3xl font-semibold tabular-nums">{formatNumber(vkTotal)}</div>
							<div className="text-muted-foreground text-xs">{t("home.keysHint")}</div>
						</div>
						<div className="flex flex-wrap gap-2">
							<Button asChild size="sm" variant="outline" className="h-7 text-xs">
								<Link to="/workspace/governance/virtual-keys">{t("home.openVirtualKeys")}</Link>
							</Button>
							<Button asChild size="sm" variant="ghost" className="h-7 text-xs">
								<Link to="/workspace/logs">{t("home.openLogs")}</Link>
							</Button>
						</div>
						{!loading && errorCount > 0 && (
							<div className="text-muted-foreground flex items-center gap-2 text-xs">
								<XCircle className="size-3.5 text-red-500" />
								{t("home.stats.errorsSub", { count: formatNumber(errorCount) })}
							</div>
						)}
					</CardContent>
				</Card>
			</div>

			<Card>
				<CardHeader className="pb-2">
					<CardTitle className="text-sm font-medium">{t("home.topModelsTitle")}</CardTitle>
				</CardHeader>
				<CardContent>
					{loading ? (
						<Skeleton className="h-24 w-full" />
					) : models.length === 0 ? (
						<div className="text-muted-foreground py-6 text-center text-sm">{t("home.noModels")}</div>
					) : (
						<div className="space-y-2">
							{models.map((m) => {
								const total = m.total;
								const err = m.error;
								const max = Math.max(1, ...models.map((x) => x.total));
								return (
									<div key={m.model} className="flex items-center gap-3">
										<div className="w-56 truncate font-mono text-sm">{m.model}</div>
										<div className="bg-muted h-2 flex-1 overflow-hidden rounded-full">
											<div className="h-full rounded-full bg-primary/70" style={{ width: `${(total / max) * 100}%` }} />
										</div>
										<div className="w-20 text-right text-xs tabular-nums">{formatNumber(total)}</div>
										{err > 0 ? (
											<Badge variant="destructive" className="text-[10px]">{t("home.errBadge", { count: formatNumber(err) })}</Badge>
										) : (
											<span className="w-12" />
										)}
									</div>
								);
							})}
						</div>
					)}
				</CardContent>
			</Card>
		</div>
	);
}
