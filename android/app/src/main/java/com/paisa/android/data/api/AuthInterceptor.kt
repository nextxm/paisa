package com.paisa.android.data.api

import com.paisa.android.data.prefs.SessionStore
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.Interceptor
import okhttp3.Response
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class AuthInterceptor @Inject constructor(
    private val sessionStore: SessionStore,
) : Interceptor {

    private val _unauthorizedEvents = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val unauthorizedEvents: SharedFlow<Unit> = _unauthorizedEvents.asSharedFlow()

    override fun intercept(chain: Interceptor.Chain): Response {
        val original = chain.request()
        val serverUrl = sessionStore.getServerUrl().toHttpUrlOrNull()

        val requestBuilder = original.newBuilder()

        // Rewrite host/scheme/port from the user's configured server URL while preserving path & query.
        if (serverUrl != null) {
            val baseSegments = serverUrl.encodedPathSegments.filter { it.isNotEmpty() }
            val originalPath = original.url.encodedPath.trimStart('/')
            val combinedPath = (baseSegments + originalPath).filter { it.isNotEmpty() }.joinToString("/")
            val newUrl = original.url.newBuilder()
                .scheme(serverUrl.scheme)
                .host(serverUrl.host)
                .port(serverUrl.port)
                .encodedPath("/$combinedPath")
                .build()
            requestBuilder.url(newUrl)
        }

        val token = sessionStore.getAuthToken()
        if (!token.isNullOrBlank()) {
            requestBuilder.header("X-Auth", token)
        }

        val response = chain.proceed(requestBuilder.build())
        val path = original.url.encodedPath
        if (response.code == 401 && !path.endsWith("/api/auth/login") && !path.endsWith("/api/auth/verify-token")) {
            sessionStore.clearSession()
            _unauthorizedEvents.tryEmit(Unit)
        }
        return response
    }
}
