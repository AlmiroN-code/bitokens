import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
	useCreatePlanMutation,
	useCreateRedemptionsMutation,
	useCreateSubscriptionMutation,
	useCreateTopUpMutation,
	useDeletePlanMutation,
	useDeleteRedemptionMutation,
	useGetCustomersQuery,
	useGetPlansQuery,
	useGetRedemptionsQuery,
	useGetSubscriptionsQuery,
	useGetTopUpsQuery,
	useRedeemMutation,
} from "@/lib/store";
import { getErrorMessage } from "@/lib/store";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

function fmt(n: number | undefined) {
	return (n ?? 0).toFixed(2);
}

export default function BillingPage() {
	const { t } = useTranslation("governance");
	const { data: customersData } = useGetCustomersQuery();
	const customers = customersData?.customers ?? [];
	const { data: redemptions = [] } = useGetRedemptionsQuery();
	const { data: topups = [] } = useGetTopUpsQuery();
	const { data: plans = [] } = useGetPlansQuery();
	const { data: subscriptions = [] } = useGetSubscriptionsQuery();

	const [createRedemptions] = useCreateRedemptionsMutation();
	const [deleteRedemption] = useDeleteRedemptionMutation();
	const [redeem] = useRedeemMutation();
	const [createTopUp] = useCreateTopUpMutation();
	const [createPlan] = useCreatePlanMutation();
	const [deletePlan] = useDeletePlanMutation();
	const [createSubscription] = useCreateSubscriptionMutation();

	const [redeemAmount, setRedeemAmount] = useState("");
	const [redeemCount, setRedeemCount] = useState("1");
	const [redeemNote, setRedeemNote] = useState("");
	const [redeemCode, setRedeemCode] = useState("");
	const [redeemCustomer, setRedeemCustomer] = useState("");
	const [topupCustomer, setTopupCustomer] = useState("");
	const [topupAmount, setTopupAmount] = useState("");
	const [topupNote, setTopupNote] = useState("");
	const [planName, setPlanName] = useState("");
	const [planAmount, setPlanAmount] = useState("");
	const [planQuota, setPlanQuota] = useState("");
	const [planPeriod, setPlanPeriod] = useState<"day" | "month" | "year">("month");
	const [subCustomer, setSubCustomer] = useState("");
	const [subPlan, setSubPlan] = useState("");

	const customerName = (id: string) => customers.find((c) => c.id === id)?.name ?? id;

	const run = async (fn: () => Promise<unknown>, okMsg: string) => {
		try {
			await fn();
			toast.success(okMsg);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	return (
		<div className="mx-auto w-full max-w-6xl space-y-6 p-4">
			<div>
				<h1 className="text-xl font-semibold">{t("billing.title", "Биллинг")}</h1>
				<p className="text-muted-foreground text-sm">
					{t("billing.subtitle", "Пополнения, коды активации и подписки. Баланс учитывается отдельно и пока не влияет на лимиты бюджета.")}
				</p>
			</div>

			<Tabs defaultValue="redemptions">
				<TabsList>
					<TabsTrigger value="redemptions">{t("billing.tabs.redemptions", "Коды активации")}</TabsTrigger>
					<TabsTrigger value="topups">{t("billing.tabs.topups", "Пополнения")}</TabsTrigger>
					<TabsTrigger value="plans">{t("billing.tabs.plans", "Тарифы")}</TabsTrigger>
					<TabsTrigger value="subscriptions">{t("billing.tabs.subscriptions", "Подписки")}</TabsTrigger>
				</TabsList>

				<TabsContent value="redemptions" className="space-y-4">
					<Card>
						<CardHeader>
							<CardTitle>{t("billing.createRedemptions", "Создать коды")}</CardTitle>
						</CardHeader>
						<CardContent className="flex flex-wrap items-end gap-3">
							<div className="space-y-1">
								<Label>{t("billing.amount", "Сумма")}</Label>
								<Input value={redeemAmount} onChange={(e) => setRedeemAmount(e.target.value)} type="number" className="w-32" />
							</div>
							<div className="space-y-1">
								<Label>{t("billing.count", "Количество")}</Label>
								<Input value={redeemCount} onChange={(e) => setRedeemCount(e.target.value)} type="number" className="w-24" />
							</div>
							<div className="space-y-1">
								<Label>{t("billing.note", "Заметка")}</Label>
								<Input value={redeemNote} onChange={(e) => setRedeemNote(e.target.value)} className="w-48" />
							</div>
							<Button
								onClick={() =>
									run(
										() => createRedemptions({ amount: Number(redeemAmount), count: Number(redeemCount) || 1, note: redeemNote }).unwrap(),
										t("billing.created", "Коды созданы"),
									)
								}
							>
								{t("billing.create", "Создать")}
							</Button>
						</CardContent>
					</Card>

					<Card>
						<CardHeader>
							<CardTitle>{t("billing.redeem", "Активировать код")}</CardTitle>
						</CardHeader>
						<CardContent className="flex flex-wrap items-end gap-3">
							<div className="space-y-1">
								<Label>{t("billing.code", "Код")}</Label>
								<Input value={redeemCode} onChange={(e) => setRedeemCode(e.target.value)} className="w-48" />
							</div>
							<div className="space-y-1">
								<Label>{t("billing.customer", "Клиент")}</Label>
								<Select value={redeemCustomer} onValueChange={setRedeemCustomer}>
									<SelectTrigger className="w-56">
										<SelectValue placeholder={t("billing.selectCustomer", "Выберите клиента")} />
									</SelectTrigger>
									<SelectContent>
										{customers.map((c) => (
											<SelectItem key={c.id} value={c.id}>
												{c.name}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</div>
							<Button
								onClick={() =>
									run(() => redeem({ code: redeemCode, customer_id: redeemCustomer }).unwrap(), t("billing.redeemed", "Код активирован"))
								}
							>
								{t("billing.redeem", "Активировать")}
							</Button>
						</CardContent>
					</Card>

					<Card>
						<CardHeader>
							<CardTitle>{t("billing.redemptionsList", "Коды")}</CardTitle>
						</CardHeader>
						<CardContent>
							<Table>
								<TableHeader>
									<TableRow>
										<TableHead>{t("billing.code", "Код")}</TableHead>
										<TableHead>{t("billing.amount", "Сумма")}</TableHead>
										<TableHead>{t("billing.status", "Статус")}</TableHead>
										<TableHead>{t("billing.redeemedBy", "Активировал")}</TableHead>
										<TableHead />
									</TableRow>
								</TableHeader>
								<TableBody>
									{redemptions.map((r) => (
										<TableRow key={r.id}>
											<TableCell className="font-mono text-xs">{r.code}</TableCell>
											<TableCell>{fmt(r.amount)}</TableCell>
											<TableCell>{r.status}</TableCell>
											<TableCell>{r.redeemed_by ? customerName(r.redeemed_by) : "—"}</TableCell>
											<TableCell>
												<Button variant="ghost" size="sm" onClick={() => run(() => deleteRedemption(r.id).unwrap(), t("billing.deleted", "Удалено"))}>
													{t("billing.delete", "Удалить")}
												</Button>
											</TableCell>
										</TableRow>
									))}
								</TableBody>
							</Table>
						</CardContent>
					</Card>
				</TabsContent>

				<TabsContent value="topups" className="space-y-4">
					<Card>
						<CardHeader>
							<CardTitle>{t("billing.manualTopUp", "Ручное пополнение")}</CardTitle>
						</CardHeader>
						<CardContent className="flex flex-wrap items-end gap-3">
							<div className="space-y-1">
								<Label>{t("billing.customer", "Клиент")}</Label>
								<Select value={topupCustomer} onValueChange={setTopupCustomer}>
									<SelectTrigger className="w-56">
										<SelectValue placeholder={t("billing.selectCustomer", "Выберите клиента")} />
									</SelectTrigger>
									<SelectContent>
										{customers.map((c) => (
											<SelectItem key={c.id} value={c.id}>
												{c.name}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</div>
							<div className="space-y-1">
								<Label>{t("billing.amount", "Сумма")}</Label>
								<Input value={topupAmount} onChange={(e) => setTopupAmount(e.target.value)} type="number" className="w-32" />
							</div>
							<div className="space-y-1">
								<Label>{t("billing.note", "Заметка")}</Label>
								<Input value={topupNote} onChange={(e) => setTopupNote(e.target.value)} className="w-48" />
							</div>
							<Button
								onClick={() =>
									run(
										() => createTopUp({ customer_id: topupCustomer, amount: Number(topupAmount), note: topupNote }).unwrap(),
										t("billing.toppedUp", "Баланс пополнен"),
									)
								}
							>
								{t("billing.topUp", "Пополнить")}
							</Button>
						</CardContent>
					</Card>

					<Card>
						<CardHeader>
							<CardTitle>{t("billing.topupsList", "История пополнений")}</CardTitle>
						</CardHeader>
						<CardContent>
							<Table>
								<TableHeader>
									<TableRow>
										<TableHead>{t("billing.customer", "Клиент")}</TableHead>
										<TableHead>{t("billing.amount", "Сумма")}</TableHead>
										<TableHead>{t("billing.method", "Способ")}</TableHead>
										<TableHead>{t("billing.note", "Заметка")}</TableHead>
									</TableRow>
								</TableHeader>
								<TableBody>
									{topups.map((tp) => (
										<TableRow key={tp.id}>
											<TableCell>{customerName(tp.customer_id)}</TableCell>
											<TableCell>{fmt(tp.amount)}</TableCell>
											<TableCell>{tp.method}</TableCell>
											<TableCell>{tp.note || "—"}</TableCell>
										</TableRow>
									))}
								</TableBody>
							</Table>
						</CardContent>
					</Card>
				</TabsContent>

				<TabsContent value="plans" className="space-y-4">
					<Card>
						<CardHeader>
							<CardTitle>{t("billing.createPlan", "Создать тариф")}</CardTitle>
						</CardHeader>
						<CardContent className="flex flex-wrap items-end gap-3">
							<div className="space-y-1">
								<Label>{t("billing.name", "Название")}</Label>
								<Input value={planName} onChange={(e) => setPlanName(e.target.value)} className="w-48" />
							</div>
							<div className="space-y-1">
								<Label>{t("billing.price", "Цена")}</Label>
								<Input value={planAmount} onChange={(e) => setPlanAmount(e.target.value)} type="number" className="w-32" />
							</div>
							<div className="space-y-1">
								<Label>{t("billing.quota", "Начисление за период")}</Label>
								<Input value={planQuota} onChange={(e) => setPlanQuota(e.target.value)} type="number" className="w-40" />
							</div>
							<div className="space-y-1">
								<Label>{t("billing.period", "Период")}</Label>
								<Select value={planPeriod} onValueChange={(v) => setPlanPeriod(v as "day" | "month" | "year")}>
									<SelectTrigger className="w-32">
										<SelectValue />
									</SelectTrigger>
									<SelectContent>
										<SelectItem value="day">{t("billing.periodDay", "День")}</SelectItem>
										<SelectItem value="month">{t("billing.periodMonth", "Месяц")}</SelectItem>
										<SelectItem value="year">{t("billing.periodYear", "Год")}</SelectItem>
									</SelectContent>
								</Select>
							</div>
							<Button
								onClick={() =>
									run(
										() =>
											createPlan({
												name: planName,
												amount: Number(planAmount),
												quota_amount: Number(planQuota),
												period: planPeriod,
												enabled: true,
											}).unwrap(),
										t("billing.planCreated", "Тариф создан"),
									)
								}
							>
								{t("billing.create", "Создать")}
							</Button>
						</CardContent>
					</Card>

					<Card>
						<CardHeader>
							<CardTitle>{t("billing.plansList", "Тарифы")}</CardTitle>
						</CardHeader>
						<CardContent>
							<Table>
								<TableHeader>
									<TableRow>
										<TableHead>{t("billing.name", "Название")}</TableHead>
										<TableHead>{t("billing.price", "Цена")}</TableHead>
										<TableHead>{t("billing.quota", "Начисление")}</TableHead>
										<TableHead>{t("billing.period", "Период")}</TableHead>
										<TableHead />
									</TableRow>
								</TableHeader>
								<TableBody>
									{plans.map((p) => (
										<TableRow key={p.id}>
											<TableCell>{p.name}</TableCell>
											<TableCell>{fmt(p.amount)}</TableCell>
											<TableCell>{fmt(p.quota_amount)}</TableCell>
											<TableCell>{p.period}</TableCell>
											<TableCell>
												<Button variant="ghost" size="sm" onClick={() => run(() => deletePlan(p.id).unwrap(), t("billing.deleted", "Удалено"))}>
													{t("billing.delete", "Удалить")}
												</Button>
											</TableCell>
										</TableRow>
									))}
								</TableBody>
							</Table>
						</CardContent>
					</Card>
				</TabsContent>

				<TabsContent value="subscriptions" className="space-y-4">
					<Card>
						<CardHeader>
							<CardTitle>{t("billing.createSubscription", "Оформить подписку")}</CardTitle>
						</CardHeader>
						<CardContent className="flex flex-wrap items-end gap-3">
							<div className="space-y-1">
								<Label>{t("billing.customer", "Клиент")}</Label>
								<Select value={subCustomer} onValueChange={setSubCustomer}>
									<SelectTrigger className="w-56">
										<SelectValue placeholder={t("billing.selectCustomer", "Выберите клиента")} />
									</SelectTrigger>
									<SelectContent>
										{customers.map((c) => (
											<SelectItem key={c.id} value={c.id}>
												{c.name}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</div>
							<div className="space-y-1">
								<Label>{t("billing.plan", "Тариф")}</Label>
								<Select value={subPlan} onValueChange={setSubPlan}>
									<SelectTrigger className="w-56">
										<SelectValue placeholder={t("billing.selectPlan", "Выберите тариф")} />
									</SelectTrigger>
									<SelectContent>
										{plans.map((p) => (
											<SelectItem key={p.id} value={p.id}>
												{p.name}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</div>
							<Button
								onClick={() =>
									run(
										() => createSubscription({ customer_id: subCustomer, plan_id: subPlan }).unwrap(),
										t("billing.subscribed", "Подписка оформлена"),
									)
								}
							>
								{t("billing.subscribe", "Оформить")}
							</Button>
						</CardContent>
					</Card>

					<Card>
						<CardHeader>
							<CardTitle>{t("billing.subscriptionsList", "Подписки")}</CardTitle>
						</CardHeader>
						<CardContent>
							<Table>
								<TableHeader>
									<TableRow>
										<TableHead>{t("billing.customer", "Клиент")}</TableHead>
										<TableHead>{t("billing.plan", "Тариф")}</TableHead>
										<TableHead>{t("billing.status", "Статус")}</TableHead>
										<TableHead>{t("billing.expiresAt", "Истекает")}</TableHead>
									</TableRow>
								</TableHeader>
								<TableBody>
									{subscriptions.map((s) => (
										<TableRow key={s.id}>
											<TableCell>{customerName(s.customer_id)}</TableCell>
											<TableCell>{plans.find((p) => p.id === s.plan_id)?.name ?? s.plan_id}</TableCell>
											<TableCell>{s.status}</TableCell>
											<TableCell>{s.expires_at ? new Date(s.expires_at).toLocaleDateString() : "—"}</TableCell>
										</TableRow>
									))}
								</TableBody>
							</Table>
						</CardContent>
					</Card>
				</TabsContent>
			</Tabs>
		</div>
	);
}
