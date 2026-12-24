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

data class FlatAccountRow(
    val node: AccountNode,
    val depth: Int,
    val isExpanded: Boolean,
    val isClosed: Boolean,
)

data class AccountsUiState(
    val isLoading: Boolean = true,
    val searchQuery: String = "",
    val rows: List<FlatAccountRow> = emptyList(),
    val errorMessage: String? = null,
)

@HiltViewModel
class AccountsViewModel @Inject constructor(
    private val repository: FinanceRepository,
) : ViewModel() {

    private var rawTree: List<AccountNode> = emptyList()
    private var closedAccounts: Set<String> = emptySet()
    private val expandedNodes = mutableSetOf<String>()

    private val _uiState = MutableStateFlow(AccountsUiState())
    val uiState: StateFlow<AccountsUiState> = _uiState.asStateFlow()

    init {
        refresh()
    }

    fun refresh() {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = rawTree.isEmpty(), errorMessage = null) }
            repository.loadAccounts()
                .onSuccess { bundle ->
                    rawTree = bundle.tree
                    closedAccounts = bundle.closedAccounts
                    if (expandedNodes.isEmpty()) {
                        rawTree.forEach { expandedNodes.add(it.fullName) }
                    }
                    rebuildRows()
                }
                .onFailure { err ->
                    _uiState.update {
                        it.copy(
                            isLoading = false,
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

    fun toggleExpanded(fullName: String) {
        if (!expandedNodes.add(fullName)) {
            expandedNodes.remove(fullName)
        }
        rebuildRows()
    }

    private fun rebuildRows() {
        val query = _uiState.value.searchQuery.trim()
        val result = mutableListOf<FlatAccountRow>()

        fun traverse(nodes: List<AccountNode>, depth: Int) {
            for (node in nodes) {
                if (query.isNotBlank()) {
                    if (node.fullName.contains(query, ignoreCase = true)) {
                        result.add(
                            FlatAccountRow(
                                node = node,
                                depth = 0,
                                isExpanded = true,
                                isClosed = closedAccounts.contains(node.fullName),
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
                            isClosed = closedAccounts.contains(node.fullName),
                        )
                    )
                    if (expanded && node.children.isNotEmpty()) {
                        traverse(node.children, depth + 1)
                    }
                }
            }
        }

        traverse(rawTree, 0)
        _uiState.update { it.copy(isLoading = false, rows = result, errorMessage = null) }
    }
}
