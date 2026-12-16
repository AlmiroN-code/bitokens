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
import { getLocale } from "@/lib/i18n";
import {
	type AlertChannel,
	type AlertChannelType,
	type AlertSeverity,
	getErrorMessage,
	useCreateAlertChannelMutation,
	useDeleteAlertChannelMutation,
	useGetAlertChannelsQuery,
	useTestAlertChannelMutation,
	useUpdateAlertChannelMutation,
} from "@/lib/store";
import { formatRelativePast } from "@/lib/utils/mcpCredential";
import { CheckCircle2, Pencil, Plus, RefreshCw, Send, Siren, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

const CHANNEL_TYPES: AlertChannelType[] = ["slack", "discord", "webhook", "email", "pagerduty", "opsgenie"];
const SEVERITIES: AlertSeverity[] = ["info", "warning", "critical"];

interface ChannelForm {
	name: string;
	type: AlertChannelType;
	enabled: boolean;
	min_severity: AlertSeverity;
	url: string;
	integration_key: string;
	api_key: string;
	to: string;
	allow_private_network: boolean;
	headers: string;
}

const EMPTY_FORM: ChannelForm = {
	name: "",
	type: "slack",
	enabled: true,
	min_severity: "info",
	url: "",
	integration_key: "",
	api_key: "",
	to: "",
	allow_private_network: false,
	headers: "",
};

function headersToText(h: unknown): string {
	if (!h || typeof h !== "object") return "";
	return Object.entries(h as Record<string, unknown>)
		.map(([k, v]) => `${k}: ${String(v ?? "")}`)
		.join("\n");
}

function textToHeaders(text: string): Record<string, string> | undefined {
	const out: Record<string, string> = {};
	for (const line of text.split("\n")) {
		const idx = line.indexOf(":");
		if (idx <= 0) continue;
		const k = line.slice(0, idx).trim();
		const v = line.slice(idx + 1).trim();
		if (k) out[k] = v;
	}
	return Object.keys(out).length ? out : undefined;
}

function toForm(ch?: AlertChannel): ChannelForm {
	if (!ch) return { ...EMPTY_FORM };
	const cfg = (ch.config ?? {}) as Record<string, unknown>;
	const str = (k: string) => (typeof cfg[k] === "string" ? (cfg[k] as string) : "");
	return {
		name: ch.name,
		type: ch.type,
		enabled: ch.enabled,
		min_severity: ch.min_severity ?? "info",
		url: str("url"),
		integration_key: str("integration_key"),
		api_key: str("api_key"),
		to: str("to"),
		allow_private_network: cfg.allow_private_network === true,
		headers: headersToText(cfg.headers ?? cfg.custom_headers),
	};
}

function buildConfig(form: ChannelForm): Record<string, unknown> {
	const cfg: Record<string, unknown> = {};
	if (form.url.trim()) cfg.url = form.url.trim();
	if (form.integration_key.trim()) cfg.integration_key = form.integration_key.trim();
	if (form.api_key.trim()) cfg.api_key = form.api_key.trim();
	if (form.to.trim()) cfg.to = form.to.trim();
	if (form.allow_private_network) cfg.allow_private_network = true;
	const headers = textToHeaders(form.headers);
	if (headers) cfg.headers = headers;
	return cfg;
}

function severityVariant(sev: string): "secondary" | "warning" | "destructive" {
	if (sev === "critical") return "destructive";
	if (sev === "warning") return "warning";
	return "secondary";
}

function formatTime(iso?: string | null): string {
	if (!iso) return "-";
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return iso;
	return d.toLocaleString(getLocale(), { dateStyle: "medium", timeStyle: "medium" });
}

export default function AlertChannelsView() {
	const { t } = useTranslation("governance");
	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<AlertChannel | null>(null);
	const [form, setForm] = useState<ChannelForm>({ ...EMPTY_FORM });

	const { data, isLoading, isFetching, refetch } = useGetAlertChannelsQuery(undefined, { pollingInterval: 15000 });
	const [createChannel, { isLoading: creating }] = useCreateAlertChannelMutation();
	const [updateChannel, { isLoading: updating }] = useUpdateAlertChannelMutation();
	const [deleteChannel] = useDeleteAlertChannelMutation();
	const [testChannel, { isLoading: testing }] = useTestAlertChannelMutation();

	const channels = data?.channels ?? [];

	const openCreate = () => {
		setEditing(null);
		setForm({ ...EMPTY_FORM });
		setDialogOpen(true);
	};

	const openEdit = (ch: AlertChannel) => {
		setEditing(ch);
		setForm(toForm(ch));
		setDialogOpen(true);
	};

	const setField = <K extends keyof ChannelForm>(key: K, value: ChannelForm[K]) => setForm((prev) => ({ ...prev, [key]: value }));

	const save = async () => {
		if (!form.name.trim()) {
			toast.error(t("alerting.nameRequired"));
			return;
		}
		const payload = {
			name: form.name.trim(),
			type: form.type,
			enabled: form.enabled,
			min_severity: form.min_severity,
			config: buildConfig(form),
		};
		try {
			if (editing) {
				await updateChannel({ id: editing.id, ...payload }).unwrap();
				toast.success(t("alerting.channels.channelUpdated"));
			} else {
				await createChannel(payload).unwrap();
				toast.success(t("alerting.channels.channelCreated"));
			}
			setDialogOpen(false);
		} catch (err) {
			toast.error(t("alerting.saveFailed"), { description: getErrorMessage(err) });
		}
	};

	const remove = async (ch: AlertChannel) => {
		if (!window.confirm(t("alerting.channels.confirmDeleteChannel", { name: ch.name }))) return;
		try {
			await deleteChannel(ch.id).unwrap();
			toast.success(t("alerting.channels.channelDeleted"));
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const test = async (ch: AlertChannel) => {
		try {
			const res = await testChannel(ch.id).unwrap();
			if (res.success) {
				toast.success(t("alerting.channels.testSuccess", { name: ch.name }));
			} else {
				toast.error(t("alerting.channels.testFailed", { name: ch.name }), { description: res.error });
			}
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	return (
		<div className="flex h-full w-full flex-col gap-3 p-4" data-testid="alert-channels-view">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex items-center gap-2">
					<Siren className="text-muted-foreground size-5" />
					<div>
						<h1 className="text-lg font-semibold">{t("alerting.channels.title")}</h1>
						<p className="text-muted-foreground text-xs">{t("alerting.channels.subtitle")}</p>
					</div>
				</div>
				<div className="flex items-center gap-2">
					<Button size="sm" variant="outline" onClick={() => refetch()} disabled={isFetching} data-testid="alert-channels-refresh">
						<RefreshCw className={`size-3.5 ${isFetching ? "animate-spin" : ""}`} />
						{t("alerting.refresh")}
					</Button>
					<Button size="sm" onClick={openCreate} data-testid="alert-channels-create">
						<Plus className="size-4" />
						{t("alerting.channels.add")}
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
				) : channels.length === 0 ? (
					<div className="text-muted-foreground p-8 text-center text-sm">{t("alerting.channels.empty")}</div>
				) : (
					<div className="h-full overflow-auto">
						<Table>
							<TableHeader className="bg-background sticky top-0 z-10">
								<TableRow>
									<TableHead>{t("alerting.columns.name")}</TableHead>
									<TableHead>{t("alerting.columns.type")}</TableHead>
									<TableHead>{t("alerting.columns.minSeverity")}</TableHead>
									<TableHead>{t("alerting.columns.status")}</TableHead>
									<TableHead>{t("alerting.columns.lastDelivery")}</TableHead>
									<TableHead className="text-right">{t("alerting.columns.actions")}</TableHead>
								</TableRow>
							</TableHeader>
							<TableBody>
								{channels.map((ch) => (
									<TableRow key={ch.id} data-testid={`alert-channel-${ch.id}`}>
										<TableCell>
											<div className="font-medium">{ch.name}</div>
											{ch.last_error ? <div className="text-destructive max-w-[320px] truncate text-xs" title={ch.last_error}>{ch.last_error}</div> : null}
										</TableCell>
										<TableCell>
											<span className="bg-muted rounded px-1.5 py-0.5 font-mono text-xs">{ch.type}</span>
										</TableCell>
										<TableCell>
											<Badge variant={severityVariant(ch.min_severity)} className="text-[11px]">
												{t(`alerting.severities.${ch.min_severity}`, { defaultValue: ch.min_severity })}
											</Badge>
										</TableCell>
										<TableCell>
											<Badge variant={ch.enabled ? "success" : "outline"} className="text-[11px]">
												{ch.enabled ? t("alerting.enabled") : t("alerting.disabled")}
											</Badge>
										</TableCell>
										<TableCell className="text-muted-foreground text-xs">
											{ch.last_success_at ? (
												<div className="flex items-center gap-1">
													<CheckCircle2 className="size-3.5 text-green-600" />
													<span title={formatTime(ch.last_success_at)}>{formatRelativePast(ch.last_success_at)}</span>
												</div>
											) : null}
											{ch.last_failure_at ? <div className="text-destructive">{formatRelativePast(ch.last_failure_at)}</div> : null}
											{!ch.last_success_at && !ch.last_failure_at ? "-" : null}
										</TableCell>
										<TableCell className="text-right">
											<div className="flex justify-end gap-1">
												<Button size="icon" variant="ghost" className="size-7" title={t("alerting.channels.test")} disabled={testing} onClick={() => test(ch)}>
													<Send className="size-3.5" />
												</Button>
												<Button size="icon" variant="ghost" className="size-7" title={t("alerting.edit")} onClick={() => openEdit(ch)}>
													<Pencil className="size-3.5" />
												</Button>
												<Button size="icon" variant="ghost" className="size-7" title={t("alerting.delete")} onClick={() => remove(ch)}>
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
						<DialogTitle>{editing ? t("alerting.channels.edit") : t("alerting.channels.add")}</DialogTitle>
						<DialogDescription>{t("alerting.channels.dialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="grid gap-3 sm:grid-cols-2">
						<div className="space-y-1">
							<Label htmlFor="ch-name" className="text-xs">
								{t("alerting.fields.name")}
							</Label>
							<Input id="ch-name" value={form.name} onChange={(e) => setField("name", e.target.value)} placeholder="Ops Slack" />
						</div>
						<div className="space-y-1">
							<Label className="text-xs">{t("alerting.fields.type")}</Label>
							<Select value={form.type} onValueChange={(v) => setField("type", v as AlertChannelType)}>
								<SelectTrigger>
									<SelectValue />
								</SelectTrigger>
								<SelectContent>
									{CHANNEL_TYPES.map((ct) => (
										<SelectItem key={ct} value={ct}>
											{t(`alerting.channelTypes.${ct}`, { defaultValue: ct })}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</div>
						<div className="space-y-1">
							<Label className="text-xs">{t("alerting.fields.minSeverity")}</Label>
							<Select value={form.min_severity} onValueChange={(v) => setField("min_severity", v as AlertSeverity)}>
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

						{form.type === "slack" || form.type === "discord" || form.type === "webhook" ? (
							<div className="space-y-1 sm:col-span-2">
								<Label htmlFor="ch-url" className="text-xs">
									{t("alerting.fields.url")}
								</Label>
								<Input id="ch-url" value={form.url} onChange={(e) => setField("url", e.target.value)} placeholder="https://hooks.slack.com/services/..." />
							</div>
						) : null}
						{form.type === "pagerduty" ? (
							<div className="space-y-1 sm:col-span-2">
								<Label htmlFor="ch-pd" className="text-xs">
									{t("alerting.fields.integrationKey")}
								</Label>
								<Input id="ch-pd" value={form.integration_key} onChange={(e) => setField("integration_key", e.target.value)} />
							</div>
						) : null}
						{form.type === "opsgenie" ? (
							<div className="space-y-1 sm:col-span-2">
								<Label htmlFor="ch-og" className="text-xs">
									{t("alerting.fields.apiKey")}
								</Label>
								<Input id="ch-og" value={form.api_key} onChange={(e) => setField("api_key", e.target.value)} />
							</div>
						) : null}
						{form.type === "email" ? (
							<div className="space-y-1 sm:col-span-2">
								<Label htmlFor="ch-to" className="text-xs">
									{t("alerting.fields.to")}
								</Label>
								<Input id="ch-to" value={form.to} onChange={(e) => setField("to", e.target.value)} placeholder="ops@example.com" />
							</div>
						) : null}

						{(form.type === "slack" || form.type === "discord" || form.type === "webhook" || form.type === "pagerduty" || form.type === "opsgenie") ? (
							<label className="flex items-center gap-2 text-sm sm:col-span-2">
								<Checkbox checked={form.allow_private_network} onCheckedChange={(v) => setField("allow_private_network", v === true)} />
								{t("alerting.fields.allowPrivateNetwork")}
							</label>
						) : null}
						{form.type === "webhook" || form.type === "slack" || form.type === "discord" ? (
							<div className="space-y-1 sm:col-span-2">
								<Label htmlFor="ch-headers" className="text-xs">
									{t("alerting.fields.headers")}
								</Label>
								<textarea
									id="ch-headers"
									rows={3}
									value={form.headers}
									onChange={(e) => setField("headers", e.target.value)}
									placeholder={"X-Api-Key: secret\nX-Env: prod"}
									className="border-input bg-background w-full rounded-md border px-3 py-2 font-mono text-xs"
								/>
							</div>
						) : null}
						{editing ? <p className="text-muted-foreground text-xs sm:col-span-2">{t("alerting.fields.secretHint")}</p> : null}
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
