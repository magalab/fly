package tech.lury.fly.vpn

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import tech.lury.fly.bridge.FlyBridge

/**
 * Native Android VpnService for Fly (tech.lury.fly).
 *
 * Responsibilities:
 * - Establishes the TUN interface via VpnService.Builder and hands tunFd to Go.
 * - Excludes Fly's own package to prevent routing loops.
 * - Runs as a compliant Foreground Service with a quick-disconnect notification action.
 * - Watches ConnectivityManager for Wi-Fi / cellular switches and notifies Go to reconnect.
 */
class FlyVpnService : VpnService() {

    companion object {
        private const val TAG = "FlyVpnService"
        const val ACTION_START = "tech.lury.fly.action.START_VPN"
        const val ACTION_STOP = "tech.lury.fly.action.STOP_VPN"
        const val EXTRA_CONFIG_PATH = "config_path"

        private const val CHANNEL_ID = "fly_vpn_channel"
        private const val NOTIFICATION_ID = 1001
        private const val DEFAULT_MTU = 9000
        private const val TUN_ADDRESS = "172.19.0.1"
        private const val TUN_PREFIX = 30
        private const val TUN_DNS = "172.19.0.2"
    }

    private var tunInterface: ParcelFileDescriptor? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopTunnel()
                return START_NOT_STICKY
            }
            ACTION_START -> {
                val configPath = intent.getStringExtra(EXTRA_CONFIG_PATH).orEmpty()
                startForegroundCompat()
                startTunnel(configPath)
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
        stopTunnel()
        super.onDestroy()
    }

    private fun startTunnel(configPath: String) {
        stopTunnelInternal()

        val builder = Builder()
            .setSession("Fly")
            .setMtu(DEFAULT_MTU)
            .addAddress(TUN_ADDRESS, TUN_PREFIX)
            .addDnsServer(TUN_DNS)
            .addRoute("0.0.0.0", 0)
            .addRoute("::", 0)

        // Prevent Fly's own sockets from looping back into the TUN interface.
        try {
            builder.addDisallowedApplication(packageName)
        } catch (e: Exception) {
            Log.w(TAG, "addDisallowedApplication failed: ${e.message}")
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            builder.setMetered(false)
        }

        val pfd = builder.establish()
        if (pfd == null) {
            Log.e(TAG, "VpnService.Builder.establish() returned null")
            stopSelf()
            return
        }

        tunInterface = pfd
        FlyBridge.attachVpnService(this)
        registerNetworkWatcher()

        // Hand off the TUN file descriptor to the Go runtime / Mihomo core.
        FlyBridge.onTunReady(
            tunFd = pfd.fd,
            mtu = DEFAULT_MTU,
            addressCidr = "$TUN_ADDRESS/$TUN_PREFIX",
            dns = TUN_DNS,
            configPath = configPath
        )
    }

    private fun stopTunnel() {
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
        unregisterNetworkWatcher()
        FlyBridge.detachVpnService()
        try {
            tunInterface?.close()
        } catch (e: Exception) {
            Log.w(TAG, "close tunInterface: ${e.message}")
        } finally {
            tunInterface = null
        }
    }

    private fun registerNetworkWatcher() {
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                val caps = cm.getNetworkCapabilities(network)
                val type = when {
                    caps?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true -> "wifi"
                    caps?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true -> "cellular"
                    caps?.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) == true -> "ethernet"
                    else -> "other"
                }
                FlyBridge.onNetworkChanged(type)
            }
        }
        cm.registerDefaultNetworkCallback(cb)
        networkCallback = cb
    }

    private fun unregisterNetworkWatcher() {
        val cb = networkCallback ?: return
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
        try {
            cm?.unregisterNetworkCallback(cb)
        } catch (_: Exception) {
        }
        networkCallback = null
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
            "Fly VPN 连接状态",
            NotificationManager.IMPORTANCE_LOW
        ).apply {
            description = "显示 Fly 代理连接状态与快捷断开操作"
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

        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(this, CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this)
        }

        return builder
            .setContentTitle("Fly 正在保护网络连接")
            .setContentText("点击展开以快速断开代理")
            .setSmallIcon(android.R.drawable.ic_menu_compass)
            .setOngoing(true)
            .addAction(
                Notification.Action.Builder(
                    null,
                    "断开连接",
                    stopPending
                ).build()
            )
            .build()
    }
}
