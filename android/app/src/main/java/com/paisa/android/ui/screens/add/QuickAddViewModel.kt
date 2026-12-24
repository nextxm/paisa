package com.paisa.android.ui.screens.add

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.paisa.android.data.api.AddTransactionRequest
import com.paisa.android.data.local.PendingDraftEntity
import com.paisa.android.domain.FinanceRepository
import com.paisa.android.domain.QuickAddRepository
import com.paisa.android.domain.SubmitTransactionResult
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.LocalDate
import javax.inject.Inject

enum class QuickAddMode { FORM, SMART_TEXT }

data class QuickAddUiState(
    val mode: QuickAddMode = QuickAddMode.FORM,
    val date: String = LocalDate.now().toString(),
    val payee: String = "",
    val amount: String = "",
    val commodity: String = "USD",
    val fromAccount: String = "",
    val toAccount: String = "",
    val narration: String = "",
    val smartText: String = "",
    val accounts: List<String> = emptyList(),
    val isSubmitting: Boolean = false,
    val statusMessage: String? = null,
    val errorMessage: String? = null,
)

@HiltViewModel
class QuickAddViewModel @Inject constructor(
    private val financeRepository: FinanceRepository,
    private val quickAddRepository: QuickAddRepository,
) : ViewModel() {

    private val _uiState = MutableStateFlow(QuickAddUiState())
    val uiState: StateFlow<QuickAddUiState> = _uiState.asStateFlow()

    val drafts: StateFlow<List<PendingDraftEntity>> = quickAddRepository.observeDrafts()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5000), emptyList())

    init {
        viewModelScope.launch {
            financeRepository.getConfig().onSuccess { cfg ->
                _uiState.update {
                    it.copy(
                        accounts = cfg.accounts,
                        commodity = cfg.config.defaultCurrency.ifBlank { it.commodity },
                    )
                }
            }
        }
    }

    fun setMode(mode: QuickAddMode) {
        _uiState.update { it.copy(mode = mode, errorMessage = null, statusMessage = null) }
    }

    fun onDateChange(v: String) = _uiState.update { it.copy(date = v, errorMessage = null) }
    fun onPayeeChange(v: String) = _uiState.update { it.copy(payee = v, errorMessage = null) }
    fun onAmountChange(v: String) = _uiState.update { it.copy(amount = v, errorMessage = null) }
    fun onCommodityChange(v: String) = _uiState.update { it.copy(commodity = v, errorMessage = null) }
    fun onFromAccountChange(v: String) = _uiState.update { it.copy(fromAccount = v, errorMessage = null) }
    fun onToAccountChange(v: String) = _uiState.update { it.copy(toAccount = v, errorMessage = null) }
    fun onNarrationChange(v: String) = _uiState.update { it.copy(narration = v, errorMessage = null) }
    fun onSmartTextChange(v: String) = _uiState.update { it.copy(smartText = v, errorMessage = null) }

    fun parseSmartText() {
        val text = _uiState.value.smartText.trim()
        if (text.isBlank()) {
            _uiState.update { it.copy(errorMessage = "Enter a description like '120 coffee from checking'") }
            return
        }
        viewModelScope.launch {
            _uiState.update { it.copy(isSubmitting = true, errorMessage = null, statusMessage = null) }
            quickAddRepository.parseText(text)
                .onSuccess { resp ->
                    val r = resp.result
                    _uiState.update {
                        it.copy(
                            isSubmitting = false,
                            mode = QuickAddMode.FORM,
                            date = r.date.take(10).ifBlank { it.date },
                            payee = r.payee.ifBlank { it.payee },
                            amount = r.amount.takeIf { amt -> amt.isNotBlank() && amt != "0" } ?: it.amount,
                            commodity = r.currency.ifBlank { it.commodity },
                            fromAccount = r.fromAccount.ifBlank { it.fromAccount },
                            toAccount = r.toAccount.ifBlank { it.toAccount },
                            narration = r.narration.ifBlank { it.narration },
                            statusMessage = "Parsed! Review and tap Save.",
                        )
                    }
                }
                .onFailure { err ->
                    _uiState.update {
                        it.copy(
                            isSubmitting = false,
                            errorMessage = err.message ?: "Unable to parse text (offline?)",
                        )
                    }
                }
        }
    }

    fun submit() {
        val state = _uiState.value
        if (state.isSubmitting) return

        if (state.mode == QuickAddMode.SMART_TEXT) {
            val raw = state.smartText.trim()
            if (raw.isBlank()) {
                _uiState.update { it.copy(errorMessage = "Enter transaction text") }
                return
            }
            viewModelScope.launch {
                _uiState.update { it.copy(isSubmitting = true, errorMessage = null, statusMessage = null) }
                val req = AddTransactionRequest(date = state.date, commodity = state.commodity)
                handleSubmitResult(quickAddRepository.submitTransaction(req, rawText = raw), clearSmart = true)
            }
            return
        }

        if (state.fromAccount.isBlank() || state.toAccount.isBlank() || state.amount.isBlank()) {
            _uiState.update { it.copy(errorMessage = "From account, To account, and Amount are required") }
            return
        }

        viewModelScope.launch {
            _uiState.update { it.copy(isSubmitting = true, errorMessage = null, statusMessage = null) }
            val req = AddTransactionRequest(
                date = state.date.trim(),
                payee = state.payee.trim(),
                narration = state.narration.trim(),
                fromAccount = state.fromAccount.trim(),
                toAccount = state.toAccount.trim(),
                amount = state.amount.trim(),
                commodity = state.commodity.trim(),
            )
            handleSubmitResult(quickAddRepository.submitTransaction(req), clearSmart = false)
        }
    }

    private fun handleSubmitResult(result: SubmitTransactionResult, clearSmart: Boolean) {
        when (result) {
            is SubmitTransactionResult.Submitted -> {
                _uiState.update {
                    it.copy(
                        isSubmitting = false,
                        payee = "",
                        amount = "",
                        narration = "",
                        smartText = if (clearSmart) "" else it.smartText,
                        statusMessage = "Transaction saved to journal",
                    )
                }
            }
            is SubmitTransactionResult.QueuedOffline -> {
                _uiState.update {
                    it.copy(
                        isSubmitting = false,
                        payee = "",
                        amount = "",
                        narration = "",
                        smartText = if (clearSmart) "" else it.smartText,
                        statusMessage = "Offline — queued for automatic sync",
                    )
                }
            }
            is SubmitTransactionResult.Error -> {
                _uiState.update { it.copy(isSubmitting = false, errorMessage = result.message) }
            }
        }
    }

    fun syncDraftsNow() {
        viewModelScope.launch {
            quickAddRepository.syncPendingDrafts()
        }
    }

    fun retryDraft(id: Long) {
        viewModelScope.launch { quickAddRepository.retryDraft(id) }
    }

    fun deleteDraft(id: Long) {
        viewModelScope.launch { quickAddRepository.deleteDraft(id) }
    }
}
