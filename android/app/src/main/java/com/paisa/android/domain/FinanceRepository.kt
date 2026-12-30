package com.paisa.android.domain

import com.paisa.android.data.api.AccountNode
import com.paisa.android.data.api.AlertItem
import com.paisa.android.data.api.AlertStateRequest
import com.paisa.android.data.api.BudgetResponse
import com.paisa.android.data.api.ConfigResponse
import com.paisa.android.data.api.DashboardResponse
import com.paisa.android.data.api.PaisaApi
import com.paisa.android.data.api.SyncRequest
import com.paisa.android.data.api.TransactionDto
import com.paisa.android.data.api.TransactionsResponse
import com.paisa.android.data.local.CachedEntryEntity
import com.paisa.android.data.local.PaisaDao
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import javax.inject.Inject
import javax.inject.Singleton

data class SyncStatus(
    val isJournalDirty: Boolean = false,
    val isReadonly: Boolean = false,
    val lastJournalSync: String? = null,
    val lastPriceUpdate: String? = null,
)

@Serializable
data class DashboardBundle(
    val dashboard: DashboardResponse,
    val alerts: List<AlertItem>,
    val currencyCode: String,
    val locale: String,
    val isJournalDirty: Boolean,
    val lastPriceUpdate: String? = null,
    val isFromCache: Boolean = false,
)

@Serializable
data class AccountsBundle(
    val tree: List<AccountNode>,
    val closedAccounts: Set<String>,
    val balances: Map<String, Double> = emptyMap(),
    val currencyCode: String = "USD",
    val locale: String = "en-US",
    val isFromCache: Boolean = false,
)

data class TransactionsBundle(
    val transactions: List<TransactionDto>,
    val totalCount: Int,
    val currencyCode: String,
    val locale: String,
    val isFromCache: Boolean = false,
)

@Serializable
data class BudgetsBundle(
    val budget: BudgetResponse,
    val currencyCode: String,
    val locale: String,
    val isFromCache: Boolean = false,
)

