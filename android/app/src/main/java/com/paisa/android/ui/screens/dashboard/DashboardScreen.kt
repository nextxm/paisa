package com.paisa.android.ui.screens.dashboard

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.paisa.android.data.api.AlertItem
import com.paisa.android.data.api.PostingDto
import com.paisa.android.domain.CurrencyFormatter
import com.paisa.android.domain.DashboardBundle
import com.paisa.android.ui.navigation.formatSyncTimestamp
import com.paisa.android.ui.theme.PaisaColors

@Composable
fun DashboardScreen(
    modifier: Modifier = Modifier,
    viewModel: DashboardViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()

    when {
        state.isLoading -> {
            Box(modifier = modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator()
            }
        }
        state.data == null && state.errorMessage != null -> {
            Column(
                modifier = modifier
                    .fillMaxSize()
                    .padding(24.dp),
                verticalArrangement = Arrangement.Center,
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(
                    text = state.errorMessage.orEmpty(),
                    color = MaterialTheme.colorScheme.error,
                )
                Spacer(modifier = Modifier.height(12.dp))
                Button(onClick = viewModel::refresh) {
                    Text("Retry")
                }
            }
        }
        state.data != null -> {
            DashboardContent(
                bundle = state.data!!,
                selectedExpenseMonth = state.selectedExpenseMonth,
                isRefreshing = state.isRefreshing,
                onRefresh = viewModel::refresh,
                onSelectExpenseMonth = viewModel::selectExpenseMonth,
                onDismissAlert = viewModel::dismissAlert,
                modifier = modifier,
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DashboardContent(
    bundle: DashboardBundle,
    selectedExpenseMonth: String?,
    isRefreshing: Boolean,
    onRefresh: () -> Unit,
    onSelectExpenseMonth: (String) -> Unit,
    onDismissAlert: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val currency = bundle.currencyCode
    val locale = bundle.locale
    val networth = bundle.dashboard.networth
    val checkingList = bundle.dashboard.checkingBalances?.assetBreakdowns
        ?.entries
        ?.map { (key, value) -> value.copy(group = value.group.ifBlank { key }) }
        ?.filter { !it.inactive }
        .orEmpty()
    val expenseMonths = bundle.dashboard.expenses.keys.sorted().takeLast(3)
    val activeExpenseMonth = selectedExpenseMonth?.takeIf { expenseMonths.contains(it) } ?: expenseMonths.lastOrNull()
    val investmentIncome = bundle.dashboard.investmentIncome

    PullToRefreshBox(
        isRefreshing = isRefreshing,
        onRefresh = onRefresh,
        modifier = modifier.fillMaxSize(),
    ) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
        if (bundle.isFromCache) {
            item {
                Surface(
                    color = MaterialTheme.colorScheme.secondaryContainer,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = "Offline mode — showing cached dashboard",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSecondaryContainer,
                        modifier = Modifier.padding(12.dp),
                    )
                }
            }
        }
        item {
            Column(modifier = Modifier.fillMaxWidth()) {
                Text("Overview", style = MaterialTheme.typography.titleLarge)
                if (!bundle.lastPriceUpdate.isNullOrBlank()) {
                    Text(
                        text = "Last price sync: ${formatSyncTimestamp(bundle.lastPriceUpdate)}",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        // 1. Net Worth
        if (networth != null) {
            item {
                Card(
                    modifier = Modifier.fillMaxWidth(),
                    colors = CardDefaults.cardColors(
                        containerColor = MaterialTheme.colorScheme.primaryContainer,
                    ),
                ) {
                    Column(modifier = Modifier.padding(16.dp)) {
                        Text(
                            text = "Net Worth",
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                        Spacer(modifier = Modifier.height(4.dp))
                        Text(
                            text = CurrencyFormatter.format(networth.networth.balanceAmount, currency, locale),
                            style = MaterialTheme.typography.headlineMedium,
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                        Spacer(modifier = Modifier.height(8.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(
                                text = "Invested: ${CurrencyFormatter.format(networth.networth.netInvestmentAmount, currency, locale)}",
                                style = MaterialTheme.typography.bodySmall,
                            )
                            Text(
                                text = "Gain: ${CurrencyFormatter.format(networth.networth.gainAmount, currency, locale)} (${CurrencyFormatter.formatPercent(networth.xirr)})",
                                style = MaterialTheme.typography.bodySmall,
                                color = if (networth.networth.gainAmount >= 0) PaisaColors.GainDark else PaisaColors.LossDark,
                            )
                        }
                    }
                }
            }
        }

        // 2. Checking Balances
        if (checkingList.isNotEmpty()) {
            item {
                Text("Checking Balances", style = MaterialTheme.typography.titleMedium)
            }
            items(checkingList, key = { it.group }) { item ->
                Card(modifier = Modifier.fillMaxWidth()) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = item.group,
                            style = MaterialTheme.typography.bodyMedium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 8.dp),
                        )
                        Text(
                            text = CurrencyFormatter.format(item.marketAmount, currency, locale),
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                        )
                    }
                }
            }
        }

        // 3. Expenses Category Chart (current month + previous 2 months)
        if (expenseMonths.isNotEmpty() && activeExpenseMonth != null) {
            item {
                ExpensesCategoryChartCard(
                    months = expenseMonths,
                    selectedMonth = activeExpenseMonth,
                    postings = bundle.dashboard.expenses[activeExpenseMonth].orEmpty(),
                    currency = currency,
                    locale = locale,
                    onSelectMonth = onSelectExpenseMonth,
                )
            }
        }

        // 4. Investment Income (TTM)
        if (investmentIncome != null) {
            item {
                val ttmTotal = investmentIncome.ttmDividend + investmentIncome.ttmInterest
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(modifier = Modifier.padding(16.dp)) {
                        Text("Investment Income (TTM)", style = MaterialTheme.typography.titleSmall)
                        Spacer(modifier = Modifier.height(8.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            MetricColumn("Dividend", CurrencyFormatter.format(investmentIncome.ttmDividend, currency, locale))
                            MetricColumn("Interest", CurrencyFormatter.format(investmentIncome.ttmInterest, currency, locale))
                            MetricColumn("Total", CurrencyFormatter.format(ttmTotal, currency, locale))
                        }
                    }
                }
            }
        }

        if (bundle.alerts.isNotEmpty()) {
            item {
                Text("Alerts", style = MaterialTheme.typography.titleMedium)
            }
            items(bundle.alerts, key = { it.id }) { alert ->
                AlertCard(alert = alert, onDismiss = { onDismissAlert(alert.id) })
            }
        }
    }
    }
}

@Composable
private fun ExpensesCategoryChartCard(
    months: List<String>,
    selectedMonth: String,
    postings: List<PostingDto>,
    currency: String,
    locale: String,
    onSelectMonth: (String) -> Unit,
) {
    val categories = postings
        .groupBy { posting ->
            val parts = posting.account.split(":")
            val top = if (parts.size >= 2) "${parts[0]}:${parts[1]}" else posting.account
            top.removePrefix("Expenses:")
        }
        .map { (name, items) -> name to items.sumOf { it.amount } }
        .filter { it.second > 0.0 }
        .sortedByDescending { it.second }

    val total = categories.sumOf { it.second }
    val maxCategory = categories.maxOfOrNull { it.second }?.coerceAtLeast(1.0) ?: 1.0

    Card(modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("Expenses by Category", style = MaterialTheme.typography.titleSmall)
                Text(
                    text = CurrencyFormatter.format(total, currency, locale),
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
                )
            }
            Spacer(modifier = Modifier.height(8.dp))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                months.forEach { month ->
                    FilterChip(
                        selected = month == selectedMonth,
                        onClick = { onSelectMonth(month) },
                        label = { Text(month) },
                    )
                }
            }
            Spacer(modifier = Modifier.height(10.dp))
            if (categories.isEmpty()) {
                Text(
                    text = "No expenses recorded for $selectedMonth.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            } else {
                categories.take(8).forEach { (name, amount) ->
                    val barFraction = (amount / maxCategory).toFloat().coerceIn(0f, 1f)
                    val pct = if (total > 0) (amount / total) * 100.0 else 0.0
                    Column(modifier = Modifier.padding(vertical = 4.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(
                                text = name,
                                style = MaterialTheme.typography.bodySmall,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f).padding(end = 8.dp),
                            )
                            Text(
                                text = "${CurrencyFormatter.format(amount, currency, locale)} (${String.format(java.util.Locale.US, "%.0f%%", pct)})",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Spacer(modifier = Modifier.height(4.dp))
                        LinearProgressIndicator(
                            progress = { barFraction },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun MetricColumn(label: String, value: String) {
    Column {
        Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(value, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
    }
}

@Composable
private fun AlertCard(alert: AlertItem, onDismiss: () -> Unit) {
    val containerColor = when (alert.severity) {
        "critical" -> MaterialTheme.colorScheme.errorContainer
        "warning" -> MaterialTheme.colorScheme.tertiaryContainer
        else -> MaterialTheme.colorScheme.surfaceVariant
    }
    Card(
        modifier = Modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(containerColor = containerColor),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(12.dp),
            verticalAlignment = Alignment.Top,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(alert.title, style = MaterialTheme.typography.titleSmall)
                Spacer(modifier = Modifier.height(2.dp))
                Text(alert.detail, style = MaterialTheme.typography.bodySmall)
            }
            IconButton(onClick = onDismiss) {
                Icon(Icons.Default.Close, contentDescription = "Dismiss alert")
            }
        }
    }
}
