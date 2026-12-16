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
import {
	getErrorMessage,
	type GuardrailRule,
	type GuardrailRuleInput,
	useCreateGuardrailRuleMutation,
	useDeleteGuardrailRuleMutation,
	useGetGuardrailRulesQuery,
	useGetGuardrailStatusQuery,
	useUpdateGuardrailRuleMutation,
} from "@/lib/store";
import { formatRelativePast } from "@/lib/utils/mcpCredential";
import { Pencil, Plus, RefreshCw, ShieldCheck, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

type RuleForm = {
	name: string;
	description: string;
	enabled: boolean;
	phase: "input" | "output";
	action: "block" | "flag";
	pattern: string;
	is_regex: boolean;
	case_sensitive: boolean;
};

const EMPTY_FORM: RuleForm = {
	name: "",
	description: "",
	enabled: true,
	phase: "input",
	action: "block",
	pattern: "",
	is_regex: false,
	case_sensitive: false,
};

function toForm(rule?: GuardrailRule): RuleForm {
	if (!rule) return { ...EMPTY_FORM };
	return {
		name: rule.name ?? "",
		description: rule.description ?? "",
		enabled: rule.enabled,
		phase: rule.phase ?? "input",
		action: rule.action ?? "block",
		pattern: rule.pattern ?? "",
		is_regex: rule.is_regex ?? false,
		case_sensitive: rule.case_sensitive ?? false,
	};
}

export default function GuardrailsConfigurationView() {
	const { t } = useTranslation("governance");
	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<GuardrailRule | null>(null);
	const [form, setForm] = useState<RuleForm>({ ...EMPTY_FORM });

	const { data: status } = useGetGuardrailStatusQuery(undefined, { pollingInterval: 20000 });
	const { data: rulesData, isLoading, isFetching, refetch } = useGetGuardrailRulesQuery(undefined, { pollingInterval: 20000 });

	const [createRule, { isLoading: creating }] = useCreateGuardrailRuleMutation();
	const [updateRule, { isLoading: updating }] = useUpdateGuardrailRuleMutation();
	const [deleteRule] = useDeleteGuardrailRuleMutation();

	const rules = rulesData?.rules ?? [];

	const openCreate = () => {
		setEditing(null);
		setForm({ ...EMPTY_FORM });
		setDialogOpen(true);
	};

	const openEdit = (rule: GuardrailRule) => {
		setEditing(rule);
		setForm(toForm(rule));
		setDialogOpen(true);
	};

	const save = async () => {
		if (!form.name.trim()) {
			toast.error(t("guardrails.nameRequired"));
			return;
		}
		if (!form.pattern.trim()) {
			toast.error(t("guardrails.patternRequired"));
			return;
		}
		const body: GuardrailRuleInput = { ...form };
		try {
			if (editing) {
				await updateRule({ id: editing.id, ...body }).unwrap();
				toast.success(t("guardrails.updated"));
			} else {
				await createRule(body).unwrap();
				toast.success(t("guardrails.created"));
			}
			setDialogOpen(false);
		} catch (err: unknown) {
			toast.error(t("guardrails.saveFailed"), { description: getErrorMessage(err) });
		}
	};

	const remove = async (rule: GuardrailRule) => {
		if (!window.confirm(t("guardrails.confirmDelete", { name: rule.name }))) return;
		try {
			await deleteRule(rule.id).unwrap();
			toast.success(t("guardrails.deleted"));
		} catch {
			toast.error(t("guardrails.deleteFailed"));
		}
	};

	const setField = <K extends keyof RuleForm>(key: K, value: RuleForm[K]) => setForm((prev) => ({ ...prev, [key]: value }));

	return (
		<div className="flex w-full flex-col gap-4" data-testid="guardrails-configuration-view">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex items-center gap-2">
					<ShieldCheck className="text-muted-foreground size-5" />
					<div>
						<h1 className="text-lg font-semibold">{t("guardrails.title")}</h1>
						<p className="text-muted-foreground text-xs">{t("guardrails.subtitle")}</p>
					</div>
				</div>
				<div className="flex items-center gap-2">
					<Button size="sm" variant="outline" onClick={() => refetch()} disabled={isFetching}>
						<RefreshCw className={`size-3.5 ${isFetching ? "animate-spin" : ""}`} />
						{t("guardrails.refresh")}
					</Button>
					<Button size="sm" onClick={openCreate} data-testid="gr-create">
						<Plus className="size-4" />
						{t("guardrails.addRule")}
					</Button>
				</div>
			</div>

			<div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("guardrails.stats.rules")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{status?.rules_total ?? rules.length}</CardContent>
				</Card>
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("guardrails.stats.enabled")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{status?.rules_enabled ?? 0}</CardContent>
				</Card>
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("guardrails.stats.incidents")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{status?.incidents_total ?? 0}</CardContent>
				</Card>
			</div>

			{status && !status.plugin_active ? (
				<div className="border-warning bg-warning/10 rounded-md border px-3 py-2 text-xs">{t("guardrails.pluginInactive")}</div>
			) : null}

			<Card className="overflow-hidden">
				{isLoading ? (
					<div className="space-y-2 p-4">
						{Array.from({ length: 5 }).map((_, i) => (
							<Skeleton key={i} className="h-9 w-full" />
						))}
					</div>
				) : rules.length === 0 ? (
					<div className="text-muted-foreground p-8 text-center text-sm">{t("guardrails.empty")}</div>
				) : (
					<div className="overflow-auto">
						<Table>
							<TableHeader>
								<TableRow>
									<TableHead>{t("guardrails.columns.name")}</TableHead>
									<TableHead>{t("guardrails.columns.phase")}</TableHead>
									<TableHead>{t("guardrails.columns.action")}</TableHead>
									<TableHead>{t("guardrails.columns.pattern")}</TableHead>
									<TableHead>{t("guardrails.columns.updated")}</TableHead>
									<TableHead className="text-right">{t("guardrails.columns.actions")}</TableHead>
								</TableRow>
							</TableHeader>
							<TableBody>
								{rules.map((rule) => (
									<TableRow key={rule.id} data-testid={`gr-rule-${rule.id}`}>
										<TableCell>
											<div className="flex items-center gap-2">
												<span className="font-medium">{rule.name}</span>
												{!rule.enabled ? <Badge variant="outline">{t("guardrails.disabled")}</Badge> : null}
											</div>
											{rule.description ? <div className="text-muted-foreground text-xs">{rule.description}</div> : null}
										</TableCell>
										<TableCell>
											<Badge variant={rule.phase === "output" ? "secondary" : "outline"}>{t(`guardrails.phases.${rule.phase}`, { defaultValue: rule.phase })}</Badge>
										</TableCell>
										<TableCell>
											<Badge variant={rule.action === "block" ? "destructive" : "warning"}>{t(`guardrails.actions.${rule.action}`, { defaultValue: rule.action })}</Badge>
										</TableCell>
										<TableCell>
											<code className="bg-muted rounded px-1.5 py-0.5 font-mono text-xs break-all">{rule.pattern}</code>
											<div className="text-muted-foreground mt-1 flex gap-2 text-[11px]">
												{rule.is_regex ? <span>{t("guardrails.regex")}</span> : <span>{t("guardrails.substring")}</span>}
												{rule.case_sensitive ? <span>{t("guardrails.caseSensitive")}</span> : null}
											</div>
										</TableCell>
										<TableCell className="text-muted-foreground text-xs">{formatRelativePast(rule.updated_at)}</TableCell>
										<TableCell className="text-right">
											<div className="flex justify-end gap-1">
												<Button size="icon" variant="ghost" className="size-7" title={t("guardrails.edit")} onClick={() => openEdit(rule)}>
													<Pencil className="size-3.5" />
												</Button>
												<Button size="icon" variant="ghost" className="size-7" title={t("guardrails.delete")} onClick={() => remove(rule)}>
													<Trash2 className="size-3.5" />
												</Button>
											</div>
										</TableCell>
									</TableRow>
								))}
							</TableBody>
						</Table>
					</div>
				)}
			</Card>

			<Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
				<DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
					<DialogHeader>
						<DialogTitle>{editing ? t("guardrails.editRule") : t("guardrails.addRule")}</DialogTitle>
						<DialogDescription>{t("guardrails.dialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="grid gap-3 sm:grid-cols-2">
						<div className="space-y-1 sm:col-span-2">
							<Label htmlFor="gr-name" className="text-xs">
								{t("guardrails.fields.name")}
							</Label>
							<Input id="gr-name" value={form.name} onChange={(e) => setField("name", e.target.value)} placeholder="Block PII" />
						</div>
						<div className="space-y-1 sm:col-span-2">
							<Label htmlFor="gr-desc" className="text-xs">
								{t("guardrails.fields.description")}
							</Label>
							<Textarea id="gr-desc" rows={2} value={form.description} onChange={(e) => setField("description", e.target.value)} />
						</div>
						<div className="space-y-1">
							<Label className="text-xs">{t("guardrails.fields.phase")}</Label>
							<Select value={form.phase} onValueChange={(v) => setField("phase", v as "input" | "output")}>
								<SelectTrigger>
									<SelectValue />
								</SelectTrigger>
								<SelectContent>
									<SelectItem value="input">{t("guardrails.phases.input")}</SelectItem>
									<SelectItem value="output">{t("guardrails.phases.output")}</SelectItem>
								</SelectContent>
							</Select>
						</div>
						<div className="space-y-1">
							<Label className="text-xs">{t("guardrails.fields.action")}</Label>
							<Select value={form.action} onValueChange={(v) => setField("action", v as "block" | "flag")}>
								<SelectTrigger>
									<SelectValue />
								</SelectTrigger>
								<SelectContent>
									<SelectItem value="block">{t("guardrails.actions.block")}</SelectItem>
									<SelectItem value="flag">{t("guardrails.actions.flag")}</SelectItem>
								</SelectContent>
							</Select>
						</div>
						<div className="space-y-1 sm:col-span-2">
							<Label htmlFor="gr-pattern" className="text-xs">
								{t("guardrails.fields.pattern")}
							</Label>
							<Textarea id="gr-pattern" rows={3} className="font-mono text-xs" value={form.pattern} onChange={(e) => setField("pattern", e.target.value)} placeholder="\\b\\d{3}-\\d{2}-\\d{4}\\b" />
						</div>
						<div className="flex items-center gap-6 pb-1 sm:col-span-2">
							<label className="flex items-center gap-2 text-sm">
								<Switch checked={form.enabled} onCheckedChange={(v) => setField("enabled", v)} />
								{t("guardrails.fields.enabled")}
							</label>
							<label className="flex items-center gap-2 text-sm">
								<Checkbox checked={form.is_regex} onCheckedChange={(v) => setField("is_regex", v === true)} />
								{t("guardrails.fields.isRegex")}
							</label>
							<label className="flex items-center gap-2 text-sm">
								<Checkbox checked={form.case_sensitive} onCheckedChange={(v) => setField("case_sensitive", v === true)} />
								{t("guardrails.fields.caseSensitive")}
							</label>
						</div>
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDialogOpen(false)}>
							{t("guardrails.cancel")}
						</Button>
						<Button onClick={save} disabled={creating || updating}>
							{editing ? t("guardrails.save") : t("guardrails.create")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	);
}
