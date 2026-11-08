package io.github.mortendnk.touchhub.work

import android.content.Context
import androidx.hilt.work.HiltWorker
import androidx.work.CoroutineWorker
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import dagger.Module
import dagger.Provides
import dagger.assisted.Assisted
import dagger.assisted.AssistedInject
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import io.github.mortendnk.touchhub.data.SpeakerRepository
import javax.inject.Singleton

/** Direct-mode sleep timer: sends the speaker to standby (the server has its own timers). */
@HiltWorker
class SleepWorker @AssistedInject constructor(
    @Assisted context: Context,
    @Assisted params: WorkerParameters,
    private val repo: SpeakerRepository,
) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val id = inputData.getString(DEVICE) ?: return Result.failure()
        return runCatching { repo.power(id, false) }.fold({ Result.success() }, { Result.retry() })
    }

    companion object {
        const val DEVICE = "device"
    }
}

@Module
@InstallIn(SingletonComponent::class)
object WorkModule {
    @Provides
    @Singleton
    fun workManager(@ApplicationContext context: Context): WorkManager = WorkManager.getInstance(context)
}
