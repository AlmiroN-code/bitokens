import PageTitle from "@/components/pageTitle";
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useDebouncedValue } from "@/hooks/useDebounce";
import {
	getErrorMessage,
	OrgBusinessUnit,
	useCreateBusinessUnitMutation,
	useDeleteBusinessUnitMutation,
	useGetBusinessUnitsQuery,
	useUpdateBusinessUnitMutation,
} from "@/lib/store";
import { Building2, Pencil, Plus, Search, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

const PAGE_SIZE = 25;

export function BusinessUnitsView() {
	const { t } = useTranslation("governance");
	const [search, setSearch] = useState("");
	const [offset, setOffset] = useState(0);
	const debouncedSearch = useDebouncedValue(search, 300);

	const { data, isLoading, error } = useGetBusinessUnitsQuery({
		limit: PAGE_SIZE,
		offset,
		search: debouncedSearch || undefined,
	});
	const [createBU, { isLoading: creating }] = useCreateBusinessUnitMutation();
	const [updateBU, { isLoading: updating }] = useUpdateBusinessUnitMutation();
	const [deleteBU] = useDeleteBusinessUnitMutation();

	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<OrgBusinessUnit | null>(null);
	const [name, setName] = useState("");
	const [deleteTarget, setDeleteTarget] = useState<OrgBusinessUnit | null>(null);

	const units = data?.business_units ?? [];
	const total = data?.total_count ?? 0;

	const openCreate = () => {
		setEditing(null);
		setName("");
		setDialogOpen(true);
	};

	const openEdit = (bu: OrgBusinessUnit) => {
		setEditing(bu);
		setName(bu.name);
		setDialogOpen(true);
	};

	const handleSave = async () => {
		if (!name.trim()) {
			toast.error(t("businessUnits.nameRequired"));
			return;
		}
		try {
			if (editing) {
				await updateBU({ id: editing.id, data: { name } }).unwrap();
				toast.success(t("businessUnits.updated"));
			} else {
				await createBU({ name }).unwrap();
				toast.success(t("businessUnits.created"));
			}
			setDialogOpen(false);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const handleDelete = async () => {
		if (!deleteTarget) return;
		try {
			await deleteBU(deleteTarget.id).unwrap();
			toast.success(t("businessUnits.deleted"));
			setDeleteTarget(null);
		} catch (err) {
			toast.error(getErrorMessage(err));
		}
	};

	const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
	const currentPage = Math.floor(offset / PAGE_SIZE) + 1;

	return (
		<>
			<PageTitle title={t("businessUnits.title")}>{t("businessUnits.description")}</PageTitle>
			<div className="flex grow flex-col overflow-y-auto">
				<div className="mb-4 flex flex-wrap items-center gap-3">
					<div className="relative max-w-sm flex-1">
						<Search className="text-muted-foreground absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2" />
						<Input
							aria-label={t("businessUnits.searchAria")}
							placeholder={t("businessUnits.searchPlaceholder")}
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
						{t("businessUnits.add")}
					</Button>
				</div>

				<div className="rounded-md border">
					<Table>
						<TableHeader>
							<TableRow>
								<TableHead>{t("businessUnits.colName")}</TableHead>
								<TableHead>{t("businessUnits.colUsers")}</TableHead>
								<TableHead>{t("businessUnits.colCustomers")}</TableHead>
								<TableHead className="w-[100px] text-right">{t("businessUnits.colActions")}</TableHead>
							</TableRow>
						</TableHeader>
						<TableBody>
							{isLoading ? (
								<TableRow>
									<TableCell colSpan={4} className="text-muted-foreground py-8 text-center">
										{t("businessUnits.loading")}
									</TableCell>
								</TableRow>
							) : error ? (
								<TableRow>
									<TableCell colSpan={4} className="text-destructive py-8 text-center">
										{getErrorMessage(error)}
									</TableCell>
								</TableRow>
							) : units.length === 0 ? (
								<TableRow>
									<TableCell colSpan={4} className="py-12 text-center">
										<Building2 className="text-muted-foreground mx-auto mb-3 h-10 w-10" strokeWidth={1} />
										<p className="text-muted-foreground">{t("businessUnits.empty")}</p>
									</TableCell>
								</TableRow>
							) : (
								units.map((bu) => (
									<TableRow key={bu.id}>
										<TableCell className="font-medium">{bu.name}</TableCell>
										<TableCell>{bu.user_count ?? 0}</TableCell>
										<TableCell>{bu.customer_count ?? 0}</TableCell>
										<TableCell className="text-right">
											<div className="flex justify-end gap-1">
												<Button variant="ghost" size="icon" onClick={() => openEdit(bu)} aria-label={t("businessUnits.edit")}>
													<Pencil className="h-4 w-4" />
												</Button>
												<Button
													variant="ghost"
													size="icon"
													onClick={() => setDeleteTarget(bu)}
													aria-label={t("businessUnits.delete")}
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
							{t("businessUnits.pageInfo", { current: currentPage, total: totalPages })}
						</span>
						<div className="flex gap-2">
							<Button variant="outline" size="sm" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>
								{t("businessUnits.prev")}
							</Button>
							<Button
								variant="outline"
								size="sm"
								disabled={offset + PAGE_SIZE >= total}
								onClick={() => setOffset(offset + PAGE_SIZE)}
							>
								{t("businessUnits.next")}
							</Button>
						</div>
					</div>
				)}
			</div>

			<Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{editing ? t("businessUnits.editTitle") : t("businessUnits.add")}</DialogTitle>
						<DialogDescription>{t("businessUnits.dialogDescription")}</DialogDescription>
					</DialogHeader>
					<div className="space-y-2 py-2">
						<Label htmlFor="bu-name">{t("businessUnits.colName")}</Label>
						<Input
							id="bu-name"
							value={name}
							onChange={(e) => setName(e.target.value)}
							placeholder={t("businessUnits.namePlaceholder")}
						/>
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDialogOpen(false)}>
							{t("businessUnits.cancel")}
						</Button>
						<Button onClick={handleSave} disabled={creating || updating}>
							{t("businessUnits.save")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			<Dialog open={!!deleteTarget} onOpenChange={(open) => !open && setDeleteTarget(null)}>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{t("businessUnits.deleteTitle")}</DialogTitle>
						<DialogDescription>{t("businessUnits.deleteDescription", { name: deleteTarget?.name ?? "" })}</DialogDescription>
					</DialogHeader>
					<DialogFooter>
						<Button variant="outline" onClick={() => setDeleteTarget(null)}>
							{t("businessUnits.cancel")}
						</Button>
						<Button variant="destructive" onClick={handleDelete}>
							{t("businessUnits.delete")}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</>
	);
}
