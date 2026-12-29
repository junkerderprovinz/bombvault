package bombvault.halleluja.design

import android.app.Service
import android.content.Intent
import android.os.IBinder

/**
 * Makes Android take the kind of account the test adds for one that syncs contacts. Android starts it without the app and so without the
 * Kotlin library.
 */
open class ContactSync : Service() {
    override fun onBind(intent: Intent?): IBinder? = null
}

class EventSync : ContactSync()
