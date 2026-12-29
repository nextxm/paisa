package com.paisa.android.domain

import com.paisa.android.data.api.LoginRequest
import com.paisa.android.data.api.PaisaApi
import com.paisa.android.data.prefs.SessionStore
import javax.inject.Inject
import javax.inject.Singleton

sealed interface ServerProbeResult {
    data object ReadyNoAuth : ServerProbeResult
    data object AuthRequired : ServerProbeResult
    data class Error(val message: String) : ServerProbeResult
}

sealed interface LoginResult {
    data object Success : LoginResult
    data class Error(val message: String) : LoginResult
}

@Singleton
class AuthRepository @Inject constructor(
    private val api: PaisaApi,
    private val sessionStore: SessionStore,
) {
    fun savedServerUrl(): String = sessionStore.getServerUrl()

    fun hasActiveSession(): Boolean =
        sessionStore.getServerUrl().isNotBlank() && sessionStore.isConnected()

    suspend fun probeServer(rawUrl: String): ServerProbeResult {
        val normalized = normalizeUrl(rawUrl)
            ?: return ServerProbeResult.Error("Enter a valid http:// or https:// server URL")

        val previousUrl = sessionStore.getServerUrl()
        sessionStore.setServerUrl(normalized)

        return try {
            val pingResp = api.ping()
            if (!pingResp.isSuccessful) {
                sessionStore.setServerUrl(previousUrl)
                return ServerProbeResult.Error("Server returned HTTP ${pingResp.code()}")
            }

            // Probe /api/config to see if TokenAuthMiddleware requires authentication.
            val cfgResp = api.getConfig()
            when {
                cfgResp.isSuccessful -> {
                    sessionStore.setConnected(true)
                    ServerProbeResult.ReadyNoAuth
                }
                cfgResp.code() == 401 -> ServerProbeResult.AuthRequired
                else -> ServerProbeResult.Error("Config check failed (HTTP ${cfgResp.code()})")
            }
        } catch (e: Exception) {
            sessionStore.setServerUrl(previousUrl)
            ServerProbeResult.Error(e.message ?: "Unable to reach server")
        }
    }

    suspend fun login(rawUrl: String, username: String, password: String): LoginResult {
        val normalized = normalizeUrl(rawUrl)
            ?: return LoginResult.Error("Enter a valid http:// or https:// server URL")

        sessionStore.setServerUrl(normalized)
        return try {
            val response = api.login(LoginRequest(username.trim(), password))
            val body = response.body()
            if (response.isSuccessful && body != null) {
                sessionStore.setAuthToken(body.token)
                sessionStore.setUsername(body.username)
                sessionStore.setConnected(true)
                LoginResult.Success
            } else if (response.code() == 401) {
                LoginResult.Error("Invalid username or password")
            } else if (response.code() == 429) {
                LoginResult.Error("Too many login attempts. Please wait a minute.")
            } else {
                LoginResult.Error("Login failed (HTTP ${response.code()})")
            }
        } catch (e: Exception) {
            LoginResult.Error(e.message ?: "Network error during login")
        }
    }

    suspend fun logout() {
        try {
            api.logout()
        } catch (_: Exception) {
            // Best-effort server revocation
        } finally {
            sessionStore.clearSession()
        }
    }

    private fun normalizeUrl(rawUrl: String): String? {
        val trimmed = rawUrl.trim().trimEnd('/')
        if (!trimmed.startsWith("http://") && !trimmed.startsWith("https://")) {
            return null
        }
        return trimmed
    }
}
