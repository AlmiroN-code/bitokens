import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { getLocale } from "@/lib/i18n";
import {
	getErrorMessage,
	type CircuitBreakerRule,
	type CircuitBreakerRuleInput,
	useCreateCircuitBreakerRuleMutation,
	useDeleteCircuitBreakerRuleMutation,
	useGetCircuitBreakerEventsQuery,
	useGetCircuitBreakerRulesQuery,
	useGetCircuitBreakerStatusQuery,
	useResetCircuitBreakerRuleMutation,
	useUpdateCircuitBreakerRuleMutation,
} from "@/lib/store";
import { formatRelativePast } from "@/lib/utils/mcpCredential";
import { Activity, CircuitBoard, Pencil, Plus, RefreshCw, RotateCcw, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

type RuleForm = Required<Omit<CircuitBreakerRuleInput, "enabled" | "auto_recover">> & { enabled: boolean; auto_recover: boolean };

const EMPTY_FORM: RuleForm = {
	name: "",
	provider: "",
	model: "",
	description: "",
	enabled: true,
	failure_threshold: 5,
	success_threshold: 2,
	timeout_seconds: 30,
	half_open_max_requests: 1,
	window_seconds: 60,
	auto_recover: true,
};

function toForm(rule?: CircuitBreakerRule): RuleForm {
	if (!rule) return { ...EMPTY_FORM };
	return {
		name: rule.name ?? "",
		provider: rule.provider ?? "",
		model: rule.model ?? "",
		description: rule.description ?? "",
		enabled: rule.enabled,
		failure_threshold: rule.failure_threshold ?? 5,
		success_threshold: rule.success_threshold ?? 2,
		timeout_seconds: rule.timeout_seconds ?? 30,
		half_open_max_requests: rule.half_open_max_requests ?? 1,
		window_seconds: rule.window_seconds ?? 60,
		auto_recover: rule.auto_recover,
	};
}

function stateVariant(state: string): "success" | "destructive" | "warning" | "outline" {
	if (state === "open") return "destructive";
	if (state === "half_open") return "warning";
	if (state === "closed") return "success";
	return "outline";
}

function formatTime(iso?: string | null): string {
	if (!iso) return "-";
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return iso;
	return d.toLocaleString(getLocale(), { dateStyle: "medium", timeStyle: "medium" });
}

function NumberField({ label, value, onChange, min, id }: { label: string; value: number; onChange: (v: number) => void; min?: number; id: string }) {
	return (
		<div className="space-y-1">
			<Label htmlFor={id} className="text-xs">
				{label}
			</Label>
			<Input id={id} type="number" min={min} value={Number.isFinite(value) ? value : 0} onChange={(e) => onChange(Number(e.target.value))} />
		</div>
	);
}

export default function CircuitBreakerView() {
	const { t: tg } = useTranslation("governance");
	const { t: tc } = useTranslation("common");
	const t = tg;
	const [tab, setTab] = useState("rules");
	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<CircuitBreakerRule | null>(null);
	const [form, setForm] = useState<RuleForm>({ ...EMPTY_FORM });
	const [eventFilter, setEventFilter] = useState("");

	const { data: status } = useGetCircuitBreakerStatusQuery(undefined, { pollingInterval: 15000 });
	const { data: rulesData, isLoading, isFetching, refetch } = useGetCircuitBreakerRulesQuery(undefined, { pollingInterval: 15000 });
	const { data: eventsData, isLoading: eventsLoading } = useGetCircuitBreakerEventsQuery(eventFilter ? { to_state: eventFilter, limit: 100 } : { limit: 100 }, {
		pollingInterval: 15000,
	});

	const [createRule, { isLoading: creating }] = useCreateCircuitBreakerRuleMutation();
	const [updateRule, { isLoading: updating }] = useUpdateCircuitBreakerRuleMutation();
	const [deleteRule] = useDeleteCircuitBreakerRuleMutation();
	const [resetRule] = useResetCircuitBreakerRuleMutation();

	const rules = rulesData?.rules ?? [];
	const events = eventsData?.events ?? [];

	const openCreate = () => {
		setEditing(null);
		setForm({ ...EMPTY_FORM });
		setDialogOpen(true);
	};

	const openEdit = (rule: CircuitBreakerRule) => {
		setEditing(rule);
		setForm(toForm(rule));
		setDialogOpen(true);
	};

	const save = async () => {
		if (!form.name.trim()) {
			toast.error(t("circuitBreaker.nameRequired"));
			return;
		}
		try {
			if (editing) {
				await updateRule({ id: editing.id, ...form }).unwrap();
				toast.success(t("circuitBreaker.updated"));
			} else {
				await createRule(form).unwrap();
				toast.success(t("circuitBreaker.created"));
			}
			setDialogOpen(false);
		} catch (err: unknown) {
			toast.error(t("circuitBreaker.saveFailed"), { description: getErrorMessage(err) });
		}
	};

	const remove = async (rule: CircuitBreakerRule) => {
		if (!window.confirm(t("circuitBreaker.confirmDelete", { name: rule.name }))) return;
		try {
			await deleteRule(rule.id).unwrap();
			toast.success(t("circuitBreaker.deleted"));
		} catch {
			toast.error(t("circuitBreaker.deleteFailed"));
		}
	};

	const reset = async (rule: CircuitBreakerRule) => {
		try {
			await resetRule(rule.id).unwrap();
			toast.success(t("circuitBreaker.resetDone", { name: rule.name }));
		} catch {
			toast.error(t("circuitBreaker.resetFailed"));
		}
	};

	const setField = <K extends keyof RuleForm>(key: K, value: RuleForm[K]) => setForm((prev) => ({ ...prev, [key]: value }));

	const openCount = status?.open_count ?? 0;
	const halfOpenCount = status?.half_open_count ?? 0;

	return (
		<div className="flex w-full flex-col gap-4" data-testid="circuit-breaker-view">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex items-center gap-2">
					<CircuitBoard className="text-muted-foreground size-5" />
					<div>
						<h1 className="text-lg font-semibold">{t("circuitBreaker.title")}</h1>
						<p className="text-muted-foreground text-xs">{t("circuitBreaker.subtitle")}</p>
					</div>
				</div>
				<div className="flex items-center gap-2">
					<Button size="sm" variant="outline" onClick={() => refetch()} disabled={isFetching}>
						<RefreshCw className={`size-3.5 ${isFetching ? "animate-spin" : ""}`} />
						{t("circuitBreaker.refresh")}
					</Button>
					<Button size="sm" onClick={openCreate} data-testid="cb-create">
						<Plus className="size-4" />
						{t("circuitBreaker.addRule")}
					</Button>
				</div>
			</div>

			<div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("circuitBreaker.stats.rules")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{status?.rules_total ?? rules.length}</CardContent>
				</Card>
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("circuitBreaker.stats.enabled")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{status?.rules_enabled ?? 0}</CardContent>
				</Card>
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("circuitBreaker.stats.open")}</CardTitle>
					</CardHeader>
					<CardContent className="flex items-center gap-2 text-2xl font-semibold">
						<span className={openCount > 0 ? "text-destructive" : ""}>{openCount}</span>
					</CardContent>
				</Card>
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("circuitBreaker.stats.halfOpen")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{halfOpenCount}</CardContent>
				</Card>
			</div>

			{status && !status.plugin_active ? (
				<div className="border-warning bg-warning/10 rounded-md border px-3 py-2 text-xs">{t("circuitBreaker.pluginInactive")}</div>
			) : null}

			<Tabs value={tab} onValueChange={setTab}>
				<TabsList>
					<TabsTrigger value="rules">
						<CircuitBoard className="mr-1.5 size-4" />
						{t("circuitBreaker.tabs.rules")}
					</TabsTrigger>
					<TabsTrigger value="events">
						<Activity className="mr-1.5 size-4" />
						{t("circuitBreaker.tabs.events")}
					</TabsTrigger>
				</TabsList>

				<TabsContent value="rules" className="mt-3">
					<Card className="overflow-hidden">
						{isLoading ? (
							<div className="space-y-2 p-4">
								{Array.from({ length: 5 }).map((_, i) => (
									<Skeleton key={i} className="h-9 w-full" />
								))}
							</div>
						) : rules.length === 0 ? (
							<div className="text-muted-foreground p-8 text-center text-sm">{t("circuitBreaker.empty")}</div>
						) : (
							<div className="overflow-auto">
								<Table>
									<TableHeader>
										<TableRow>
											<TableHead>{t("circuitBreaker.columns.name")}</TableHead>
											<TableHead>{t("circuitBreaker.columns.target")}</TableHead>
											<TableHead>{t("circuitBreaker.columns.state")}</TableHead>
											<TableHead className="text-right">{t("circuitBreaker.columns.thresholds")}</TableHead>
											<TableHead className="text-right">{t("circuitBreaker.columns.stats")}</TableHead>
											<TableHead>{t("circuitBreaker.columns.updated")}</TableHead>
											<TableHead className="text-right">{t("circuitBreaker.columns.actions")}</TableHead>
										</TableRow>
									</TableHeader>
									<TableBody>
										{rules.map((rule) => {
											const st = rule.state ?? "closed";
											return (
												<TableRow key={rule.id} data-testid={`cb-rule-${rule.id}`}>
													<TableCell>
														<div className="flex items-center gap-2">
															<span className="font-medium">{rule.name}</span>
															{!rule.enabled ? <Badge variant="outline">{t("circuitBreaker.disabled")}</Badge> : null}
														</div>
														{rule.description ? <div className="text-muted-foreground text-xs">{rule.description}</div> : null}
													</TableCell>
													<TableCell>
														<div className="font-mono text-xs">
															{rule.provider || "*"}/{rule.model || "*"}
														</div>
													</TableCell>
													<TableCell>
														<Badge variant={stateVariant(st)}>{t(`circuitBreaker.states.${st}`, { defaultValue: st })}</Badge>
														{st !== "closed" && rule.retry_after ? (
															<div className="text-muted-foreground mt-1 text-[11px]">
																{t("circuitBreaker.retryAfter")}: {formatTime(rule.retry_after)}
															</div>
														) : null}
													</TableCell>
													<TableCell className="text-right font-mono text-xs">
														<div>
															{t("circuitBreaker.thresholdLine", {
																fail: rule.failure_threshold,
																success: rule.success_threshold,
																timeout: rule.timeout_seconds,
															})}
														</div>
														<div className="text-muted-foreground">
															{t("circuitBreaker.windowLine", { window: rule.window_seconds, halfOpen: rule.half_open_max_requests })}
														</div>
													</TableCell>
													<TableCell className="text-right font-mono text-xs">
														{(rule.total_requests ?? 0).toLocaleString(getLocale())} / {rule.total_failures ?? 0} / {rule.total_rejected ?? 0}
													</TableCell>
													<TableCell className="text-muted-foreground text-xs">{formatRelativePast(rule.updated_at)}</TableCell>
													<TableCell className="text-right">
														<div className="flex justify-end gap-1">
															<Button size="icon" variant="ghost" className="size-7" title={t("circuitBreaker.reset")} onClick={() => reset(rule)}>
																<RotateCcw className="size-3.5" />
															</Button>
															<Button size="icon" variant="ghost" className="size-7" title={tc("edit")} onClick={() => openEdit(rule)}>
																<Pencil className="size-3.5" />
															</Button>
															<Button size="icon" variant="ghost" className="size-7" title={tc("delete")} onClick={() => remove(rule)}>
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
				</TabsContent>

				<TabsContent value="events" className="mt-3">
					<div className="mb-2 flex justify-end">
						<Select value={eventFilter || "__all__"} onValueChange={(v) => setEventFilter(v === "__all__" ? "" : v)}>
							<SelectTrigger size="sm" className="w-[180px]">
								<SelectValue placeholder={t("circuitBreaker.events.filterState")} />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="__all__">{t("circuitBreaker.events.all")}</SelectItem>
								<SelectItem value="open">{t("circuitBreaker.states.open")}</SelectItem>
								<SelectItem value="half_open">{t("circuitBreaker.states.half_open")}</SelectItem>
								<SelectItem value="closed">{t("circuitBreaker.states.closed")}</SelectItem>
							</SelectContent>
						</Select>
					</div>
					<Card className="overflow-hidden">
						{eventsLoading ? (
							<div className="space-y-2 p-4">
								{Array.from({ length: 5 }).map((_, i) => (
									<Skeleton key={i} className="h-9 w-full" />
								))}
							</div>
						) : events.length === 0 ? (
							<div className="text-muted-foreground p-8 text-center text-sm">{t("circuitBreaker.events.empty")}</div>
						) : (
							<div className="overflow-auto">
								<Table>
									<TableHeader>
										<TableRow>
											<TableHead>{t("circuitBreaker.events.time")}</TableHead>
											<TableHead>{t("circuitBreaker.columns.name")}</TableHead>
											<TableHead>{t("circuitBreaker.columns.target")}</TableHead>
											<TableHead>{t("circuitBreaker.events.transition")}</TableHead>
											<TableHead>{t("circuitBreaker.events.reason")}</TableHead>
										</TableRow>
									</TableHeader>
									<TableBody>
										{events.map((ev) => (
											<TableRow key={ev.id}>
												<TableCell className="text-muted-foreground text-xs">{formatTime(ev.timestamp)}</TableCell>
												<TableCell className="text-sm">{ev.rule_name || `#${ev.rule_id}`}</TableCell>
												<TableCell className="font-mono text-xs">
													{ev.provider || "*"}/{ev.model || "*"}
												</TableCell>
												<TableCell>
													<div className="flex items-center gap-1.5">
														<Badge variant={stateVariant(ev.from_state)} className="text-[11px]">
															{t(`circuitBreaker.states.${ev.from_state}`, { defaultValue: ev.from_state })}
														</Badge>
														<span className="text-muted-foreground">→</span>
														<Badge variant={stateVariant(ev.to_state)} className="text-[11px]">
															{t(`circuitBreaker.states.${ev.to_state}`, { defaultValue: ev.to_state })}
														</Badge>
													</div>
												</TableCell>
												<TableCell className="text-xs">
													<div>{ev.reason}</div>
													{ev.error_message ? <div className="text-destructive break-words">{ev.error_message}</div> : null}
												</TableCell>
											</TableRow>
										))}
									</TableBody>
								</Table>
							</div>
						)}
					</Card>
				</TabsContent>
			</Tabs>

			<Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
				<DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
					<DialogHeader>
						<DialogTitle>{editing ? t("circuitBreaker.editRule") : t("circuitBreaker.addRule")}</DialogTitle>
						<DialogDescription>{t("circuitBreaker.dialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="grid gap-3 sm:grid-cols-2">
						<div className="space-y-1 sm:col-span-2">
							<Label htmlFor="cb-name" className="text-xs">
								{t("circuitBreaker.fields.name")}
							</Label>
							<Input id="cb-name" value={form.name} onChange={(e) => setField("name", e.target.value)} placeholder="OpenAI outage" />
						</div>
						<div className="space-y-1">
							<Label htmlFor="cb-provider" className="text-xs">
								{t("circuitBreaker.fields.provider")}
							</Label>
							<Input id="cb-provider" value={form.provider} onChange={(e) => setField("provider", e.target.value)} placeholder="openai" />
						</div>
						<div className="space-y-1">
							<Label htmlFor="cb-model" className="text-xs">
								{t("circuitBreaker.fields.model")}
							</Label>
							<Input id="cb-model" value={form.model} onChange={(e) => setField("model", e.target.value)} placeholder="*" />
						</div>
						<div className="space-y-1 sm:col-span-2">
							<Label htmlFor="cb-desc" className="text-xs">
								{t("circuitBreaker.fields.description")}
							</Label>
							<Textarea id="cb-desc" rows={2} value={form.description} onChange={(e) => setField("description", e.target.value)} />
						</div>
						<NumberField id="cb-failure" label={t("circuitBreaker.fields.failureThreshold")} value={form.failure_threshold} min={1} onChange={(v) => setField("failure_threshold", v)} />
						<NumberField id="cb-success" label={t("circuitBreaker.fields.successThreshold")} value={form.success_threshold} min={1} onChange={(v) => setField("success_threshold", v)} />
						<NumberField id="cb-timeout" label={t("circuitBreaker.fields.timeoutSeconds")} value={form.timeout_seconds} min={1} onChange={(v) => setField("timeout_seconds", v)} />
						<NumberField id="cb-half" label={t("circuitBreaker.fields.halfOpenMax")} value={form.half_open_max_requests} min={1} onChange={(v) => setField("half_open_max_requests", v)} />
						<NumberField id="cb-window" label={t("circuitBreaker.fields.windowSeconds")} value={form.window_seconds} min={1} onChange={(v) => setField("window_seconds", v)} />
						<div className="flex items-end gap-6 pb-1">
							<label className="flex items-center gap-2 text-sm">
								<Switch checked={form.enabled} onCheckedChange={(v) => setField("enabled", v)} />
								{t("circuitBreaker.fields.enabled")}
							</label>
							<label className="flex items-center gap-2 text-sm">
								<Checkbox checked={form.auto_recover} onCheckedChange={(v) => setField("auto_recover", v === true)} />
								{t("circuitBreaker.fields.autoRecover")}
							</label>
						</div>
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDialogOpen(false)}>
							{t("circuitBreaker.cancel")}
						</Button>
						<Button onClick={save} disabled={creating || updating}>
							{editing ? t("circuitBreaker.save") : t("circuitBreaker.create")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	);
}
