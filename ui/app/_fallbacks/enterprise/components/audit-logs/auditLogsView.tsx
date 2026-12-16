import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useDebouncedValue } from "@/hooks/useDebounce";
import type { AuditLogEntry, GetAuditLogsParams } from "@/lib/store";
import { useGetAuditLogFilterOptionsQuery, useGetAuditLogsQuery } from "@/lib/store";
import { getLocale } from "@/lib/i18n";
import { getApiBaseUrl } from "@/lib/utils/port";
import { formatRelativePast } from "@/lib/utils/mcpCredential";
import { ChevronDown, ChevronRight, Download, RefreshCw, ScrollText, Search } from "lucide-react";
import { Fragment, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";

const PAGE_SIZES = [25, 50, 100];
const ALL = "__all__";

type SortBy = NonNullable<GetAuditLogsParams["sort_by"]>;

function formatTimestamp(iso: string): string {
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return iso;
	return d.toLocaleString(getLocale(), { dateStyle: "medium", timeStyle: "medium" });
}

function statusVariant(status: string): "success" | "destructive" | "warning" | "outline" {
	if (status === "success") return "success";
	if (status === "error") return "destructive";
	if (status === "denied") return "warning";
	return "outline";
}

function pretty(value: unknown): string {
	if (value === undefined || value === null) return "";
	try {
		return JSON.stringify(value, null, 2);
	} catch {
		return String(value);
	}
}

function DetailsBlock({ entry }: { entry: AuditLogEntry }) {
	const { t } = useTranslation("governance");
	const details = entry.details ?? {};
	const { before, after, ...rest } = details;
	const hasDetails = Object.keys(details).length > 0;
	return (
		<div className="space-y-3 py-2">
			<div className="grid gap-3 text-xs sm:grid-cols-3">
				<div>
					<div className="text-muted-foreground">{t("auditLogs.details.id")}</div>
					<div className="font-mono">{entry.id}</div>
				</div>
				<div>
					<div className="text-muted-foreground">{t("auditLogs.details.actorType")}</div>
					<div className="font-mono">{entry.actor_type || "-"}</div>
				</div>
				<div>
					<div className="text-muted-foreground">{t("auditLogs.details.ip")}</div>
					<div className="font-mono">{entry.ip || "-"}</div>
				</div>
				{entry.method || entry.path ? (
					<div className="sm:col-span-2">
						<div className="text-muted-foreground">{t("auditLogs.details.request")}</div>
						<div className="font-mono break-all">
							{entry.method} {entry.path}
							{entry.status_code ? ` → ${entry.status_code}` : ""}
						</div>
					</div>
				) : null}
				{entry.resource_id ? (
					<div>
						<div className="text-muted-foreground">{t("auditLogs.details.resourceId")}</div>
						<div className="font-mono break-all">{entry.resource_id}</div>
					</div>
				) : null}
				{entry.user_agent ? (
					<div className="sm:col-span-3">
						<div className="text-muted-foreground">{t("auditLogs.details.userAgent")}</div>
						<div className="font-mono break-all">{entry.user_agent}</div>
					</div>
				) : null}
			</div>
			{hasDetails ? (
				<div className="space-y-2">
					{before !== undefined ? (
						<div>
							<div className="text-muted-foreground mb-1 text-xs">{t("auditLogs.details.before")}</div>
							<pre className="bg-muted max-h-64 overflow-auto rounded-md p-2 font-mono text-xs">{pretty(before)}</pre>
						</div>
					) : null}
					{after !== undefined ? (
						<div>
							<div className="text-muted-foreground mb-1 text-xs">{t("auditLogs.details.after")}</div>
							<pre className="bg-muted max-h-64 overflow-auto rounded-md p-2 font-mono text-xs">{pretty(after)}</pre>
						</div>
					) : null}
					{Object.keys(rest).length > 0 ? (
						<div>
							<div className="text-muted-foreground mb-1 text-xs">{t("auditLogs.details.metadata")}</div>
							<pre className="bg-muted max-h-64 overflow-auto rounded-md p-2 font-mono text-xs">{pretty(rest)}</pre>
						</div>
					) : null}
				</div>
			) : (
				<div className="text-muted-foreground text-xs">{t("auditLogs.details.none")}</div>
			)}
		</div>
	);
}

function FilterSelect({
	value,
	onChange,
	placeholder,
	allLabel,
	options,
	testId,
}: {
	value: string;
	onChange: (v: string) => void;
	placeholder: string;
	allLabel: string;
	options: string[];
	testId: string;
}) {
	return (
		<Select value={value || ALL} onValueChange={(v) => onChange(v === ALL ? "" : v)}>
			<SelectTrigger size="sm" className="w-[160px]" data-testid={testId}>
				<SelectValue placeholder={placeholder} />
			</SelectTrigger>
			<SelectContent>
				<SelectItem value={ALL}>{allLabel}</SelectItem>
				{options.map((o) => (
					<SelectItem key={o} value={o}>
						{o}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	);
}

export default function AuditLogsView() {
	const { t } = useTranslation("governance");
	const [qInput, setQInput] = useState("");
	const debouncedQ = useDebouncedValue(qInput, 300) as string;
	const [actor, setActor] = useState("");
	const [action, setAction] = useState("");
	const [resourceType, setResourceType] = useState("");
	const [status, setStatus] = useState("");
	const [range, setRange] = useState<string>("");
	const [limit, setLimit] = useState(50);
	const [offset, setOffset] = useState(0);
	const [sortBy, setSortBy] = useState<SortBy>("timestamp");
	const [order, setOrder] = useState<"asc" | "desc">("desc");
	const [expanded, setExpanded] = useState<number | null>(null);

	const { startTime, endTime } = useMemo(() => {
		if (!range) return { startTime: undefined as string | undefined, endTime: undefined as string | undefined };
		const now = Date.now();
		const hours: Record<string, number> = { "1h": 1, "24h": 24, "7d": 24 * 7, "30d": 24 * 30, "90d": 24 * 90 };
		const h = hours[range];
		if (!h) return { startTime: undefined, endTime: undefined };
		return { startTime: new Date(now - h * 3600 * 1000).toISOString(), endTime: new Date(now).toISOString() };
	}, [range]);

	const params: GetAuditLogsParams = {
		q: debouncedQ || undefined,
		actor: actor || undefined,
		action: action || undefined,
		resource_type: resourceType || undefined,
		status: status || undefined,
		start_time: startTime,
		end_time: endTime,
		limit,
		offset,
		sort_by: sortBy,
		order,
	};

	const { data, isLoading, isFetching, refetch, isError } = useGetAuditLogsQuery(params, { pollingInterval: 15000 });
	const { data: filterOptions } = useGetAuditLogFilterOptionsQuery();
	const logs = data?.logs ?? [];
	const total = data?.total_count ?? 0;
	const pageStart = total === 0 ? 0 : offset + 1;
	const pageEnd = Math.min(offset + limit, total);

	const resetPage = () => setOffset(0);

	const onSort = (col: SortBy) => {
		if (sortBy === col) {
			setOrder(order === "desc" ? "asc" : "desc");
		} else {
			setSortBy(col);
			setOrder("desc");
		}
		resetPage();
	};

	const onExport = () => {
		const sp = new URLSearchParams();
		if (debouncedQ) sp.set("q", debouncedQ);
		if (actor) sp.set("actor", actor);
		if (action) sp.set("action", action);
		if (resourceType) sp.set("resource_type", resourceType);
		if (status) sp.set("status", status);
		if (startTime) sp.set("start_time", startTime);
		if (endTime) sp.set("end_time", endTime);
		const url = `${getApiBaseUrl()}/audit-logs/export?${sp.toString()}`;
		const a = document.createElement("a");
		a.href = url;
		a.rel = "noopener";
		document.body.appendChild(a);
		a.click();
		a.remove();
	};

	const clearFilters = () => {
		setQInput("");
		setActor("");
		setAction("");
		setResourceType("");
		setStatus("");
		setRange("");
		resetPage();
	};

	const hasActiveFilters = Boolean(qInput || actor || action || resourceType || status || range);

	const sortIndicator = (col: SortBy) => (sortBy === col ? (order === "asc" ? " ↑" : " ↓") : "");

	const columns: { key: SortBy | null; label: string; className?: string }[] = [
		{ key: "timestamp", label: t("auditLogs.columns.time"), className: "w-[190px]" },
		{ key: "actor", label: t("auditLogs.columns.actor"), className: "w-[140px]" },
		{ key: "action", label: t("auditLogs.columns.action") },
		{ key: "resource_type", label: t("auditLogs.columns.resource"), className: "w-[220px]" },
		{ key: "status", label: t("auditLogs.columns.status"), className: "w-[100px]" },
	];

	return (
		<div className="flex h-full w-full flex-col gap-3 p-4" data-testid="audit-logs-view">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex items-center gap-2">
					<ScrollText className="text-muted-foreground size-5" />
					<div>
						<h1 className="text-lg font-semibold">{t("auditLogs.title")}</h1>
						<p className="text-muted-foreground text-xs">{t("auditLogs.subtitle")}</p>
					</div>
				</div>
				<div className="flex items-center gap-2">
					<Button size="sm" variant="outline" onClick={() => refetch()} disabled={isFetching} data-testid="audit-logs-refresh">
						<RefreshCw className={`size-3.5 ${isFetching ? "animate-spin" : ""}`} />
						{t("auditLogs.refresh")}
					</Button>
					<Button size="sm" variant="outline" onClick={onExport} disabled={total === 0} data-testid="audit-logs-export">
						<Download className="size-3.5" />
						{t("auditLogs.export")}
					</Button>
				</div>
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
							placeholder={t("auditLogs.filters.searchPlaceholder")}
							className="h-8 pl-8"
							data-testid="audit-logs-search"
						/>
					</div>
					<FilterSelect
						value={actor}
						onChange={(v) => {
							setActor(v);
							resetPage();
						}}
						placeholder={t("auditLogs.filters.actor")}
						allLabel={t("auditLogs.filters.allActors")}
						options={filterOptions?.actors ?? []}
						testId="audit-logs-filter-actor"
					/>
					<FilterSelect
						value={action}
						onChange={(v) => {
							setAction(v);
							resetPage();
						}}
						placeholder={t("auditLogs.filters.action")}
						allLabel={t("auditLogs.filters.allActions")}
						options={filterOptions?.actions ?? []}
						testId="audit-logs-filter-action"
					/>
					<FilterSelect
						value={resourceType}
						onChange={(v) => {
							setResourceType(v);
							resetPage();
						}}
						placeholder={t("auditLogs.filters.resource")}
						allLabel={t("auditLogs.filters.allResources")}
						options={filterOptions?.resource_types ?? []}
						testId="audit-logs-filter-resource"
					/>
					<Select
						value={status || ALL}
						onValueChange={(v) => {
							setStatus(v === ALL ? "" : v);
							resetPage();
						}}
					>
						<SelectTrigger size="sm" className="w-[130px]" data-testid="audit-logs-filter-status">
							<SelectValue placeholder={t("auditLogs.filters.status")} />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value={ALL}>{t("auditLogs.filters.allStatuses")}</SelectItem>
							{(filterOptions?.statuses?.length ? filterOptions.statuses : ["success", "denied", "error"]).map((s) => (
								<SelectItem key={s} value={s}>
									{t(`auditLogs.status.${s}`, { defaultValue: s })}
								</SelectItem>
							))}
						</SelectContent>
					</Select>
					<Select
						value={range || ALL}
						onValueChange={(v) => {
							setRange(v === ALL ? "" : v);
							resetPage();
						}}
					>
						<SelectTrigger size="sm" className="w-[130px]" data-testid="audit-logs-filter-range">
							<SelectValue placeholder={t("auditLogs.filters.range")} />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value={ALL}>{t("auditLogs.range.all")}</SelectItem>
							<SelectItem value="1h">{t("auditLogs.range.h1")}</SelectItem>
							<SelectItem value="24h">{t("auditLogs.range.h24")}</SelectItem>
							<SelectItem value="7d">{t("auditLogs.range.d7")}</SelectItem>
							<SelectItem value="30d">{t("auditLogs.range.d30")}</SelectItem>
							<SelectItem value="90d">{t("auditLogs.range.d90")}</SelectItem>
						</SelectContent>
					</Select>
					{hasActiveFilters ? (
						<Button size="sm" variant="ghost" className="h-8" onClick={clearFilters} data-testid="audit-logs-clear">
							{t("auditLogs.filters.clear")}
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
					<div className="text-destructive p-8 text-center text-sm">{t("auditLogs.errorLoad")}</div>
				) : logs.length === 0 ? (
					<div className="text-muted-foreground p-8 text-center text-sm">
						{hasActiveFilters ? t("auditLogs.emptyFiltered") : t("auditLogs.empty")}
					</div>
				) : (
					<div className="h-full overflow-auto">
						<Table>
							<TableHeader className="sticky top-0 z-10">
								<TableRow>
									<TableHead className="w-[36px]" />
									{columns.map((c) => (
										<TableHead key={c.label} className={c.className}>
											{c.key ? (
												<button
													type="button"
													className="hover:text-foreground inline-flex items-center gap-1"
													onClick={() => onSort(c.key!)}
												>
													{c.label}
													{sortIndicator(c.key)}
												</button>
											) : (
												c.label
											)}
										</TableHead>
									))}
								</TableRow>
							</TableHeader>
							<TableBody>
								{logs.map((entry) => {
									const isOpen = expanded === entry.id;
									return (
										<Fragment key={entry.id}>
											<TableRow
												className="cursor-pointer"
												onClick={() => setExpanded(isOpen ? null : entry.id)}
												data-testid={`audit-log-row-${entry.id}`}
											>
												<TableCell className="pr-0">
													{isOpen ? (
														<ChevronDown className="text-muted-foreground size-4" />
													) : (
														<ChevronRight className="text-muted-foreground size-4" />
													)}
												</TableCell>
												<TableCell title={formatTimestamp(entry.timestamp)}>
													<div className="text-xs">{formatRelativePast(entry.timestamp)}</div>
													<div className="text-muted-foreground text-[11px]">{formatTimestamp(entry.timestamp)}</div>
												</TableCell>
												<TableCell className="max-w-[160px] truncate" title={entry.actor}>
													<span>{entry.actor}</span>
												</TableCell>
												<TableCell>
													<span className="bg-muted rounded px-1.5 py-0.5 font-mono text-xs">{entry.action}</span>
												</TableCell>
												<TableCell className="max-w-[260px] truncate" title={entry.resource_name || entry.resource_id}>
													<span className="text-muted-foreground mr-1 text-xs">{entry.resource_type}</span>
													{entry.resource_name || entry.resource_id ? (
														<span className="text-xs">{entry.resource_name || entry.resource_id}</span>
													) : null}
												</TableCell>
												<TableCell>
													<Badge variant={statusVariant(entry.status)} className="text-[11px]">
														{t(`auditLogs.status.${entry.status}`, { defaultValue: entry.status })}
													</Badge>
												</TableCell>
											</TableRow>
											{isOpen ? (
												<TableRow className="bg-muted/20 hover:bg-muted/20">
													<TableCell colSpan={columns.length + 1} className="whitespace-normal">
														<DetailsBlock entry={entry} />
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
				<div className="text-muted-foreground" data-testid="audit-logs-range">
					{total > 0 ? t("auditLogs.pagination.showing", { from: pageStart, to: pageEnd, total }) : t("auditLogs.pagination.none")}
				</div>
				<div className="flex items-center gap-2">
					<Select
						value={String(limit)}
						onValueChange={(v) => {
							setLimit(Number(v));
							resetPage();
						}}
					>
						<SelectTrigger size="sm" className="h-8 w-[110px]">
							<SelectValue />
						</SelectTrigger>
						<SelectContent>
							{PAGE_SIZES.map((s) => (
								<SelectItem key={s} value={String(s)}>
									{t("auditLogs.pagination.perPage", { count: s })}
								</SelectItem>
							))}
						</SelectContent>
					</Select>
					<Button
						size="sm"
						variant="outline"
						className="h-8"
						disabled={offset <= 0}
						onClick={() => setOffset(Math.max(0, offset - limit))}
						data-testid="audit-logs-prev"
					>
						{t("auditLogs.pagination.prev")}
					</Button>
					<Button
						size="sm"
						variant="outline"
						className="h-8"
						disabled={offset + limit >= total}
						onClick={() => setOffset(offset + limit)}
						data-testid="audit-logs-next"
					>
						{t("auditLogs.pagination.next")}
					</Button>
				</div>
			</div>
		</div>
	);
}
