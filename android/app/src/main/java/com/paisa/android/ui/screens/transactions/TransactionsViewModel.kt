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
import javax.inject.Inject

data class TransactionsUiState(
    val isLoading: Boolean = true,
    val isLoadingMore: Boolean = false,
    val searchQuery: String = "",
    val accountFilter: String? = null,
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
    }

    fun setAccountFilter(account: String?) {
        if (_uiState.value.accountFilter == account) return
        _uiState.update { it.copy(accountFilter = account) }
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

    fun refresh() = load(reset = true)

    fun loadMore() {
        val state = _uiState.value
        if (state.isLoading || state.isLoadingMore || state.transactions.size >= state.totalCount) return
        load(reset = false)
    }

    fun selectTransaction(tx: TransactionDto?) {
        _uiState.update { it.copy(selectedTransaction = tx) }
    }

    private fun load(reset: Boolean) {
        val state = _uiState.value
        val offset = if (reset) 0 else state.transactions.size

        viewModelScope.launch {
            _uiState.update {
                it.copy(
                    isLoading = reset && it.transactions.isEmpty(),
                    isLoadingMore = !reset,
                    errorMessage = null,
                )
            }
            repository.loadTransactions(
                query = state.searchQuery,
                account = state.accountFilter,
                offset = offset,
                limit = 50,
            ).onSuccess { bundle ->
                _uiState.update { current ->
                    val merged = if (reset) bundle.transactions else current.transactions + bundle.transactions
                    current.copy(
                        isLoading = false,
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
                        isLoadingMore = false,
                        errorMessage = err.message ?: "Unable to load transactions",
                    )
                }
            }
        }
    }
}
