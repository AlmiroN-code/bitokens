import PageTitle from "@/components/pageTitle";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import {
	getErrorMessage,
	OrgRole,
	useCreateOrgRoleMutation,
	useDeleteOrgRoleMutation,
	useGetOrgOperationsQuery,
	useGetOrgResourcesQuery,
	useGetOrgRolePermissionsQuery,
	useGetOrgRolesQuery,
	useUpdateOrgRolePermissionsMutation,
} from "@/lib/store";
import { Lock, Pencil, Plus, ShieldCheck, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

export default function RBACView() {
	const { t } = useTranslation("governance");
	const { data: rolesData, isLoading, error } = useGetOrgRolesQuery();
	const { data: resourcesData } = useGetOrgResourcesQuery();
	const { data: operationsData } = useGetOrgOperationsQuery();
	const [createRole, { isLoading: creating }] = useCreateOrgRoleMutation();
	const [deleteRole] = useDeleteOrgRoleMutation();
	const [updatePermissions, { isLoading: savingPerms }] = useUpdateOrgRolePermissionsMutation();

	const [dialogOpen, setDialogOpen] = useState(false);
	const [name, setName] = useState("");
	const [description, setDescription] = useState("");
	const [deleteTarget, setDeleteTarget] = useState<OrgRole | null>(null);
	const [permRole, setPermRole] = useState<OrgRole | null>(null);

	const roles = rolesData?.roles ?? [];
	const resources = resourcesData?.resources ?? [];
	const operations = operationsData?.operations ?? [];

	const openCreate = () => {
		setName("");
		setDescription("");
		setDialogOpen(true);
	};

	const handleCreate = async () => {
		if (!name.trim()) {
			toast.error(t("rbac.nameRequired"));
			return;
		}
		try {
			await createRole({ name, description }).unwrap();
			toast.success(t("rbac.created"));
			setDialogOpen(false);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const handleDelete = async () => {
		if (!deleteTarget) return;
		try {
			await deleteRole(deleteTarget.id).unwrap();
			toast.success(t("rbac.deleted"));
			setDeleteTarget(null);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	return (
		<>
			<PageTitle title={t("rbac.title")}>{t("rbac.description")}</PageTitle>
			<div className="flex grow flex-col overflow-y-auto">
				<div className="mb-4 flex items-center justify-end">
					<Button onClick={openCreate}>
						<Plus className="mr-2 h-4 w-4" />
						{t("rbac.addRole")}
					</Button>
				</div>

				<div className="rounded-md border">
					<Table>
						<TableHeader>
							<TableRow>
								<TableHead>{t("rbac.colName")}</TableHead>
								<TableHead>{t("rbac.colDescription")}</TableHead>
								<TableHead>{t("rbac.colType")}</TableHead>
								<TableHead className="w-[120px] text-right">{t("rbac.colActions")}</TableHead>
							</TableRow>
						</TableHeader>
						<TableBody>
							{isLoading ? (
								<TableRow>
									<TableCell colSpan={4} className="text-muted-foreground py-8 text-center">
										{t("rbac.loading")}
									</TableCell>
								</TableRow>
							) : error ? (
								<TableRow>
									<TableCell colSpan={4} className="text-destructive py-8 text-center">
										{getErrorMessage(error)}
									</TableCell>
								</TableRow>
							) : roles.length === 0 ? (
								<TableRow>
									<TableCell colSpan={4} className="py-12 text-center">
										<ShieldCheck className="text-muted-foreground mx-auto mb-3 h-10 w-10" strokeWidth={1} />
										<p className="text-muted-foreground">{t("rbac.empty")}</p>
									</TableCell>
								</TableRow>
							) : (
								roles.map((role) => (
									<TableRow key={role.id}>
										<TableCell className="font-medium">{role.name}</TableCell>
										<TableCell className="text-muted-foreground">{role.description || "—"}</TableCell>
										<TableCell>
											{role.is_system_role ? (
												<Badge variant="secondary" className="gap-1">
													<Lock className="h-3 w-3" />
													{t("rbac.systemRole")}
												</Badge>
											) : (
												<Badge variant="outline">{t("rbac.customRole")}</Badge>
											)}
										</TableCell>
										<TableCell className="text-right">
											<div className="flex justify-end gap-1">
												<Button
													variant="ghost"
													size="icon"
													onClick={() => setPermRole(role)}
													aria-label={t("rbac.editPermissions")}
												>
													<Pencil className="h-4 w-4" />
												</Button>
												{!role.is_system_role && (
													<Button
														variant="ghost"
														size="icon"
														onClick={() => setDeleteTarget(role)}
														aria-label={t("rbac.delete")}
													>
														<Trash2 className="text-destructive h-4 w-4" />
													</Button>
												)}
											</div>
										</TableCell>
									</TableRow>
								))
							)}
						</TableBody>
					</Table>
				</div>
			</div>

			<Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{t("rbac.addRole")}</DialogTitle>
						<DialogDescription>{t("rbac.dialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="space-y-4 py-2">
						<div className="space-y-2">
							<Label htmlFor="role-name">{t("rbac.colName")}</Label>
							<Input id="role-name" value={name} onChange={(e) => setName(e.target.value)} />
						</div>
						<div className="space-y-2">
							<Label htmlFor="role-desc">{t("rbac.colDescription")}</Label>
							<Input id="role-desc" value={description} onChange={(e) => setDescription(e.target.value)} />
						</div>
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDialogOpen(false)}>
							{t("rbac.cancel")}
						</Button>
						<Button onClick={handleCreate} disabled={creating}>
							{t("rbac.save")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			<Dialog open={!!deleteTarget} onOpenChange={(open) => !open && setDeleteTarget(null)}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{t("rbac.deleteTitle")}</DialogTitle>
						<DialogDescription>{t("rbac.deleteDescription", { name: deleteTarget?.name ?? "" })}</DialogDescription>
					</DialogHeader>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDeleteTarget(null)}>
							{t("rbac.cancel")}
						</Button>
						<Button variant="destructive" onClick={handleDelete}>
							{t("rbac.delete")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			{permRole && (
				<PermissionsDialog
					role={permRole}
					resources={resources}
					operations={operations}
					saving={savingPerms}
					onClose={() => setPermRole(null)}
					onSave={async (perms) => {
						try {
							await updatePermissions({ id: permRole.id, permissions: perms }).unwrap();
							toast.success(t("rbac.permissionsSaved"));
							setPermRole(null);
						} catch (err) {
							toast.error(getErrorMessage(err));
						}
					}}
				/>
			)}
		</>
	);
}

function PermissionsDialog({
	role,
	resources,
	operations,
	saving,
	onClose,
	onSave,
}: {
	role: OrgRole;
	resources: string[];
	operations: string[];
	saving: boolean;
	onClose: () => void;
	onSave: (perms: { resource: string; operation: string }[]) => void;
}) {
	const { t } = useTranslation("governance");
	const { data } = useGetOrgRolePermissionsQuery(role.id);
	const [selected, setSelected] = useState<Set<string>>(new Set());

	useEffect(() => {
		if (data?.permissions) {
			setSelected(new Set(data.permissions.map((p) => `${p.resource}:${p.operation}`)));
		}
	}, [data]);

	const toggle = (key: string) => {
		setSelected((prev) => {
			const next = new Set(prev);
			if (next.has(key)) next.delete(key);
			else next.add(key);
			return next;
		});
	};

	const handleSave = () => {
		const perms = Array.from(selected).map((key) => {
			const [resource, operation] = key.split(":");
			return { resource, operation };
		});
		onSave(perms);
	};

	return (
		<Dialog open onOpenChange={(open) => !open && onClose()}>
			<DialogContent className="max-h-[80vh] max-w-3xl overflow-hidden">
				<DialogHeader>
					<DialogTitle>{t("rbac.permissionsTitle", { name: role.name })}</DialogTitle>
					<DialogDescription>{t("rbac.permissionsDescription")}</DialogDescription>
				</DialogHeader>
				<div className="max-h-[55vh] overflow-auto rounded-md border">
					<Table>
						<TableHeader>
							<TableRow>
								<TableHead className="sticky left-0 bg-background">{t("rbac.resource")}</TableHead>
								{operations.map((op) => (
									<TableHead key={op} className="text-center capitalize">
										{op}
									</TableHead>
								))}
							</TableRow>
						</TableHeader>
						<TableBody>
							{resources.map((res) => (
								<TableRow key={res}>
									<TableCell className="sticky left-0 bg-background font-medium">{res}</TableCell>
									{operations.map((op) => {
										const key = `${res}:${op}`;
										return (
											<TableCell key={op} className="text-center">
												<Checkbox checked={selected.has(key)} onCheckedChange={() => toggle(key)} />
											</TableCell>
										);
									})}
								</TableRow>
							))}
						</TableBody>
					</Table>
				</div>
				<DialogFooter>
					<Button variant="outline" onClick={onClose}>
						{t("rbac.cancel")}
					</Button>
					<Button onClick={handleSave} disabled={saving}>
						{t("rbac.save")}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	);
}
