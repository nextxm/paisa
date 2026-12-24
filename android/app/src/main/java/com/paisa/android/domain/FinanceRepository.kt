package com.paisa.android.domain

import com.paisa.android.data.api.AccountNode
import com.paisa.android.data.api.AlertItem
import com.paisa.android.data.api.AlertStateRequest
import com.paisa.android.data.api.ConfigResponse
import com.paisa.android.data.api.DashboardResponse
import com.paisa.android.data.api.PaisaApi
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import javax.inject.Inject
import javax.inject.Singleton

data class DashboardBundle(
    val dashboard: DashboardResponse,
    val alerts: List<AlertItem>,
    val currencyCode: String,
    val locale: String,
    val isJournalDirty: Boolean,
)

data class AccountsBundle(
    val tree: List<AccountNode>,
    val closedAccounts: Set<String>,
)

@Singleton
class FinanceRepository @Inject constructor(
    private val api: PaisaApi,
) {
    private var cachedConfig: ConfigResponse? = null

    suspend fun getConfig(forceRefresh: Boolean = false): Result<ConfigResponse> {
        if (!forceRefresh && cachedConfig != null) {
            return Result.success(cachedConfig!!)
        }
        return runCatching {
            val resp = api.getConfig()
            if (!resp.isSuccessful || resp.body() == null) {
                error("Failed to load config (HTTP ${resp.code()})")
            }
            resp.body()!!.also { cachedConfig = it }
        }
    }

    suspend fun loadDashboard(): Result<DashboardBundle> = runCatching {
        coroutineScope {
            val configDeferred = async { getConfig() }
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
            )
        }
    }

    suspend fun dismissAlert(alertId: String): Result<Unit> = runCatching {
        val resp = api.updateAlertState(AlertStateRequest(action = "dismiss", id = alertId))
        if (!resp.isSuccessful) {
            error("Failed to dismiss alert (HTTP ${resp.code()})")
        }
    }

    suspend fun loadAccounts(): Result<AccountsBundle> = runCatching {
        coroutineScope {
            val treeDeferred = async { api.getAccountTree() }
            val closedDeferred = async { api.getClosedAccounts() }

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

            AccountsBundle(
                tree = treeResp.body()!!.accounts,
                closedAccounts = closedSet,
            )
        }
    }
}
