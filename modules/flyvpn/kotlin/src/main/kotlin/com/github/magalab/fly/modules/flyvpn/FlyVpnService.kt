package com.github.magalab.fly.modules.flyvpn

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import java.util.concurrent.CompletableFuture
import java.util.concurrent.atomic.AtomicReference

/**
 * Android VpnService for Fly (tech.lury.fly).
 *
 * Establishes a TUN interface excluding Fly's own package (preventing outbound
 * routing loops for libmihomo.so) and hands the TUN file descriptor back to Go.
 */
class FlyVpnService : VpnService() {

    companion object {
        private const val TAG = "FlyVpnService"
        const val ACTION_START = "tech.lury.fly.action.START_VPN"
        const val ACTION_STOP = "tech.lury.fly.action.STOP_VPN"
        const val EXTRA_MTU = "mtu"
        const val PREFS_NAME = "fly_vpn_prefs"
        const val KEY_BYPASS_APPS = "bypass_apps"

        private const val CHANNEL_ID = "fly_vpn_channel"
        private const val NOTIFICATION_ID = 1001
        private const val DEFAULT_MTU = 9000
        private const val TUN_ADDR_V4 = "172.19.0.1"
        private const val TUN_PREFIX_V4 = 30
        private const val TUN_DNS_V4 = "172.19.0.2"

        internal val pendingStart = AtomicReference<CompletableFuture<Int>?>(null)

        @Volatile
        internal var activeInstance: FlyVpnService? = null

        @Volatile
        internal var activeFd: Int = -1
    }

    private var tunInterface: ParcelFileDescriptor? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopTunnel()
                return START_NOT_STICKY
            }
            ACTION_START -> {
                val mtu = intent.getIntExtra(EXTRA_MTU, DEFAULT_MTU).takeIf { it > 0 } ?: DEFAULT_MTU
                startForegroundCompat()
                startTunnel(mtu)
                return START_STICKY
            }
        }
        return START_NOT_STICKY
    }

    override fun onRevoke() {
        Log.i(TAG, "VPN permission revoked by system")
        stopTunnel()
        super.onRevoke()
    }

    override fun onDestroy() {
        stopTunnelInternal()
        super.onDestroy()
    }

    private fun startTunnel(mtu: Int) {
        stopTunnelInternal()
        try {
            val builder = Builder()
                .setSession("Fly")
                .setMtu(mtu)
                .addAddress(TUN_ADDR_V4, TUN_PREFIX_V4)
                .addDnsServer(TUN_DNS_V4)
                .addRoute("0.0.0.0", 0)

            // Exclude Fly itself so libmihomo.so outbound sockets bypass the TUN interface.
            try {
                builder.addDisallowedApplication(packageName)
            } catch (e: Exception) {
                Log.w(TAG, "addDisallowedApplication failed: ${e.message}")
            }

            // Exclude user-selected split-tunneling bypass apps.
            val bypassCSV = getSharedPreferences(PREFS_NAME, MODE_PRIVATE)
                .getString(KEY_BYPASS_APPS, "")
                .orEmpty()
            if (bypassCSV.isNotEmpty()) {
                for (rawPkg in bypassCSV.split(",")) {
                    val pkg = rawPkg.trim()
                    if (pkg.isEmpty() || pkg == packageName) continue
                    try {
                        builder.addDisallowedApplication(pkg)
                    } catch (e: Exception) {
                        Log.w(TAG, "bypass $pkg failed: ${e.message}")
                    }
                }
            }

            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                builder.setMetered(false)
            }

            val pfd = builder.establish()
            if (pfd == null) {
                val err = IllegalStateException("VpnService.Builder.establish() returned null")
                Log.e(TAG, err.message ?: "establish failed")
                pendingStart.getAndSet(null)?.completeExceptionally(err)
                stopTunnel()
                return
            }

            tunInterface = pfd
            activeInstance = this
            activeFd = pfd.fd
            Log.i(TAG, "TUN established: fd=${pfd.fd} mtu=$mtu")
            FlyTileService.requestSync(this)
            pendingStart.getAndSet(null)?.complete(pfd.fd)
        } catch (t: Throwable) {
            Log.e(TAG, "startTunnel failed", t)
            pendingStart.getAndSet(null)?.completeExceptionally(t)
            stopTunnel()
        }
    }

    internal fun stopTunnel() {
        stopTunnelInternal()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            stopForeground(STOP_FOREGROUND_REMOVE)
        } else {
            @Suppress("DEPRECATION")
            stopForeground(true)
        }
        stopSelf()
    }

    private fun stopTunnelInternal() {
        activeFd = -1
        if (activeInstance === this) {
            activeInstance = null
        }
        try {
            tunInterface?.close()
        } catch (e: Exception) {
            Log.w(TAG, "close tunInterface: ${e.message}")
        } finally {
            tunInterface = null
            FlyTileService.requestSync(this)
        }
    }

    private fun startForegroundCompat() {
        ensureNotificationChannel()
        val notification = buildNotification()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(
                NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
            )
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    private fun ensureNotificationChannel() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val nm = getSystemService(NotificationManager::class.java) ?: return
        val channel = NotificationChannel(
            CHANNEL_ID,
            "Fly VPN",
            NotificationManager.IMPORTANCE_LOW
        ).apply {
            description = "Fly proxy connection status"
            setShowBadge(false)
        }
        nm.createNotificationChannel(channel)
    }

    private fun buildNotification(): Notification {
        val stopIntent = Intent(this, FlyVpnService::class.java).apply {
            action = ACTION_STOP
        }
        val flags = PendingIntent.FLAG_UPDATE_CURRENT or
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) PendingIntent.FLAG_IMMUTABLE else 0
        val stopPending = PendingIntent.getService(this, 0, stopIntent, flags)

        val launchIntent = packageManager.getLaunchIntentForPackage(packageName)
        val contentPending = launchIntent?.let {
            PendingIntent.getActivity(this, 1, it, flags)
        }

        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(this, CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this)
        }

        builder
            .setContentTitle("Fly")
            .setContentText("Proxy active")
            .setSmallIcon(android.R.drawable.ic_menu_compass)
            .setOngoing(true)
            .addAction(
                Notification.Action.Builder(
                    null,
                    "Disconnect",
                    stopPending
                ).build()
            )
        if (contentPending != null) {
            builder.setContentIntent(contentPending)
        }
        return builder.build()
    }
}
