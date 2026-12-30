package com.paisa.android.data.api

import com.paisa.android.data.prefs.SessionStore
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.runTest
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

private class InMemorySessionStore(
    private var serverUrl: String = "",
    private var token: String? = null,
) : SessionStore {
    override fun getServerUrl(): String = serverUrl
    override fun setServerUrl(url: String) { serverUrl = url.trimEnd('/') }
    override fun getAuthToken(): String? = token
    override fun setAuthToken(token: String?) { this.token = token }
    override fun getUsername(): String? = null
    override fun setUsername(username: String?) {}
    override fun isBiometricEnabled(): Boolean = false
    override fun setBiometricEnabled(enabled: Boolean) {}
    override fun isConnected(): Boolean = true
    override fun setConnected(connected: Boolean) {}
    override fun clearSession() { token = null }
}

class AuthInterceptorTest {

    private lateinit var server: MockWebServer

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `rewrites base url and injects X-Auth header`() {
        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"success":true}"""))
        val store = InMemorySessionStore(
            serverUrl = server.url("/").toString(),
            token = "tok_123",
        )
        val client = OkHttpClient.Builder()
            .addInterceptor(AuthInterceptor(store))
            .build()

        val request = Request.Builder().url("http://localhost/api/ping").build()
        val response = client.newCall(request).execute()

        assertEquals(200, response.code)
        val recorded = server.takeRequest()
        assertEquals("/api/ping", recorded.path)
        assertEquals("tok_123", recorded.getHeader("X-Auth"))
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun `clears session and emits unauthorized event on 401`() = runTest {
        server.enqueue(MockResponse().setResponseCode(401))
        val store = InMemorySessionStore(
            serverUrl = server.url("/").toString(),
            token = "expired_tok",
        )
        val interceptor = AuthInterceptor(store)
        val client = OkHttpClient.Builder()
            .addInterceptor(interceptor)
            .build()

        var emitted = false
        val job = launch(UnconfinedTestDispatcher(testScheduler)) {
            interceptor.unauthorizedEvents.first()
            emitted = true
        }

        val response = client.newCall(
            Request.Builder().url("http://localhost/api/config").build()
        ).execute()

        assertEquals(401, response.code)
        assertNull(store.getAuthToken())
        job.join()
        assertEquals(true, emitted)
    }

    @Test
    fun `does not emit unauthorized event on verify-token 401`() = runTest {
        server.enqueue(MockResponse().setResponseCode(401))
        val store = InMemorySessionStore(
            serverUrl = server.url("/").toString(),
            token = "bad_tok",
        )
        val interceptor = AuthInterceptor(store)
        val client = OkHttpClient.Builder()
            .addInterceptor(interceptor)
            .build()

        val response = client.newCall(
            Request.Builder().url("http://localhost/api/auth/verify-token").build()
        ).execute()

        assertEquals(401, response.code)
        assertEquals("bad_tok", store.getAuthToken())
    }
}
