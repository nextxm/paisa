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

private class FakeSessionStore : SessionStore {
    private var serverUrl = ""
    private var token: String? = null
    private var username: String? = null
    private var bio = false
    private var connected = false

    override fun getServerUrl(): String = serverUrl
    override fun setServerUrl(url: String) { serverUrl = url.trimEnd('/') }
    override fun getAuthToken(): String? = token
    override fun setAuthToken(token: String?) { this.token = token }
    override fun getUsername(): String? = username
    override fun setUsername(username: String?) { this.username = username }
    override fun isBiometricEnabled(): Boolean = bio
    override fun setBiometricEnabled(enabled: Boolean) { bio = enabled }
    override fun isConnected(): Boolean = connected
    override fun setConnected(connected: Boolean) { this.connected = connected }
    override fun clearSession() { token = null; username = null; connected = false }
}

class AuthRepositoryTest {

    private lateinit var server: MockWebServer
    private lateinit var store: FakeSessionStore
    private lateinit var repo: AuthRepository

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        store = FakeSessionStore()
        val json = Json { ignoreUnknownKeys = true }
        val client = OkHttpClient.Builder()
            .addInterceptor(AuthInterceptor(store))
            .build()
        val api = Retrofit.Builder()
            .baseUrl("http://localhost/")
            .client(client)
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(PaisaApi::class.java)
        repo = AuthRepository(api, store)
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `probeServer detects auth required when config returns 401`() = runTest {
        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"success":true}"""))
        server.enqueue(MockResponse().setResponseCode(401))

        val result = repo.probeServer(server.url("/").toString())
        assertTrue(result is ServerProbeResult.AuthRequired)
    }

    @Test
    fun `login stores token and username on success`() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"token":"abc123","expires_at":"2027-01-01T00:00:00Z","username":"alice"}""")
        )

        val result = repo.login(server.url("/").toString(), "alice", "secret")
        assertTrue(result is LoginResult.Success)
        assertEquals("abc123", store.getAuthToken())
        assertEquals("alice", store.getUsername())
        assertTrue(repo.hasActiveSession())
    }

    @Test
    fun `probeServer ReadyNoAuth remembers session until explicit logout`() = runTest {
        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"success":true}"""))
        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"config":{"default_currency":"USD"},"accounts":[]}"""))

        val result = repo.probeServer(server.url("/").toString())
        assertTrue(result is ServerProbeResult.ReadyNoAuth)
        assertTrue(repo.hasActiveSession())

        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"success":true}"""))
        repo.logout()
        assertEquals(false, repo.hasActiveSession())
    }
}
