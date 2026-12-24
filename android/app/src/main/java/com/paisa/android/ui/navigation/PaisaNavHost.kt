package com.paisa.android.ui.navigation

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import com.paisa.android.data.api.AuthInterceptor
import com.paisa.android.domain.AuthRepository
import com.paisa.android.ui.screens.connect.ConnectScreen
import kotlinx.coroutines.flow.collectLatest

object Routes {
    const val CONNECT = "connect"
    const val HOME = "home"
}

@Composable
fun PaisaNavHost(
    authRepository: AuthRepository,
    authInterceptor: AuthInterceptor,
) {
    val navController = rememberNavController()
    val startDestination = if (authRepository.hasActiveSession()) Routes.HOME else Routes.CONNECT

    LaunchedEffect(authInterceptor) {
        authInterceptor.unauthorizedEvents.collectLatest {
            navController.navigate(Routes.CONNECT) {
                popUpTo(0) { inclusive = true }
            }
        }
    }

    NavHost(navController = navController, startDestination = startDestination) {
        composable(Routes.CONNECT) {
            ConnectScreen(
                onConnected = {
                    navController.navigate(Routes.HOME) {
                        popUpTo(Routes.CONNECT) { inclusive = true }
                    }
                }
            )
        }
        composable(Routes.HOME) {
            Scaffold { innerPadding ->
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(innerPadding)
                        .padding(24.dp),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        text = "Connected to Paisa",
                        style = MaterialTheme.typography.headlineSmall,
                    )
                    Button(
                        onClick = {
                            navController.navigate(Routes.CONNECT) {
                                popUpTo(Routes.HOME) { inclusive = true }
                            }
                        },
                        modifier = Modifier.padding(top = 16.dp),
                    ) {
                        Text("Switch Server")
                    }
                }
            }
        }
    }
}
