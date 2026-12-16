import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useGetGuardrailRulesQuery } from "@/lib/store";
import { ShieldCheck } from "lucide-react";
import { useTranslation } from "react-i18next";

export default function guardrailsProviderView() {
	const { t } = useTranslation("governance");
	const { data, isLoading } = useGetGuardrailRulesQuery(undefined, { pollingInterval: 20000 });
	const rules = data?.rules ?? [];

	const inputRules = rules.filter((r) => r.phase === "input");
	const outputRules = rules.filter((r) => r.phase === "output");
	const enabledCount = rules.filter((r) => r.enabled).length;

	return (
		<div className="flex w-full flex-col gap-4" data-testid="guardrails-provider-view">
			<div className="flex items-center gap-2">
				<ShieldCheck className="text-muted-foreground size-5" />
				<div>
					<h1 className="text-lg font-semibold">{t("guardrails.provider.title")}</h1>
					<p className="text-muted-foreground text-xs">{t("guardrails.provider.subtitle")}</p>
				</div>
			</div>

			<div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("guardrails.provider.total")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{rules.length}</CardContent>
				</Card>
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("guardrails.provider.enabled")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{enabledCount}</CardContent>
				</Card>
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("guardrails.phases.input")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{inputRules.length}</CardContent>
				</Card>
				<Card>
					<CardHeader className="pb-1">
						<CardTitle className="text-muted-foreground text-xs font-medium">{t("guardrails.phases.output")}</CardTitle>
					</CardHeader>
					<CardContent className="text-2xl font-semibold">{outputRules.length}</CardContent>
				</Card>
			</div>

			<Card className="overflow-hidden">
				{isLoading ? (
					<div className="space-y-2 p-4">
						{Array.from({ length: 4 }).map((_, i) => (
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
									<TableHead>{t("guardrails.columns.status")}</TableHead>
								</TableRow>
							</TableHeader>
							<TableBody>
								{rules.map((rule) => (
									<TableRow key={rule.id}>
										<TableCell className="font-medium">{rule.name}</TableCell>
										<TableCell>
											<Badge variant={rule.phase === "output" ? "secondary" : "outline"}>{t(`guardrails.phases.${rule.phase}`, { defaultValue: rule.phase })}</Badge>
										</TableCell>
										<TableCell>
											<Badge variant={rule.action === "block" ? "destructive" : "warning"}>{t(`guardrails.actions.${rule.action}`, { defaultValue: rule.action })}</Badge>
										</TableCell>
										<TableCell>
											<Badge variant={rule.enabled ? "success" : "outline"}>{rule.enabled ? t("guardrails.enabledState") : t("guardrails.disabled")}</Badge>
										</TableCell>
									</TableRow>
								))}
							</TableBody>
						</Table>
					</div>
				)}
			</Card>
		</div>
	);
}
