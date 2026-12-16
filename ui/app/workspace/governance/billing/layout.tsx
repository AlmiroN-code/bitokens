import { createFileRoute } from "@tanstack/react-router";
import BillingPage from "./page";

export const Route = createFileRoute("/workspace/governance/billing")({
	component: BillingPage,
});
