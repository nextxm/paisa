package com.paisa.android.domain

import com.paisa.android.data.api.AuthInterceptor
import com.paisa.android.data.api.PaisaApi
import com.paisa.android.data.prefs.SessionStore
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

class FinanceRepositoryTest {

    private lateinit var server: MockWebServer
    private lateinit var repository: FinanceRepository

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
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
        repository = FinanceRepository(api)
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `loadDashboard combines config, dashboard, and alerts`() = runTest {
        server.enqueue(MockResponse().setBody("""{"config":{"default_currency":"INR","locale":"en-IN"},"accounts":["Assets:Bank"]}"""))
        server.enqueue(MockResponse().setBody("""{"networth":{"xirr":0.12,"networth":{"balanceAmount":100000,"netInvestmentAmount":80000,"gainAmount":20000}}}"""))
        server.enqueue(MockResponse().setBody("""{"as_of_date":"2026-12-24","counts":{"critical":1,"warning":0,"info":0,"total":1},"alerts":[{"id":"a1","severity":"critical","category":"budget","title":"Over budget","detail":"Dining exceeded"}]}"""))

        val result = repository.loadDashboard()
        assertTrue(result.isSuccess)
        val bundle = result.getOrThrow()
        assertEquals("INR", bundle.currencyCode)
        assertEquals(100000.0, bundle.dashboard.networth?.networth?.balanceAmount ?: 0.0, 0.01)
        assertEquals(1, bundle.alerts.size)
    }

    @Test
    fun `loadAccounts fetches tree and closed accounts`() = runTest {
        server.enqueue(MockResponse().setBody("""{"accounts":[{"name":"Assets","full_name":"Assets","is_leaf":false,"children":[{"name":"Checking","full_name":"Assets:Checking","is_leaf":true}]}]}"""))
        server.enqueue(MockResponse().setBody("""{"closed_accounts":["Assets:Old"]}"""))

        val result = repository.loadAccounts()
        assertTrue(result.isSuccess)
        val bundle = result.getOrThrow()
        assertEquals(1, bundle.tree.size)
        assertTrue(bundle.closedAccounts.contains("Assets:Old"))
    }
}
