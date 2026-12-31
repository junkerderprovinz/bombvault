package bombvault.halleluja.design

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.os.BatteryManager
import android.os.PowerManager
import androidx.core.content.ContextCompat
import org.json.JSONObject
import java.io.File

/** What the engine cannot read about the phone, as conditions.json hands it over. */
internal data class DeviceState(
    val charging: Boolean,
    val unmetered: Boolean,
    val battery: Int,
    val idle: Boolean,
    val at: Long,
    /** Shizuku runs and this app may use it. */
    val shizuku: Boolean = false,
)

internal fun conditionsJson(state: DeviceState): String =
    JSONObject()
        .put("charging", state.charging)
        .put("unmetered", state.unmetered)
        .put("battery", state.battery)
        .put("idle", state.idle)
        .put("at", state.at)
        .put("shizuku", state.shizuku)
        .toString()

/** Zero when the phone gives no usable level, so a battery condition never passes on a guess. */
internal fun batteryPercent(level: Int, scale: Int): Int =
    if (level < 0 || scale <= 0) 0 else level * 100 / scale

internal fun isCharging(plugged: Int): Boolean = plugged != 0

internal fun writeConditions(folder: File, state: DeviceState) {
    replaceFile(folder, "conditions.json", conditionsJson(state))
}

/**
 * Keeps conditions.json current while the engine runs: each change of the
 * battery, the network or the screen writes it, and so does every beat of the
 * service, so the engine can tell a quiet phone from a stopped app.
 */
internal class DeviceConditions(private val context: Context) {
    private val manager = context.getSystemService(ConnectivityManager::class.java)
    private val power = context.getSystemService(PowerManager::class.java)

    private val changed = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            write()
        }
    }

    /**
     * What the callback last said about the network in use. While it runs,
     * Android can still name the network just left as the active one.
     */
    @Volatile
    private var current: NetworkCapabilities? = null

    private val network = object : ConnectivityManager.NetworkCallback() {
        override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) {
            current = capabilities
            write()
        }

        override fun onLost(network: Network) {
            current = null
            write()
        }
    }

    private var running = false

    private val shizukuChanged: () -> Unit = { write() }

    @Synchronized
    fun start() {
        if (running) return
        running = true
        val filter = IntentFilter().apply {
            addAction(Intent.ACTION_BATTERY_CHANGED)
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_SCREEN_OFF)
            addAction(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED)
        }
        ContextCompat.registerReceiver(context, changed, filter, ContextCompat.RECEIVER_NOT_EXPORTED)
        current = manager?.getNetworkCapabilities(manager.activeNetwork)
        manager?.registerDefaultNetworkCallback(network)
        ShizukuAccess.listen(shizukuChanged)
        write()
    }

    @Synchronized
    fun stop() {
        if (!running) return
        running = false
        runCatching { context.unregisterReceiver(changed) }
        runCatching { manager?.unregisterNetworkCallback(network) }
        ShizukuAccess.unlisten(shizukuChanged)
    }

    /** Whether the phone charges on a Wi-Fi without a data limit. */
    val plugged: Boolean get() = read().let { it.charging && it.unmetered }

    fun write() {
        runCatching { writeConditions(Apps.folder(context), read()) }
    }

    private fun read(): DeviceState {
        val battery = context.registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        val caps = current
        return DeviceState(
            charging = isCharging(battery?.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) ?: 0),
            unmetered = caps != null &&
                caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) &&
                caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED),
            battery = batteryPercent(
                battery?.getIntExtra(BatteryManager.EXTRA_LEVEL, -1) ?: -1,
                battery?.getIntExtra(BatteryManager.EXTRA_SCALE, -1) ?: -1,
            ),
            idle = power.isDeviceIdleMode || !power.isInteractive,
            at = System.currentTimeMillis(),
            shizuku = ShizukuAccess.ready(context),
        )
    }
}
