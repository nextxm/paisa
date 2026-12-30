package com.paisa.android.data.api

import retrofit2.Response
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.Path
import retrofit2.http.Query

interface PaisaApi {
    @GET("api/ping")
    suspend fun ping(): Response<SuccessResponse>

    @POST("api/auth/login")
    suspend fun login(@Body request: LoginRequest): Response<LoginResponse>

    @POST("api/auth/logout")
    suspend fun logout(): Response<SuccessResponse>

    @GET("api/auth/verify-token")
    suspend fun verifyToken(): Response<VerifyTokenResponse>

    @GET("api/config")
    suspend fun getConfig(): Response<ConfigResponse>

    @GET("api/dashboard")
    suspend fun getDashboard(): Response<DashboardResponse>

    @GET("api/alerts")
    suspend fun getAlerts(): Response<AlertsResponse>

    @POST("api/alerts/state")
    suspend fun updateAlertState(@Body request: AlertStateRequest): Response<Map<String, AlertState>>

    @GET("api/account/tree")
    suspend fun getAccountTree(): Response<AccountTreeResponse>

    @GET("api/account/closed")
    suspend fun getClosedAccounts(): Response<ClosedAccountsResponse>

    @GET("api/assets/balance")
    suspend fun getAssetsBalance(@Query("flat") flat: Boolean = true): Response<CheckingBalancesWrapper>

    @GET("api/liabilities/balance")
    suspend fun getLiabilitiesBalance(): Response<LiabilityBalancesWrapper>

    @GET("api/transaction")
    suspend fun getTransactions(
        @Query("q") query: String? = null,
        @Query("account") account: String? = null,
        @Query("date_from") dateFrom: String? = null,
        @Query("date_to") dateTo: String? = null,
        @Query("limit") limit: Int? = 50,
        @Query("offset") offset: Int? = 0,
    ): Response<TransactionsResponse>

    @POST("api/transaction/add")
    suspend fun addTransaction(@Body request: AddTransactionRequest): Response<AddTransactionResponse>

    @POST("api/parser/parse")
    suspend fun parseTransaction(@Body request: ParseTransactionRequest): Response<ParseTransactionResponse>

    @POST("api/parser/create-transaction")
    suspend fun createParsedTransaction(@Body request: CreateParsedTransactionRequest): Response<AddTransactionResponse>

    @GET("api/budget")
    suspend fun getBudget(): Response<BudgetResponse>

    @POST("api/sync")
    suspend fun triggerSync(@Body request: SyncRequest): Response<SyncAcceptedResponse>

    @GET("api/jobs/{id}")
    suspend fun getJobStatus(@Path("id") jobId: String): Response<JobStatusResponse>
}
