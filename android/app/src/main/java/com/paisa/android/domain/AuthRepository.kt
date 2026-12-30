package com.paisa.android.domain

import com.paisa.android.data.api.PaisaApi
import com.paisa.android.data.prefs.SessionStore
import javax.inject.Inject
import javax.inject.Singleton

sealed interface LoginResult {
    data class Success(val usedStoredToken: Boolean = false) : LoginResult
    data class Error(val message: String) : LoginResult
}

@Singleton
class AuthRepository @Inject constructor(
    private val api: PaisaApi,
    private val sessionStore: SessionStore,
) {
    fun savedServerUrl(): String = sessionStore.getServerUrl()

    fun savedAuthToken(): String = sessionStore.getAuthToken().orEmpty()

    fun hasActiveSession(): Boolean =
        sessionStore.getServerUrl().isNotBlank() &&
            !sessionStore.getAuthToken().isNullOrBlank() &&
            sessionStore.isConnected()

    suspend fun connectWithToken(rawUrl: String, rawToken: String): LoginResult {
        val normalized = normalizeUrl(rawUrl)
            ?: return LoginResult.Error("Enter a valid http:// or https:// server URL")
        val trimmedToken = rawToken.trim()
        if (trimmedToken.isBlank()) {
            return LoginResult.Error("API token is required. Generate one in Paisa Settings → API Tokens.")
        }

        val previousUrl = sessionStore.getServerUrl()
        val previousToken = sessionStore.getAuthToken()
        sessionStore.setServerUrl(normalized)
        sessionStore.setAuthToken(trimmedToken)

        return try {
            val verifyResp = api.verifyToken()
            val body = verifyResp.body()
            if (verifyResp.isSuccessful && body?.valid == true) {
                val usedStoredToken = !previousToken.isNullOrBlank() && trimmedToken == previousToken
                sessionStore.setUsername(body.name)
                sessionStore.setConnected(true)
                LoginResult.Success(usedStoredToken = usedStoredToken)
            } else if (verifyResp.code() == 401) {
                sessionStore.setAuthToken(null)
                sessionStore.setConnected(false)
                LoginResult.Error("Invalid or revoked API token. Generate one in Paisa Settings → API Tokens.")
            } else {
                sessionStore.setAuthToken(null)
                sessionStore.setConnected(false)
                LoginResult.Error("Token verification failed (HTTP ${verifyResp.code()})")
            }
        } catch (e: Exception) {
            sessionStore.setServerUrl(previousUrl)
            sessionStore.setAuthToken(previousToken)
            LoginResult.Error(e.message ?: "Unable to reach server")
        }
    }

    suspend fun logout() {
        try {
            api.logout()
        } catch (_: Exception) {
            // Best-effort server call
        }
        // Keep saved serverUrl and authToken so next launch unlocks via fingerprint and reconnects.
    }

    fun forgetSession() {
        sessionStore.clearSession()
    }

    private fun normalizeUrl(rawUrl: String): String? {
        val trimmed = rawUrl.trim().trimEnd('/')
        if (!trimmed.startsWith("http://") && !trimmed.startsWith("https://")) {
            return null
        }
        return trimmed
    }
}