@Singleton
class FinanceRepository @Inject constructor(
    private val api: PaisaApi,
    private val dao: PaisaDao,
    private val json: Json,
) {
    private var cachedConfig: ConfigResponse? = null

    private val _syncStatus = MutableStateFlow(SyncStatus())
    val syncStatus: StateFlow<SyncStatus> = _syncStatus.asStateFlow()

    private val _refreshEvents = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val refreshEvents: SharedFlow<Unit> = _refreshEvents.asSharedFlow()

    private fun updateSyncStatus(config: ConfigResponse) {
        _syncStatus.value = SyncStatus(
            isJournalDirty = config.isJournalDirty,
            isReadonly = config.config.readonly,
            lastJournalSync = config.lastJournalSync,
            lastPriceUpdate = config.lastPriceUpdate,
        )
    }

    suspend fun getConfig(forceRefresh: Boolean = false): Result<ConfigResponse> {
        if (!forceRefresh && cachedConfig != null) {
            return Result.success(cachedConfig!!)
        }
        return runCatching {
            val resp = api.getConfig()
            if (!resp.isSuccessful || resp.body() == null) {
                error("Failed to load config (HTTP ${resp.code()})")
            }
            resp.body()!!.also {
                cachedConfig = it
                updateSyncStatus(it)
                saveCache(KEY_CONFIG, it)
            }
        }.recoverCatching { err ->
            loadCache<ConfigResponse>(KEY_CONFIG)?.also {
                cachedConfig = it
                updateSyncStatus(it)
            } ?: throw err
        }
    }

    suspend fun triggerSync(
        request: SyncRequest = SyncRequest(
            journal = true,
            prices = true,
            forcePrices = false,
            portfolios = true,
        ),
    ): Result<Unit> = runCatching {
        val syncResp = api.triggerSync(request)
        if (!syncResp.isSuccessful || syncResp.body() == null) {
            error("Sync failed (HTTP ${syncResp.code()})")
        }
        val jobId = syncResp.body()!!.jobId
        if (jobId.isNotBlank()) {
            var completed = false
            for (attempt in 0 until 160) {
                delay(750)
                val jobResp = api.getJobStatus(jobId)
                val job = jobResp.body()
                if (jobResp.isSuccessful && job != null) {
                    when (job.status.lowercase()) {
                        "completed", "succeeded", "done" -> {
                            completed = true
                            break
                        }
                        "failed" -> error(job.error.ifBlank { "Sync failed" })
                    }
                }
            }
            if (!completed) {
                error("Sync timed out")
            }
        }
        getConfig(forceRefresh = true)
        _refreshEvents.tryEmit(Unit)
    }

    suspend fun syncPricesAndJournal(forcePrices: Boolean = false): Result<Unit> =
        triggerSync(
            SyncRequest(
                journal = true,
                prices = true,
                forcePrices = forcePrices,
                portfolios = true,
            )
        )

    suspend fun reloadAll(): Result<Unit> = runCatching {
        val resp = api.getConfig()
        if (!resp.isSuccessful || resp.body() == null) {
            error("Reload failed (HTTP ${resp.code()})")
        }
        val config = resp.body()!!
        cachedConfig = config
        updateSyncStatus(config)
        saveCache(KEY_CONFIG, config)
        _refreshEvents.tryEmit(Unit)
    }

    suspend fun loadDashboard(forceConfigRefresh: Boolean = false): Result<DashboardBundle> = runCatching {
        coroutineScope {
            val configDeferred = async { getConfig(forceRefresh = forceConfigRefresh) }
            val dashDeferred = async { api.getDashboard() }
            val alertsDeferred = async { api.getAlerts() }

            val config = configDeferred.await().getOrElse { ConfigResponse() }
            val dashResp = dashDeferred.await()
            if (!dashResp.isSuccessful || dashResp.body() == null) {
                error("Failed to load dashboard (HTTP ${dashResp.code()})")
            }
            val alertsResp = alertsDeferred.await()
            val alerts = if (alertsResp.isSuccessful) alertsResp.body()?.alerts.orEmpty() else emptyList()

            DashboardBundle(
                dashboard = dashResp.body()!!,
                alerts = alerts,
                currencyCode = config.config.defaultCurrency,
                locale = config.config.locale,
                isJournalDirty = config.isJournalDirty,
                lastPriceUpdate = config.lastPriceUpdate,
                isFromCache = false,
            ).also { saveCache(KEY_DASHBOARD, it) }
        }
    }.recoverCatching { err ->
        loadCache<DashboardBundle>(KEY_DASHBOARD)?.copy(isFromCache = true) ?: throw err
    }

    suspend fun dismissAlert(alertId: String): Result<Unit> = runCatching {
        val resp = api.updateAlertState(AlertStateRequest(action = "dismiss", id = alertId))
        if (!resp.isSuccessful) {
            error("Failed to dismiss alert (HTTP ${resp.code()})")
        }
    }

    suspend fun loadAccounts(forceConfigRefresh: Boolean = false): Result<AccountsBundle> = runCatching {
        coroutineScope {
            val configDeferred = async { getConfig(forceRefresh = forceConfigRefresh) }
            val treeDeferred = async { api.getAccountTree() }
            val closedDeferred = async { api.getClosedAccounts() }
            val assetBalanceDeferred = async { runCatching { api.getAssetsBalance(flat = true) }.getOrNull() }
            val liabilityBalanceDeferred = async { runCatching { api.getLiabilitiesBalance() }.getOrNull() }

            val config = configDeferred.await().getOrElse { ConfigResponse() }
            val treeResp = treeDeferred.await()
            if (!treeResp.isSuccessful || treeResp.body() == null) {
                error("Failed to load accounts (HTTP ${treeResp.code()})")
            }
            val closedResp = closedDeferred.await()
            val closedSet = if (closedResp.isSuccessful) {
                closedResp.body()?.closedAccounts.orEmpty().toSet()
            } else {
                emptySet()
            }
            val balances = buildMap<String, Double> {
                val assetResp = assetBalanceDeferred.await()
                if (assetResp != null && assetResp.isSuccessful) {
                    assetResp.body()?.assetBreakdowns?.forEach { (k, v) ->
                        put(v.group.ifBlank { k }, v.marketAmount)
                    }
                }
                val liabResp = liabilityBalanceDeferred.await()
                if (liabResp != null && liabResp.isSuccessful) {
                    liabResp.body()?.liabilityBreakdowns?.forEach { (k, v) ->
                        put(v.group.ifBlank { k }, v.balanceAmount)
                    }
                }
            }

            AccountsBundle(
                tree = treeResp.body()!!.accounts,
                closedAccounts = closedSet,
                balances = balances,
                currencyCode = config.config.defaultCurrency,
                locale = config.config.locale,
                isFromCache = false,
            ).also { saveCache(KEY_ACCOUNTS, it) }
        }
    }.recoverCatching { err ->
        loadCache<AccountsBundle>(KEY_ACCOUNTS)?.copy(isFromCache = true) ?: throw err
    }

    suspend fun loadTransactions(
        query: String? = null,
        account: String? = null,
        dateFrom: String? = null,
        dateTo: String? = null,
        offset: Int = 0,
        limit: Int = 50,
        forceConfigRefresh: Boolean = false,
    ): Result<TransactionsBundle> = runCatching {
        val config = getConfig(forceRefresh = forceConfigRefresh).getOrElse { ConfigResponse() }
        val resp = api.getTransactions(
            query = query?.takeIf { it.isNotBlank() },
            account = account?.takeIf { it.isNotBlank() },
            dateFrom = dateFrom?.takeIf { it.isNotBlank() },
            dateTo = dateTo?.takeIf { it.isNotBlank() },
            limit = limit,
            offset = offset,
        )
        if (!resp.isSuccessful || resp.body() == null) {
            error("Failed to load transactions (HTTP ${resp.code()})")
        }
        val body = resp.body()!!
        if (query.isNullOrBlank() && account.isNullOrBlank() && dateFrom.isNullOrBlank() && dateTo.isNullOrBlank() && offset == 0) {
            saveCache(KEY_TRANSACTIONS, body)
        }
        TransactionsBundle(
            transactions = body.transactions,
            totalCount = body.totalCount,
            currencyCode = config.config.defaultCurrency,
            locale = config.config.locale,
            isFromCache = false,
        )
    }.recoverCatching { err ->
        if (query.isNullOrBlank() && account.isNullOrBlank() && dateFrom.isNullOrBlank() && dateTo.isNullOrBlank() && offset == 0) {
            val cached = loadCache<TransactionsResponse>(KEY_TRANSACTIONS)
            val cfg = loadCache<ConfigResponse>(KEY_CONFIG) ?: ConfigResponse()
            if (cached != null) {
                return@recoverCatching TransactionsBundle(
                    transactions = cached.transactions,
                    totalCount = cached.totalCount,
                    currencyCode = cfg.config.defaultCurrency,
                    locale = cfg.config.locale,
                    isFromCache = true,
                )
            }
        }
        throw err
    }

    suspend fun loadBudgets(forceConfigRefresh: Boolean = false): Result<BudgetsBundle> = runCatching {
        val config = getConfig(forceRefresh = forceConfigRefresh).getOrElse { ConfigResponse() }
        val resp = api.getBudget()
        if (!resp.isSuccessful || resp.body() == null) {
            error("Failed to load budgets (HTTP ${resp.code()})")
        }
        BudgetsBundle(
            budget = resp.body()!!,
            currencyCode = config.config.defaultCurrency,
            locale = config.config.locale,
            isFromCache = false,
        ).also { saveCache(KEY_BUDGETS, it) }
    }.recoverCatching { err ->
        loadCache<BudgetsBundle>(KEY_BUDGETS)?.copy(isFromCache = true) ?: throw err
    }

    private suspend inline fun <reified T> saveCache(key: String, value: T) {
        runCatching {
            dao.putCached(
                CachedEntryEntity(
                    cacheKey = key,
                    payloadJson = json.encodeToString(value),
                    updatedAtMillis = System.currentTimeMillis(),
                )
            )
        }
    }

    private suspend inline fun <reified T> loadCache(key: String): T? {
        return runCatching {
            val entry = dao.getCached(key) ?: return null
            json.decodeFromString<T>(entry.payloadJson)
        }.getOrNull()
    }

    private companion object {
        const val KEY_CONFIG = "config"
        const val KEY_DASHBOARD = "dashboard"
        const val KEY_ACCOUNTS = "accounts"
        const val KEY_TRANSACTIONS = "transactions_recent"
        const val KEY_BUDGETS = "budgets"
    }
}
