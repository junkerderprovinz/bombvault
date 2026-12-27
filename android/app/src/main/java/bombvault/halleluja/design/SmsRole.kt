package bombvault.halleluja.design

import android.annotation.SuppressLint
import android.app.Activity
import android.app.Service
import android.app.role.RoleManager
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.PackageManager.COMPONENT_ENABLED_STATE_DEFAULT
import android.content.pm.PackageManager.COMPONENT_ENABLED_STATE_ENABLED
import android.content.res.Resources
import android.os.Bundle
import android.os.IBinder
import android.provider.Telephony
import androidx.core.content.edit

/**
 * Lets the app stand in for the SMS app while messages come back, since Android lets no other app write them. What Android wants from an
 * SMS app is off in the manifest and only switched on for that time.
 */
object SmsRole {
    private const val PREFS = "smsRole"
    private const val BEFORE = "before"
    private const val MARKED = "marked"

    private val PARTS = listOf(SmsReceiver::class.java, PushReceiver::class.java, SmsActivity::class.java, ReplyService::class.java)

    /** Whether this process switched the parts on. */
    @Volatile
    private var inUse = false

    /** Telephony names no SMS app to one that holds the role without asking for every SMS permission, so this asks for the role itself. */
    fun held(context: Context): Boolean = context.getSystemService(RoleManager::class.java).isRoleHeld(RoleManager.ROLE_SMS)

    /** The package of the SMS app, or of the one before while this app stands in for it. */
    fun app(context: Context): String? =
        if (held(context)) prefs(context).getString(BEFORE, null) else Telephony.Sms.getDefaultSmsPackage(context)

    /** Gets the app ready and returns the question to the person, or null on a phone without SMS. */
    fun request(context: Context): Intent? {
        val roles = context.getSystemService(RoleManager::class.java)
        if (!roles.isRoleAvailable(RoleManager.ROLE_SMS)) return null
        prefs(context).edit { putString(BEFORE, app(context)) }
        begin(context)
        return roles.createRequestRoleIntent(RoleManager.ROLE_SMS)
    }

    fun begin(context: Context) {
        inUse = true
        PARTS.forEach { switch(context, it, COMPONENT_ENABLED_STATE_ENABLED) }
    }

    /**
     * The question that hands the role to the SMS app from before, which Android takes only from the app that holds it. Null when Android
     * returns to that app by itself.
     */
    @SuppressLint("DiscouragedApi")
    fun handBack(context: Context): Intent? {
        val before = app(context) ?: return null
        val system = Resources.getSystem()
        val own = system.getIdentifier("config_defaultSms", "string", "android").takeIf { it != 0 }?.let(system::getString)
        return if (before == own) null else Intent(Telephony.Sms.Intents.ACTION_CHANGE_DEFAULT).putExtra(Telephony.Sms.Intents.EXTRA_PACKAGE_NAME, before)
    }

    /**
     * Makes the app one that handles no SMS, so that Android takes the role away. Android 10 looks up to ten seconds later, and only when
     * the switched on parts of all apps differ from the last time it looked. So every other time PushReceiver stays on, which does nothing
     * without the role.
     */
    fun end(context: Context) {
        inUse = false
        if (context.packageManager.getComponentEnabledSetting(ComponentName(context, SmsReceiver::class.java)) != COMPONENT_ENABLED_STATE_ENABLED) return
        val marked = !prefs(context).getBoolean(MARKED, false)
        prefs(context).edit(commit = true) { putBoolean(MARKED, marked) }
        PARTS.forEach {
            switch(context, it, if (marked && it == PushReceiver::class.java) COMPONENT_ENABLED_STATE_ENABLED else COMPONENT_ENABLED_STATE_DEFAULT)
        }
    }

    /** Ends what a process that died in the middle left behind. */
    fun tidy(context: Context) {
        if (!inUse) end(context)
    }

    private fun switch(context: Context, part: Class<*>, state: Int) =
        context.packageManager.setComponentEnabledSetting(ComponentName(context, part), state, PackageManager.DONT_KILL_APP)

    private fun prefs(context: Context) = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}

/** Keeps a message that comes in while the app stands in, for the SMS app to find later. */
class SmsReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Telephony.Sms.Intents.SMS_DELIVER_ACTION) return
        val parts = Telephony.Sms.Intents.getMessagesFromIntent(intent).orEmpty().filterNotNull()
        val first = parts.firstOrNull() ?: return
        val message = ContentValues().apply {
            put(Telephony.Sms.ADDRESS, first.displayOriginatingAddress)
            put(Telephony.Sms.BODY, parts.joinToString("") { it.displayMessageBody.orEmpty() })
            put(Telephony.Sms.DATE, System.currentTimeMillis())
            put(Telephony.Sms.DATE_SENT, first.timestampMillis)
            put(Telephony.Sms.PROTOCOL, first.protocolIdentifier)
            put(Telephony.Sms.SERVICE_CENTER, first.serviceCenterAddress)
            put(Telephony.Sms.READ, 0)
            put(Telephony.Sms.SEEN, 0)
        }
        context.contentResolver.insert(Telephony.Sms.Inbox.CONTENT_URI, message)
    }
}

/** Leaves an MMS to the network, which announces it again until somebody fetches it. */
@SuppressLint("UnsafeProtectedBroadcastReceiver")
class PushReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = Unit
}

/** An SMS app has to offer writing a message, which this one never does. */
class SmsActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        finish()
    }
}

/** An SMS app has to offer answering a call with a message, which this one never does. */
class ReplyService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        stopSelf(startId)
        return START_NOT_STICKY
    }
}
