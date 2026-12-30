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
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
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
    fun `connectWithToken requires non-blank token`() = runTest {
        val result = repo.connectWithToken(server.url("/").toString(), "")
        assertTrue(result is LoginResult.Error)
        assertFalse(repo.hasActiveSession())
    }

    @Test
    fun `connectWithToken rejects invalid token on 401`() = runTest {
        server.enqueue(MockResponse().setResponseCode(401))

        val result = repo.connectWithToken(server.url("/").toString(), "paisa_bad")
        assertTrue(result is LoginResult.Error)
        assertNull(store.getAuthToken())
        assertFalse(repo.hasActiveSession())
    }

    @Test
    fun `connectWithToken stores token and logout preserves it for fingerprint unlock`() = runTest {
        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"valid":true,"name":"Pixel 8"}"""))

        val result = repo.connectWithToken(server.url("/").toString(), "paisa_valid123")
        assertTrue(result is LoginResult.Success)
        assertFalse((result as LoginResult.Success).usedStoredToken)
        assertEquals("paisa_valid123", store.getAuthToken())
        assertEquals("Pixel 8", store.getUsername())
        assertTrue(repo.hasActiveSession())

        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"valid":true,"name":"Pixel 8"}"""))
        val reused = repo.connectWithToken(server.url("/").toString(), "paisa_valid123")
        assertTrue(reused is LoginResult.Success && reused.usedStoredToken)

        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"success":true}"""))
        repo.logout()
        assertEquals("paisa_valid123", store.getAuthToken())
        assertTrue(repo.hasActiveSession())

        repo.forgetSession()
        assertFalse(repo.hasActiveSession())
    }
}
