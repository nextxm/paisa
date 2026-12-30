package com.paisa.android.ui.screens.accounts

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.paisa.android.data.api.AccountNode
import com.paisa.android.domain.FinanceRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject
import kotlin.math.abs

enum class AccountSortOrder(val label: String) {
    VALUE_DESC("Sort: Value ↓"),
    NAME_ASC("Sort: Name A–Z"),
}

data class FlatAccountRow(
    val node: AccountNode,
    val depth: Int,
    val isExpanded: Boolean,
    val isClosed: Boolean,
    val balance: Double?,
)

data class AccountsUiState(
    val isLoading: Boolean = true,
    val isRefreshing: Boolean = false,
    val isFromCache: Boolean = false,
    val searchQuery: String = "",
    val hideClosed: Boolean = true,
    val hideZeroBalance: Boolean = true,
    val flatten: Boolean = true,
    val sortOrder: AccountSortOrder = AccountSortOrder.VALUE_DESC,
    val currencyCode: String = "USD",
    val locale: String = "en-US",
    val rows: List<FlatAccountRow> = emptyList(),
    val errorMessage: String? = null,
)

@HiltViewModel
class AccountsViewModel @Inject constructor(
    private val repository: FinanceRepository,
) : ViewModel() {

    private var rawTree: List<AccountNode> = emptyList()
    private var closedAccounts: Set<String> = emptySet()
    private var balances: Map<String, Double> = emptyMap()
    private val expandedNodes = mutableSetOf<String>()

    private val _uiState = MutableStateFlow(AccountsUiState())
    val uiState: StateFlow<AccountsUiState> = _uiState.asStateFlow()

    init {
        load(isPullToRefresh = false)
        viewModelScope.launch {
            repository.refreshEvents.collect {
                load(isPullToRefresh = false, forceConfigRefresh = false)
            }
        }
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
                    isLoading = !isPullToRefresh && rawTree.isEmpty(),
                    isRefreshing = isPullToRefresh,
                    errorMessage = null,
                )
            }
            repository.loadAccounts(forceConfigRefresh = forceConfigRefresh)
                .onSuccess { bundle ->
                    rawTree = bundle.tree
                    closedAccounts = bundle.closedAccounts
                    balances = bundle.balances
                    if (expandedNodes.isEmpty()) {
                        rawTree.forEach { expandedNodes.add(it.fullName) }
                    }
                    _uiState.update {
                        it.copy(
                            isRefreshing = false,
                            isFromCache = bundle.isFromCache,
                            currencyCode = bundle.currencyCode,
                            locale = bundle.locale,
                        )
                    }
                    rebuildRows()
                }
                .onFailure { err ->
                    _uiState.update {
                        it.copy(
                            isLoading = false,
                            isRefreshing = false,
                            errorMessage = err.message ?: "Unable to load accounts",
                        )
                    }
                }
        }
    }

    fun onSearchQueryChange(query: String) {
        _uiState.update { it.copy(searchQuery = query) }
        rebuildRows()
    }

    fun toggleHideClosed() {
        _uiState.update { it.copy(hideClosed = !it.hideClosed) }
        rebuildRows()
    }

    fun toggleHideZeroBalance() {
        _uiState.update { it.copy(hideZeroBalance = !it.hideZeroBalance) }
        rebuildRows()
    }

    fun toggleFlatten() {
        _uiState.update { it.copy(flatten = !it.flatten) }
        rebuildRows()
    }

    fun toggleSortOrder() {
        _uiState.update {
            val next = if (it.sortOrder == AccountSortOrder.VALUE_DESC) {
                AccountSortOrder.NAME_ASC
            } else {
                AccountSortOrder.VALUE_DESC
            }
            it.copy(sortOrder = next)
        }
        rebuildRows()
    }

    fun toggleExpanded(fullName: String) {
        if (!expandedNodes.add(fullName)) {
            expandedNodes.remove(fullName)
        }
        rebuildRows()
    }

    private fun rebuildRows() {
        val state = _uiState.value
        val query = state.searchQuery.trim()
        val showFlat = state.flatten || query.isNotBlank()
        val result = mutableListOf<FlatAccountRow>()

        fun isAllowedAccountRoot(fullName: String): Boolean =
            fullName == "Assets" ||
                fullName.startsWith("Assets:") ||
                fullName == "Liabilities" ||
                fullName.startsWith("Liabilities:")

        fun isNodeVisible(node: AccountNode): Boolean {
            if (!isAllowedAccountRoot(node.fullName)) return false

            val isClosed = closedAccounts.contains(node.fullName)
            if (state.hideClosed && isClosed) return false

            val bal = balances[node.fullName]
            if (state.hideZeroBalance && node.isLeaf && balances.isNotEmpty() && (bal == null || abs(bal) < 0.005)) {
                return false
            }

            if (node.children.isNotEmpty() && !node.isLeaf) {
                return node.children.any { isNodeVisible(it) } ||
                    (!state.hideZeroBalance && (!state.hideClosed || !isClosed))
            }
            return true
        }

        fun sortNodes(nodes: List<AccountNode>): List<AccountNode> {
            return when (state.sortOrder) {
                AccountSortOrder.NAME_ASC -> nodes.sortedBy { it.fullName.lowercase() }
                AccountSortOrder.VALUE_DESC -> nodes.sortedWith(
                    compareByDescending<AccountNode> { abs(balances[it.fullName] ?: 0.0) }
                        .thenBy { it.fullName.lowercase() }
                )
            }
        }

        fun traverse(nodes: List<AccountNode>, depth: Int) {
            for (node in sortNodes(nodes)) {
                if (!isNodeVisible(node)) continue
                val isClosed = closedAccounts.contains(node.fullName)
                val bal = balances[node.fullName]

                if (showFlat) {
                    val matchesQuery = query.isBlank() || node.fullName.contains(query, ignoreCase = true)
                    val includeInFlat = if (state.flatten && query.isBlank()) node.isLeaf || node.children.isEmpty() else true
                    if (matchesQuery && includeInFlat) {
                        result.add(
                            FlatAccountRow(
                                node = node,
                                depth = 0,
                                isExpanded = true,
                                isClosed = isClosed,
                                balance = bal,
                            )
                        )
                    }
                    traverse(node.children, depth + 1)
                } else {
                    val expanded = expandedNodes.contains(node.fullName)
                    result.add(
                        FlatAccountRow(
                            node = node,
                            depth = depth,
                            isExpanded = expanded,
                            isClosed = isClosed,
                            balance = bal,
                        )
                    )
                    if (expanded && node.children.isNotEmpty()) {
                        traverse(node.children, depth + 1)
                    }
                }
            }
        }

        traverse(rawTree, 0)
        val finalRows = if (showFlat) {
            when (state.sortOrder) {
                AccountSortOrder.NAME_ASC -> result.sortedBy { it.node.fullName.lowercase() }
                AccountSortOrder.VALUE_DESC -> result.sortedWith(
                    compareByDescending<FlatAccountRow> { abs(it.balance ?: 0.0) }
                        .thenBy { it.node.fullName.lowercase() }
                )
            }
        } else {
            result
        }
        _uiState.update { it.copy(isLoading = false, rows = finalRows, errorMessage = null) }
    }
}
