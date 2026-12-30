package com.paisa.android.ui.screens.connect

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.paisa.android.domain.AuthRepository
import com.paisa.android.domain.LoginResult
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class ConnectUiState(
    val serverUrl: String = "",
    val authToken: String = "",
    val isLoading: Boolean = false,
    val errorMessage: String? = null,
    val isConnected: Boolean = false,
    val requiresBiometric: Boolean = false,
)

@HiltViewModel
class ConnectViewModel @Inject constructor(
    private val authRepository: AuthRepository,
) : ViewModel() {

    private val _uiState = MutableStateFlow(
        ConnectUiState(
            serverUrl = authRepository.savedServerUrl().ifBlank { "http://10.0.2.2:7500" },
            authToken = authRepository.savedAuthToken(),
        )
    )
    val uiState: StateFlow<ConnectUiState> = _uiState.asStateFlow()

    fun onServerUrlChange(value: String) {
        _uiState.update { it.copy(serverUrl = value, errorMessage = null) }
    }

    fun onAuthTokenChange(value: String) {
        _uiState.update { it.copy(authToken = value, errorMessage = null) }
    }

    fun connect() {
        val state = _uiState.value
        if (state.isLoading) return

        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, errorMessage = null) }
            when (val result = authRepository.connectWithToken(state.serverUrl, state.authToken)) {
                is LoginResult.Success -> {
                    _uiState.update {
                        it.copy(
                            isLoading = false,
                            isConnected = true,
                            requiresBiometric = result.usedStoredToken,
                        )
                    }
                }
                is LoginResult.Error -> {
                    _uiState.update { it.copy(isLoading = false, errorMessage = result.message) }
                }
            }
        }
    }
}
