import { Button } from "@/components/ui/button";
import { useBranding } from "@/lib/hooks/useBranding";
import { getErrorMessage, useGetBrandingQuery, useResetBrandingMutation, useUpdateBrandingMutation } from "@/lib/store/apis";
import { useTheme } from "next-themes";
import { useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Loader2, RotateCcw, Upload } from "lucide-react";

const ACCEPT = "image/png,image/jpeg,image/webp,image/gif";
const MAX_BYTES = 2 * 1024 * 1024;

function readFileAsBase64(file: File): Promise<string> {
	return new Promise((resolve, reject) => {
		const reader = new FileReader();
		reader.onerror = () => reject(new Error("Не удалось прочитать файл"));
		reader.onload = () => {
			const result = String(reader.result ?? "");
			const comma = result.indexOf(",");
			resolve(comma >= 0 ? result.slice(comma + 1) : result);
		};
		reader.readAsDataURL(file);
	});
}

function validateFile(file: File): string | null {
	if (!ACCEPT.split(",").includes(file.type)) return "Неподдерживаемый формат изображения";
	if (file.size > MAX_BYTES) return "Файл больше 2 МБ";
	return null;
}

export default function BrandingView() {
	const { t } = useTranslation("config");
	const { resolvedTheme } = useTheme();
	const isDark = resolvedTheme === "dark";
	const { data: state, isLoading } = useGetBrandingQuery();
	const [updateBranding, { isLoading: saving }] = useUpdateBrandingMutation();
	const [resetBranding, { isLoading: resetting }] = useResetBrandingMutation();
	const { logoSrc, iconSrc } = useBranding(isDark);
	const [preview, setPreview] = useState<{ slot: "logo" | "icon"; url: string } | null>(null);
	const logoInput = useRef<HTMLInputElement>(null);
	const iconInput = useRef<HTMLInputElement>(null);

	const currentLogo = preview?.slot === "logo" ? preview.url : logoSrc;
	const currentIcon = preview?.slot === "icon" ? preview.url : iconSrc;

	const busy = saving || resetting;

	const onFile = async (slot: "logo" | "icon", file: File | undefined) => {
		if (!file) return;
		const err = validateFile(file);
		if (err) {
			toast.error(err);
			return;
		}
		try {
			const blobUrl = URL.createObjectURL(file);
			setPreview({ slot, url: blobUrl });
			const data = await readFileAsBase64(file);
			const payload =
				slot === "logo"
					? { logo: data, logo_mime: file.type }
					: { icon: data, icon_mime: file.type };
			await updateBranding(payload).unwrap();
			toast.success(t("branding.saved"));
		} catch (e) {
			toast.error(getErrorMessage(e));
		} finally {
			setPreview((p) => {
				if (p) URL.revokeObjectURL(p.url);
				return null;
			});
		}
	};

	const onReset = async () => {
		try {
			await resetBranding().unwrap();
			toast.success(t("branding.resetDone"));
		} catch (e) {
			toast.error(getErrorMessage(e));
		}
	};

	const enabled = Boolean(state?.enabled);
	const updatedAt = useMemo(() => (state?.updated_at ? new Date(state.updated_at).toLocaleString() : ""), [state?.updated_at]);

	if (isLoading) {
		return (
			<div className="flex items-center gap-2 p-6 text-sm text-muted-foreground">
				<Loader2 className="size-4 animate-spin" /> {t("saving")}
			</div>
		);
	}

	return (
		<div className="mx-auto w-full max-w-3xl space-y-6 p-4">
			<div className="space-y-1">
				<h1 className="text-xl font-semibold">{t("branding.title")}</h1>
				<p className="text-muted-foreground text-sm">{t("branding.description")}</p>
			</div>

			<div className="grid gap-4 sm:grid-cols-2">
				<div className="rounded-md border p-4 space-y-3">
					<div>
						<div className="font-medium text-sm">{t("branding.logo")}</div>
						<div className="text-muted-foreground text-xs">{t("branding.logoHelp")}</div>
					</div>
					<div className="flex h-20 items-center justify-center rounded-sm border bg-muted/30">
						<img src={currentLogo} alt="" className="max-h-12 max-w-[200px] object-contain" />
					</div>
					<div className="flex items-center gap-2">
						<input
							ref={logoInput}
							type="file"
							accept={ACCEPT}
							className="hidden"
							onChange={(e) => {
								void onFile("logo", e.target.files?.[0]);
								e.target.value = "";
							}}
						/>
						<Button variant="outline" size="sm" disabled={busy} onClick={() => logoInput.current?.click()}>
							<Upload className="size-3.5" /> {t("branding.upload")}
						</Button>
					</div>
				</div>

				<div className="rounded-md border p-4 space-y-3">
					<div>
						<div className="font-medium text-sm">{t("branding.icon")}</div>
						<div className="text-muted-foreground text-xs">{t("branding.iconHelp")}</div>
					</div>
					<div className="flex h-20 items-center justify-center rounded-sm border bg-muted/30">
						<img src={currentIcon} alt="" className="size-12 object-contain" />
					</div>
					<div className="flex items-center gap-2">
						<input
							ref={iconInput}
							type="file"
							accept={ACCEPT}
							className="hidden"
							onChange={(e) => {
								void onFile("icon", e.target.files?.[0]);
								e.target.value = "";
							}}
						/>
						<Button variant="outline" size="sm" disabled={busy} onClick={() => iconInput.current?.click()}>
							<Upload className="size-3.5" /> {t("branding.upload")}
						</Button>
					</div>
				</div>
			</div>

			<div className="flex items-center justify-between gap-4">
				<div className="text-muted-foreground text-xs">
					{enabled ? (updatedAt ? t("branding.updatedAt", { date: updatedAt }) : t("branding.active")) : t("branding.defaults")}
				</div>
				<Button variant="outline" size="sm" disabled={busy || !enabled} onClick={() => void onReset()}>
					{resetting ? <Loader2 className="size-3.5 animate-spin" /> : <RotateCcw className="size-3.5" />}
					{t("branding.reset")}
				</Button>
			</div>
		</div>
	);
}
