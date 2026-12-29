package com.paisa.android.domain

import com.paisa.android.data.api.AddTransactionRequest
import com.paisa.android.data.api.AuthInterceptor
import com.paisa.android.data.api.PaisaApi
import com.paisa.android.data.local.CachedEntryEntity
import com.paisa.android.data.local.PaisaDao
import com.paisa.android.data.local.PendingDraftEntity
import com.paisa.android.data.prefs.SessionStore
import com.paisa.android.worker.DraftSyncScheduler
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
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory

private class QuickAddSessionStore(private var url: String) : SessionStore {
    override fun getServerUrl(): String = url
    override fun setServerUrl(url: String) { this.url = url }
    override fun getAuthToken(): String? = "tok"
    override fun setAuthToken(token: String?) {}
    override fun getUsername(): String? = null
    override fun setUsername(username: String?) {}
    override fun isBiometricEnabled(): Boolean = false
    override fun setBiometricEnabled(enabled: Boolean) {}
    override fun isConnected(): Boolean = true
    override fun setConnected(connected: Boolean) {}
    override fun clearSession() {}
}

private class InMemoryDraftDao : PaisaDao {
    private val list = mutableListOf<PendingDraftEntity>()
    private val flow = MutableStateFlow<List<PendingDraftEntity>>(emptyList())
    private var nextId = 1L

    override suspend fun getCached(key: String): CachedEntryEntity? = null
    override suspend fun putCached(entry: CachedEntryEntity) {}
    override fun observeDrafts(): Flow<List<PendingDraftEntity>> = flow
    override suspend fun getPendingDrafts(): List<PendingDraftEntity> =
        list.filter { it.status == PendingDraftEntity.STATUS_PENDING }

    override suspend fun insertDraft(draft: PendingDraftEntity): Long {
        val withId = draft.copy(id = nextId++)
        list.add(withId)
        flow.value = list.toList()
        return withId.id
    }

    override suspend fun updateDraftStatus(id: Long, status: String, error: String?) {
        val idx = list.indexOfFirst { it.id == id }
        if (idx >= 0) {
            list[idx] = list[idx].copy(status = status, lastError = error)
            flow.value = list.toList()
        }
    }

    override suspend fun deleteDraft(id: Long) {
        list.removeAll { it.id == id }
        flow.value = list.toList()
    }
}

class QuickAddRepositoryTest {

    private lateinit var server: MockWebServer
    private lateinit var dao: InMemoryDraftDao
    private var scheduledCount = 0
    private lateinit var repository: QuickAddRepository

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        dao = InMemoryDraftDao()
        scheduledCount = 0
        val json = Json { ignoreUnknownKeys = true; coerceInputValues = true }
        val store = QuickAddSessionStore(server.url("/").toString())
        val client = OkHttpClient.Builder().addInterceptor(AuthInterceptor(store)).build()
        val api = Retrofit.Builder()
            .baseUrl("http://localhost/")
            .client(client)
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(PaisaApi::class.java)
        val scheduler = DraftSyncScheduler { scheduledCount++ }
        repository = QuickAddRepository(api, dao, scheduler)
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `submitTransaction queues offline draft when server is unreachable and syncs when online`() = runTest {
        server.shutdown()
        val req = AddTransactionRequest(
            date = "2026-12-24",
            payee = "Bakery",
            fromAccount = "Assets:Checking",
            toAccount = "Expenses:Dining",
            amount = "15",
            commodity = "USD",
        )

        val queued = repository.submitTransaction(req)
        assertTrue(queued is SubmitTransactionResult.QueuedOffline)
        assertEquals(1, scheduledCount)
        assertEquals(1, dao.getPendingDrafts().size)

        // Bring a new server up to test syncPendingDrafts
        val newServer = MockWebServer()
        newServer.start()
        newServer.enqueue(MockResponse().setBody("""{"success":true,"entry":"2026-12-24 Bakery","errors":[]}"""))
        val json = Json { ignoreUnknownKeys = true; coerceInputValues = true }
        val client = OkHttpClient.Builder()
            .addInterceptor(AuthInterceptor(QuickAddSessionStore(newServer.url("/").toString())))
            .build()
        val api = Retrofit.Builder()
            .baseUrl("http://localhost/")
            .client(client)
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(PaisaApi::class.java)
        val onlineRepo = QuickAddRepository(api, dao, DraftSyncScheduler {})

        val synced = onlineRepo.syncPendingDrafts()
        assertTrue(synced)
        assertEquals(0, dao.getPendingDrafts().size)
        newServer.shutdown()
    }

    @Test
    fun `parseText decodes Go ParseResult with numeric amount and currency`() = runTest {
        server.enqueue(
            MockResponse().setBody(
                """{"result":{"date":"2026-12-24T00:00:00Z","amount":150,"currency":"INR","payee":"BlueTokai","from_account":"Assets:Checking","to_account":"Expenses:Dining","direction":"expense"},"auto_create":false,"requires_confirmation":true}"""
            )
        )

        val result = repository.parseText("150 coffee at BlueTokai")
        assertTrue(result.isSuccess)
        val data = result.getOrThrow().result
        assertEquals("150", data.amount)
        assertEquals("INR", data.currency)
        assertEquals("BlueTokai", data.payee)
        assertEquals("2026-12-24T00:00:00Z", data.date)
    }
}
