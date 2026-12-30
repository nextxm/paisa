package com.paisa.android.ui.screens.transactions

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.paisa.android.data.api.TransactionDto
import com.paisa.android.domain.FinanceRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneOffset
import javax.inject.Inject

enum class DateRangePreset(val label: String) {
    ALL("All"),
    THIS_MONTH("This Month"),
    LAST_MONTH("Last Month"),
    LAST_3_MONTHS("Last 3M"),
    LAST_6_MONTHS("Last 6M"),
    THIS_YEAR("This Year"),
    CUSTOM("Custom"),
}

data class TransactionsUiState(
    val isLoading: Boolean = true,
    val isRefreshing: Boolean = false,
    val isLoadingMore: Boolean = false,
    val searchQuery: String = "",
    val accountFilter: String? = null,
    val datePreset: DateRangePreset = DateRangePreset.ALL,
    val dateFrom: String? = null,
    val dateTo: String? = null,
    val transactions: List<TransactionDto> = emptyList(),
    val totalCount: Int = 0,
    val currencyCode: String = "USD",
    val locale: String = "en-US",
    val isFromCache: Boolean = false,
    val selectedTransaction: TransactionDto? = null,
    val errorMessage: String? = null,
)

@HiltViewModel
class TransactionsViewModel @Inject constructor(
    private val repository: FinanceRepository,
) : ViewModel() {

    private val _uiState = MutableStateFlow(TransactionsUiState())
    val uiState: StateFlow<TransactionsUiState> = _uiState.asStateFlow()

    private var searchJob: Job? = null

    init {
        load(reset = true)
        viewModelScope.launch {
            repository.refreshEvents.collect {
                load(reset = true, isPullToRefresh = false, forceConfigRefresh = false)
            }
        }
    }

    fun setAccountFilter(account: String?) {
        if (_uiState.value.accountFilter == account) return
        _uiState.update { it.copy(accountFilter = account) }
        load(reset = true)
    }

    fun selectDatePreset(preset: DateRangePreset) {
        val today = LocalDate.now()
        val (from, to) = when (preset) {
            DateRangePreset.ALL -> null to null
            DateRangePreset.THIS_MONTH -> today.withDayOfMonth(1).toString() to today.toString()
            DateRangePreset.LAST_MONTH -> {
                val prev = today.minusMonths(1)
                prev.withDayOfMonth(1).toString() to prev.withDayOfMonth(prev.lengthOfMonth()).toString()
            }
            DateRangePreset.LAST_3_MONTHS -> today.minusMonths(3).toString() to today.toString()
            DateRangePreset.LAST_6_MONTHS -> today.minusMonths(6).toString() to today.toString()
            DateRangePreset.THIS_YEAR -> today.withDayOfYear(1).toString() to today.toString()
            DateRangePreset.CUSTOM -> return
        }
        _uiState.update { it.copy(datePreset = preset, dateFrom = from, dateTo = to) }
        load(reset = true)
    }

    fun setCustomDateRange(startMillis: Long?, endMillis: Long?) {
        if (startMillis == null || endMillis == null) return
        val from = Instant.ofEpochMilli(startMillis).atZone(ZoneOffset.UTC).toLocalDate().toString()
        val to = Instant.ofEpochMilli(endMillis).atZone(ZoneOffset.UTC).toLocalDate().toString()
        _uiState.update {
            it.copy(
                datePreset = DateRangePreset.CUSTOM,
                dateFrom = from,
                dateTo = to,
            )
        }
        load(reset = true)
    }

    fun onSearchQueryChange(query: String) {
        _uiState.update { it.copy(searchQuery = query) }
        searchJob?.cancel()
        searchJob = viewModelScope.launch {
            delay(300)
            load(reset = true)
        }
    }

    fun refresh() = load(reset = true, isPullToRefresh = false, forceConfigRefresh = true)

    fun pullToRefresh() = load(reset = true, isPullToRefresh = true, forceConfigRefresh = true)

    fun loadMore() {
        val state = _uiState.value
        if (state.isLoading || state.isLoadingMore || state.transactions.size >= state.totalCount) return
        load(reset = false)
    }

    fun selectTransaction(tx: TransactionDto?) {
        _uiState.update { it.copy(selectedTransaction = tx) }
    }

    private fun load(
        reset: Boolean,
        isPullToRefresh: Boolean = false,
        forceConfigRefresh: Boolean = isPullToRefresh,
    ) {
        val state = _uiState.value
        val offset = if (reset) 0 else state.transactions.size

        viewModelScope.launch {
            _uiState.update {
                it.copy(
                    isLoading = reset && !isPullToRefresh && it.transactions.isEmpty(),
                    isRefreshing = isPullToRefresh,
                    isLoadingMore = !reset,
                    errorMessage = null,
                )
            }
            repository.loadTransactions(
                query = state.searchQuery,
                account = state.accountFilter,
                dateFrom = state.dateFrom,
                dateTo = state.dateTo,
                offset = offset,
                limit = 50,
                forceConfigRefresh = forceConfigRefresh,
            ).onSuccess { bundle ->
                _uiState.update { current ->
                    val merged = if (reset) bundle.transactions else current.transactions + bundle.transactions
                    current.copy(
                        isLoading = false,
                        isRefreshing = false,
                        isLoadingMore = false,
                        transactions = merged,
                        totalCount = bundle.totalCount,
                        currencyCode = bundle.currencyCode,
                        locale = bundle.locale,
                        isFromCache = bundle.isFromCache,
                        errorMessage = null,
                    )
                }
            }.onFailure { err ->
                _uiState.update {
                    it.copy(
                        isLoading = false,
                        isRefreshing = false,
                        isLoadingMore = false,
                        errorMessage = err.message ?: "Unable to load transactions",
                    )
                }
            }
        }
    }
}
