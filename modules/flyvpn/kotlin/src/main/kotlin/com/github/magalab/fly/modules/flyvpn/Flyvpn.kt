package com.github.magalab.fly.modules.flyvpn

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.core.content.FileProvider
import com.google.zxing.integration.android.IntentIntegrator
import dev.mygo.PluginHost
import java.io.File
import java.security.KeyStore
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

fun makeVPN(): VPN = AndroidVPN()

private class AndroidVPN : VPN {

    private val mainHandler = Handler(Looper.getMainLooper())

    override fun nativeLibDir(): String {
        return PluginHost.context.applicationInfo.nativeLibraryDir
    }

    override fun dataDir(): String {
        return PluginHost.context.filesDir.absolutePath
    }

    override fun startTunnel(mtu: Int): Int {
        val ctx = PluginHost.context

        // 1. Ensure Android VPN permission is granted (prompts system dialog if needed).
        val prepareIntent = VpnService.prepare(ctx)
        if (prepareIntent != null) {
            val permFuture = CompletableFuture<Boolean>()
            mainHandler.post {
                try {
                    PluginHost.startForResult(prepareIntent) { resultCode, _ ->
                        permFuture.complete(resultCode == Activity.RESULT_OK)
                    }
                } catch (t: Throwable) {
                    permFuture.completeExceptionally(t)
                }
            }
            val granted = try {
                permFuture.get(60, TimeUnit.SECONDS)
            } catch (t: Throwable) {
                throw IllegalStateException("VPN permission request failed: ${t.message}", t)
            }
            if (!granted) {
                throw IllegalStateException("VPN permission denied by user")
            }
        }

        // 2. Start FlyVpnService and await the established TUN file descriptor.
        val fdFuture = CompletableFuture<Int>()
        FlyVpnService.pendingStart.getAndSet(fdFuture)?.cancel(true)

        val startIntent = Intent(ctx, FlyVpnService::class.java).apply {
            action = FlyVpnService.ACTION_START
            putExtra(FlyVpnService.EXTRA_MTU, if (mtu > 0) mtu else 9000)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            ctx.startForegroundService(startIntent)
        } else {
            ctx.startService(startIntent)
        }

        val fd = try {
            fdFuture.get(15, TimeUnit.SECONDS)
        } catch (t: Throwable) {
            FlyVpnService.pendingStart.compareAndSet(fdFuture, null)
            throw IllegalStateException("Failed to establish VPN tunnel: ${t.message}", t)
        }
        if (fd <= 0) {
            throw IllegalStateException("Invalid TUN fd: $fd")
        }
        return fd
    }

    override fun stopTunnel() {
        FlyVpnService.activeInstance?.stopTunnel()
        val ctx = PluginHost.context
        val stopIntent = Intent(ctx, FlyVpnService::class.java).apply {
            action = FlyVpnService.ACTION_STOP
        }
        try {
            ctx.startService(stopIntent)
        } catch (_: Throwable) {
            // Service may already be stopped.
        }
    }

    override fun isRunning(): Boolean {
        return FlyVpnService.activeFd > 0
    }

    override fun scanQRCode(): String {
        // 1. Request camera permission on main thread if not already granted.
        val permFuture = CompletableFuture<Boolean>()
        mainHandler.post {
            try {
                PluginHost.requestPermissions(arrayOf(Manifest.permission.CAMERA)) { granted ->
                    permFuture.complete(granted)
                }
            } catch (t: Throwable) {
                permFuture.completeExceptionally(t)
            }
        }
        val granted = try {
            permFuture.get(60, TimeUnit.SECONDS)
        } catch (t: Throwable) {
            throw IllegalStateException("Camera permission failed: ${t.message}", t)
        }
        if (!granted) {
            throw IllegalStateException("Camera permission denied")
        }

        // 2. Launch ZXing embedded QR scanner Activity.
        val scanFuture = CompletableFuture<String>()
        mainHandler.post {
            try {
                val act = PluginHost.activity
                if (act == null) {
                    scanFuture.complete("")
                    return@post
                }
                val scanIntent = IntentIntegrator(act)
                    .setDesiredBarcodeFormats(IntentIntegrator.QR_CODE)
                    .setPrompt("")
                    .setBeepEnabled(false)
                    .setOrientationLocked(false)
                    .createScanIntent()
                PluginHost.startForResult(scanIntent) { resultCode, data ->
                    if (resultCode != Activity.RESULT_OK || data == null) {
                        scanFuture.complete("")
                        return@startForResult
                    }
                    val parsed = IntentIntegrator.parseActivityResult(resultCode, data)
                    scanFuture.complete(parsed?.contents.orEmpty())
                }
            } catch (t: Throwable) {
                scanFuture.completeExceptionally(t)
            }
        }
        return try {
            scanFuture.get(120, TimeUnit.SECONDS)
        } catch (t: Throwable) {
            throw IllegalStateException("QR scan failed: ${t.message}", t)
        }
    }

