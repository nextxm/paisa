package com.paisa.android.ui.navigation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.paisa.android.data.api.SyncRequest
import com.paisa.android.domain.FinanceRepository
import com.paisa.android.domain.SyncStatus
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class MainShellUiState(
    val isSyncing: Boolean = false,
    val activeSyncLabel: String? = null,
    val syncStatus: SyncStatus = SyncStatus(),
    val snackbarMessage: String? = null,
)

@HiltViewModel
class MainShellViewModel @Inject constructor(
    private val repository: FinanceRepository,
) : ViewModel() {

    private val _uiState = MutableStateFlow(MainShellUiState())
    val uiState: StateFlow<MainShellUiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            repository.syncStatus.collectLatest { status ->
                _uiState.update { it.copy(syncStatus = status) }
            }
        }
    }

    fun refreshSyncStatus() {
        viewModelScope.launch {
            repository.getConfig(forceRefresh = true)
        }
    }

    fun reloadData() {
        if (_uiState.value.isSyncing) return
        viewModelScope.launch {
            _uiState.update { it.copy(isSyncing = true, activeSyncLabel = "Reloading data…") }
            val result = repository.reloadAll()
            _uiState.update {
                it.copy(
                    isSyncing = false,
                    activeSyncLabel = null,
                    snackbarMessage = result.fold(
                        onSuccess = { "Data reloaded" },
                        onFailure = { err -> err.message ?: "Unable to reload data" },
                    ),
                )
            }
        }
    }

    fun syncAll() = runSync(
        label = "Syncing all…",
        successMessage = "Sync completed",
        request = SyncRequest(
            journal = true,
            prices = true,
            forcePrices = false,
            portfolios = true,
        ),
    )

    fun syncJournal() = runSync(
        label = "Syncing journal…",
        successMessage = "Journal synced",
        request = SyncRequest(
            journal = true,
            prices = false,
            forcePrices = false,
            portfolios = false,
        ),
    )

    fun syncPrices(forceHistorical: Boolean = false) = runSync(
        label = if (forceHistorical) "Refreshing full price history…" else "Syncing prices…",
        successMessage = if (forceHistorical) "Full price history synced" else "Prices synced",
        request = SyncRequest(
            journal = false,
            prices = true,
            forcePrices = forceHistorical,
            portfolios = false,
        ),
    )

    fun clearSnackbar() {
        _uiState.update { it.copy(snackbarMessage = null) }
    }

    private fun runSync(
        label: String,
        successMessage: String,
        request: SyncRequest,
    ) {
        if (_uiState.value.isSyncing) return
        viewModelScope.launch {
            _uiState.update { it.copy(isSyncing = true, activeSyncLabel = label) }
            val result = repository.triggerSync(request)
            _uiState.update {
                it.copy(
                    isSyncing = false,
                    activeSyncLabel = null,
                    snackbarMessage = result.fold(
                        onSuccess = { successMessage },
                        onFailure = { err -> err.message ?: "Sync failed" },
                    ),
                )
            }
        }
    }
}
