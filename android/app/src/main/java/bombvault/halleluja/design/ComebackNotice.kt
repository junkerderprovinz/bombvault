package bombvault.halleluja.design

import android.content.Context
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.LoopbackTransport
import bombvault.halleluja.design.model.Comebacks
import bombvault.halleluja.design.model.NoticeKind

/** Offers the data of an app someone installed again. */
class ComebackNotice(private val context: Context, private val notices: Notices) {
    private val api = EngineApi(LoopbackTransport())
    private val comebacks = Comebacks(api)

    suspend fun installed(packageName: String) = try {
        comebacks.of(packageName)?.let {
            notices.show(
                NoticeKind.Comeback, NOTIFICATION, context.getString(R.string.notice_comeback, it.label.ifEmpty { packageName }),
                context.getString(R.string.notice_comeback_sub, day(context, it.at)), R.string.notice_comeback_btn,
                EngineService.bringBackIntent(context, it), tag = packageName,
            )
        }
    } catch (_: EngineRefused) {
        // Without an answer from the engine there is nothing to offer.
    }

    suspend fun bringBack(packageName: String, versions: List<Long>) {
        clear(packageName)
        try {
            api.restoreVersions(versions, deviceIds = false)
        } catch (_: EngineRefused) {
            // Another run was faster. The app lists the backup as before.
        }
    }

    fun clear(packageName: String) = notices.clear(NOTIFICATION, packageName)

    private companion object {
        const val NOTIFICATION = 9
    }
}
