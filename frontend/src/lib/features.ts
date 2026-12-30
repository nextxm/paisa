export interface ModuleFeatureConfig {
  enabled?: boolean;
  tabs?: Record<string, boolean>;
}

export type FeatureModuleId =
  | "cash_flow"
  | "wealth"
  | "planning"
  | "tax"
  | "ledger"
  | "market_data"
  | "transactions_tools"
  | "global_ui";

export type FeaturesConfig = Partial<Record<FeatureModuleId, ModuleFeatureConfig>>;

export interface FeatureTabMeta {
  id: string;
  label: string;
  description: string;
  core?: boolean;
  defaultDisabled?: boolean;
  alpha?: boolean;
}

export interface FeatureModuleMeta {
  id: FeatureModuleId;
  label: string;
  route: string;
  description: string;
  core?: boolean;
  tabs: FeatureTabMeta[];
}

export interface CoreStaticModuleMeta {
  id: string;
  label: string;
  route: string;
  description: string;
}

export const CORE_STATIC_MODULES: CoreStaticModuleMeta[] = [
  {
    id: "dashboard",
    label: "Dashboard",
    route: "/",
    description: "Core financial overview and customizable widgets"
  },
  {
    id: "transactions",
    label: "Transactions",
    route: "/transactions",
    description: "Core transaction ledger, search, and account registers"
  },
  {
    id: "reports",
    label: "Reports",
    route: "/reports",
    description: "Consolidated monthly and annual financial review"
  },
  {
    id: "settings",
    label: "Settings",
    route: "/settings",
    description: "Application configuration and system details"
  }
];

export const CORE_PILLAR_STATIC_MODULES: CoreStaticModuleMeta[] = [
  {
    id: "today",
    label: "Dashboard",
    route: "/",
    description: "Core financial overview and customizable widgets"
  },
  {
    id: "spend_activity",
    label: "Activity",
    route: "/spend",
    description: "Core transaction ledger, search, and account registers"
  },
  {
    id: "plan_review",
    label: "Health & Review",
    route: "/plan",
    description: "Consolidated monthly and annual financial review"
  },
  {
    id: "settings",
    label: "Settings",
    route: "/settings",
    description: "Application configuration and system details"
  }
];

export interface PillarFeatureItem {
  moduleId: FeatureModuleId;
  tab: FeatureTabMeta;
  label?: string;
}

export interface PillarFeatureSection {
  id: string;
  label: string;
  description?: string;
  moduleId?: FeatureModuleId;
  items: PillarFeatureItem[];
}

export interface PillarFeatureGroup {
  id: string;
  label: string;
  route: string;
  description: string;
  core?: boolean;
  sections: PillarFeatureSection[];
  items: PillarFeatureItem[];
}

function pickTabs(
  moduleId: FeatureModuleId,
  tabIds?: readonly string[],
  labelOverrides?: Record<string, string>
): PillarFeatureItem[] {
  const mod = FEATURE_MODULES.find((m) => m.id === moduleId);
  if (!mod) return [];
  const tabs = tabIds
    ? tabIds
        .map((id) => mod.tabs.find((t) => t.id === id))
        .filter((t): t is FeatureTabMeta => Boolean(t))
    : mod.tabs;
  return tabs.map((tab) => ({ moduleId, tab, label: labelOverrides?.[tab.id] }));
}

