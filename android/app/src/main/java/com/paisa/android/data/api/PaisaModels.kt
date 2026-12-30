package com.paisa.android.data.api

import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.JsonDecoder
import kotlinx.serialization.json.jsonPrimitive

object FlexibleIdSerializer : KSerializer<String> {
    override val descriptor = PrimitiveSerialDescriptor("FlexibleId", PrimitiveKind.STRING)
    override fun serialize(encoder: Encoder, value: String) = encoder.encodeString(value)
    override fun deserialize(decoder: Decoder): String {
        return if (decoder is JsonDecoder) {
            decoder.decodeJsonElement().jsonPrimitive.content
        } else {
            decoder.decodeString()
        }
    }
}

@Serializable
data class SuccessResponse(
    val success: Boolean,
)

@Serializable
data class LoginRequest(
    val username: String,
    val password: String,
)

@Serializable
data class LoginResponse(
    val token: String,
    @SerialName("expires_at") val expiresAt: String,
    val username: String,
)

@Serializable
data class VerifyTokenResponse(
    val valid: Boolean = false,
    val name: String = "",
)

@Serializable
data class RuntimeConfigPayload(
    @SerialName("default_currency") val defaultCurrency: String = "USD",
    val locale: String = "en-US",
    @SerialName("ledger_cli") val ledgerCli: String = "ledger",
    val readonly: Boolean = false,
)

@Serializable
data class ConfigResponse(
    val config: RuntimeConfigPayload = RuntimeConfigPayload(),
    val accounts: List<String> = emptyList(),
    val commodities: List<String> = emptyList(),
    @SerialName("last_price_update") val lastPriceUpdate: String? = null,
    @SerialName("last_journal_sync") val lastJournalSync: String? = null,
    @SerialName("is_journal_dirty") val isJournalDirty: Boolean = false,
    @SerialName("closed_accounts") val closedAccounts: List<String> = emptyList(),
)

@Serializable
data class NetworthSummary(
    val balanceAmount: Double = 0.0,
    val netInvestmentAmount: Double = 0.0,
    val gainAmount: Double = 0.0,
)

@Serializable
data class NetworthWrapper(
    val xirr: Double = 0.0,
    val networth: NetworthSummary = NetworthSummary(),
)

@Serializable
data class AssetBreakdown(
    val group: String = "",
    val marketAmount: Double = 0.0,
    val investmentAmount: Double = 0.0,
    val gainAmount: Double = 0.0,
    val xirr: Double = 0.0,
    val inactive: Boolean = false,
)

@Serializable
data class CheckingBalancesWrapper(
    @SerialName("asset_breakdowns") val assetBreakdowns: Map<String, AssetBreakdown> = emptyMap(),
)

@Serializable
data class LiabilityBreakdown(
    val group: String = "",
    @SerialName("balance_amount") val balanceAmount: Double = 0.0,
)

@Serializable
data class LiabilityBalancesWrapper(
    @SerialName("liability_breakdowns") val liabilityBreakdowns: Map<String, LiabilityBreakdown> = emptyMap(),
)

@Serializable
data class CashFlowPeriod(
    val date: String = "",
    val income: Double = 0.0,
    val expenses: Double = 0.0,
    val investment: Double = 0.0,
    val balance: Double = 0.0,
)

@Serializable
data class GoalSummary(
    val id: String = "",
    val name: String = "",
    val type: String = "",
    val current: Double = 0.0,
    val target: Double = 0.0,
    val targetDate: String = "",
)

@Serializable
data class InvestmentIncomeSummary(
    @SerialName("ttm_dividend") val ttmDividend: Double = 0.0,
    @SerialName("ttm_interest") val ttmInterest: Double = 0.0,
)

@Serializable
data class DashboardResponse(
    val networth: NetworthWrapper? = null,
    val checkingBalances: CheckingBalancesWrapper? = null,
    val investmentIncome: InvestmentIncomeSummary? = null,
    val expenses: Map<String, List<PostingDto>> = emptyMap(),
    val cashFlows: List<CashFlowPeriod> = emptyList(),
    val goalSummaries: List<GoalSummary> = emptyList(),
)

@Serializable
data class AlertItem(
    val id: String,
    val severity: String,
    val category: String,
    val title: String,
    val detail: String,
    val href: String = "",
)

@Serializable
data class AlertCounts(
    val critical: Int = 0,
    val warning: Int = 0,
    val info: Int = 0,
    val total: Int = 0,
)

@Serializable
data class AlertsResponse(
    @SerialName("as_of_date") val asOfDate: String = "",
    val counts: AlertCounts = AlertCounts(),
    val alerts: List<AlertItem> = emptyList(),
)

