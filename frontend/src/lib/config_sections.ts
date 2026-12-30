export interface ConfigSection {
  id: string;
  label: string;
  schemaKeys: string[];
  advancedSchemaKeys?: string[];
  description: string;
}

export interface ConfigGroup {
  label: string;
  sections: ConfigSection[];
}

export const CONFIG_GROUPS: ConfigGroup[] = [
  {
    label: "Essentials",
    sections: [
      {
        id: "core-setup",
        label: "Core Setup",
        schemaKeys: [
          "journal_path",
          "add_journal_path",
          "db_path",
          "sheets_directory",
          "ledger_cli",
          "auto_sync_on_change",
          "sync_interval",
          "price_sync_interval"
        ],
        advancedSchemaKeys: ["add_journal_path", "db_path", "sheets_directory"],
        description: "Journal path, ledger engine, and automatic sync options"
      },
      {
        id: "display-format",
        label: "Display & Format",
        schemaKeys: [
          "default_currency",
          "currencies",
          "display_precision",
          "locale",
          "time_zone",
          "financial_year_starting_month",
          "week_starting_day",
          "amount_alignment_column"
        ],
        description: "Currency, locale, number formatting, and calendar preferences"
      },
      {
        id: "notifications",
        label: "Notifications",
        schemaKeys: ["notifications"],
        description: "Enable or disable individual alert sources in the Notification Center"
      }
    ]
  },
  {
    label: "Personalization",
    sections: [
      {
        id: "features",
        label: "Features",
        schemaKeys: [],
        description: "Enable or disable optional modules, tabs, and UI tools"
      },
      {
        id: "collections",
        label: "Collections",
        schemaKeys: ["collections"],
        description: "Named account subsets for scoping the app from the header selector"
      },
      {
        id: "allocation-targets",
        label: "Allocation Targets",
        schemaKeys: ["allocation_targets"],
        description: "Define your target asset allocation to track portfolio drift"
      },
      {
        id: "taxonomies",
        label: "Taxonomies",
        schemaKeys: ["taxonomies"],
        description: "Hierarchical portfolio classification lenses and split-weight assignments"
      },
      {
        id: "goals",
        label: "Goals",
        schemaKeys: ["goals"],
        description: "Retirement savings targets and financial milestones"
      },
      {
        id: "budget",
        label: "Budget",
        schemaKeys: ["budget"],
        description: "Monthly budget rollover and spending rules"
      },
      {
        id: "accounts",
        label: "Accounts",
        schemaKeys: ["accounts", "checking_accounts", "inactive_accounts"],
        description: "Custom icons and display settings for account names"
      }
    ]
  },
  {
    label: "Optional & Advanced",
    sections: [
      {
        id: "commodities",
        label: "Commodities & Prices",
        schemaKeys: ["commodities"],
        description: "External price providers for stocks, mutual funds, and other assets"
      },
      {
        id: "credit-cards",
        label: "Credit Cards",
        schemaKeys: ["credit_cards"],
        description: "Credit card limits, statement cycles, and due dates"
      },
      {
        id: "tax",
        label: "Tax & Harvesting",
        schemaKeys: ["tax"],
        description: "LTCG exemption, wash-sale window, loss carry-forward, and tax buckets"
      },
      {
        id: "schedule-al",
        label: "Schedule AL (*Alpha)",
        schemaKeys: ["schedule_al"],
        description: "Map accounts to Indian Income Tax Schedule AL categories"
      },
      {
        id: "import-templates",
        label: "Import Templates",
        schemaKeys: ["import_templates"],
        description: "Templates for parsing CSV and bank statement imports"
      },
      {
        id: "doctor",
        label: "Doctor Rules",
        schemaKeys: ["doctor"],
        description: "Automated journal health checks for balances and prices"
      },
      {
        id: "security",
        label: "Security & Auth",
        schemaKeys: ["user_accounts", "strict"],
        description: "User accounts, passwords, and strict mode"
      },
      {
        id: "backup",
        label: "Backup & Export",
        schemaKeys: [],
        description: "Export full zip archive of journals, configuration, and sheet files"
      },
      {
        id: "labs",
        label: "Labs",
        schemaKeys: ["labs"],
        description: "Enable experimental features"
      },
      {
        id: "advanced",
        label: "Advanced",
        schemaKeys: [
          "provider_debug_http",
          "disable_multi_currency_prices",
          "disable_missing_price_logging",
          "use_legacy_ui"
        ],
        description: "Debugging, multi-currency flags, and UI preferences"
      }
    ]
  }
];

export const ALL_SECTIONS = CONFIG_GROUPS.flatMap((g) => g.sections);
export const DEFAULT_SECTION_ID = "core-setup";

export function filterConfigGroups(groups: ConfigGroup[], rawQuery: string): ConfigGroup[] {
  const q = rawQuery.trim().toLowerCase();
  if (!q) return groups;
  return groups
    .map((group) => ({
      ...group,
      sections: group.sections.filter(
        (sec) =>
          sec.label.toLowerCase().includes(q) ||
          sec.description.toLowerCase().includes(q) ||
          sec.schemaKeys.some((k) => k.toLowerCase().includes(q))
      )
    }))
    .filter((group) => group.sections.length > 0);
}
