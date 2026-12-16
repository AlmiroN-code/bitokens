import VirtualKeysTable from "@/app/workspace/virtual-keys/views/virtualKeysTable";
import FullPageLoader from "@/components/fullPageLoader";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { useDebouncedValue } from "@/hooks/useDebounce";
import { parseAsSafeString } from "@/lib/queryParamsParser";
import { useGetVirtualKeysQuery } from "@/lib/store";
import { VirtualKeySortBy } from "@/lib/types/governance";
import { parseAsInteger, parseAsString, useQueryStates } from "nuqs";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";

const POLLING_INTERVAL = 5000;
const PAGE_SIZE = 25;

export default function APIKeysView() {
	const { t } = useTranslation("config");
	const [urlState, setUrlState] = useQueryStates(
		{
			search: parseAsSafeString.withDefault(""),
			offset: parseAsInteger.withDefault(0),
			sort_by: parseAsString.withDefault(""),
			order: parseAsString.withDefault(""),
			selected_vk: parseAsString.withDefault(""),
		},
		{ history: "push" },
	);
	const debouncedSearch = useDebouncedValue(urlState.search, 300);

	const { data, isLoading } = useGetVirtualKeysQuery(
		{
			limit: PAGE_SIZE,
			offset: urlState.offset,
			search: debouncedSearch || undefined,
			sort_by: (urlState.sort_by as VirtualKeySortBy) || undefined,
			order: (urlState.order as "asc" | "desc") || undefined,
		},
		{ pollingInterval: POLLING_INTERVAL },
	);

	const total = data?.total_count ?? 0;
	useEffect(() => {
		if (!data || urlState.offset < total) return;
		setUrlState({ offset: total === 0 ? 0 : Math.floor((total - 1) / PAGE_SIZE) * PAGE_SIZE });
	}, [total, urlState.offset, data, setUrlState]);

	if (isLoading) {
		return <FullPageLoader />;
	}

	return (
		<div className="flex min-h-0 w-full flex-1 flex-col gap-3">
			<Alert variant="default">
				<AlertDescription className="text-sm text-muted-foreground">{t("apiKeys.governanceHint")}</AlertDescription>
			</Alert>
			<div className="no-padding-parent flex min-h-0 flex-1 flex-col overflow-hidden">
				<VirtualKeysTable
					virtualKeys={data?.virtual_keys || []}
					totalCount={total}
					search={urlState.search}
					debouncedSearch={debouncedSearch}
					onSearchChange={(value) => setUrlState({ search: value || null, offset: 0 })}
					customerFilter=""
					onCustomerFilterChange={() => undefined}
					teamFilter=""
					onTeamFilterChange={() => undefined}
					userFilter=""
					onUserFilterChange={() => undefined}
					metadataFilterKey=""
					metadataFilterValue=""
					onMetadataFilterChange={() => undefined}
					offset={urlState.offset}
					limit={PAGE_SIZE}
					onOffsetChange={(offset) => setUrlState({ offset })}
					sortBy={urlState.sort_by}
					order={urlState.order}
					onSortChange={(sortBy, order) => setUrlState({ sort_by: sortBy || null, order: order || null, offset: 0 })}
					selectedVkId={urlState.selected_vk}
					onSelectedVkChange={(id, options) =>
						setUrlState({
							selected_vk: id || null,
							...(options?.offset !== undefined ? { offset: options.offset } : {}),
						})
					}
				/>
			</div>
		</div>
	);
}
