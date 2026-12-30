package com.paisa.android.ui.screens.budgets

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.paisa.android.domain.BudgetsBundle
import com.paisa.android.domain.FinanceRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class BudgetsUiState(
    val isLoading: Boolean = true,
    val isRefreshing: Boolean = false,
    val bundle: BudgetsBundle? = null,
    val selectedMonth: String? = null,
    val errorMessage: String? = null,
)

@HiltViewModel
class BudgetsViewModel @Inject constructor(
    private val repository: FinanceRepository,
) : ViewModel() {

    private val _uiState = MutableStateFlow(BudgetsUiState())
    val uiState: StateFlow<BudgetsUiState> = _uiState.asStateFlow()

    init {
        load(isPullToRefresh = false)
        viewModelScope.launch {
            repository.refreshEvents.collect {
                load(isPullToRefresh = false, forceConfigRefresh = false)
            }
        }
    }

    fun selectMonth(month: String) {
        _uiState.update { it.copy(selectedMonth = month) }
    }

    fun refresh() = load(isPullToRefresh = false, forceConfigRefresh = true)

    fun pullToRefresh() = load(isPullToRefresh = true, forceConfigRefresh = true)

    private fun load(
        isPullToRefresh: Boolean,
        forceConfigRefresh: Boolean = isPullToRefresh,
    ) {
        viewModelScope.launch {
            _uiState.update {
                it.copy(
                    isLoading = !isPullToRefresh && it.bundle == null,
                    isRefreshing = isPullToRefresh,
                    errorMessage = null,
                )
            }
            repository.loadBudgets(forceConfigRefresh = forceConfigRefresh)
                .onSuccess { data ->
                    val months = data.budget.budgetsByMonth.keys.sorted()
                    _uiState.update { current ->
                        val chosen = current.selectedMonth?.takeIf { months.contains(it) } ?: months.lastOrNull()
                        current.copy(
                            isLoading = false,
                            isRefreshing = false,
                            bundle = data,
                            selectedMonth = chosen,
                            errorMessage = null,
                        )
                    }
                }
                .onFailure { err ->
                    _uiState.update {
                        it.copy(
                            isLoading = false,
                            isRefreshing = false,
                            errorMessage = err.message ?: "Unable to load budgets",
                        )
                    }
                }
        }
    }
}