export const FEATURE_MODULES: FeatureModuleMeta[] = [
  {
    id: "cash_flow",
    label: "Cash Flow",
    route: "/cash-flow",
    description: "Income, expenses, P&L statements, budgeting, and recurring transactions",
    core: true,
    tabs: [
      {
        id: "cashflow",
        label: "Cash Flow Timeline",
        description: "Monthly and yearly income vs. expense summary",
        core: true
      },
      {
        id: "statement",
        label: "Income Statement",
        description: "P&L breakdown across income, expenses, and tax"
      },
      {
        id: "sankey",
        label: "Money Flow (Sankey)",
        description: "Visual flow diagram from income to spending & savings"
      },
      {
        id: "income",
        label: "Income Timeline",
        description: "Historical income breakdown"
      },
      {
        id: "expenses",
        label: "Expenses & Anomalies",
        description: "Category breakdown, daily heatmap, and anomaly trends"
      },
      {
        id: "budget",
        label: "Budgeting",
        description: "Monthly/annual targets, rollover, and sinking funds"
      },
      {
        id: "recurring",
        label: "Recurring Transactions",
        description: "Detected recurring bills and income"
      }
    ]
  },
  {
    id: "wealth",
    label: "Wealth",
    route: "/wealth",
    description: "Net worth, investments, asset allocation, portfolio analytics, and debt",
    core: true,
    tabs: [
      {
        id: "overview",
        label: "Net Worth Overview",
        description: "Historical net worth timeline",
        core: true
      },
      {
        id: "liabilities",
        label: "Debt & Credit Cards",
        description: "Loans, interest, repayment, and credit card cycles",
        core: true
      },
      {
        id: "assets",
        label: "Assets Breakdown",
        description: "Tree and flat asset balances"
      },
      {
        id: "investments",
        label: "Investments & Gains",
        description: "XIRR, benchmarks, holding lots, and FIFO simulator"
      },
      {
        id: "inv_timeline",
        label: "Investment Timeline",
        description: "Monthly/yearly investment contributions"
      },
      {
        id: "allocation",
        label: "Allocation & Rebalance",
        description: "Target drift tracking and rebalance calculator"
      },
      {
        id: "taxonomy",
        label: "Taxonomies",
        description: "Hierarchical portfolio classification lenses and split weights"
      },
      {
        id: "portfolio",
        label: "Portfolio & FX Exposure",
        description: "Underlying securities, sectors, and currency exposure"
      },
      {
        id: "income",
        label: "Investment Income",
        description: "Dividends and interest tracking"
      }
    ]
  },
  {
    id: "planning",
    label: "Planning",
    route: "/planning",
    description: "Projections, financial goals, what-if scenarios, and retirement drawdown",
    tabs: [
      {
        id: "projection",
        label: "Projection & Financial DNA",
        description: "CAGR & Monte Carlo FIRE projections"
      },
      {
        id: "goals",
        label: "Goals",
        description: "Retirement, savings, and life milestone goals"
      },
      {
        id: "whatif",
        label: "What-If Scenarios",
        description: "Compare SIP changes, pauses, and return assumptions"
      },
      {
        id: "drawdown",
        label: "Drawdown",
        description: "Post-retirement withdrawal simulation"
      },
      {
        id: "buckets",
        label: "3-Bucket Strategy",
        description: "Multi-year retirement cash, income, and growth buckets"
      }
    ]
  },
  {
    id: "tax",
    label: "Tax",
    route: "/tax",
    description: "Tax harvesting, lot explorer, advance tax, capital gains, and schedules",
    tabs: [
      {
        id: "harvest",
        label: "Tax Harvesting",
        description: "Tax-loss and tax-gain harvesting opportunities"
      },
      {
        id: "lot_explorer",
        label: "Tax-Lot Explorer",
        description: "Holding-period FIFO/SpecID lots and wash-sale alerts"
      },
      {
        id: "tax_planner",
        label: "Advance Tax & Deductions",
        description: "Deduction cap trackers and advance tax instalment pacing",
        defaultDisabled: true,
        alpha: true
      },
      {
        id: "capital_gains",
        label: "Capital Gains",
        description: "STCG / LTCG realized gains by financial year"
      },
      {
        id: "schedule_al",
        label: "Schedule AL",
        description: "Indian Income Tax Schedule AL reporting",
        defaultDisabled: true,
        alpha: true
      },
      {
        id: "schedule_fa",
        label: "Foreign Assets",
        description: "Foreign-currency assets & holdings disclosure"
      }
    ]
  },
  {
    id: "ledger",
    label: "Ledger Tools",
    route: "/ledger",
    description: "Statement import, raw journal editor, sheets, and data health",
    tabs: [
      {
        id: "import",
        label: "Import",
        description: "CSV/statement import, presets, templates, and undo"
      },
      {
        id: "editor",
        label: "Journal Editor",
        description: "In-browser .ledger file editor and validator"
      },
      {
        id: "sheets",
        label: "Sheets",
        description: "Custom spreadsheet views"
      },
      {
        id: "health",
        label: "Data Health (Doctor)",
        description: "Diagnostics, duplicates, and outlier checks"
      }
    ]
  },
  {
    id: "market_data",
    label: "Market Data",
    route: "/market-data",
    description: "Commodity price history, providers, and FX rates",
    tabs: [
      {
        id: "prices",
        label: "Commodity Prices",
        description: "NAV/stock price history and provider cache"
      },
      {
        id: "fx",
        label: "FX Rates",
        description: "Foreign exchange rate explorer"
      }
    ]
  },
  {
    id: "transactions_tools",
    label: "Transactions & Accounts",
    route: "/transactions",
    description: "Optional power-user tools on Transactions & Account Register pages",
    core: true,
    tabs: [
      {
        id: "saved_searches",
        label: "Saved Searches",
        description: "Save and reuse transaction filter presets"
      },
      {
        id: "patching",
        label: "Transaction Editing",
        description: "Edit postings, payees, and tags from the UI drawer"
      },
      {
        id: "bulk_triage",
        label: "Bulk Triage & Rename",
        description: "Multi-select tagging and bulk payee/account rename"
      },
      {
        id: "rules",
        label: "Auto-Categorization Rules",
        description: "Payee-to-account matching rules"
      },
      {
        id: "reconcile",
        label: "Account Reconciliation",
        description: "Statement balance reconciliation & assertions"
      },
      {
        id: "lifecycle",
        label: "Account Open/Close",
        description: "Create open/close directives from UI"
      },
      {
        id: "notes",
        label: "Account Notes",
        description: "Persistent notes per account"
      }
    ]
  },
  {
    id: "global_ui",
    label: "Global UI & System",
    route: "Header / Settings",
    description: "Cross-cutting shortcuts, privacy, and system utilities",
    core: true,
    tabs: [
      {
        id: "quick_add",
        label: "Quick Add (+)",
        description: "Global modal & natural-language transaction parser"
      },
      {
        id: "as_of_date",
        label: "As-Of Date (Time Travel)",
        description: "Global historical date picker in header"
      },
      {
        id: "obscure_mode",
        label: "Obscure Mode",
        description: "Privacy toggle to mask monetary amounts"
      },
      {
        id: "command_palette",
        label: "Command Palette (Cmd+K)",
        description: "Keyboard quick-jump across pages and accounts"
      },
      {
        id: "backup",
        label: "Backup & Export",
        description: "Zip export and preview in Settings"
      },
      {
        id: "logs",
        label: "System Logs",
        description: "Log viewer tab in Settings"
      }
    ]
  }
];

