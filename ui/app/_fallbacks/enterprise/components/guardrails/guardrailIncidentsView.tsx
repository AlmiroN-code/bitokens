import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { getLocale } from "@/lib/i18n";
import { useGetGuardrailIncidentsQuery } from "@/lib/store";
import { AlertTriangle, RefreshCw } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";

const PAGE_SIZE = 50;

function formatTime(iso?: string | null): string {
	if (!iso) return "-";
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return iso;
	return d.toLocaleString(getLocale(), { dateStyle: "medium", timeStyle: "medium" });
}

export default function GuardrailIncidentsView() {
	const { t } = useTranslation("governance");
	const [phase, setPhase] = useState("");
	const [action, setAction] = useState("");
	const [page, setPage] = useState(0);

	const params = {
		limit: PAGE_SIZE,
		offset: page * PAGE_SIZE,
		...(phase ? { phase } : {}),
		...(action ? { action } : {}),
	};
	const { data, isLoading, isFetching, refetch } = useGetGuardrailIncidentsQuery(params, { pollingInterval: 20000 });

	const incidents = data?.incidents ?? [];
	const total = data?.total_count ?? 0;
	const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

	return (
		<div className="flex w-full flex-col gap-4" data-testid="guardrail-incidents-view">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex items-center gap-2">
					<AlertTriangle className="text-muted-foreground size-5" />
					<div>
						<h1 className="text-lg font-semibold">{t("guardrails.incidents.title")}</h1>
						<p className="text-muted-foreground text-xs">{t("guardrails.incidents.subtitle")}</p>
					</div>
				</div>
				<div className="flex items-center gap-2">
					<Select
						value={phase || "__all__"}
						onValueChange={(v) => {
							setPhase(v === "__all__" ? "" : v);
							setPage(0);
						}}
					>
						<SelectTrigger size="sm" className="w-[150px]">
							<SelectValue placeholder={t("guardrails.incidents.filterPhase")} />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value="__all__">{t("guardrails.incidents.allPhases")}</SelectItem>
							<SelectItem value="input">{t("guardrails.phases.input")}</SelectItem>
							<SelectItem value="output">{t("guardrails.phases.output")}</SelectItem>
						</SelectContent>
					</Select>
					<Select
						value={action || "__all__"}
						onValueChange={(v) => {
							setAction(v === "__all__" ? "" : v);
							setPage(0);
						}}
					>
						<SelectTrigger size="sm" className="w-[150px]">
							<SelectValue placeholder={t("guardrails.incidents.filterAction")} />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value="__all__">{t("guardrails.incidents.allActions")}</SelectItem>
							<SelectItem value="block">{t("guardrails.actions.block")}</SelectItem>
							<SelectItem value="flag">{t("guardrails.actions.flag")}</SelectItem>
						</SelectContent>
					</Select>
					<Button size="sm" variant="outline" onClick={() => refetch()} disabled={isFetching}>
						<RefreshCw className={`size-3.5 ${isFetching ? "animate-spin" : ""}`} />
						{t("guardrails.refresh")}
					</Button>
				</div>
			</div>

			<Card className="overflow-hidden">
				{isLoading ? (
					<div className="space-y-2 p-4">
						{Array.from({ length: 6 }).map((_, i) => (
							<Skeleton key={i} className="h-9 w-full" />
						))}
					</div>
				) : incidents.length === 0 ? (
					<div className="text-muted-foreground p-8 text-center text-sm">{t("guardrails.incidents.empty")}</div>
				) : (
					<div className="overflow-auto">
						<Table>
							<TableHeader>
								<TableRow>
									<TableHead>{t("guardrails.incidents.columns.time")}</TableHead>
									<TableHead>{t("guardrails.incidents.columns.rule")}</TableHead>
									<TableHead>{t("guardrails.incidents.columns.phase")}</TableHead>
									<TableHead>{t("guardrails.incidents.columns.action")}</TableHead>
									<TableHead>{t("guardrails.incidents.columns.target")}</TableHead>
									<TableHead>{t("guardrails.incidents.columns.matched")}</TableHead>
								</TableRow>
							</TableHeader>
							<TableBody>
								{incidents.map((inc) => (
									<TableRow key={inc.id}>
										<TableCell className="text-muted-foreground text-xs whitespace-nowrap">{formatTime(inc.created_at)}</TableCell>
										<TableCell className="text-sm">{inc.rule_name || (inc.rule_id ? `#${inc.rule_id}` : "-")}</TableCell>
										<TableCell>
											<Badge variant={inc.phase === "output" ? "secondary" : "outline"}>{t(`guardrails.phases.${inc.phase}`, { defaultValue: inc.phase })}</Badge>
										</TableCell>
										<TableCell>
											<Badge variant={inc.action === "block" ? "destructive" : "warning"}>{t(`guardrails.actions.${inc.action}`, { defaultValue: inc.action })}</Badge>
										</TableCell>
										<TableCell className="font-mono text-xs">
											{inc.provider || "*"}/{inc.model || "*"}
										</TableCell>
										<TableCell className="max-w-[280px]">
											<code className="bg-muted rounded px-1.5 py-0.5 font-mono text-xs break-all">{inc.matched_text || "-"}</code>
										</TableCell>
									</TableRow>
								))}
							</TableBody>
						</Table>
					</div>
				)}
			</Card>

			{total > PAGE_SIZE ? (
				<div className="flex items-center justify-between text-xs">
					<span className="text-muted-foreground">
						{t("guardrails.pageInfo", { page: page + 1, total: totalPages, count: total })}
					</span>
					<div className="flex gap-2">
						<Button size="sm" variant="outline" disabled={page === 0} onClick={() => setPage((p) => Math.max(0, p - 1))}>
							{t("guardrails.prev")}
						</Button>
						<Button size="sm" variant="outline" disabled={page + 1 >= totalPages} onClick={() => setPage((p) => p + 1)}>
							{t("guardrails.next")}
						</Button>
					</div>
				</div>
			) : null}
		</div>
	);
}
