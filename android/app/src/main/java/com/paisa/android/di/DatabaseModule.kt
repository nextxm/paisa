package com.paisa.android.di

import android.content.Context
import androidx.room.Room
import com.paisa.android.data.local.PaisaDao
import com.paisa.android.data.local.PaisaDatabase
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
object DatabaseModule {

    @Provides
    @Singleton
    fun provideDatabase(@ApplicationContext context: Context): PaisaDatabase {
        return Room.databaseBuilder(
            context,
            PaisaDatabase::class.java,
            "paisa_android.db",
        ).build()
    }

    @Provides
    @Singleton
    fun providePaisaDao(db: PaisaDatabase): PaisaDao = db.paisaDao()
}