export function getPillarFeatureGroups(): PillarFeatureGroup[] {
  const buildGroup = (
    id: string,
    label: string,
    route: string,
    description: string,
    sections: PillarFeatureSection[],
    core?: boolean
  ): PillarFeatureGroup => ({
    id,
    label,
    route,
    description,
    core,
    sections,
    items: sections.flatMap((s) => s.items)
  });

  return [
    buildGroup(
      "spend",
      "Spend & Budget",
      "/spend",
      "Cash Flow, Income, Expenses, Activity, Budgets, and Recurring",
      [
        {
          id: "spend_cashflow",
          label: "Cash Flow (Sub-views)",
          items: pickTabs("cash_flow", ["cashflow", "statement", "sankey"], {
            cashflow: "Timeline & Liquidity",
            statement: "P&L Statement",
            sankey: "Money Flow"
          })
        },
        {
          id: "spend_tabs",
          label: "Income, Expenses, Budgets & Recurring",
          items: pickTabs("cash_flow", ["income", "expenses", "budget", "recurring"], {
            income: "Income",
            expenses: "Expenses",
            budget: "Budgets",
            recurring: "Recurring"
          })
        },
        {
          id: "spend_tools",
          label: "Activity & Account Tools",
          items: pickTabs("transactions_tools")
        }
      ],
      true
    ),
    buildGroup(
      "wealth",
      "Wealth",
      "/wealth",
      "Overview, Investments, Inv. Timeline, Allocation & Risk, Investment Income, and Debt & Credit",
      [
        {
          id: "wealth_tabs",
          label: "Wealth Tabs",
          items: pickTabs(
            "wealth",
            [
              "overview",
              "assets",
              "investments",
              "inv_timeline",
              "allocation",
              "portfolio",
              "taxonomy",
              "income",
              "liabilities"
            ],
            {
              overview: "Overview → Net Worth",
              assets: "Overview → Assets",
              investments: "Investments",
              inv_timeline: "Inv. Timeline",
              allocation: "Allocation & Risk → Targets",
              portfolio: "Allocation & Risk → Portfolio",
              taxonomy: "Taxonomies",
              income: "Investment Income",
              liabilities: "Debt & Credit"
            }
          )
        }
      ],
      true
    ),
    buildGroup(
      "plan",
      "Plan & Tax",
      "/plan",
      "Health & Review, Projection, Goals, Tax & Lots, and Tax Schedules",
      [
        {
          id: "plan_projection",
          label: "Projection & Goals",
          description: "Projection (Simple / Monte Carlo, What-If, Drawdown) and Goals",
          moduleId: "planning",
          items: pickTabs("planning", ["projection", "whatif", "drawdown", "buckets", "goals"], {
            projection: "Projection → Simple / Monte Carlo",
            whatif: "Projection → What-If",
            drawdown: "Projection → Drawdown",
            buckets: "Projection → 3-Bucket Strategy",
            goals: "Goals"
          })
        },
        {
          id: "plan_tax",
          label: "Tax & Lots / Tax Schedules",
          description: "Harvesting, Lots, Capital Gains, Foreign Assets, and Tax Schedules",
          moduleId: "tax",
          items: pickTabs("tax", [
            "harvest",
            "lot_explorer",
            "capital_gains",
            "schedule_fa",
            "tax_planner",
            "schedule_al"
          ])
        }
      ]
    ),
    buildGroup(
      "data",
      "Data & Ledger",
      "/data",
      "Import, Sheets, Journal Editor, Data Health, and Market Prices",
      [
        {
          id: "data_ledger",
          label: "Import, Sheets, Journal Editor & Data Health",
          description: "Statement import, query sheets, raw journal editor, and data health",
          moduleId: "ledger",
          items: pickTabs("ledger", ["import", "sheets", "editor", "health"], {
            import: "Import",
            sheets: "Sheets",
            editor: "Journal Editor",
            health: "Data Health"
          })
        },
        {
          id: "data_market",
          label: "Market Prices",
          description: "Commodity Prices and FX Rates",
          moduleId: "market_data",
          items: pickTabs("market_data", ["prices", "fx"])
        }
      ]
    ),
    buildGroup(
      "global_ui",
      "Global UI & System",
      "Header / Settings",
      "Cross-cutting shortcuts, privacy, and system utilities",
      [
        {
          id: "global_ui_items",
          label: "System & Shortcuts",
          items: pickTabs("global_ui")
        }
      ],
      true
    )
  ];
}

