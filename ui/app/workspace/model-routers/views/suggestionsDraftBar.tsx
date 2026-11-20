import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { LoaderCircle } from "lucide-react";
import { useTranslation } from "react-i18next";
import { draftBarAction } from "./suggestions.utils";

interface Props {
	// Groups accepted from Suggestions and staged in the draft.
	groups: number;
	// A decision-model router's staged examples are tested on their groups'
	// requests rather than replayed against the window.
	testsExamples?: boolean;
	// False while the draft switches the classifier and the switch is not
	// saved: the gateway tests against the saved router, so testing waits.
	testable?: boolean;
	// Whether the impact of the draft is what is on screen.
	onImpact: boolean;
	// Whether anything staged is of the kind the current classifier tests;
	// without it there is nothing to review, and the draft is applied as is.
	reviewable?: boolean;
	canSave: boolean;
	isSaving: boolean;
	// Why the last save failed, shown beside the actions that started it.
	error?: string | null;
	// Fields the last Apply found invalid, which kept it from saving.
	invalidFields?: number;
	onOpenConfiguration?: () => void;
	onDiscard: () => void;
	onReviewImpact: () => void;
	onApply: () => void;
}

// SuggestionsDraftBar stays at the foot of a router's page while groups
// accepted from Suggestions wait in the draft: they can be thrown away, their
// impact reviewed, and, from the review, applied with the rest of the draft.
// With nothing staged that the current classifier can review, Apply is
// offered directly.
export default function SuggestionsDraftBar({
	groups,
	testsExamples = false,
	testable = true,
	onImpact,
	reviewable = true,
	canSave,
	isSaving,
	error,
	invalidFields = 0,
	onOpenConfiguration,
	onDiscard,
	onReviewImpact,
	onApply,
}: Props) {
	const { t } = useTranslation("models", { keyPrefix: "routing.complexityUi.suggestions.draftBar" });
	const action = draftBarAction({ onImpact, reviewable });
	return (
		<div
			className="bg-card flex flex-wrap items-center gap-x-3 gap-y-2 rounded-sm border px-4 py-2.5 shadow-sm"
			data-testid="complexity-suggestions-draft-bar"
		>
			<Badge variant="warning">{t("badge")}</Badge>
			<span className="text-muted-foreground text-sm" data-testid="complexity-suggestions-draft-message">
				{t("message", { count: groups })}
			</span>
			<div className="ml-auto flex items-center gap-2">
				<Button
					type="button"
					variant="ghost"
					size="sm"
					onClick={onDiscard}
					disabled={isSaving}
					data-testid="complexity-suggestions-draft-discard"
				>
					{t("discard")}
				</Button>
				{action === "apply" ? (
					<Button
						type="button"
						size="sm"
						onClick={onApply}
						disabled={!canSave || isSaving}
						data-testid="complexity-suggestions-draft-apply"
					>
						{isSaving && <LoaderCircle className="size-3.5 animate-spin" />}
						{t("apply")}
					</Button>
				) : (
					<Button type="button" size="sm" onClick={onReviewImpact} disabled={!testable} data-testid="complexity-suggestions-draft-review">
						{testsExamples ? t("testExamples") : t("reviewImpact")}
					</Button>
				)}
			</div>
			{!testable && action === "review" && (
				<p className="text-muted-foreground w-full text-xs" data-testid="complexity-suggestions-draft-save-classifier">
					{t("saveClassifierToTest")}
				</p>
			)}
			{error ? (
				<p role="alert" className="text-destructive w-full text-xs" data-testid="complexity-suggestions-draft-error">
					{error}
				</p>
			) : invalidFields > 0 ? (
				<p
					role="alert"
					className="text-destructive flex w-full items-center gap-2 text-xs"
					data-testid="complexity-suggestions-draft-invalid"
				>
					{t("invalid", { count: invalidFields })}
					{onOpenConfiguration && (
						<Button
							type="button"
							variant="link"
							size="sm"
							className="text-destructive h-auto p-0 text-xs underline"
							onClick={onOpenConfiguration}
							data-testid="complexity-suggestions-draft-open-configuration"
						>
							{t("openConfiguration")}
						</Button>
					)}
				</p>
			) : null}
		</div>
	);
}