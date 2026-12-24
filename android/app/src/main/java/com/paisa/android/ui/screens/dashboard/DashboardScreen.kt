package com.paisa.android.ui.screens.dashboard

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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.paisa.android.data.api.AlertItem
import com.paisa.android.domain.CurrencyFormatter
import com.paisa.android.domain.DashboardBundle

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
                isRefreshing = state.isRefreshing,
                onRefresh = viewModel::refresh,
                onDismissAlert = viewModel::dismissAlert,
                modifier = modifier,
            )
        }
    }
}

@Composable
private fun DashboardContent(
    bundle: DashboardBundle,
    isRefreshing: Boolean,
    onRefresh: () -> Unit,
    onDismissAlert: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val currency = bundle.currencyCode
    val locale = bundle.locale
    val networth = bundle.dashboard.networth
    val latestCashFlow = bundle.dashboard.cashFlows.lastOrNull()
    val checkingList = bundle.dashboard.checkingBalances?.assetBreakdowns?.values?.toList().orEmpty()

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("Overview", style = MaterialTheme.typography.titleLarge)
                IconButton(onClick = onRefresh, enabled = !isRefreshing) {
                    Icon(Icons.Default.Refresh, contentDescription = "Refresh dashboard")
                }
            }
        }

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
                            )
                        }
                    }
                }
            }
        }

        if (latestCashFlow != null) {
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(modifier = Modifier.padding(16.dp)) {
                        Text(
                            text = "Latest Cash Flow (${latestCashFlow.date})",
                            style = MaterialTheme.typography.titleSmall,
                        )
                        Spacer(modifier = Modifier.height(8.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            MetricColumn("Income", CurrencyFormatter.format(latestCashFlow.income, currency, locale))
                            MetricColumn("Expenses", CurrencyFormatter.format(latestCashFlow.expenses, currency, locale))
                            MetricColumn("Saved", CurrencyFormatter.format(latestCashFlow.balance, currency, locale))
                        }
                    }
                }
            }
        }

        if (checkingList.isNotEmpty()) {
            item {
                Text("Checking & Liquid", style = MaterialTheme.typography.titleMedium)
            }
            items(checkingList, key = { it.name }) { item ->
                Card(modifier = Modifier.fillMaxWidth()) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = item.name,
                            style = MaterialTheme.typography.bodyMedium,
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            text = CurrencyFormatter.format(item.balanceAmount, currency, locale),
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                        )
                    }
                }
            }
        }

        if (bundle.dashboard.goalSummaries.isNotEmpty()) {
            item {
                Text("Goals", style = MaterialTheme.typography.titleMedium)
            }
            items(bundle.dashboard.goalSummaries, key = { it.id }) { goal ->
                val progress = if (goal.target > 0) (goal.current / goal.target).toFloat().coerceIn(0f, 1f) else 0f
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(modifier = Modifier.padding(16.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(goal.name, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                            Text(
                                text = "${CurrencyFormatter.format(goal.current, currency, locale)} / ${CurrencyFormatter.format(goal.target, currency, locale)}",
                                style = MaterialTheme.typography.bodySmall,
                            )
                        }
                        Spacer(modifier = Modifier.height(8.dp))
                        LinearProgressIndicator(progress = { progress }, modifier = Modifier.fillMaxWidth())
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
