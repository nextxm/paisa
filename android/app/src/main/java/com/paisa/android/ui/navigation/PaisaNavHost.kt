package com.paisa.android.ui.navigation

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.automirrored.filled.ShowChart
import androidx.compose.material.icons.filled.AccountBalance
import androidx.compose.material.icons.filled.AddCircle
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.LockOpen
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PieChart
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Sync
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import com.paisa.android.data.api.AuthInterceptor
import com.paisa.android.data.prefs.SessionStore
import com.paisa.android.domain.AuthRepository
import com.paisa.android.ui.auth.BiometricLockScreen
import com.paisa.android.ui.auth.canAuthenticateBiometric
import com.paisa.android.ui.components.PaisaLogo
import com.paisa.android.ui.screens.accounts.AccountsScreen
import com.paisa.android.ui.screens.add.QuickAddScreen
import com.paisa.android.ui.screens.budgets.BudgetsScreen
import com.paisa.android.ui.screens.connect.ConnectScreen
import com.paisa.android.ui.screens.dashboard.DashboardScreen
import com.paisa.android.ui.screens.transactions.TransactionsScreen
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import java.time.Duration
import java.time.Instant
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter

object Routes {
    const val CONNECT = "connect"
    const val MAIN = "main"
}

enum class MainTab(val label: String, val icon: ImageVector) {
    HOME("Home", Icons.Default.Home),
    TRANSACTIONS("Transactions", Icons.AutoMirrored.Filled.List),
    ADD("Add", Icons.Default.AddCircle),
    ACCOUNTS("Accounts", Icons.Default.AccountBalance),
    BUDGETS("Budgets", Icons.Default.PieChart),
}

