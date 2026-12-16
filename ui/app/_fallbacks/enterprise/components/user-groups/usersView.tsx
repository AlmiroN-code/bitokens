import PageTitle from "@/components/pageTitle";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useDebouncedValue } from "@/hooks/useDebounce";
import {
	getErrorMessage,
	OrgUser,
	useCreateOrgUserMutation,
	useDeleteOrgUserMutation,
	useGetOrgRolesQuery,
	useGetOrgUsersQuery,
	useUpdateOrgUserMutation,
	useUpdateOrgUserRoleMutation,
} from "@/lib/store";
import { Pencil, Plus, Search, Trash2, Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

const PAGE_SIZE = 25;

interface UserFormState {
	name: string;
	email: string;
	role_id: string;
	is_service_account: boolean;
}

const emptyForm: UserFormState = { name: "", email: "", role_id: "", is_service_account: false };

export default function UsersView() {
	const { t } = useTranslation("governance");
	const [search, setSearch] = useState("");
	const [offset, setOffset] = useState(0);
	const debouncedSearch = useDebouncedValue(search, 300);

	const { data, isLoading, error } = useGetOrgUsersQuery({
		limit: PAGE_SIZE,
		offset,
		search: debouncedSearch || undefined,
	});
	const { data: rolesData } = useGetOrgRolesQuery();
	const [createUser, { isLoading: creating }] = useCreateOrgUserMutation();
	const [updateUser, { isLoading: updating }] = useUpdateOrgUserMutation();
	const [deleteUser] = useDeleteOrgUserMutation();
	const [updateRole] = useUpdateOrgUserRoleMutation();

	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<OrgUser | null>(null);
	const [form, setForm] = useState<UserFormState>(emptyForm);
	const [deleteTarget, setDeleteTarget] = useState<OrgUser | null>(null);

	const roles = rolesData?.roles ?? [];
	const users = data?.users ?? [];
	const total = data?.total_count ?? 0;

	const openCreate = () => {
		setEditing(null);
		setForm(emptyForm);
		setDialogOpen(true);
	};

	const openEdit = (user: OrgUser) => {
		setEditing(user);
		setForm({
			name: user.name,
			email: user.email,
			role_id: user.role_id ? String(user.role_id) : "",
			is_service_account: user.is_service_account,
		});
		setDialogOpen(true);
	};

	const handleSave = async () => {
		if (!form.name.trim() || !form.email.trim()) {
			toast.error(t("users.nameEmailRequired"));
			return;
		}
		try {
			if (editing) {
				await updateUser({
					id: editing.id,
					data: { name: form.name, email: form.email, is_service_account: form.is_service_account },
				}).unwrap();
				const newRoleId = form.role_id ? Number(form.role_id) : null;
				if (newRoleId !== (editing.role_id ?? null)) {
					await updateRole({ id: editing.id, role_id: newRoleId }).unwrap();
				}
				toast.success(t("users.updated"));
			} else {
				await createUser({
					name: form.name,
					email: form.email,
					role_id: form.role_id ? Number(form.role_id) : null,
					is_service_account: form.is_service_account,
				}).unwrap();
				toast.success(t("users.created"));
			}
			setDialogOpen(false);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const handleDelete = async () => {
		if (!deleteTarget) return;
		try {
			await deleteUser(deleteTarget.id).unwrap();
			toast.success(t("users.deleted"));
			setDeleteTarget(null);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const handleRoleChange = async (user: OrgUser, roleId: string) => {
		try {
			await updateRole({ id: user.id, role_id: roleId ? Number(roleId) : null }).unwrap();
			toast.success(t("users.roleUpdated"));
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
	const currentPage = Math.floor(offset / PAGE_SIZE) + 1;

	return (
		<>
			<PageTitle title={t("users.title")}>{t("users.description")}</PageTitle>
			<div className="flex grow flex-col overflow-y-auto">
				<div className="mb-4 flex flex-wrap items-center gap-3">
					<div className="relative max-w-sm flex-1">
						<Search className="text-muted-foreground absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2" />
						<Input
							aria-label={t("users.searchAria")}
							placeholder={t("users.searchPlaceholder")}
							value={search}
							onChange={(e) => {
								setSearch(e.target.value);
								setOffset(0);
							}}
							className="pl-9"
						/>
					</div>
					<Button onClick={openCreate} className="ml-auto">
						<Plus className="mr-2 h-4 w-4" />
						{t("users.addUser")}
					</Button>
				</div>

				<div className="rounded-md border">
					<Table>
						<TableHeader>
							<TableRow>
								<TableHead>{t("users.colName")}</TableHead>
								<TableHead>{t("users.colEmail")}</TableHead>
								<TableHead>{t("users.colRole")}</TableHead>
								<TableHead>{t("users.colTeams")}</TableHead>
								<TableHead className="w-[100px] text-right">{t("users.colActions")}</TableHead>
							</TableRow>
						</TableHeader>
						<TableBody>
							{isLoading ? (
								<TableRow>
									<TableCell colSpan={5} className="text-muted-foreground py-8 text-center">
										{t("users.loading")}
									</TableCell>
								</TableRow>
							) : error ? (
								<TableRow>
									<TableCell colSpan={5} className="text-destructive py-8 text-center">
										{getErrorMessage(error)}
									</TableCell>
								</TableRow>
							) : users.length === 0 ? (
								<TableRow>
									<TableCell colSpan={5} className="py-12 text-center">
										<Users className="text-muted-foreground mx-auto mb-3 h-10 w-10" strokeWidth={1} />
										<p className="text-muted-foreground">{t("users.empty")}</p>
									</TableCell>
								</TableRow>
							) : (
								users.map((user) => (
									<TableRow key={user.id}>
										<TableCell className="font-medium">
											<div className="flex items-center gap-2">
												{user.name}
												{user.is_service_account && <Badge variant="secondary">{t("users.serviceAccount")}</Badge>}
											</div>
										</TableCell>
										<TableCell className="text-muted-foreground">{user.email}</TableCell>
										<TableCell>
											<Select
												value={user.role_id ? String(user.role_id) : "none"}
												onValueChange={(v) => handleRoleChange(user, v === "none" ? "" : v)}
											>
												<SelectTrigger className="h-8 w-[160px]">
													<SelectValue placeholder={t("users.noRole")} />
												</SelectTrigger>
												<SelectContent>
													<SelectItem value="none">{t("users.noRole")}</SelectItem>
													{roles.map((role) => (
														<SelectItem key={role.id} value={String(role.id)}>
															{role.name}
														</SelectItem>
													))}
												</SelectContent>
											</Select>
										</TableCell>
										<TableCell>
											<div className="flex flex-wrap gap-1">
												{(user.teams ?? []).map((team) => (
													<Badge key={team.id} variant="outline">
														{team.name}
													</Badge>
												))}
											</div>
										</TableCell>
										<TableCell className="text-right">
											<div className="flex justify-end gap-1">
												<Button variant="ghost" size="icon" onClick={() => openEdit(user)} aria-label={t("users.edit")}>
													<Pencil className="h-4 w-4" />
												</Button>
												<Button
													variant="ghost"
													size="icon"
													onClick={() => setDeleteTarget(user)}
													aria-label={t("users.delete")}
												>
													<Trash2 className="text-destructive h-4 w-4" />
												</Button>
											</div>
										</TableCell>
									</TableRow>
								))
							)}
						</TableBody>
					</Table>
				</div>

				{total > PAGE_SIZE && (
					<div className="mt-4 flex items-center justify-between">
						<span className="text-muted-foreground text-sm">
							{t("users.pageInfo", { current: currentPage, total: totalPages })}
						</span>
						<div className="flex gap-2">
							<Button
								variant="outline"
								size="sm"
								disabled={offset === 0}
								onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
							>
								{t("users.prev")}
							</Button>
							<Button
								variant="outline"
								size="sm"
								disabled={offset + PAGE_SIZE >= total}
								onClick={() => setOffset(offset + PAGE_SIZE)}
							>
								{t("users.next")}
							</Button>
						</div>
					</div>
				)}
			</div>

			<Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{editing ? t("users.editUser") : t("users.addUser")}</DialogTitle>
						<DialogDescription>{t("users.dialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="space-y-4 py-2">
						<div className="space-y-2">
							<Label htmlFor="user-name">{t("users.colName")}</Label>
							<Input
								id="user-name"
								value={form.name}
								onChange={(e) => setForm({ ...form, name: e.target.value })}
								placeholder={t("users.namePlaceholder")}
							/>
						</div>
						<div className="space-y-2">
							<Label htmlFor="user-email">{t("users.colEmail")}</Label>
							<Input
								id="user-email"
								type="email"
								value={form.email}
								onChange={(e) => setForm({ ...form, email: e.target.value })}
								placeholder={t("users.emailPlaceholder")}
							/>
						</div>
						<div className="space-y-2">
							<Label>{t("users.colRole")}</Label>
							<Select value={form.role_id || "none"} onValueChange={(v) => setForm({ ...form, role_id: v === "none" ? "" : v })}>
								<SelectTrigger>
									<SelectValue placeholder={t("users.noRole")} />
								</SelectTrigger>
								<SelectContent>
									<SelectItem value="none">{t("users.noRole")}</SelectItem>
									{roles.map((role) => (
										<SelectItem key={role.id} value={String(role.id)}>
											{role.name}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</div>
						<div className="flex items-center justify-between">
							<Label htmlFor="user-sa">{t("users.serviceAccount")}</Label>
							<Switch
								id="user-sa"
								checked={form.is_service_account}
								onCheckedChange={(v) => setForm({ ...form, is_service_account: v })}
							/>
						</div>
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDialogOpen(false)}>
							{t("users.cancel")}
						</Button>
						<Button onClick={handleSave} disabled={creating || updating}>
							{t("users.save")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			<Dialog open={!!deleteTarget} onOpenChange={(open) => !open && setDeleteTarget(null)}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{t("users.deleteTitle")}</DialogTitle>
						<DialogDescription>{t("users.deleteDescription", { name: deleteTarget?.name ?? "" })}</DialogDescription>
					</DialogHeader>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDeleteTarget(null)}>
							{t("users.cancel")}
						</Button>
						<Button variant="destructive" onClick={handleDelete}>
							{t("users.delete")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</>
	);
}
