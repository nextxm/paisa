import { apiGet } from "$lib/api";
import { buildExplainUrl, type ExplainData, type FetchExplainParams } from "$lib/explain";

export async function fetchExplain(params: FetchExplainParams): Promise<ExplainData> {
  return apiGet<ExplainData>(buildExplainUrl(params), { background: true });
}