@Composable
fun PaisaNavHost(
    authRepository: AuthRepository,
    authInterceptor: AuthInterceptor,
    sessionStore: SessionStore,
) {
    val navController = rememberNavController()
    val context = LocalContext.current
    val startDestination = if (authRepository.hasActiveSession()) Routes.MAIN else Routes.CONNECT
    val scope = rememberCoroutineScope()
    var biometricEnabled by remember { mutableStateOf(sessionStore.isBiometricEnabled()) }
    var isUnlocked by remember {
        mutableStateOf(
            !authRepository.hasActiveSession() ||
                !biometricEnabled ||
                !canAuthenticateBiometric(context)
        )
    }

    LaunchedEffect(authInterceptor) {
        authInterceptor.unauthorizedEvents.collectLatest {
            navController.navigate(Routes.CONNECT) {
                popUpTo(0) { inclusive = true }
            }
        }
    }

    if (!isUnlocked) {
        BiometricLockScreen(
            onUnlocked = { isUnlocked = true },
            onChangeServer = {
                isUnlocked = true
                navController.navigate(Routes.CONNECT) {
                    popUpTo(0) { inclusive = true }
                }
            },
        )
        return
    }

    NavHost(navController = navController, startDestination = startDestination) {
        composable(Routes.CONNECT) {
            ConnectScreen(
                onConnected = { requiresBiometric ->
                    isUnlocked = !requiresBiometric || !biometricEnabled || !canAuthenticateBiometric(context)
                    navController.navigate(Routes.MAIN) {
                        popUpTo(Routes.CONNECT) { inclusive = true }
                    }
                }
            )
        }
        composable(Routes.MAIN) {
            MainShell(
                biometricEnabled = biometricEnabled,
                onToggleBiometric = {
                    val next = !biometricEnabled
                    biometricEnabled = next
                    sessionStore.setBiometricEnabled(next)
                },
                onOpenWeb = {
                    val url = authRepository.savedServerUrl()
                    if (url.isNotBlank()) {
                        context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
                    }
                },
                onLogout = {
                    scope.launch {
                        authRepository.logout()
                        if (biometricEnabled && canAuthenticateBiometric(context)) {
                            isUnlocked = false
                        } else {
                            navController.navigate(Routes.CONNECT) {
                                popUpTo(Routes.MAIN) { inclusive = true }
                            }
                        }
                    }
                }
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun MainShell(
    biometricEnabled: Boolean,
    onToggleBiometric: () -> Unit,
    onOpenWeb: () -> Unit,
    onLogout: () -> Unit,
    shellViewModel: MainShellViewModel = hiltViewModel(),
) {
    val shellState by shellViewModel.uiState.collectAsStateWithLifecycle()
    val snackbarHostState = remember { SnackbarHostState() }
    var selectedTab by remember { mutableStateOf(MainTab.HOME) }
    var selectedAccountFilter by remember { mutableStateOf<String?>(null) }
    var showSyncMenu by remember { mutableStateOf(false) }
    var showOverflowMenu by remember { mutableStateOf(false) }

    LaunchedEffect(shellState.snackbarMessage) {
        val message = shellState.snackbarMessage ?: return@LaunchedEffect
        snackbarHostState.showSnackbar(message)
        shellViewModel.clearSnackbar()
    }

    Scaffold(
        snackbarHost = { SnackbarHost(hostState = snackbarHostState) },
        topBar = {
            TopAppBar(
                title = {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        PaisaLogo(size = 26.dp)
                        Text("Paisa")
                    }
                },
                actions = {
                    Box {
                        IconButton(
                            onClick = {
                                showSyncMenu = true
                                shellViewModel.refreshSyncStatus()
                            },
                        ) {
                            if (shellState.isSyncing) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(20.dp),
                                    strokeWidth = 2.dp,
                                )
                            } else {
                                BadgedBox(
                                    badge = {
                                        if (shellState.syncStatus.isJournalDirty) {
                                            Badge()
                                        }
                                    },
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Sync,
                                        contentDescription = "Reload or sync data",
                                    )
                                }
                            }
                        }

                        DropdownMenu(
                            expanded = showSyncMenu,
                            onDismissRequest = { showSyncMenu = false },
                        ) {
                            val syncStatus = shellState.syncStatus
                            Column(
                                modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
                                verticalArrangement = Arrangement.spacedBy(2.dp),
                            ) {
                                if (shellState.isSyncing && !shellState.activeSyncLabel.isNullOrBlank()) {
                                    Text(
                                        text = shellState.activeSyncLabel.orEmpty(),
                                        style = MaterialTheme.typography.labelMedium,
                                        fontWeight = FontWeight.SemiBold,
                                        color = MaterialTheme.colorScheme.primary,
                                    )
                                } else if (syncStatus.isJournalDirty) {
                                    Text(
                                        text = "Journal has unsynced changes",
                                        style = MaterialTheme.typography.labelMedium,
                                        fontWeight = FontWeight.SemiBold,
                                        color = MaterialTheme.colorScheme.error,
                                    )
                                }
                                Text(
                                    text = "Journal sync: ${formatSyncTimestamp(syncStatus.lastJournalSync)}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                Text(
                                    text = "Price sync: ${formatSyncTimestamp(syncStatus.lastPriceUpdate)}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                if (syncStatus.isReadonly) {
                                    Text(
                                        text = "Read-only server (sync disabled)",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }

                            HorizontalDivider()

                            DropdownMenuItem(
                                text = {
                                    Column {
                                        Text("Reload Data")
                                        Text(
                                            text = "Re-fetch latest data from server",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                },
                                leadingIcon = {
                                    Icon(Icons.Default.Refresh, contentDescription = null)
                                },
                                enabled = !shellState.isSyncing,
                                onClick = {
                                    showSyncMenu = false
                                    shellViewModel.reloadData()
                                },
                            )

                            HorizontalDivider()

                            val canServerSync = !shellState.isSyncing && !syncStatus.isReadonly
                            DropdownMenuItem(
                                text = {
                                    Column {
                                        Text("Sync All")
                                        Text(
                                            text = "Journal, latest prices & portfolios",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                },
                                leadingIcon = {
                                    Icon(Icons.Default.Sync, contentDescription = null)
                                },
                                enabled = canServerSync,
                                onClick = {
                                    showSyncMenu = false
                                    shellViewModel.syncAll()
                                },
                            )

                            DropdownMenuItem(
                                text = {
                                    Column {
                                        Text("Sync Journal")
                                        Text(
                                            text = "Re-parse ledger files",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                },
                                leadingIcon = {
                                    Icon(Icons.Default.Description, contentDescription = null)
                                },
                                enabled = canServerSync,
                                onClick = {
                                    showSyncMenu = false
                                    shellViewModel.syncJournal()
                                },
                            )

                            DropdownMenuItem(
                                text = {
                                    Column {
                                        Text("Sync Prices")
                                        Text(
                                            text = "Fetch new prices incrementally",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                },
                                leadingIcon = {
                                    Icon(Icons.AutoMirrored.Filled.ShowChart, contentDescription = null)
                                },
                                enabled = canServerSync,
                                onClick = {
                                    showSyncMenu = false
                                    shellViewModel.syncPrices(forceHistorical = false)
                                },
                            )
                        }
                    }

                    Box {
                        IconButton(onClick = { showOverflowMenu = true }) {
                            Icon(Icons.Default.MoreVert, contentDescription = "More options")
                        }
                        DropdownMenu(
                            expanded = showOverflowMenu,
                            onDismissRequest = { showOverflowMenu = false },
                        ) {
                            DropdownMenuItem(
                                text = {
                                    Text(if (biometricEnabled) "Secure Login: On" else "Secure Login: Off")
                                },
                                leadingIcon = {
                                    Icon(
                                        imageVector = if (biometricEnabled) Icons.Default.Lock else Icons.Default.LockOpen,
                                        contentDescription = null,
                                        tint = if (biometricEnabled) {
                                            MaterialTheme.colorScheme.primary
                                        } else {
                                            MaterialTheme.colorScheme.onSurfaceVariant
                                        },
                                    )
                                },
                                onClick = {
                                    showOverflowMenu = false
                                    onToggleBiometric()
                                },
                            )
                            DropdownMenuItem(
                                text = { Text("Open Web UI") },
                                leadingIcon = {
                                    Icon(Icons.AutoMirrored.Filled.OpenInNew, contentDescription = null)
                                },
                                onClick = {
                                    showOverflowMenu = false
                                    onOpenWeb()
                                },
                            )
                            HorizontalDivider()
                            DropdownMenuItem(
                                text = { Text("Disconnect") },
                                leadingIcon = {
                                    Icon(Icons.AutoMirrored.Filled.Logout, contentDescription = null)
                                },
                                onClick = {
                                    showOverflowMenu = false
                                    onLogout()
                                },
                            )
                        }
                    }
                },
            )
        },
        bottomBar = {
            NavigationBar {
                MainTab.entries.forEach { tab ->
                    NavigationBarItem(
                        selected = selectedTab == tab,
                        onClick = {
                            if (tab != MainTab.TRANSACTIONS) {
                                selectedAccountFilter = null
                            }
                            selectedTab = tab
                        },
                        icon = { Icon(tab.icon, contentDescription = tab.label) },
                        label = {
                            Text(
                                text = tab.label,
                                maxLines = 1,
                                softWrap = false,
                                overflow = TextOverflow.Ellipsis,
                                fontSize = 10.sp,
                            )
                        },
                    )
                }
            }
        },
    ) { innerPadding ->
        val modifier = Modifier.padding(innerPadding)
        when (selectedTab) {
            MainTab.HOME -> DashboardScreen(modifier = modifier)
            MainTab.ACCOUNTS -> AccountsScreen(
                onAccountClick = { accountName ->
                    selectedAccountFilter = accountName
                    selectedTab = MainTab.TRANSACTIONS
                },
                modifier = modifier,
            )
            MainTab.TRANSACTIONS -> TransactionsScreen(
                accountFilter = selectedAccountFilter,
                onClearAccountFilter = { selectedAccountFilter = null },
                modifier = modifier,
            )
            MainTab.ADD -> QuickAddScreen(modifier = modifier)
            MainTab.BUDGETS -> BudgetsScreen(modifier = modifier)
        }
    }
}

internal fun formatSyncTimestamp(raw: String?, now: Instant = Instant.now()): String {
    if (raw.isNullOrBlank()) return "Never"
    val parsed = runCatching { OffsetDateTime.parse(raw).toInstant() }
        .recoverCatching { Instant.parse(raw) }
        .getOrNull() ?: return raw

    val seconds = Duration.between(parsed, now).seconds
    if (seconds < 0) {
        return DateTimeFormatter.ofPattern("MMM d, HH:mm")
            .withZone(ZoneId.systemDefault())
            .format(parsed)
    }
    return when {
        seconds < 60 -> "Just now"
        seconds < 3600 -> "${seconds / 60}m ago"
        seconds < 86_400 -> "${seconds / 3600}h ago"
        seconds < 7 * 86_400 -> "${seconds / 86_400}d ago"
        else -> DateTimeFormatter.ofPattern("MMM d, yyyy")
            .withZone(ZoneId.systemDefault())
            .format(parsed)
    }
}

