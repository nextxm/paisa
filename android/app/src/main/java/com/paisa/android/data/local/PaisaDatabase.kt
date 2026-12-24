package com.paisa.android.data.local

import androidx.room.Dao
import androidx.room.Database
import androidx.room.Entity
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.RoomDatabase
import kotlinx.coroutines.flow.Flow

@Entity(tableName = "cached_entries")
data class CachedEntryEntity(
    @PrimaryKey val cacheKey: String,
    val payloadJson: String,
    val updatedAtMillis: Long,
)

@Entity(tableName = "pending_drafts")
data class PendingDraftEntity(
    @PrimaryKey(autoGenerate = true) val id: Long = 0,
    val date: String,
    val payee: String,
    val narration: String,
    val fromAccount: String,
    val toAccount: String,
    val amount: String,
    val commodity: String,
    val rawText: String? = null,
    val status: String = STATUS_PENDING,
    val lastError: String? = null,
    val createdAtMillis: Long = System.currentTimeMillis(),
) {
    companion object {
        const val STATUS_PENDING = "PENDING"
        const val STATUS_FAILED = "FAILED"
    }
}

@Dao
interface PaisaDao {
    @Query("SELECT * FROM cached_entries WHERE cacheKey = :key LIMIT 1")
    suspend fun getCached(key: String): CachedEntryEntity?

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun putCached(entry: CachedEntryEntity)

    @Query("SELECT * FROM pending_drafts ORDER BY createdAtMillis DESC")
    fun observeDrafts(): Flow<List<PendingDraftEntity>>

    @Query("SELECT * FROM pending_drafts WHERE status = 'PENDING' ORDER BY createdAtMillis ASC")
    suspend fun getPendingDrafts(): List<PendingDraftEntity>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertDraft(draft: PendingDraftEntity): Long

    @Query("UPDATE pending_drafts SET status = :status, lastError = :error WHERE id = :id")
    suspend fun updateDraftStatus(id: Long, status: String, error: String?)

    @Query("DELETE FROM pending_drafts WHERE id = :id")
    suspend fun deleteDraft(id: Long)
}

@Database(
    entities = [CachedEntryEntity::class, PendingDraftEntity::class],
    version = 1,
    exportSchema = false,
)
abstract class PaisaDatabase : RoomDatabase() {
    abstract fun paisaDao(): PaisaDao
}
