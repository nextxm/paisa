import { apiPost } from "./api";

export interface AccountNode {
  name: string;
  full_name?: string;
  fullName?: string;
  is_leaf?: boolean;
  isLeaf?: boolean;
  children?: AccountNode[];
}

export interface GetAccountTreeResponse {
  accounts?: AccountNode[];
}

export interface GetConfigResponse {
  config?: {
    default_currency?: string;
    locale?: string;
    readonly?: boolean;
    [key: string]: unknown;
  };
  schema?: Record<string, unknown>;
  accounts?: string[];
  commodities?: string[];
  last_price_update?: string;
  lastPriceUpdate?: string;
  is_journal_dirty?: boolean;
  isJournalDirty?: boolean;
  now?: string;
}

export interface UpdateConfigResponse {
  success?: boolean;
}

export function connectGetConfig(): Promise<GetConfigResponse> {
  return apiPost<GetConfigResponse>(
    "/connect/paisa.v1.PaisaService/GetConfig",
    {},
    { background: true, skipAuthRedirect: true }
  );
}

export function connectUpdateConfig(
  config: Record<string, unknown>
): Promise<UpdateConfigResponse> {
  return apiPost<UpdateConfigResponse>(
    "/connect/paisa.v1.PaisaService/UpdateConfig",
    { config },
    { background: true }
  );
}

export function connectGetAccountTree(): Promise<GetAccountTreeResponse> {
  return apiPost<GetAccountTreeResponse>(
    "/connect/paisa.v1.PaisaService/GetAccountTree",
    {},
    { background: true }
  );
}
