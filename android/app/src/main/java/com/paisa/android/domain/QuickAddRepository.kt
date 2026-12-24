package com.paisa.android.domain

import com.paisa.android.data.api.AddTransactionRequest
import com.paisa.android.data.api.CreateParsedTransactionRequest
import com.paisa.android.data.api.PaisaApi
import com.paisa.android.data.api.ParseTransactionRequest
import com.paisa.android.data.api.ParseTransactionResponse
import com.paisa.android.data.local.PaisaDao
import com.paisa.android.data.local.PendingDraftEntity
import com.paisa.android.worker.DraftSyncScheduler
import kotlinx.coroutines.flow.Flow
import java.io.IOException
import javax.inject.Inject
import javax.inject.Singleton

sealed interface SubmitTransactionResult {
    data object Submitted : SubmitTransactionResult
    data object QueuedOffline : SubmitTransactionResult
    data class Error(val message: String) : SubmitTransactionResult
}

@Singleton
class QuickAddRepository @Inject constructor(
    private val api: PaisaApi,
    private val dao: PaisaDao,
    private val syncScheduler: DraftSyncScheduler,
) {
    fun observeDrafts(): Flow<List<PendingDraftEntity>> = dao.observeDrafts()

    suspend fun parseText(text: String): Result<ParseTransactionResponse> = runCatching {
        val resp = api.parseTransaction(ParseTransactionRequest(text.trim()))
        if (!resp.isSuccessful || resp.body() == null) {
            error("Parse failed (HTTP ${resp.code()})")
        }
        resp.body()!!
    }

    suspend fun submitTransaction(
        request: AddTransactionRequest,
        rawText: String? = null,
    ): SubmitTransactionResult {
        return try {
            val resp = if (!rawText.isNullOrBlank() && request.fromAccount.isBlank()) {
                api.createParsedTransaction(
                    CreateParsedTransactionRequest(
                        text = rawText,
                        date = request.date,
                        payee = request.payee,
                        narration = request.narration,
                        fromAccount = request.fromAccount,
                        toAccount = request.toAccount,
                        amount = request.amount,
                        commodity = request.commodity,
                    )
                )
            } else {
                api.addTransaction(request)
            }

            val body = resp.body()
            if (resp.isSuccessful && body != null) {
                if (body.errors.isEmpty()) {
                    SubmitTransactionResult.Submitted
                } else {
                    SubmitTransactionResult.Error(body.errors.joinToString("\n") { it.message })
                }
            } else {
                SubmitTransactionResult.Error("Server rejected transaction (HTTP ${resp.code()})")
            }
        } catch (_: IOException) {
            queueOfflineDraft(request, rawText)
            SubmitTransactionResult.QueuedOffline
        } catch (e: Exception) {
            SubmitTransactionResult.Error(e.message ?: "Failed to submit transaction")
        }
    }

    suspend fun queueOfflineDraft(request: AddTransactionRequest, rawText: String? = null) {
        dao.insertDraft(
            PendingDraftEntity(
                date = request.date,
                payee = request.payee,
                narration = request.narration,
                fromAccount = request.fromAccount,
                toAccount = request.toAccount,
                amount = request.amount,
                commodity = request.commodity,
                rawText = rawText,
                status = PendingDraftEntity.STATUS_PENDING,
            )
        )
        syncScheduler.scheduleSync()
    }

    suspend fun retryDraft(id: Long) {
        dao.updateDraftStatus(id, PendingDraftEntity.STATUS_PENDING, null)
        syncPendingDrafts()
    }

    suspend fun deleteDraft(id: Long) {
        dao.deleteDraft(id)
    }

    suspend fun syncPendingDrafts(): Boolean {
        val drafts = dao.getPendingDrafts()
        var allSucceeded = true

        for (draft in drafts) {
            val req = AddTransactionRequest(
                date = draft.date,
                payee = draft.payee,
                narration = draft.narration,
                fromAccount = draft.fromAccount,
                toAccount = draft.toAccount,
                amount = draft.amount,
                commodity = draft.commodity,
            )
            when (val result = submitSingleWithoutRequeue(req, draft.rawText)) {
                is SubmitTransactionResult.Submitted -> dao.deleteDraft(draft.id)
                is SubmitTransactionResult.QueuedOffline -> {
                    allSucceeded = false
                    break
                }
                is SubmitTransactionResult.Error -> {
                    dao.updateDraftStatus(draft.id, PendingDraftEntity.STATUS_FAILED, result.message)
                }
            }
        }
        return allSucceeded
    }

    private suspend fun submitSingleWithoutRequeue(
        request: AddTransactionRequest,
        rawText: String?,
    ): SubmitTransactionResult {
        return try {
            val resp = if (!rawText.isNullOrBlank() && request.fromAccount.isBlank()) {
                api.createParsedTransaction(
                    CreateParsedTransactionRequest(
                        text = rawText,
                        date = request.date,
                        payee = request.payee,
                        narration = request.narration,
                        fromAccount = request.fromAccount,
                        toAccount = request.toAccount,
                        amount = request.amount,
                        commodity = request.commodity,
                    )
                )
            } else {
                api.addTransaction(request)
            }
            val body = resp.body()
            if (resp.isSuccessful && body != null) {
                if (body.errors.isEmpty()) {
                    SubmitTransactionResult.Submitted
                } else {
                    SubmitTransactionResult.Error(body.errors.joinToString("\n") { it.message })
                }
            } else {
                SubmitTransactionResult.Error("HTTP ${resp.code()}")
            }
        } catch (_: IOException) {
            SubmitTransactionResult.QueuedOffline
        } catch (e: Exception) {
            SubmitTransactionResult.Error(e.message ?: "Sync failed")
        }
    }
}
