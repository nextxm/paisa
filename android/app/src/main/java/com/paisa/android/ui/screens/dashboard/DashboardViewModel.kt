package com.paisa.android.ui.screens.dashboard

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.paisa.android.domain.DashboardBundle
import com.paisa.android.domain.FinanceRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class DashboardUiState(
    val isLoading: Boolean = true,
    val isRefreshing: Boolean = false,
    val data: DashboardBundle? = null,
    val selectedExpenseMonth: String? = null,
    val errorMessage: String? = null,
)

@HiltViewModel
class DashboardViewModel @Inject constructor(
    private val repository: FinanceRepository,
) : ViewModel() {

    private val _uiState = MutableStateFlow(DashboardUiState())
    val uiState: StateFlow<DashboardUiState> = _uiState.asStateFlow()

    init {
        load(isRefresh = false)
        viewModelScope.launch {
            repository.refreshEvents.collect {
                load(isRefresh = false, forceConfigRefresh = false)
            }
        }
    }

    fun refresh() = load(isRefresh = true, forceConfigRefresh = true)

    fun selectExpenseMonth(month: String) {
        _uiState.update { it.copy(selectedExpenseMonth = month) }
    }

    private fun load(
        isRefresh: Boolean,
        forceConfigRefresh: Boolean = isRefresh,
    ) {
        viewModelScope.launch {
            _uiState.update {
                it.copy(
                    isLoading = !isRefresh && it.data == null,
                    isRefreshing = isRefresh,
                    errorMessage = null,
                )
            }
            repository.loadDashboard(forceConfigRefresh = forceConfigRefresh)
                .onSuccess { bundle ->
                    val months = bundle.dashboard.expenses.keys.sorted()
                    _uiState.update { current ->
                        val chosenMonth = current.selectedExpenseMonth
                            ?.takeIf { months.contains(it) }
                            ?: months.lastOrNull()
                        current.copy(
                            isLoading = false,
                            isRefreshing = false,
                            data = bundle,
                            selectedExpenseMonth = chosenMonth,
                            errorMessage = null,
                        )
                    }
                }
                .onFailure { err ->
                    _uiState.update {
                        it.copy(
                            isLoading = false,
                            isRefreshing = false,
                            errorMessage = err.message ?: "Unable to load dashboard",
                        )
                    }
                }
        }
    }

    fun dismissAlert(alertId: String) {
        viewModelScope.launch {
            repository.dismissAlert(alertId)
                .onSuccess {
                    _uiState.update { state ->
                        val current = state.data ?: return@update state
                        state.copy(
                            data = current.copy(
                                alerts = current.alerts.filterNot { it.id == alertId }
                            )
                        )
                    }
                }
        }
    }
}
