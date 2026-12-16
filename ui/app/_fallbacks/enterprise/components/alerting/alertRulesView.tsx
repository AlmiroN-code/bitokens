import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { getLocale } from "@/lib/i18n";
import {
	type AlertCondition,
	type AlertRule,
	type AlertSeverity,
	getErrorMessage,
	useCreateAlertRuleMutation,
	useDeleteAlertRuleMutation,
	useGetAlertChannelsQuery,
	useGetAlertRulesQuery,
	useUpdateAlertRuleMutation,
} from "@/lib/store";
import { formatRelativePast } from "@/lib/utils/mcpCredential";
import { BellRing, Pencil, Plus, RefreshCw, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

const METRICS = ["error_rate", "error_count", "request_count", "latency_avg_ms", "latency_max_ms", "circuit_breaker_open"];
const CONDITIONS: AlertCondition[] = ["gt", "gte", "lt", "lte", "eq"];
const SEVERITIES: AlertSeverity[] = ["info", "warning", "critical"];

interface RuleForm {
	name: string;
	description: string;
	metric: string;
	condition: AlertCondition;
	threshold: number;
	window_seconds: number;
	severity: AlertSeverity;
	cooldown_seconds: number;
	provider: string;
	model: string;
	enabled: boolean;
	channel_ids: number[];
}

const EMPTY_FORM: RuleForm = {
	name: "",
	description: "",
	metric: "error_rate",
	condition: "gt",
	threshold: 10,
	window_seconds: 60,
	severity: "warning",
	cooldown_seconds: 300,
	provider: "",
	model: "",
	enabled: true,
	channel_ids: [],
};

function toForm(rule?: AlertRule): RuleForm {
	if (!rule) return { ...EMPTY_FORM };
	return {
		name: rule.name,
		description: rule.description ?? "",
		metric: rule.metric,
		condition: rule.condition,
		threshold: rule.threshold,
		window_seconds: rule.window_seconds,
		severity: rule.severity,
		cooldown_seconds: rule.cooldown_seconds,
		provider: rule.provider ?? "",
		model: rule.model ?? "",
		enabled: rule.enabled,
		channel_ids: rule.channel_ids ?? [],
	};
}

function severityVariant(sev: string): "secondary" | "warning" | "destructive" {
	if (sev === "critical") return "destructive";
	if (sev === "warning") return "warning";
	return "secondary";
}

function formatNumber(v: number | null | undefined): string {
	if (v === null || v === undefined) return "-";
	if (Number.isInteger(v)) return String(v);
	return v.toFixed(2);
}

function formatTime(iso?: string | null): string {
	if (!iso) return "-";
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return iso;
	return d.toLocaleString(getLocale(), { dateStyle: "medium", timeStyle: "medium" });
}

export default function AlertRulesView() {
	const { t } = useTranslation("governance");
	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<AlertRule | null>(null);
	const [form, setForm] = useState<RuleForm>({ ...EMPTY_FORM });

	const { data, isLoading, isFetching, refetch } = useGetAlertRulesQuery(undefined, { pollingInterval: 15000 });
	const { data: channelsData } = useGetAlertChannelsQuery();
	const [createRule, { isLoading: creating }] = useCreateAlertRuleMutation();
	const [updateRule, { isLoading: updating }] = useUpdateAlertRuleMutation();
	const [deleteRule] = useDeleteAlertRuleMutation();

	const rules = data?.rules ?? [];
	const channels = channelsData?.channels ?? [];
	const channelName = (id: number) => channels.find((c) => c.id === id)?.name ?? `#${id}`;

	const openCreate = () => {
		setEditing(null);
		setForm({ ...EMPTY_FORM });
		setDialogOpen(true);
	};

	const openEdit = (rule: AlertRule) => {
		setEditing(rule);
		setForm(toForm(rule));
		setDialogOpen(true);
	};

	const setField = <K extends keyof RuleForm>(key: K, value: RuleForm[K]) => setForm((prev) => ({ ...prev, [key]: value }));

	const toggleChannel = (id: number, checked: boolean) => {
		setForm((prev) => ({
			...prev,
			channel_ids: checked ? [...new Set([...prev.channel_ids, id])] : prev.channel_ids.filter((c) => c !== id),
		}));
	};

	const save = async () => {
		if (!form.name.trim()) {
			toast.error(t("alerting.nameRequired"));
			return;
		}
		const payload = {
			...form,
			name: form.name.trim(),
			threshold: Number(form.threshold),
			window_seconds: Number(form.window_seconds),
			cooldown_seconds: Number(form.cooldown_seconds),
		};
		try {
			if (editing) {
				await updateRule({ id: editing.id, ...payload }).unwrap();
				toast.success(t("alerting.rules.ruleUpdated"));
			} else {
				await createRule(payload).unwrap();
				toast.success(t("alerting.rules.ruleCreated"));
			}
			setDialogOpen(false);
		} catch (err) {
			toast.error(t("alerting.saveFailed"), { description: getErrorMessage(err) });
		}
	};

	const remove = async (rule: AlertRule) => {
		if (!window.confirm(t("alerting.rules.confirmDeleteRule", { name: rule.name }))) return;
		try {
			await deleteRule(rule.id).unwrap();
			toast.success(t("alerting.rules.ruleDeleted"));
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const metricLabel = (m: string) => t(`alerting.metrics.${m}`, { defaultValue: m });
	const conditionSymbol = (c: string) => ({ gt: ">", gte: "≥", lt: "<", lte: "≤", eq: "=" })[c] ?? c;

	return (
		<div className="flex h-full w-full flex-col gap-3 p-4" data-testid="alert-rules-view">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex items-center gap-2">
					<BellRing className="text-muted-foreground size-5" />
					<div>
						<h1 className="text-lg font-semibold">{t("alerting.rules.title")}</h1>
						<p className="text-muted-foreground text-xs">{t("alerting.rules.subtitle")}</p>
					</div>
				</div>
				<div className="flex items-center gap-2">
					<Button size="sm" variant="outline" onClick={() => refetch()} disabled={isFetching} data-testid="alert-rules-refresh">
						<RefreshCw className={`size-3.5 ${isFetching ? "animate-spin" : ""}`} />
						{t("alerting.refresh")}
					</Button>
					<Button size="sm" onClick={openCreate} data-testid="alert-rules-create">
						<Plus className="size-4" />
						{t("alerting.rules.add")}
					</Button>
				</div>
			</div>

			<Card className="min-h-0 flex-1 overflow-hidden">
				{isLoading ? (
					<div className="space-y-2 p-4">
						{Array.from({ length: 5 }).map((_, i) => (
							<Skeleton key={i} className="h-9 w-full" />
						))}
					</div>
				) : rules.length === 0 ? (
					<div className="text-muted-foreground p-8 text-center text-sm">{t("alerting.rules.empty")}</div>
				) : (
					<div className="h-full overflow-auto">
						<Table>
							<TableHeader className="bg-background sticky top-0 z-10">
								<TableRow>
									<TableHead>{t("alerting.columns.name")}</TableHead>
									<TableHead>{t("alerting.columns.condition")}</TableHead>
									<TableHead>{t("alerting.columns.severity")}</TableHead>
									<TableHead>{t("alerting.columns.channels")}</TableHead>
									<TableHead>{t("alerting.columns.state")}</TableHead>
									<TableHead>{t("alerting.columns.lastTriggered")}</TableHead>
									<TableHead className="text-right">{t("alerting.columns.actions")}</TableHead>
								</TableRow>
							</TableHeader>
							<TableBody>
								{rules.map((rule) => {
									const alerting = rule.last_state === "alerting";
									return (
										<TableRow key={rule.id} data-testid={`alert-rule-${rule.id}`}>
											<TableCell>
												<div className="flex items-center gap-2">
													<span className="font-medium">{rule.name}</span>
													{!rule.enabled ? <Badge variant="outline">{t("alerting.disabled")}</Badge> : null}
												</div>
												{rule.description ? <div className="text-muted-foreground text-xs">{rule.description}</div> : null}
												{rule.provider || rule.model ? (
													<div className="text-muted-foreground font-mono text-[11px]">
														{rule.provider || "*"}/{rule.model || "*"}
													</div>
												) : null}
											</TableCell>
											<TableCell>
												<div className="font-mono text-xs">
													{metricLabel(rule.metric)} {conditionSymbol(rule.condition)} {rule.threshold}
												</div>
												<div className="text-muted-foreground text-[11px]">
													{t("alerting.ruleWindow", { seconds: rule.window_seconds, cooldown: rule.cooldown_seconds })}
												</div>
											</TableCell>
											<TableCell>
												<Badge variant={severityVariant(rule.severity)} className="text-[11px]">
													{t(`alerting.severities.${rule.severity}`, { defaultValue: rule.severity })}
												</Badge>
											</TableCell>
											<TableCell>
												{(rule.channel_ids ?? []).length === 0 ? (
													<span className="text-muted-foreground text-xs">{t("alerting.inAppOnly")}</span>
												) : (
													<div className="flex flex-wrap gap-1">
														{rule.channel_ids.map((id) => (
															<span key={id} className="bg-muted rounded px-1.5 py-0.5 text-[11px]">
																{channelName(id)}
															</span>
														))}
													</div>
												)}
											</TableCell>
											<TableCell>
												<Badge variant={alerting ? "destructive" : "success"} className="text-[11px]">
													{alerting ? t("alerting.state.alerting") : t("alerting.state.ok")}
												</Badge>
												{rule.last_value !== null && rule.last_value !== undefined ? (
													<div className="text-muted-foreground mt-1 font-mono text-[11px]">{formatNumber(rule.last_value)}</div>
												) : null}
											</TableCell>
											<TableCell className="text-muted-foreground text-xs" title={formatTime(rule.last_triggered_at)}>
												{rule.last_triggered_at ? formatRelativePast(rule.last_triggered_at) : "-"}
											</TableCell>
											<TableCell className="text-right">
												<div className="flex justify-end gap-1">
													<Button size="icon" variant="ghost" className="size-7" title={t("alerting.edit")} onClick={() => openEdit(rule)}>
														<Pencil className="size-3.5" />
													</Button>
													<Button size="icon" variant="ghost" className="size-7" title={t("alerting.delete")} onClick={() => remove(rule)}>
														<Trash2 className="size-3.5" />
													</Button>
												</div>
											</TableCell>
										</TableRow>
									);
								})}
							</TableBody>
						</Table>
					</div>
				)}
			</Card>

			<Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
				<DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
					<DialogHeader>
						<DialogTitle>{editing ? t("alerting.rules.edit") : t("alerting.rules.add")}</DialogTitle>
						<DialogDescription>{t("alerting.rules.dialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="grid gap-3 sm:grid-cols-2">
						<div className="space-y-1 sm:col-span-2">
							<Label htmlFor="rule-name" className="text-xs">
								{t("alerting.fields.name")}
							</Label>
							<Input id="rule-name" value={form.name} onChange={(e) => setField("name", e.target.value)} placeholder="High error rate" />
						</div>
						<div className="space-y-1 sm:col-span-2">
							<Label htmlFor="rule-desc" className="text-xs">
								{t("alerting.fields.description")}
							</Label>
							<Textarea id="rule-desc" rows={2} value={form.description} onChange={(e) => setField("description", e.target.value)} />
						</div>
						<div className="space-y-1">
							<Label className="text-xs">{t("alerting.fields.metric")}</Label>
							<Select value={form.metric} onValueChange={(v) => setField("metric", v)}>
								<SelectTrigger>
									<SelectValue />
								</SelectTrigger>
								<SelectContent>
									{METRICS.map((m) => (
										<SelectItem key={m} value={m}>
											{metricLabel(m)}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</div>
						<div className="grid grid-cols-2 gap-2">
							<div className="space-y-1">
								<Label className="text-xs">{t("alerting.fields.condition")}</Label>
								<Select value={form.condition} onValueChange={(v) => setField("condition", v as AlertCondition)}>
									<SelectTrigger>
										<SelectValue />
									</SelectTrigger>
									<SelectContent>
										{CONDITIONS.map((c) => (
											<SelectItem key={c} value={c}>
												{conditionSymbol(c)} {t(`alerting.conditions.${c}`, { defaultValue: c })}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</div>
							<div className="space-y-1">
								<Label htmlFor="rule-threshold" className="text-xs">
									{t("alerting.fields.threshold")}
								</Label>
								<Input id="rule-threshold" type="number" step="any" value={form.threshold} onChange={(e) => setField("threshold", Number(e.target.value))} />
							</div>
						</div>
						<div className="space-y-1">
							<Label htmlFor="rule-window" className="text-xs">
								{t("alerting.fields.windowSeconds")}
							</Label>
							<Input id="rule-window" type="number" min={1} value={form.window_seconds} onChange={(e) => setField("window_seconds", Number(e.target.value))} />
						</div>
						<div className="space-y-1">
							<Label htmlFor="rule-cooldown" className="text-xs">
								{t("alerting.fields.cooldownSeconds")}
							</Label>
							<Input id="rule-cooldown" type="number" min={0} value={form.cooldown_seconds} onChange={(e) => setField("cooldown_seconds", Number(e.target.value))} />
						</div>
						<div className="space-y-1">
							<Label className="text-xs">{t("alerting.fields.severity")}</Label>
							<Select value={form.severity} onValueChange={(v) => setField("severity", v as AlertSeverity)}>
								<SelectTrigger>
									<SelectValue />
								</SelectTrigger>
								<SelectContent>
									{SEVERITIES.map((s) => (
										<SelectItem key={s} value={s}>
											{t(`alerting.severities.${s}`, { defaultValue: s })}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</div>
						<div className="space-y-1">
							<Label className="text-xs">{t("alerting.fields.enabled")}</Label>
							<div className="flex h-9 items-center">
								<Switch checked={form.enabled} onCheckedChange={(v) => setField("enabled", v)} />
							</div>
						</div>
						<div className="space-y-1">
							<Label htmlFor="rule-provider" className="text-xs">
								{t("alerting.fields.provider")}
							</Label>
							<Input id="rule-provider" value={form.provider} onChange={(e) => setField("provider", e.target.value)} placeholder="*" />
						</div>
						<div className="space-y-1">
							<Label htmlFor="rule-model" className="text-xs">
								{t("alerting.fields.model")}
							</Label>
							<Input id="rule-model" value={form.model} onChange={(e) => setField("model", e.target.value)} placeholder="*" />
						</div>
						<div className="space-y-2 sm:col-span-2">
							<Label className="text-xs">{t("alerting.fields.channels")}</Label>
							{channels.length === 0 ? (
								<p className="text-muted-foreground text-xs">{t("alerting.rules.noChannels")}</p>
							) : (
								<div className="grid gap-1.5 sm:grid-cols-2">
									{channels.map((ch) => (
										<label key={ch.id} className="flex items-center gap-2 text-sm">
											<Checkbox checked={form.channel_ids.includes(ch.id)} onCheckedChange={(v) => toggleChannel(ch.id, v === true)} />
											<span>{ch.name}</span>
											<span className="text-muted-foreground text-xs">{ch.type}</span>
										</label>
									))}
								</div>
							)}
						</div>
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDialogOpen(false)}>
							{t("alerting.cancel")}
						</Button>
						<Button onClick={save} disabled={creating || updating}>
							{editing ? t("alerting.save") : t("alerting.create")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	);
}
