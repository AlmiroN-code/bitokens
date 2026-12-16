import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useDebouncedValue } from "@/hooks/useDebounce";
import { getLocale } from "@/lib/i18n";
import { type AlertHistoryParams, useGetAlertHistoryQuery } from "@/lib/store";
import { formatRelativePast } from "@/lib/utils/mcpCredential";
import { ChevronDown, ChevronRight, History, RefreshCw, Search } from "lucide-react";
import { Fragment, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";

const PAGE_SIZES = [25, 50, 100];
const ALL = "__all__";

function formatTimestamp(iso: string): string {
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return iso;
	return d.toLocaleString(getLocale(), { dateStyle: "medium", timeStyle: "medium" });
}

function severityVariant(sev: string): "secondary" | "warning" | "destructive" {
	if (sev === "critical") return "destructive";
	if (sev === "warning") return "warning";
	return "secondary";
}

function statusVariant(status: string): "success" | "destructive" | "warning" | "outline" {
	if (status === "delivered") return "success";
	if (status === "failed") return "destructive";
	return "outline";
}

export default function AlertHistoryView() {
	const { t } = useTranslation("governance");
	const [qInput, setQInput] = useState("");
	const debouncedQ = useDebouncedValue(qInput, 300) as string;
	const [severity, setSeverity] = useState("");
	const [status, setStatus] = useState("");
	const [channelType, setChannelType] = useState("");
	const [range, setRange] = useState("");
	const [limit, setLimit] = useState(50);
	const [offset, setOffset] = useState(0);
	const [expanded, setExpanded] = useState<number | null>(null);

	const { startTime, endTime } = useMemo(() => {
		if (!range) return { startTime: undefined as string | undefined, endTime: undefined as string | undefined };
		const now = Date.now();
		const hours: Record<string, number> = { "1h": 1, "24h": 24, "7d": 24 * 7, "30d": 24 * 30 };
		const h = hours[range];
		if (!h) return { startTime: undefined, endTime: undefined };
		return { startTime: new Date(now - h * 3600 * 1000).toISOString(), endTime: new Date(now).toISOString() };
	}, [range]);

	const params: AlertHistoryParams = {
		q: debouncedQ || undefined,
		severity: severity || undefined,
		status: status || undefined,
		channel_type: channelType || undefined,
		start_time: startTime,
		end_time: endTime,
		limit,
		offset,
	};

	const { data, isLoading, isFetching, refetch, isError } = useGetAlertHistoryQuery(params, { pollingInterval: 15000 });
	const entries = data?.history ?? [];
	const total = data?.total_count ?? 0;
	const pageStart = total === 0 ? 0 : offset + 1;
	const pageEnd = Math.min(offset + limit, total);
	const resetPage = () => setOffset(0);

	const clearFilters = () => {
		setQInput("");
		setSeverity("");
		setStatus("");
		setChannelType("");
		setRange("");
		resetPage();
	};
	const hasActiveFilters = Boolean(qInput || severity || status || channelType || range);

	return (
		<div className="flex h-full w-full flex-col gap-3 p-4" data-testid="alert-history-view">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex items-center gap-2">
					<History className="text-muted-foreground size-5" />
					<div>
						<h1 className="text-lg font-semibold">{t("alerting.history.title")}</h1>
						<p className="text-muted-foreground text-xs">{t("alerting.history.subtitle")}</p>
					</div>
				</div>
				<Button size="sm" variant="outline" onClick={() => refetch()} disabled={isFetching} data-testid="alert-history-refresh">
					<RefreshCw className={`size-3.5 ${isFetching ? "animate-spin" : ""}`} />
					{t("alerting.refresh")}
				</Button>
			</div>

			<Card className="p-3">
				<div className="flex flex-wrap items-center gap-2">
					<div className="relative min-w-[200px] flex-1">
						<Search className="text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2" />
						<Input
							value={qInput}
							onChange={(e) => {
								setQInput(e.target.value);
								resetPage();
							}}
							placeholder={t("alerting.history.searchPlaceholder")}
							className="h-8 pl-8"
							data-testid="alert-history-search"
						/>
					</div>
					<Select value={severity || ALL} onValueChange={(v) => { setSeverity(v === ALL ? "" : v); resetPage(); }}>
						<SelectTrigger size="sm" className="w-[140px]">
							<SelectValue placeholder={t("alerting.columns.severity")} />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value={ALL}>{t("alerting.history.allSeverities")}</SelectItem>
							<SelectItem value="info">{t("alerting.severities.info")}</SelectItem>
							<SelectItem value="warning">{t("alerting.severities.warning")}</SelectItem>
							<SelectItem value="critical">{t("alerting.severities.critical")}</SelectItem>
						</SelectContent>
					</Select>
					<Select value={status || ALL} onValueChange={(v) => { setStatus(v === ALL ? "" : v); resetPage(); }}>
						<SelectTrigger size="sm" className="w-[140px]">
							<SelectValue placeholder={t("alerting.columns.status")} />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value={ALL}>{t("alerting.history.allStatuses")}</SelectItem>
							<SelectItem value="delivered">{t("alerting.historyStatus.delivered")}</SelectItem>
							<SelectItem value="failed">{t("alerting.historyStatus.failed")}</SelectItem>
							<SelectItem value="no_channels">{t("alerting.historyStatus.no_channels")}</SelectItem>
						</SelectContent>
					</Select>
					<Select value={channelType || ALL} onValueChange={(v) => { setChannelType(v === ALL ? "" : v); resetPage(); }}>
						<SelectTrigger size="sm" className="w-[140px]">
							<SelectValue placeholder={t("alerting.columns.type")} />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value={ALL}>{t("alerting.history.allChannels")}</SelectItem>
							{["slack", "discord", "webhook", "email", "pagerduty", "opsgenie", "in_app"].map((c) => (
								<SelectItem key={c} value={c}>
									{t(`alerting.channelTypes.${c}`, { defaultValue: c })}
								</SelectItem>
							))}
						</SelectContent>
					</Select>
					<Select value={range || ALL} onValueChange={(v) => { setRange(v === ALL ? "" : v); resetPage(); }}>
						<SelectTrigger size="sm" className="w-[130px]">
							<SelectValue placeholder={t("alerting.history.range")} />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value={ALL}>{t("alerting.history.rangeAll")}</SelectItem>
							<SelectItem value="1h">{t("alerting.history.range1h")}</SelectItem>
							<SelectItem value="24h">{t("alerting.history.range24h")}</SelectItem>
							<SelectItem value="7d">{t("alerting.history.range7d")}</SelectItem>
							<SelectItem value="30d">{t("alerting.history.range30d")}</SelectItem>
						</SelectContent>
					</Select>
					{hasActiveFilters ? (
						<Button size="sm" variant="ghost" className="h-8" onClick={clearFilters}>
							{t("alerting.history.clear")}
						</Button>
					) : null}
				</div>
			</Card>

			<Card className="min-h-0 flex-1 overflow-hidden">
				{isLoading ? (
					<div className="space-y-2 p-4">
						{Array.from({ length: 8 }).map((_, i) => (
							<Skeleton key={i} className="h-9 w-full" />
						))}
					</div>
				) : isError ? (
					<div className="text-destructive p-8 text-center text-sm">{t("alerting.history.errorLoad")}</div>
				) : entries.length === 0 ? (
					<div className="text-muted-foreground p-8 text-center text-sm">
						{hasActiveFilters ? t("alerting.history.emptyFiltered") : t("alerting.history.empty")}
					</div>
				) : (
					<div className="h-full overflow-auto">
						<Table>
							<TableHeader className="bg-background sticky top-0 z-10">
								<TableRow>
									<TableHead className="w-[36px]" />
									<TableHead className="w-[170px]">{t("alerting.history.time")}</TableHead>
									<TableHead>{t("alerting.columns.rule")}</TableHead>
									<TableHead className="w-[110px]">{t("alerting.columns.severity")}</TableHead>
									<TableHead>{t("alerting.columns.channel")}</TableHead>
									<TableHead className="w-[120px]">{t("alerting.columns.status")}</TableHead>
								</TableRow>
							</TableHeader>
							<TableBody>
								{entries.map((entry) => {
									const isOpen = expanded === entry.id;
									return (
										<Fragment key={entry.id}>
											<TableRow className="cursor-pointer" onClick={() => setExpanded(isOpen ? null : entry.id)} data-testid={`alert-history-row-${entry.id}`}>
												<TableCell className="pr-0">
													{isOpen ? <ChevronDown className="text-muted-foreground size-4" /> : <ChevronRight className="text-muted-foreground size-4" />}
												</TableCell>
												<TableCell title={formatTimestamp(entry.triggered_at)}>
													<div className="text-xs">{formatRelativePast(entry.triggered_at)}</div>
													<div className="text-muted-foreground text-[11px]">{formatTimestamp(entry.triggered_at)}</div>
												</TableCell>
												<TableCell>
													<div className="text-sm font-medium">{entry.title || entry.rule_name}</div>
													<div className="text-muted-foreground max-w-[420px] truncate text-xs">{entry.message}</div>
												</TableCell>
												<TableCell>
													<Badge variant={severityVariant(entry.severity)} className="text-[11px]">
														{t(`alerting.severities.${entry.severity}`, { defaultValue: entry.severity })}
													</Badge>
												</TableCell>
												<TableCell>
													{entry.channel_name ? (
														<span className="text-xs">
															{entry.channel_name}
															<span className="text-muted-foreground ml-1 font-mono">{entry.channel_type}</span>
														</span>
													) : (
														<span className="text-muted-foreground text-xs">-</span>
													)}
												</TableCell>
												<TableCell>
													<Badge variant={statusVariant(entry.status)} className="text-[11px]">
														{t(`alerting.historyStatus.${entry.status}`, { defaultValue: entry.status })}
													</Badge>
												</TableCell>
											</TableRow>
											{isOpen ? (
												<TableRow className="bg-muted/20 hover:bg-muted/20">
													<TableCell colSpan={6} className="whitespace-normal">
														<div className="grid gap-3 py-2 text-xs sm:grid-cols-3">
															<div>
																<div className="text-muted-foreground">{t("alerting.columns.metric")}</div>
																<div className="font-mono">
																	{entry.metric || "-"} {entry.value ?? "-"} / {entry.threshold ?? "-"}
																</div>
															</div>
															<div>
																<div className="text-muted-foreground">{t("alerting.fields.target")}</div>
																<div className="font-mono">
																	{entry.provider || "*"}/{entry.model || "*"}
																</div>
															</div>
															<div>
																<div className="text-muted-foreground">{t("alerting.history.deliveredAt")}</div>
																<div className="font-mono">{entry.delivered_at ? formatTimestamp(entry.delivered_at) : "-"}</div>
															</div>
															{entry.error ? (
																<div className="sm:col-span-3">
																	<div className="text-muted-foreground">{t("alerting.history.error")}</div>
																	<div className="text-destructive break-words font-mono">{entry.error}</div>
																</div>
															) : null}
															<div className="sm:col-span-3">
																<div className="text-muted-foreground mb-1">{t("alerting.history.message")}</div>
																<pre className="bg-muted max-h-64 overflow-auto rounded-md p-2 font-mono text-xs whitespace-pre-wrap">{entry.message}</pre>
															</div>
														</div>
													</TableCell>
												</TableRow>
											) : null}
										</Fragment>
									);
								})}
							</TableBody>
						</Table>
					</div>
				)}
			</Card>

			<div className="flex flex-wrap items-center justify-between gap-2 text-xs">
				<div className="text-muted-foreground">
					{total > 0 ? t("alerting.pagination.showing", { from: pageStart, to: pageEnd, total }) : t("alerting.pagination.none")}
				</div>
				<div className="flex items-center gap-2">
					<Select value={String(limit)} onValueChange={(v) => { setLimit(Number(v)); resetPage(); }}>
						<SelectTrigger size="sm" className="h-8 w-[110px]">
							<SelectValue />
						</SelectTrigger>
						<SelectContent>
							{PAGE_SIZES.map((s) => (
								<SelectItem key={s} value={String(s)}>
									{t("alerting.pagination.perPage", { count: s })}
								</SelectItem>
							))}
						</SelectContent>
					</Select>
					<Button size="sm" variant="outline" className="h-8" disabled={offset <= 0} onClick={() => setOffset(Math.max(0, offset - limit))}>
						{t("alerting.pagination.prev")}
					</Button>
					<Button size="sm" variant="outline" className="h-8" disabled={offset + limit >= total} onClick={() => setOffset(offset + limit)}>
						{t("alerting.pagination.next")}
					</Button>
				</div>
			</div>
		</div>
	);
}
