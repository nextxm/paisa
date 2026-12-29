package com.paisa.android.ui.navigation

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import android.content.Intent
import android.net.Uri
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.AccountBalance
import androidx.compose.material.icons.filled.AddCircle
import androidx.compose.material.icons.filled.Fingerprint
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.PieChart
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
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
import androidx.compose.ui.unit.dp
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
        BiometricLockScreen(onUnlocked = { isUnlocked = true })
        return
    }

    NavHost(navController = navController, startDestination = startDestination) {
        composable(Routes.CONNECT) {
            ConnectScreen(
                onConnected = {
                    isUnlocked = true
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
                        isUnlocked = true
                        navController.navigate(Routes.CONNECT) {
                            popUpTo(Routes.MAIN) { inclusive = true }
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
) {
    var selectedTab by remember { mutableStateOf(MainTab.HOME) }
    var selectedAccountFilter by remember { mutableStateOf<String?>(null) }

    Scaffold(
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
                    IconButton(onClick = onToggleBiometric) {
                        Icon(
                            imageVector = Icons.Default.Fingerprint,
                            contentDescription = if (biometricEnabled) "Fingerprint lock enabled" else "Fingerprint lock disabled",
                            tint = if (biometricEnabled) {
                                androidx.compose.material3.MaterialTheme.colorScheme.primary
                            } else {
                                androidx.compose.material3.MaterialTheme.colorScheme.onSurfaceVariant
                            },
                        )
                    }
                    IconButton(onClick = onOpenWeb) {
                        Icon(Icons.AutoMirrored.Filled.OpenInNew, contentDescription = "Open Web UI")
                    }
                    IconButton(onClick = onLogout) {
                        Icon(Icons.AutoMirrored.Filled.Logout, contentDescription = "Disconnect")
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
                        label = { Text(tab.label) },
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
