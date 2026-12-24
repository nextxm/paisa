package com.paisa.android.ui.screens.connect

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.paisa.android.domain.AuthRepository
import com.paisa.android.domain.LoginResult
import com.paisa.android.domain.ServerProbeResult
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class ConnectUiState(
    val serverUrl: String = "",
    val username: String = "",
    val password: String = "",
    val requiresAuth: Boolean = false,
    val isLoading: Boolean = false,
    val errorMessage: String? = null,
    val isConnected: Boolean = false,
)

@HiltViewModel
class ConnectViewModel @Inject constructor(
    private val authRepository: AuthRepository,
) : ViewModel() {

    private val _uiState = MutableStateFlow(
        ConnectUiState(
            serverUrl = authRepository.savedServerUrl().ifBlank { "http://10.0.2.2:7500" },
        )
    )
    val uiState: StateFlow<ConnectUiState> = _uiState.asStateFlow()

    fun onServerUrlChange(value: String) {
        _uiState.update { it.copy(serverUrl = value, errorMessage = null, requiresAuth = false) }
    }

    fun onUsernameChange(value: String) {
        _uiState.update { it.copy(username = value, errorMessage = null) }
    }

    fun onPasswordChange(value: String) {
        _uiState.update { it.copy(password = value, errorMessage = null) }
    }

    fun testAndConnect() {
        val state = _uiState.value
        if (state.isLoading) return

        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, errorMessage = null) }
            when (val result = authRepository.probeServer(state.serverUrl)) {
                is ServerProbeResult.ReadyNoAuth -> {
                    _uiState.update { it.copy(isLoading = false, isConnected = true) }
                }
                is ServerProbeResult.AuthRequired -> {
                    _uiState.update { it.copy(isLoading = false, requiresAuth = true) }
                }
                is ServerProbeResult.Error -> {
                    _uiState.update { it.copy(isLoading = false, errorMessage = result.message) }
                }
            }
        }
    }

    fun login() {
        val state = _uiState.value
        if (state.isLoading) return
        if (state.username.isBlank() || state.password.isBlank()) {
            _uiState.update { it.copy(errorMessage = "Username and password are required") }
            return
        }

        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, errorMessage = null) }
            when (val result = authRepository.login(state.serverUrl, state.username, state.password)) {
                is LoginResult.Success -> {
                    _uiState.update { it.copy(isLoading = false, isConnected = true) }
                }
                is LoginResult.Error -> {
                    _uiState.update { it.copy(isLoading = false, errorMessage = result.message) }
                }
            }
        }
    }
}
