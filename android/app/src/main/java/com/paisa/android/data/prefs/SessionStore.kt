package com.paisa.android.data.prefs

import android.content.Context
import android.content.SharedPreferences
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton

interface SessionStore {
    fun getServerUrl(): String
    fun setServerUrl(url: String)
    fun getAuthToken(): String?
    fun setAuthToken(token: String?)
    fun getUsername(): String?
    fun setUsername(username: String?)
    fun isBiometricEnabled(): Boolean
    fun setBiometricEnabled(enabled: Boolean)
    fun isConnected(): Boolean
    fun setConnected(connected: Boolean)
    fun clearSession()
}

@Singleton
class EncryptedSessionStore @Inject constructor(
    @ApplicationContext context: Context,
) : SessionStore {

    private val prefs: SharedPreferences by lazy {
        val masterKey = MasterKey.Builder(context)
            .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
            .build()
        EncryptedSharedPreferences.create(
            context,
            PREFS_NAME,
            masterKey,
            EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
            EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM,
        )
    }

    override fun getServerUrl(): String =
        prefs.getString(KEY_SERVER_URL, "").orEmpty()

    override fun setServerUrl(url: String) {
        prefs.edit().putString(KEY_SERVER_URL, url.trim().trimEnd('/')).apply()
    }

    override fun getAuthToken(): String? =
        prefs.getString(KEY_AUTH_TOKEN, null)?.takeIf { it.isNotBlank() }

    override fun setAuthToken(token: String?) {
        prefs.edit().putString(KEY_AUTH_TOKEN, token).apply()
    }

    override fun getUsername(): String? =
        prefs.getString(KEY_USERNAME, null)?.takeIf { it.isNotBlank() }

    override fun setUsername(username: String?) {
        prefs.edit().putString(KEY_USERNAME, username).apply()
    }

    override fun isBiometricEnabled(): Boolean =
        prefs.getBoolean(KEY_BIOMETRIC_ENABLED, true)

    override fun setBiometricEnabled(enabled: Boolean) {
        prefs.edit().putBoolean(KEY_BIOMETRIC_ENABLED, enabled).apply()
    }

    override fun isConnected(): Boolean =
        prefs.getBoolean(KEY_CONNECTED, false)

    override fun setConnected(connected: Boolean) {
        prefs.edit().putBoolean(KEY_CONNECTED, connected).apply()
    }

    override fun clearSession() {
        prefs.edit()
            .remove(KEY_AUTH_TOKEN)
            .remove(KEY_USERNAME)
            .putBoolean(KEY_CONNECTED, false)
            .apply()
    }

    private companion object {
        const val PREFS_NAME = "paisa_secure_session"
        const val KEY_SERVER_URL = "server_url"
        const val KEY_AUTH_TOKEN = "auth_token"
        const val KEY_USERNAME = "username"
        const val KEY_BIOMETRIC_ENABLED = "biometric_enabled"
        const val KEY_CONNECTED = "connected"
    }
}
