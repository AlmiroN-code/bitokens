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
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { useDebouncedValue } from "@/hooks/useDebounce";
import {
	getErrorMessage,
	OrgProject,
	useCreateOrgProjectMutation,
	useDeleteOrgProjectMutation,
	useGetOrgProjectsQuery,
	useUpdateOrgProjectMutation,
} from "@/lib/store";
import { FolderKanban, Pencil, Plus, Search, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

const PAGE_SIZE = 25;

interface ProjectFormState {
	name: string;
	description: string;
	is_active: boolean;
}

const emptyForm: ProjectFormState = { name: "", description: "", is_active: true };

export default function ProjectsIndexView() {
	const { t } = useTranslation("governance");
	const [search, setSearch] = useState("");
	const [offset, setOffset] = useState(0);
	const debouncedSearch = useDebouncedValue(search, 300);

	const { data, isLoading, error } = useGetOrgProjectsQuery({
		limit: PAGE_SIZE,
		offset,
		search: debouncedSearch || undefined,
	});
	const [createProject, { isLoading: creating }] = useCreateOrgProjectMutation();
	const [updateProject, { isLoading: updating }] = useUpdateOrgProjectMutation();
	const [deleteProject] = useDeleteOrgProjectMutation();

	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<OrgProject | null>(null);
	const [form, setForm] = useState<ProjectFormState>(emptyForm);
	const [deleteTarget, setDeleteTarget] = useState<OrgProject | null>(null);

	const projects = data?.projects ?? [];
	const total = data?.pagination?.total ?? 0;

	const openCreate = () => {
		setEditing(null);
		setForm(emptyForm);
		setDialogOpen(true);
	};

	const openEdit = (project: OrgProject) => {
		setEditing(project);
		setForm({
			name: project.name,
			description: project.description ?? "",
			is_active: project.is_active,
		});
		setDialogOpen(true);
	};

	const handleSave = async () => {
		if (!form.name.trim()) {
			toast.error(t("projects.nameRequired"));
			return;
		}
		try {
			if (editing) {
				await updateProject({
					id: editing.id,
					data: { name: form.name, description: form.description, is_active: form.is_active },
				}).unwrap();
				toast.success(t("projects.updated"));
			} else {
				await createProject({ name: form.name, description: form.description }).unwrap();
				toast.success(t("projects.created"));
			}
			setDialogOpen(false);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const handleDelete = async () => {
		if (!deleteTarget) return;
		try {
			await deleteProject(deleteTarget.id).unwrap();
			toast.success(t("projects.deleted"));
			setDeleteTarget(null);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
	const currentPage = Math.floor(offset / PAGE_SIZE) + 1;

	return (
		<>
			<PageTitle title={t("projects.title")}>{t("projects.description")}</PageTitle>
			<div className="flex grow flex-col overflow-y-auto">
				<div className="mb-4 flex flex-wrap items-center gap-3">
					<div className="relative max-w-sm flex-1">
						<Search className="text-muted-foreground absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2" />
						<Input
							aria-label={t("projects.searchAria")}
							placeholder={t("projects.searchPlaceholder")}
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
						{t("projects.add")}
					</Button>
				</div>

				<div className="rounded-md border">
					<Table>
						<TableHeader>
							<TableRow>
								<TableHead>{t("projects.colName")}</TableHead>
								<TableHead>{t("projects.colDescription")}</TableHead>
								<TableHead>{t("projects.colStatus")}</TableHead>
								<TableHead className="w-[100px] text-right">{t("projects.colActions")}</TableHead>
							</TableRow>
						</TableHeader>
						<TableBody>
							{isLoading ? (
								<TableRow>
									<TableCell colSpan={4} className="text-muted-foreground py-8 text-center">
										{t("projects.loading")}
									</TableCell>
								</TableRow>
							) : error ? (
								<TableRow>
									<TableCell colSpan={4} className="text-destructive py-8 text-center">
										{getErrorMessage(error)}
									</TableCell>
								</TableRow>
							) : projects.length === 0 ? (
								<TableRow>
									<TableCell colSpan={4} className="py-12 text-center">
										<FolderKanban className="text-muted-foreground mx-auto mb-3 h-10 w-10" strokeWidth={1} />
										<p className="text-muted-foreground">{t("projects.empty")}</p>
									</TableCell>
								</TableRow>
							) : (
								projects.map((project) => (
									<TableRow key={project.id}>
										<TableCell className="font-medium">{project.name}</TableCell>
										<TableCell className="text-muted-foreground max-w-xs truncate">
											{project.description || "—"}
										</TableCell>
										<TableCell>
											{project.is_active ? (
												<Badge variant="secondary">{t("projects.active")}</Badge>
											) : (
												<Badge variant="outline">{t("projects.inactive")}</Badge>
											)}
										</TableCell>
										<TableCell className="text-right">
											<div className="flex justify-end gap-1">
												<Button variant="ghost" size="icon" onClick={() => openEdit(project)} aria-label={t("projects.edit")}>
													<Pencil className="h-4 w-4" />
												</Button>
												<Button
													variant="ghost"
													size="icon"
													onClick={() => setDeleteTarget(project)}
													aria-label={t("projects.delete")}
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
							{t("projects.pageInfo", { current: currentPage, total: totalPages })}
						</span>
						<div className="flex gap-2">
							<Button variant="outline" size="sm" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>
								{t("projects.prev")}
							</Button>
							<Button
								variant="outline"
								size="sm"
								disabled={offset + PAGE_SIZE >= total}
								onClick={() => setOffset(offset + PAGE_SIZE)}
							>
								{t("projects.next")}
							</Button>
						</div>
					</div>
				)}
			</div>

			<Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{editing ? t("projects.editTitle") : t("projects.add")}</DialogTitle>
						<DialogDescription>{t("projects.dialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="space-y-4 py-2">
						<div className="space-y-2">
							<Label htmlFor="project-name">{t("projects.colName")}</Label>
							<Input
								id="project-name"
								value={form.name}
								onChange={(e) => setForm({ ...form, name: e.target.value })}
								placeholder={t("projects.namePlaceholder")}
							/>
						</div>
						<div className="space-y-2">
							<Label htmlFor="project-desc">{t("projects.colDescription")}</Label>
							<Textarea
								id="project-desc"
								value={form.description}
								onChange={(e) => setForm({ ...form, description: e.target.value })}
								placeholder={t("projects.descriptionPlaceholder")}
							/>
						</div>
						{editing && (
							<div className="flex items-center justify-between">
								<Label htmlFor="project-active">{t("projects.active")}</Label>
								<Switch
									id="project-active"
									checked={form.is_active}
									onCheckedChange={(v) => setForm({ ...form, is_active: v })}
								/>
							</div>
						)}
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDialogOpen(false)}>
							{t("projects.cancel")}
						</Button>
						<Button onClick={handleSave} disabled={creating || updating}>
							{t("projects.save")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			<Dialog open={!!deleteTarget} onOpenChange={(open) => !open && setDeleteTarget(null)}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{t("projects.deleteTitle")}</DialogTitle>
						<DialogDescription>{t("projects.deleteDescription", { name: deleteTarget?.name ?? "" })}</DialogDescription>
					</DialogHeader>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDeleteTarget(null)}>
							{t("projects.cancel")}
						</Button>
						<Button variant="destructive" onClick={handleDelete}>
							{t("projects.delete")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</>
	);
}