    override fun installAPK(apkPath: String) {
        val ctx = PluginHost.context
        val file = File(apkPath)
        if (!file.exists()) {
            throw IllegalArgumentException("APK not found: $apkPath")
        }
        val uri = FileProvider.getUriForFile(ctx, "${ctx.packageName}.fly.fileprovider", file)
        val intent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        mainHandler.post {
            ctx.startActivity(intent)
        }
    }

    private fun getOrCreateAesKey(): SecretKey {
        val alias = "fly_secrets_aes_key"
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(alias, null) as? SecretKey)?.let { return it }

        val keyGen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        val spec = KeyGenParameterSpec.Builder(
            alias,
            KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
        )
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build()
        keyGen.init(spec)
        return keyGen.generateKey()
    }

    override fun saveSecret(key: String, value: String) {
        val prefs = PluginHost.context.getSharedPreferences("fly_secrets", Context.MODE_PRIVATE)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, getOrCreateAesKey())
        val iv = cipher.iv
        val ct = cipher.doFinal(value.toByteArray(Charsets.UTF_8))
        val combined = ByteArray(iv.size + ct.size)
        System.arraycopy(iv, 0, combined, 0, iv.size)
        System.arraycopy(ct, 0, combined, iv.size, ct.size)
        val encoded = Base64.encodeToString(combined, Base64.NO_WRAP)
        prefs.edit().putString(key, encoded).apply()
    }

    override fun loadSecret(key: String): String {
        val prefs = PluginHost.context.getSharedPreferences("fly_secrets", Context.MODE_PRIVATE)
        val encoded = prefs.getString(key, null) ?: return ""
        return try {
            val combined = Base64.decode(encoded, Base64.NO_WRAP)
            if (combined.size <= 12) return ""
            val iv = combined.copyOfRange(0, 12)
            val ct = combined.copyOfRange(12, combined.size)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, getOrCreateAesKey(), GCMParameterSpec(128, iv))
            String(cipher.doFinal(ct), Charsets.UTF_8)
        } catch (_: Throwable) {
            ""
        }
    }

    override fun deleteSecret(key: String) {
        val prefs = PluginHost.context.getSharedPreferences("fly_secrets", Context.MODE_PRIVATE)
        prefs.edit().remove(key).apply()
    }

    override fun setBypassApps(packagesCSV: String) {
        val prefs = PluginHost.context.getSharedPreferences(FlyVpnService.PREFS_NAME, Context.MODE_PRIVATE)
        prefs.edit().putString(FlyVpnService.KEY_BYPASS_APPS, packagesCSV).apply()
    }

    override fun listInstalledApps(): String {
        val ctx = PluginHost.context
        val pm = ctx.packageManager
        val intent = Intent(Intent.ACTION_MAIN).apply {
            addCategory(Intent.CATEGORY_LAUNCHER)
        }
        val activities = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            pm.queryIntentActivities(intent, PackageManager.ResolveInfoFlags.of(0))
        } else {
            @Suppress("DEPRECATION")
            pm.queryIntentActivities(intent, 0)
        }
        val seen = HashSet<String>()
        val items = ArrayList<Pair<String, String>>()
        for (ri in activities) {
            val pkg = ri.activityInfo?.packageName ?: continue
            if (pkg == ctx.packageName || !seen.add(pkg)) continue
            val label = try {
                ri.loadLabel(pm)?.toString()?.trim().orEmpty()
            } catch (_: Throwable) {
                ""
            }.ifEmpty { pkg }
            items.add(pkg to label)
        }
        items.sortBy { it.second.lowercase() }
        val sb = StringBuilder("[")
        for ((idx, pair) in items.withIndex()) {
            if (idx > 0) sb.append(',')
            sb.append("{\"package\":\"").append(escapeJson(pair.first))
                .append("\",\"label\":\"").append(escapeJson(pair.second))
                .append("\"}")
        }
        sb.append(']')
        return sb.toString()
    }

    private fun escapeJson(s: String): String {
        val out = StringBuilder(s.length)
        for (c in s) {
            when (c) {
                '\\' -> out.append("\\\\")
                '"' -> out.append("\\\"")
                '\n' -> out.append("\\n")
                '\r' -> out.append("\\r")
                '\t' -> out.append("\\t")
                else -> out.append(c)
            }
        }
        return out.toString()
    }
}

/** Dedicated FileProvider subclass avoiding Manifest Merger collision with dev.mygo's FileProvider. */
class FlyFileProvider : FileProvider()
