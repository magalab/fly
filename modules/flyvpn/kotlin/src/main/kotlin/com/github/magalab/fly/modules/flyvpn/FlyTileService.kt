package com.github.magalab.fly.modules.flyvpn

import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import androidx.annotation.RequiresApi

/**
 * Android Quick Settings Tile for one-tap Fly VPN toggle from the notification shade.
 */
@RequiresApi(Build.VERSION_CODES.N)
class FlyTileService : TileService() {

    companion object {
        fun requestSync(ctx: Context) {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.N) return
            try {
                requestListeningState(ctx, ComponentName(ctx, FlyTileService::class.java))
            } catch (_: Throwable) {
                // Ignore if tile has not been added by user.
            }
        }
    }

    override fun onStartListening() {
        super.onStartListening()
        updateTileState()
    }

    override fun onClick() {
        super.onClick()
        if (FlyVpnService.activeFd > 0) {
            // Stop VPN directly without opening the app.
            FlyVpnService.activeInstance?.stopTunnel()
            val stopIntent = Intent(this, FlyVpnService::class.java).apply {
                action = FlyVpnService.ACTION_STOP
            }
            try {
                startService(stopIntent)
            } catch (_: Throwable) {
            }
            updateTileState(false)
            return
        }

        // Launch Fly via fly://connect deep link so Go starts Mihomo + VPN cleanly.
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse("fly://connect")).apply {
            setPackage(packageName)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            val pi = PendingIntent.getActivity(
                this,
                42,
                intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )
            startActivityAndCollapse(pi)
        } else {
            @Suppress("DEPRECATION")
            startActivityAndCollapse(intent)
        }
    }

    private fun updateTileState(active: Boolean = FlyVpnService.activeFd > 0) {
        val tile = qsTile ?: return
        tile.state = if (active) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.label = "Fly"
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = if (active) "On" else "Off"
        }
        tile.updateTile()
    }
}
