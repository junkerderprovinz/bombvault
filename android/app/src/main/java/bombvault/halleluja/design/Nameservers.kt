package bombvault.halleluja.design

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.util.Log
import java.io.File

/**
 * Keeps a file with the active network's nameservers, which the engine and its
 * restic and rclone read on every lookup (see android/restic). An engine
 * started on Wi-Fi would otherwise keep asking the router at home after the
 * phone left it.
 */
object Nameservers {
    private const val TAG = "BombVault"

    private var following: ConnectivityManager.NetworkCallback? = null

    fun file(context: Context) = File(Engine.home(context), "nameservers")

    @Synchronized
    fun follow(caller: Context) {
        if (following != null) return
        val context = caller.applicationContext
        try {
            val manager = context.getSystemService(ConnectivityManager::class.java) ?: return
            // The callback reports the current network too, but possibly after
            // the engine made its first lookup.
            write(context, manager.activeNetwork?.let { manager.getLinkProperties(it) })
            val callback = object : ConnectivityManager.NetworkCallback() {
                override fun onLinkPropertiesChanged(network: Network, links: LinkProperties) = write(context, links)
            }
            manager.registerDefaultNetworkCallback(callback)
            following = callback
        } catch (e: Exception) {
            Log.w(TAG, "could not follow the nameservers: ${e.javaClass.simpleName}")
        }
    }

    /** With no server named, the last list stays rather than a guessed public resolver. */
    private fun write(context: Context, links: LinkProperties?) {
        val list = links?.dnsServers?.mapNotNull { it.hostAddress }?.filter { it.isNotBlank() }
        if (list.isNullOrEmpty()) return
        try {
            val target = file(context)
            val next = File(target.parentFile, "${target.name}.new")
            next.writeText(list.joinToString(","))
            // Renamed into place, so a lookup never reads half a list.
            if (!next.renameTo(target)) Log.w(TAG, "could not replace the nameserver file")
        } catch (e: Exception) {
            Log.w(TAG, "could not write the nameservers: ${e.javaClass.simpleName}")
        }
    }
}
