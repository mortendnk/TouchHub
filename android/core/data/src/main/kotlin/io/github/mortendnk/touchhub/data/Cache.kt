package io.github.mortendnk.touchhub.data

import android.content.Context
import androidx.room.Dao
import androidx.room.Database
import androidx.room.Entity
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.Upsert
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import io.github.mortendnk.touchhub.model.Station
import javax.inject.Singleton

/** Last known speakers, so direct mode works when the server is down. */
@Entity(tableName = "devices")
data class DeviceEntity(
    @PrimaryKey val deviceId: String,
    val name: String,
    val host: String,
    val port: Int,
    val type: String,
)

/** Favorite stations for offline browsing (Android Auto, widgets). */
@Entity(tableName = "stations")
data class StationEntity(
    @PrimaryKey val id: String,
    val name: String,
    val streamUrl: String,
    val imageUrl: String?,
) {
    fun toModel() = Station(id = id, name = name, streamUrl = streamUrl, imageUrl = imageUrl, favorite = true)
}

@Dao
interface CacheDao {
    @Query("SELECT * FROM devices ORDER BY name")
    suspend fun devices(): List<DeviceEntity>

    @Upsert
    suspend fun putDevices(list: List<DeviceEntity>)

    @Query("SELECT * FROM stations ORDER BY name")
    suspend fun favorites(): List<StationEntity>

    @Query("DELETE FROM stations")
    suspend fun clearFavorites()

    @Upsert
    suspend fun putFavorites(list: List<StationEntity>)
}

@Database(entities = [DeviceEntity::class, StationEntity::class], version = 1, exportSchema = true)
abstract class CacheDatabase : RoomDatabase() {
    abstract fun dao(): CacheDao
}

@Module
@InstallIn(SingletonComponent::class)
object CacheModule {
    @Provides
    @Singleton
    fun database(@ApplicationContext context: Context): CacheDatabase =
        Room.databaseBuilder(context, CacheDatabase::class.java, "cache.db").fallbackToDestructiveMigration(true).build()

    @Provides
    fun dao(db: CacheDatabase): CacheDao = db.dao()
}
