package com.paisa.android.data.api

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import retrofit2.Response
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.POST

@Serializable
data class SuccessResponse(
    val success: Boolean,
)

@Serializable
data class LoginRequest(
    val username: String,
    val password: String,
)

@Serializable
data class LoginResponse(
    val token: String,
    @SerialName("expires_at") val expiresAt: String,
    val username: String,
)

@Serializable
data class ConfigResponse(
    val accounts: List<String> = emptyList(),
    @SerialName("last_price_update") val lastPriceUpdate: String? = null,
    @SerialName("last_journal_sync") val lastJournalSync: String? = null,
    @SerialName("is_journal_dirty") val isJournalDirty: Boolean = false,
)

interface PaisaApi {
    @GET("api/ping")
    suspend fun ping(): Response<SuccessResponse>

    @POST("api/auth/login")
    suspend fun login(@Body request: LoginRequest): Response<LoginResponse>

    @POST("api/auth/logout")
    suspend fun logout(): Response<SuccessResponse>

    @GET("api/config")
    suspend fun getConfig(): Response<ConfigResponse>
}