export function isCoreModule(moduleId: FeatureModuleId): boolean {
  const mod = FEATURE_MODULES.find((m) => m.id === moduleId);
  return Boolean(mod?.core);
}

export function isCoreTab(moduleId: FeatureModuleId, tabId: string): boolean {
  const mod = FEATURE_MODULES.find((m) => m.id === moduleId);
  return Boolean(mod?.tabs.find((t) => t.id === tabId)?.core);
}

export function isDefaultDisabledTab(moduleId: FeatureModuleId, tabId: string): boolean {
  const mod = FEATURE_MODULES.find((m) => m.id === moduleId);
  return Boolean(mod?.tabs.find((t) => t.id === tabId)?.defaultDisabled);
}

export function isModuleEnabled(
  features: FeaturesConfig | undefined,
  moduleId: FeatureModuleId
): boolean {
  if (isCoreModule(moduleId)) return true;
  const mc = features?.[moduleId];
  if (!mc) return true;
  if (mc.enabled === false) return false;
  return true;
}

export function isFeatureEnabled(
  features: FeaturesConfig | undefined,
  moduleId: FeatureModuleId,
  tabId?: string
): boolean {
  if (tabId && isCoreTab(moduleId, tabId)) return true;
  if (!isModuleEnabled(features, moduleId)) return false;
  if (!tabId) return true;
  const val = features?.[moduleId]?.tabs?.[tabId];
  if (val !== undefined) return val !== false;
  if (moduleId === "tax" && features?.planning?.tabs?.[tabId] !== undefined) {
    return features.planning.tabs[tabId] !== false;
  }
  if (isDefaultDisabledTab(moduleId, tabId)) return false;
  return true;
}

export function isAnyFeatureEnabled(
  features: FeaturesConfig | undefined,
  checks: Array<[FeatureModuleId, string]>
): boolean {
  return checks.some(([mod, tab]) => isFeatureEnabled(features, mod, tab));
}

export function getFirstEnabledTab<T extends string>(
  features: FeaturesConfig | undefined,
  moduleId: FeatureModuleId,
  orderedTabs: readonly T[]
): T | null {
  for (const tab of orderedTabs) {
    if (isFeatureEnabled(features, moduleId, tab)) {
      return tab;
    }
  }
  return null;
}

/**
 * Normalizes a FeaturesConfig object for saving to paisa.yaml:
 * strips core module/tab flags and omits redundant `true` defaults.
 */
export function normalizeFeaturesForSave(features: FeaturesConfig): FeaturesConfig {
  const out: FeaturesConfig = {};
  for (const mod of FEATURE_MODULES) {
    const mc = features[mod.id];
    if (!mc) continue;
    const nextMod: ModuleFeatureConfig = {};
    if (!mod.core && mc.enabled === false) {
      nextMod.enabled = false;
    }
    if (mc.tabs) {
      const savedTabs: Record<string, boolean> = {};
      for (const tab of mod.tabs) {
        if (tab.core) continue;
        if (tab.defaultDisabled) {
          if (mc.tabs[tab.id] === true) {
            savedTabs[tab.id] = true;
          }
        } else if (mc.tabs[tab.id] === false) {
          savedTabs[tab.id] = false;
        }
      }
      if (Object.keys(savedTabs).length > 0) {
        nextMod.tabs = savedTabs;
      }
    }
    if (nextMod.enabled === false || (nextMod.tabs && Object.keys(nextMod.tabs).length > 0)) {
      out[mod.id] = nextMod;
    }
  }
  return out;
}
