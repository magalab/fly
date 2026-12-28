package tech.lury.fly.bridge

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.util.Log
import tech.lury.fly.vpn.FlyVpnService
import java.lang.ref.WeakReference

/**
 * Kotlin <-> Go bridge contract for Fly Android (tech.lury.fly).
 *
 * Bridges:
 * - VPN permission preparation (VpnService.prepare) & service lifecycle.
 * - TUN file descriptor handoff and socket protection (VpnService.protect).
 * - Network change events (Wi-Fi <-> 5G handoff).
 */
object FlyBridge {
    private const val TAG = "FlyBridge"
    const val VPN_PERMISSION_REQUEST_CODE = 0xF101

    private var vpnServiceRef: WeakReference<FlyVpnService>? = null

    interface GoCallbacks {
        fun onTunReady(tunFd: Int, mtu: Int, addressCidr: String, dns: String, configPath: String)
        fun onNetworkChanged(networkType: String)
        fun onVpnStopped()
    }

    @Volatile
    private var callbacks: GoCallbacks? = null

    fun setGoCallbacks(cb: GoCallbacks?) {
        callbacks = cb
    }

    fun attachVpnService(service: FlyVpnService) {
        vpnServiceRef = WeakReference(service)
    }

    fun detachVpnService() {
        vpnServiceRef = null
        callbacks?.onVpnStopped()
    }

    /**
     * Checks VpnService permission. If already granted, starts FlyVpnService immediately
     * and returns true; otherwise launches the system consent dialog and returns false.
     */
    fun requestPermissionAndStart(activity: Activity, configPath: String): Boolean {
        val prepareIntent = VpnService.prepare(activity)
        if (prepareIntent != null) {
            activity.startActivityForResult(prepareIntent, VPN_PERMISSION_REQUEST_CODE)
            return false
        }
        startVpnService(activity, configPath)
        return true
    }

    fun startVpnService(context: Context, configPath: String) {
        val intent = Intent(context, FlyVpnService::class.java).apply {
            action = FlyVpnService.ACTION_START
            putExtra(FlyVpnService.EXTRA_CONFIG_PATH, configPath)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            context.startForegroundService(intent)
        } else {
            context.startService(intent)
        }
    }

    fun stopVpnService(context: Context) {
        val intent = Intent(context, FlyVpnService::class.java).apply {
            action = FlyVpnService.ACTION_STOP
        }
        context.startService(intent)
    }

    /**
     * Called from Go/Mihomo to mark outbound sockets as bypassing the VPN TUN interface.
     */
    fun protectSocket(fd: Int): Boolean {
        val svc = vpnServiceRef?.get() ?: return false
        return svc.protect(fd)
    }

    internal fun onTunReady(tunFd: Int, mtu: Int, addressCidr: String, dns: String, configPath: String) {
        Log.i(TAG, "TUN ready: fd=$tunFd mtu=$mtu addr=$addressCidr")
        callbacks?.onTunReady(tunFd, mtu, addressCidr, dns, configPath)
    }

    internal fun onNetworkChanged(networkType: String) {
        Log.i(TAG, "Network changed: $networkType")
        callbacks?.onNetworkChanged(networkType)
    }
}
