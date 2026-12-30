package com.paisa.android.ui.navigation

import com.paisa.android.data.api.AuthInterceptor
import com.paisa.android.data.api.PaisaApi
import com.paisa.android.data.local.CachedEntryEntity
import com.paisa.android.data.local.PaisaDao
import com.paisa.android.data.local.PendingDraftEntity
import com.paisa.android.data.prefs.SessionStore
import com.paisa.android.domain.FinanceRepository
import com.paisa.android.ui.screens.dashboard.DashboardViewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import java.time.Instant
import java.util.Collections

private class TestSessionStore(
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
    override fun isConnected(): Boolean = true
    override fun setConnected(connected: Boolean) {}
    override fun clearSession() {}
}

private class InMemoryDao : PaisaDao {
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

@OptIn(ExperimentalCoroutinesApi::class)
class SyncAndReloadBehaviorTest {

    private lateinit var server: MockWebServer
    private lateinit var repository: FinanceRepository

    @Before
    fun setUp() {
        Dispatchers.setMain(Dispatchers.Default)
        server = MockWebServer()
        server.start()
        val json = Json { ignoreUnknownKeys = true; coerceInputValues = true; encodeDefaults = true }
        val store = TestSessionStore(server.url("/").toString())
        val client = OkHttpClient.Builder()
            .addInterceptor(AuthInterceptor(store))
            .build()
        val api = Retrofit.Builder()
            .baseUrl("http://localhost/")
            .client(client)
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(PaisaApi::class.java)
        repository = FinanceRepository(api, InMemoryDao(), json)
    }

    @After
    fun tearDown() {
        server.shutdown()
        Dispatchers.resetMain()
    }

    @Test
    fun `DashboardViewModel refresh reloads data without invoking api sync`() = runBlocking {
        val seenPaths = Collections.synchronizedList(mutableListOf<String>())
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                seenPaths.add(request.path.orEmpty())
                return when (request.path) {
                    "/api/config" -> MockResponse().setBody("""{"config":{"default_currency":"USD","locale":"en-US"},"accounts":[]}""")
                    "/api/dashboard" -> MockResponse().setBody("""{"networth":{"xirr":0.1,"networth":{"balanceAmount":1000,"netInvestmentAmount":900,"gainAmount":100}}}""")
                    "/api/alerts" -> MockResponse().setBody("""{"alerts":[]}""")
                    else -> MockResponse().setResponseCode(404)
                }
            }
        }

        val vm = DashboardViewModel(repository)
        withTimeout(5_000) {
            vm.uiState.first { !it.isLoading && it.data != null }
        }
        seenPaths.clear()

        vm.refresh()
        withTimeout(5_000) {
            vm.uiState.first { !it.isRefreshing && seenPaths.contains("/api/dashboard") }
        }

        assertFalse("Pull-to-refresh must not call /api/sync", seenPaths.contains("/api/sync"))
        assertTrue(seenPaths.contains("/api/dashboard"))
        assertTrue(seenPaths.contains("/api/config"))
        assertFalse(vm.uiState.value.isRefreshing)
    }

    @Test
    fun `MainShellViewModel syncAll sends incremental request and sets completion snackbar`() = runBlocking {
        val syncBody = java.util.concurrent.atomic.AtomicReference("")
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                return when (request.path) {
                    "/api/sync" -> {
                        syncBody.set(request.body.readUtf8())
                        MockResponse().setResponseCode(202).setBody("""{"job_id":"job-99"}""")
                    }
                    "/api/jobs/job-99" -> MockResponse().setBody("""{"id":"job-99","status":"completed"}""")
                    "/api/config" -> MockResponse().setBody(
                        """{"config":{"default_currency":"USD","locale":"en-US"},"accounts":[],"last_journal_sync":"2026-12-29T21:55:00Z","last_price_update":"2026-12-29T21:56:00Z"}"""
                    )
                    else -> MockResponse().setResponseCode(404)
                }
            }
        }

        val vm = MainShellViewModel(repository)
        vm.syncAll()
        val finalState = withTimeout(5_000) {
            vm.uiState.first { !it.isSyncing && it.snackbarMessage != null }
        }

        val body = syncBody.get()
        assertTrue(body.contains("\"journal\":true"))
        assertTrue(body.contains("\"prices\":true"))
        assertTrue(body.contains("\"force_prices\":false"))
        assertTrue(body.contains("\"portfolios\":true"))
        assertFalse(finalState.isSyncing)
        assertEquals("Sync completed", finalState.snackbarMessage)
    }

    @Test
    fun `formatSyncTimestamp formats relative durations and fallbacks`() {
        val now = Instant.parse("2026-12-29T22:00:00Z")
        assertEquals("Never", formatSyncTimestamp(null, now))
        assertEquals("Never", formatSyncTimestamp("", now))
        assertEquals("Just now", formatSyncTimestamp("2026-12-29T21:59:30Z", now))
        assertEquals("15m ago", formatSyncTimestamp("2026-12-29T21:45:00Z", now))
        assertEquals("3h ago", formatSyncTimestamp("2026-12-29T19:00:00Z", now))
        assertEquals("2d ago", formatSyncTimestamp("2026-12-27T22:00:00Z", now))
        assertEquals("not-a-timestamp", formatSyncTimestamp("not-a-timestamp", now))
    }
}
