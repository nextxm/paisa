package com.paisa.android.domain

import com.paisa.android.data.api.AuthInterceptor
import com.paisa.android.data.api.PaisaApi
import com.paisa.android.data.local.CachedEntryEntity
import com.paisa.android.data.local.PaisaDao
import com.paisa.android.data.local.PendingDraftEntity
import com.paisa.android.data.prefs.SessionStore
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory

private class StubSessionStore(
    private var serverUrl: String,
) : SessionStore {
    override fun getServerUrl(): String = serverUrl
    override fun setServerUrl(url: String) { serverUrl = url }
    override fun getAuthToken(): String? = "tok"
    override fun setAuthToken(token: String?) {}
    override fun getUsername(): String? = null
    override fun setUsername(username: String?) {}
    override fun isBiometricEnabled(): Boolean = false
    override fun setBiometricEnabled(enabled: Boolean) {}
    override fun clearSession() {}
}

private class FakePaisaDao : PaisaDao {
    private val cache = mutableMapOf<String, CachedEntryEntity>()
    private val drafts = MutableStateFlow<List<PendingDraftEntity>>(emptyList())

    override suspend fun getCached(key: String): CachedEntryEntity? = cache[key]
    override suspend fun putCached(entry: CachedEntryEntity) { cache[entry.cacheKey] = entry }
    override fun observeDrafts(): Flow<List<PendingDraftEntity>> = drafts
    override suspend fun getPendingDrafts(): List<PendingDraftEntity> = drafts.value
    override suspend fun insertDraft(draft: PendingDraftEntity): Long = 1L
    override suspend fun updateDraftStatus(id: Long, status: String, error: String?) {}
    override suspend fun deleteDraft(id: Long) {}
}

class FinanceRepositoryTest {

    private lateinit var server: MockWebServer
    private lateinit var dao: FakePaisaDao
    private lateinit var repository: FinanceRepository

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        dao = FakePaisaDao()
        val json = Json { ignoreUnknownKeys = true; coerceInputValues = true }
        val store = StubSessionStore(server.url("/").toString())
        val client = OkHttpClient.Builder()
            .addInterceptor(AuthInterceptor(store))
            .build()
        val api = Retrofit.Builder()
            .baseUrl("http://localhost/")
            .client(client)
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(PaisaApi::class.java)
        repository = FinanceRepository(api, dao, json)
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `loadDashboard combines config, dashboard, and alerts`() = runTest {
        server.enqueue(MockResponse().setBody("""{"config":{"default_currency":"INR","locale":"en-IN"},"accounts":["Assets:Bank"]}"""))
        server.enqueue(MockResponse().setBody("""{"networth":{"xirr":0.12,"networth":{"balanceAmount":100000,"netInvestmentAmount":80000,"gainAmount":20000}},"checkingBalances":{"asset_breakdowns":{"Assets:Checking":{"group":"Assets:Checking","marketAmount":25000,"inactive":false}}},"expenses":{"2026-12":[{"date":"2026-12-10","account":"Expenses:Dining","amount":1200}]}}"""))
        server.enqueue(MockResponse().setBody("""{"as_of_date":"2026-12-24","counts":{"critical":1,"warning":0,"info":0,"total":1},"alerts":[{"id":"a1","severity":"critical","category":"budget","title":"Over budget","detail":"Dining exceeded"}]}"""))

        val result = repository.loadDashboard()
        assertTrue(result.isSuccess)
        val bundle = result.getOrThrow()
        assertEquals("INR", bundle.currencyCode)
        assertEquals(100000.0, bundle.dashboard.networth?.networth?.balanceAmount ?: 0.0, 0.01)
        assertEquals(25000.0, bundle.dashboard.checkingBalances?.assetBreakdowns?.get("Assets:Checking")?.marketAmount ?: 0.0, 0.01)
        assertEquals(1, bundle.dashboard.expenses["2026-12"]?.size)
        assertEquals(1, bundle.alerts.size)
        assertFalse(bundle.isFromCache)
    }

    @Test
    fun `loadAccounts fetches tree, closed accounts, and balances`() = runTest {
        server.enqueue(MockResponse().setBody("""{"config":{"default_currency":"USD","locale":"en-US"},"accounts":[]}"""))
        server.enqueue(MockResponse().setBody("""{"accounts":[{"name":"Assets","full_name":"Assets","is_leaf":false,"children":[{"name":"Checking","full_name":"Assets:Checking","is_leaf":true}]}]}"""))
        server.enqueue(MockResponse().setBody("""{"closed_accounts":["Assets:Old"]}"""))
        server.enqueue(MockResponse().setBody("""{"asset_breakdowns":{"Assets:Checking":{"group":"Assets:Checking","marketAmount":4200}}}"""))
        server.enqueue(MockResponse().setBody("""{"liability_breakdowns":{"Liabilities:Card":{"group":"Liabilities:Card","balance_amount":-350}}}"""))

        val result = repository.loadAccounts()
        assertTrue(result.isSuccess)
        val bundle = result.getOrThrow()
        assertEquals(1, bundle.tree.size)
        assertTrue(bundle.closedAccounts.contains("Assets:Old"))
        assertEquals(4200.0, bundle.balances["Assets:Checking"] ?: 0.0, 0.01)
        assertEquals(-350.0, bundle.balances["Liabilities:Card"] ?: 0.0, 0.01)
    }

    @Test
    fun `loadTransactions caches response and falls back when offline`() = runTest {
        server.enqueue(MockResponse().setBody("""{"config":{"default_currency":"USD","locale":"en-US"},"accounts":[]}"""))
        server.enqueue(
            MockResponse().setBody(
                """{"transactions":[{"id":42,"date":"2026-12-24","payee":"Coffee Shop","postings":[{"account":"Expenses:Dining","amount":5.5,"commodity":"USD"}]}],"total_count":1}"""
            )
        )

        val live = repository.loadTransactions()
        assertTrue(live.isSuccess)
        assertEquals("42", live.getOrThrow().transactions.first().id)
        assertFalse(live.getOrThrow().isFromCache)

        // Simulate offline failure on next call
        server.shutdown()
        val offline = repository.loadTransactions()
        assertTrue(offline.isSuccess)
        assertTrue(offline.getOrThrow().isFromCache)
        assertEquals("Coffee Shop", offline.getOrThrow().transactions.first().payee)
    }

    @Test
    fun `loadBudgets fetches monthly budget entries`() = runTest {
        server.enqueue(MockResponse().setBody("""{"config":{"default_currency":"USD","locale":"en-US"},"accounts":[]}"""))
        server.enqueue(
            MockResponse().setBody(
                """{"budgetsByMonth":{"2026-12":{"accounts":[{"account":"Expenses:Dining","forecast":500,"actual":320,"available":180}]}},"checkingBalance":2500,"availableForBudgeting":2000}"""
            )
        )

        val result = repository.loadBudgets()
        assertTrue(result.isSuccess)
        val bundle = result.getOrThrow()
        assertEquals(2500.0, bundle.budget.checkingBalance, 0.01)
        assertEquals(320.0, bundle.budget.budgetsByMonth["2026-12"]?.accounts?.first()?.actual ?: 0.0, 0.01)
    }
}
