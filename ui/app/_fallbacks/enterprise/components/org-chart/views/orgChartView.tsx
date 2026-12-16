import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
	useGetBusinessUnitsQuery,
	useGetOrgProjectsQuery,
	useGetOrgUsersQuery,
} from "@/lib/store";
import { Building2, ChevronRight, FolderKanban, Network, Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";

function Section({
	icon,
	title,
	count,
	children,
	defaultOpen = false,
}: {
	icon: React.ReactNode;
	title: string;
	count: number;
	children: React.ReactNode;
	defaultOpen?: boolean;
}) {
	const [open, setOpen] = useState(defaultOpen);
	return (
		<div className="rounded-md border">
			<button
				type="button"
				onClick={() => setOpen((v) => !v)}
				className="hover:bg-muted/50 flex w-full items-center gap-2 px-3 py-2 text-left"
			>
				<ChevronRight className={`text-muted-foreground size-4 transition-transform ${open ? "rotate-90" : ""}`} />
				{icon}
				<span className="flex-1 text-sm font-medium">{title}</span>
				<Badge variant="outline">{count}</Badge>
			</button>
			{open && <div className="border-t px-3 py-2">{children}</div>}
		</div>
	);
}

export function OrgChartView() {
	const { t } = useTranslation("governance");
	const { data: buData, isLoading: buLoading } = useGetBusinessUnitsQuery({ limit: 200 });
	const { data: projData, isLoading: projLoading } = useGetOrgProjectsQuery({ limit: 200 });
	const { data: usersData, isLoading: usersLoading } = useGetOrgUsersQuery({ limit: 500 });

	const businessUnits = buData?.business_units ?? [];
	const projects = projData?.projects ?? [];
	const users = usersData?.users ?? [];

	const teamsMap = new Map<string, { id: string; name: string; members: typeof users }>();
	for (const u of users) {
		for (const team of u.teams ?? []) {
			const entry = teamsMap.get(team.id) ?? { id: team.id, name: team.name, members: [] };
			entry.members.push(u);
			teamsMap.set(team.id, entry);
		}
	}
	const teams = Array.from(teamsMap.values());

	const loading = buLoading || projLoading || usersLoading;

	return (
		<div className="flex w-full flex-col gap-4 p-4" data-testid="org-chart-view">
			<div className="flex items-center gap-2">
				<Network className="text-muted-foreground size-5" />
				<div>
					<h1 className="text-lg font-semibold">{t("orgChart.title")}</h1>
					<p className="text-muted-foreground text-xs">{t("orgChart.subtitle")}</p>
				</div>
			</div>

			{loading ? (
				<div className="space-y-2">
					{Array.from({ length: 4 }).map((_, i) => (
						<Skeleton key={i} className="h-10 w-full" />
					))}
				</div>
			) : (
				<div className="space-y-2">
					<Section icon={<Building2 className="text-muted-foreground size-4" />} title={t("orgChart.businessUnits")} count={businessUnits.length} defaultOpen>
						{businessUnits.length === 0 ? (
							<p className="text-muted-foreground py-2 text-xs">{t("orgChart.noBusinessUnits")}</p>
						) : (
							<ul className="space-y-1">
								{businessUnits.map((bu) => (
									<li key={bu.id} className="flex items-center justify-between rounded px-2 py-1 text-sm hover:bg-muted/40">
										<span>{bu.name}</span>
										<span className="text-muted-foreground text-xs">
											{t("orgChart.usersCount", { count: bu.user_count ?? 0 })}
										</span>
									</li>
								))}
							</ul>
						)}
					</Section>

					<Section icon={<FolderKanban className="text-muted-foreground size-4" />} title={t("orgChart.projects")} count={projects.length}>
						{projects.length === 0 ? (
							<p className="text-muted-foreground py-2 text-xs">{t("orgChart.noProjects")}</p>
						) : (
							<ul className="space-y-1">
								{projects.map((p) => (
									<li key={p.id} className="flex items-center justify-between rounded px-2 py-1 text-sm hover:bg-muted/40">
										<span className="flex items-center gap-2">
											{p.name}
											{!p.is_active && <Badge variant="outline">{t("orgChart.inactive")}</Badge>}
										</span>
										<span className="text-muted-foreground text-xs">
											{t("orgChart.membersCount", { count: p.member_count ?? 0 })}
										</span>
									</li>
								))}
							</ul>
						)}
					</Section>

					<Section icon={<Users className="text-muted-foreground size-4" />} title={t("orgChart.teams")} count={teams.length}>
						{teams.length === 0 ? (
							<p className="text-muted-foreground py-2 text-xs">{t("orgChart.noTeams")}</p>
						) : (
							<ul className="space-y-1">
								{teams.map((team) => (
									<li key={team.id} className="rounded px-2 py-1 text-sm hover:bg-muted/40">
										<div className="flex items-center justify-between">
											<span className="font-medium">{team.name}</span>
											<span className="text-muted-foreground text-xs">
												{t("orgChart.membersCount", { count: team.members.length })}
											</span>
										</div>
										<div className="text-muted-foreground mt-0.5 flex flex-wrap gap-1 text-xs">
											{team.members.map((m) => (
												<span key={m.id} className="bg-muted rounded px-1.5 py-0.5">
													{m.name || m.email}
												</span>
											))}
										</div>
									</li>
								))}
							</ul>
						)}
					</Section>
				</div>
			)}
		</div>
	);
}
