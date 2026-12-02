/*
Copyright (C) 2023-2026 SuperMind

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

*/
import { useTranslation } from "react-i18next";

import { SectionPageLayout } from "@/components/layout";
import {
  CardStaggerContainer,
  CardStaggerItem,
} from "@/components/page-transition";
import { ROLE } from "@/lib/roles";
import { cn } from "@/lib/utils";
import { useAuthStore } from "@/stores/auth-store";

import { useDashboardContentVisibility } from "../../hooks/use-status-data";
import { AnnouncementsPanel } from "./announcements-panel";
import { ApiInfoPanel } from "./api-info-panel";
import { FAQPanel } from "./faq-panel";
import { PerformanceHealthPanel } from "./performance-health-panel";
import { SummaryCards } from "./summary-cards";
import { UptimePanel } from "./uptime-panel";

export function OverviewDashboard() {
  const { t } = useTranslation();
  const user = useAuthStore((state) => state.auth.user);
  const {
    apiInfo: showApiInfoPanel,
    announcements: showAnnouncementsPanel,
    faq: showFAQPanel,
    uptimeKuma: showUptimePanel,
  } = useDashboardContentVisibility();

  const isAdmin = Boolean(user?.role && user.role >= ROLE.ADMIN);
  const showMainColumn = isAdmin || showAnnouncementsPanel || showFAQPanel;
  const showSideColumn = showUptimePanel || showApiInfoPanel;
  const showContentPanels = showMainColumn || showSideColumn;

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t("Overview")}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className="flex flex-col gap-4">
          <SummaryCards />

          {showContentPanels && (
            <CardStaggerContainer className="grid grid-cols-1 items-start gap-4 lg:grid-cols-3">
              {showMainColumn && (
                <div
                  className={cn(
                    "flex min-w-0 flex-col gap-4",
                    showSideColumn ? "lg:col-span-2" : "lg:col-span-3",
                  )}
                >
                  {isAdmin && (
                    <CardStaggerItem>
                      <PerformanceHealthPanel />
                    </CardStaggerItem>
                  )}
                  {showAnnouncementsPanel && (
                    <CardStaggerItem>
                      <AnnouncementsPanel />
                    </CardStaggerItem>
                  )}
                  {showFAQPanel && (
                    <CardStaggerItem>
                      <FAQPanel />
                    </CardStaggerItem>
                  )}
                </div>
              )}
              {showSideColumn && (
                <div
                  className={cn(
                    "flex min-w-0 flex-col gap-4",
                    !showMainColumn && "lg:col-span-3",
                  )}
                >
                  {showUptimePanel && (
                    <CardStaggerItem>
                      <UptimePanel />
                    </CardStaggerItem>
                  )}
                  {showApiInfoPanel && (
                    <CardStaggerItem>
                      <ApiInfoPanel />
                    </CardStaggerItem>
                  )}
                </div>
              )}
            </CardStaggerContainer>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  );
}
