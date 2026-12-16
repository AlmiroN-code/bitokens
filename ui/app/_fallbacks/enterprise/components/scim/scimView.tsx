import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
	getErrorMessage,
	useCreateSCIMGroupMutation,
	useCreateSCIMUserMutation,
	useDeleteSCIMGroupMutation,
	useDeleteSCIMUserMutation,
	useGetSCIMGroupsQuery,
	useGetSCIMUsersQuery,
	useUpdateSCIMUserMutation,
	type SCIMGroup,
	type SCIMUser,
} from "@/lib/store";
import { BookUser, Pencil, Plus, RefreshCw, Trash2, Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

const PAGE_SIZE = 100;

export default function SCIMView() {
	const { t } = useTranslation("config");
	const [tab, setTab] = useState("users");

	const [userPage, setUserPage] = useState(0);
	const { data: usersData, isLoading: usersLoading, isFetching: usersFetching, refetch: refetchUsers } = useGetSCIMUsersQuery(
		{ startIndex: userPage * PAGE_SIZE + 1, count: PAGE_SIZE },
		{ pollingInterval: 30000 },
	);
	const [createUser, { isLoading: creatingUser }] = useCreateSCIMUserMutation();
	const [updateUser, { isLoading: updatingUser }] = useUpdateSCIMUserMutation();
	const [deleteUser] = useDeleteSCIMUserMutation();

	const [groupPage, setGroupPage] = useState(0);
	const { data: groupsData, isLoading: groupsLoading, isFetching: groupsFetching, refetch: refetchGroups } = useGetSCIMGroupsQuery(
		{ startIndex: groupPage * PAGE_SIZE + 1, count: PAGE_SIZE },
		{ pollingInterval: 30000 },
	);
	const [createGroup, { isLoading: creatingGroup }] = useCreateSCIMGroupMutation();
	const [deleteGroup] = useDeleteSCIMGroupMutation();

	const [userDialog, setUserDialog] = useState(false);
	const [editingUser, setEditingUser] = useState<SCIMUser | null>(null);
	const [userForm, setUserForm] = useState({ userName: "", displayName: "", active: true });

	const [groupDialog, setGroupDialog] = useState(false);
	const [groupName, setGroupName] = useState("");

	const users = usersData?.Resources ?? [];
	const groups = groupsData?.Resources ?? [];

	const openCreateUser = () => {
		setEditingUser(null);
		setUserForm({ userName: "", displayName: "", active: true });
		setUserDialog(true);
	};

	const openEditUser = (u: SCIMUser) => {
		setEditingUser(u);
		setUserForm({ userName: u.userName, displayName: u.displayName ?? "", active: u.active ?? true });
		setUserDialog(true);
	};

	const saveUser = async () => {
		if (!userForm.userName.trim()) {
			toast.error(t("proxy.scimManagement.userNameRequired"));
			return;
		}
		const body = { userName: userForm.userName.trim(), displayName: userForm.displayName.trim(), active: userForm.active };
		try {
			if (editingUser?.id) {
				await updateUser({ id: editingUser.id, ...body }).unwrap();
				toast.success(t("proxy.scimManagement.userUpdated"));
			} else {
				await createUser(body).unwrap();
				toast.success(t("proxy.scimManagement.userCreated"));
			}
			setUserDialog(false);
		} catch (err: unknown) {
			toast.error(t("proxy.scimManagement.saveFailed"), { description: getErrorMessage(err) });
		}
	};

	const removeUser = async (u: SCIMUser) => {
		if (!u.id) return;
		if (!window.confirm(t("proxy.scimManagement.confirmDeleteUser", { name: u.userName }))) return;
		try {
			await deleteUser(u.id).unwrap();
			toast.success(t("proxy.scimManagement.userDeleted"));
		} catch {
			toast.error(t("proxy.scimManagement.deleteFailed"));
		}
	};

	const saveGroup = async () => {
		if (!groupName.trim()) {
			toast.error(t("proxy.scimManagement.groupNameRequired"));
			return;
		}
		try {
			await createGroup({ displayName: groupName.trim() }).unwrap();
			toast.success(t("proxy.scimManagement.groupCreated"));
			setGroupDialog(false);
			setGroupName("");
		} catch (err: unknown) {
			toast.error(t("proxy.scimManagement.saveFailed"), { description: getErrorMessage(err) });
		}
	};

	const removeGroup = async (g: SCIMGroup) => {
		if (!g.id) return;
		if (!window.confirm(t("proxy.scimManagement.confirmDeleteGroup", { name: g.displayName }))) return;
		try {
			await deleteGroup(g.id).unwrap();
			toast.success(t("proxy.scimManagement.groupDeleted"));
		} catch {
			toast.error(t("proxy.scimManagement.deleteFailed"));
		}
	};

	return (
		<div className="flex w-full flex-col gap-4 p-4" data-testid="scim-view">
			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex items-center gap-2">
					<BookUser className="text-muted-foreground size-5" />
					<div>
						<h1 className="text-lg font-semibold">{t("proxy.scimManagement.title")}</h1>
						<p className="text-muted-foreground text-xs">{t("proxy.scimManagement.subtitle")}</p>
					</div>
				</div>
			</div>

			<Tabs value={tab} onValueChange={setTab}>
				<TabsList>
					<TabsTrigger value="users">
						<Users className="mr-1.5 size-4" />
						{t("proxy.scimManagement.tabs.users")}
					</TabsTrigger>
					<TabsTrigger value="groups">
						<BookUser className="mr-1.5 size-4" />
						{t("proxy.scimManagement.tabs.groups")}
					</TabsTrigger>
				</TabsList>

				<TabsContent value="users" className="mt-3">
					<div className="mb-2 flex justify-end gap-2">
						<Button size="sm" variant="outline" onClick={() => refetchUsers()} disabled={usersFetching}>
							<RefreshCw className={`size-3.5 ${usersFetching ? "animate-spin" : ""}`} />
							{t("proxy.scimManagement.refresh")}
						</Button>
						<Button size="sm" onClick={openCreateUser}>
							<Plus className="size-4" />
							{t("proxy.scimManagement.addUser")}
						</Button>
					</div>
					<Card className="overflow-hidden">
						{usersLoading ? (
							<div className="space-y-2 p-4">
								{Array.from({ length: 5 }).map((_, i) => (
									<Skeleton key={i} className="h-9 w-full" />
								))}
							</div>
						) : users.length === 0 ? (
							<div className="text-muted-foreground p-8 text-center text-sm">{t("proxy.scimManagement.emptyUsers")}</div>
						) : (
							<div className="overflow-auto">
								<Table>
									<TableHeader>
										<TableRow>
											<TableHead>{t("proxy.scimManagement.columns.userName")}</TableHead>
											<TableHead>{t("proxy.scimManagement.columns.displayName")}</TableHead>
											<TableHead>{t("proxy.scimManagement.columns.active")}</TableHead>
											<TableHead className="text-right">{t("proxy.scimManagement.columns.actions")}</TableHead>
										</TableRow>
									</TableHeader>
									<TableBody>
										{users.map((u) => (
											<TableRow key={u.id}>
												<TableCell className="font-mono text-xs">{u.userName}</TableCell>
												<TableCell>{u.displayName || "-"}</TableCell>
												<TableCell>
													<Badge variant={u.active === false ? "outline" : "success"}>{u.active === false ? t("proxy.scimManagement.inactive") : t("proxy.scimManagement.active")}</Badge>
												</TableCell>
												<TableCell className="text-right">
													<div className="flex justify-end gap-1">
														<Button size="icon" variant="ghost" className="size-7" onClick={() => openEditUser(u)}>
															<Pencil className="size-3.5" />
														</Button>
														<Button size="icon" variant="ghost" className="size-7" onClick={() => removeUser(u)}>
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
				</TabsContent>

				<TabsContent value="groups" className="mt-3">
					<div className="mb-2 flex justify-end gap-2">
						<Button size="sm" variant="outline" onClick={() => refetchGroups()} disabled={groupsFetching}>
							<RefreshCw className={`size-3.5 ${groupsFetching ? "animate-spin" : ""}`} />
							{t("proxy.scimManagement.refresh")}
						</Button>
						<Button size="sm" onClick={() => setGroupDialog(true)}>
							<Plus className="size-4" />
							{t("proxy.scimManagement.addGroup")}
						</Button>
					</div>
					<Card className="overflow-hidden">
						{groupsLoading ? (
							<div className="space-y-2 p-4">
								{Array.from({ length: 5 }).map((_, i) => (
									<Skeleton key={i} className="h-9 w-full" />
								))}
							</div>
						) : groups.length === 0 ? (
							<div className="text-muted-foreground p-8 text-center text-sm">{t("proxy.scimManagement.emptyGroups")}</div>
						) : (
							<div className="overflow-auto">
								<Table>
									<TableHeader>
										<TableRow>
											<TableHead>{t("proxy.scimManagement.columns.groupName")}</TableHead>
											<TableHead>{t("proxy.scimManagement.columns.members")}</TableHead>
											<TableHead className="text-right">{t("proxy.scimManagement.columns.actions")}</TableHead>
										</TableRow>
									</TableHeader>
									<TableBody>
										{groups.map((g) => (
											<TableRow key={g.id}>
												<TableCell className="font-medium">{g.displayName}</TableCell>
												<TableCell className="text-muted-foreground text-xs">{g.members?.length ?? 0}</TableCell>
												<TableCell className="text-right">
													<Button size="icon" variant="ghost" className="size-7" onClick={() => removeGroup(g)}>
														<Trash2 className="size-3.5" />
													</Button>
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

			<Dialog open={userDialog} onOpenChange={setUserDialog}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{editingUser ? t("proxy.scimManagement.editUser") : t("proxy.scimManagement.addUser")}</DialogTitle>
						<DialogDescription>{t("proxy.scimManagement.userDialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="space-y-3">
						<div className="space-y-1">
							<Label htmlFor="scim-username" className="text-xs">
								{t("proxy.scimManagement.fields.userName")}
							</Label>
							<Input id="scim-username" value={userForm.userName} onChange={(e) => setUserForm((p) => ({ ...p, userName: e.target.value }))} placeholder="user@example.com" />
						</div>
						<div className="space-y-1">
							<Label htmlFor="scim-display" className="text-xs">
								{t("proxy.scimManagement.fields.displayName")}
							</Label>
							<Input id="scim-display" value={userForm.displayName} onChange={(e) => setUserForm((p) => ({ ...p, displayName: e.target.value }))} />
						</div>
						<label className="flex items-center gap-2 text-sm">
							<Switch checked={userForm.active} onCheckedChange={(v) => setUserForm((p) => ({ ...p, active: v }))} />
							{t("proxy.scimManagement.fields.active")}
						</label>
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setUserDialog(false)}>
							{t("proxy.scimManagement.cancel")}
						</Button>
						<Button onClick={saveUser} disabled={creatingUser || updatingUser}>
							{editingUser ? t("proxy.scimManagement.save") : t("proxy.scimManagement.create")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			<Dialog open={groupDialog} onOpenChange={setGroupDialog}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{t("proxy.scimManagement.addGroup")}</DialogTitle>
						<DialogDescription>{t("proxy.scimManagement.groupDialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="space-y-1">
						<Label htmlFor="scim-group" className="text-xs">
							{t("proxy.scimManagement.fields.groupName")}
						</Label>
						<Input id="scim-group" value={groupName} onChange={(e) => setGroupName(e.target.value)} placeholder="Engineering" />
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setGroupDialog(false)}>
							{t("proxy.scimManagement.cancel")}
						</Button>
						<Button onClick={saveGroup} disabled={creatingGroup}>
							{t("proxy.scimManagement.create")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	);
}