@Serializable
data class AlertStateRequest(
    val action: String,
    val id: String? = null,
    val days: Int? = null,
)

@Serializable
data class AlertState(
    val dismissed: Boolean = false,
    @SerialName("snoozed_until") val snoozedUntil: String? = null,
)

@Serializable
data class AccountNode(
    val name: String,
    @SerialName("full_name") val fullName: String,
    @SerialName("is_leaf") val isLeaf: Boolean,
    val children: List<AccountNode> = emptyList(),
)

@Serializable
data class AccountTreeResponse(
    val accounts: List<AccountNode> = emptyList(),
)

@Serializable
data class ClosedAccountsResponse(
    @SerialName("closed_accounts") val closedAccounts: List<String> = emptyList(),
)

@Serializable
data class PostingDto(
    val id: Long = 0,
    val date: String = "",
    val account: String = "",
    val amount: Double = 0.0,
    @SerialName("original_amount") val originalAmount: Double = 0.0,
    val commodity: String = "",
    val payee: String = "",
    val narration: String = "",
    val status: String = "",
    val tags: List<String> = emptyList(),
    val note: String = "",
)

@Serializable
data class TransactionDto(
    @Serializable(with = FlexibleIdSerializer::class)
    val id: String = "",
    val date: String = "",
    val payee: String = "",
    val narration: String = "",
    val note: String = "",
    val status: String = "",
    val tags: List<String> = emptyList(),
    val postings: List<PostingDto> = emptyList(),
)

@Serializable
data class TransactionsResponse(
    val transactions: List<TransactionDto> = emptyList(),
    @SerialName("total_count") val totalCount: Int = 0,
    @SerialName("filtered_total") val filteredTotal: Double = 0.0,
)

@Serializable
data class AddTransactionRequest(
    val date: String,
    val payee: String = "",
    val narration: String = "",
    @SerialName("from_account") val fromAccount: String = "",
    @SerialName("to_account") val toAccount: String = "",
    val amount: String = "",
    val commodity: String = "",
)

@Serializable
data class LedgerFileErrorDto(
    @SerialName("file_name") val fileName: String = "",
    @SerialName("line_from") val lineFrom: Long = 0,
    @SerialName("line_to") val lineTo: Long = 0,
    val message: String = "",
)

@Serializable
data class AddTransactionResponse(
    val success: Boolean = false,
    val entry: String = "",
    val errors: List<LedgerFileErrorDto> = emptyList(),
)

@Serializable
data class ParseTransactionRequest(
    val text: String,
)

@Serializable
data class ParsedTransactionData(
    val date: String = "",
    val payee: String = "",
    val narration: String = "",
    @SerialName("from_account") val fromAccount: String = "",
    @SerialName("to_account") val toAccount: String = "",
    @Serializable(with = FlexibleIdSerializer::class)
    val amount: String = "",
    val currency: String = "",
    val direction: String = "",
)

@Serializable
data class ParseTransactionResponse(
    val result: ParsedTransactionData = ParsedTransactionData(),
    @SerialName("auto_create") val autoCreate: Boolean = false,
    @SerialName("requires_confirmation") val requiresConfirmation: Boolean = true,
)

@Serializable
data class CreateParsedTransactionRequest(
    val text: String,
    val date: String = "",
    val payee: String = "",
    val narration: String = "",
    @SerialName("from_account") val fromAccount: String = "",
    @SerialName("to_account") val toAccount: String = "",
    val amount: String = "",
    val commodity: String = "",
)

@Serializable
data class BudgetAccountEntry(
    val account: String = "",
    val forecast: Double = 0.0,
    val actual: Double = 0.0,
    val available: Double = 0.0,
)

@Serializable
data class BudgetMonthData(
    val accounts: List<BudgetAccountEntry> = emptyList(),
)

@Serializable
data class BudgetResponse(
    val budgetsByMonth: Map<String, BudgetMonthData> = emptyMap(),
    val checkingBalance: Double = 0.0,
    val availableForBudgeting: Double = 0.0,
)

@Serializable
data class SyncRequest(
    val journal: Boolean = true,
    val prices: Boolean = true,
    @SerialName("force_prices") val forcePrices: Boolean = false,
    val portfolios: Boolean = true,
)

@Serializable
data class SyncAcceptedResponse(
    @SerialName("job_id") val jobId: String = "",
    val deduplicated: Boolean = false,
)

@Serializable
data class JobStatusResponse(
    val id: String = "",
    val status: String = "",
    val error: String = "",
)
