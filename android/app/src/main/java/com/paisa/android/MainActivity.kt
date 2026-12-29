package com.paisa.android

import android.os.Bundle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.fragment.app.FragmentActivity
import com.paisa.android.data.api.AuthInterceptor
import com.paisa.android.data.prefs.SessionStore
import com.paisa.android.domain.AuthRepository
import com.paisa.android.ui.navigation.PaisaNavHost
import com.paisa.android.ui.theme.PaisaTheme
import dagger.hilt.android.AndroidEntryPoint
import javax.inject.Inject

@AndroidEntryPoint
class MainActivity : FragmentActivity() {

    @Inject
    lateinit var authRepository: AuthRepository

    @Inject
    lateinit var authInterceptor: AuthInterceptor

    @Inject
    lateinit var sessionStore: SessionStore

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            PaisaTheme {
                PaisaNavHost(
                    authRepository = authRepository,
                    authInterceptor = authInterceptor,
                    sessionStore = sessionStore,
                )
            }
        }
    }
}
