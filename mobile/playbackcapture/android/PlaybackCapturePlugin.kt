package dev.mygo

import android.Manifest
import android.app.Activity
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioPlaybackCaptureConfiguration
import android.media.AudioRecord
import android.media.projection.MediaProjection
import android.media.projection.MediaProjectionManager
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.util.Base64
import org.json.JSONObject
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.abs

private const val PC_PLUGIN_ID = "playbackcapture"
private const val PC_CHANNEL_ID = "soryvu_playback_capture"
private const val PC_NOTIF_ID = 2107
private const val PC_ACTION_STOP = "dev.mygo.playbackcapture.STOP"
private const val PC_ACTION_OPEN = "dev.mygo.playbackcapture.OPEN"
private const val PC_SAMPLE_RATE = 48000
private const val PC_CHANNELS = 2
private const val PC_FRAMES_PER_BLOCK = 480 // 10 ms at 48 kHz
private const val PC_BLOCK_BYTES = PC_FRAMES_PER_BLOCK * PC_CHANNELS * 2 // 1,920 bytes
private const val PC_MAX_WAKELOCK_MS = 6L * 60L * 60L * 1000L // 6 hour safety cap

private fun pcEmitState(session: String, state: String, reason: String = "") {
    val obj = JSONObject()
        .put("session", session)
        .put("state", state)
    if (reason.isNotEmpty()) obj.put("reason", reason)
    PluginHost.emit(PC_PLUGIN_ID, "state", obj)
}

class PlaybackCapturePlugin : MyGoPlugin {
    companion object {
        @Volatile internal var instance: PlaybackCapturePlugin? = null
    }

    init {
        instance = this
    }

    private val main = Handler(Looper.getMainLooper())
    private val control = Executors.newSingleThreadExecutor { r -> Thread(r, "soryvu-pc-ctrl") }
    private val stateLock = Any()
    private val stopping = AtomicBoolean(false)

    @Volatile private var activeSession: String? = null
    @Volatile private var starting = false
    @Volatile private var pendingSession: String? = null

    private fun cancelled(sid: String, reply: PluginReply): Boolean {
        if (pendingSession == sid) return false
        synchronized(stateLock) { starting = false }
        reply.failure(PluginFailure("Cancelled", "Siaran dibatalkan"))
        return true
    }
    @Volatile private var projection: MediaProjection? = null
    @Volatile private var projectionCb: MediaProjection.Callback? = null
    @Volatile private var recorder: AudioRecord? = null
    @Volatile private var worker: Thread? = null
    @Volatile private var wifiLock: WifiManager.WifiLock? = null
    @Volatile private var wakeLock: PowerManager.WakeLock? = null

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "isSupported" -> reply.success(JSONObject().put("supported", Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q))
            "start" -> startCapture(args.getString("session"), reply)
            "stop" -> {
                val sid = args.optString("session", "")
                control.execute {
                    stopLocked(sid, "stopped")
                    reply.success(null)
                }
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    internal fun stopFromNotification() {
        control.execute { stopLocked("", "notification") }
    }

    private fun startCapture(sid: String, reply: PluginReply) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
            reply.failure(PluginFailure("Unsupported", "Audio playback capture requires Android 10 (API 29+)"))
            return
        }
        synchronized(stateLock) {
            if (starting || activeSession != null) {
                reply.failure(PluginFailure("Busy", "Capture session already active"))
                return
            }
            pendingSession = sid
            starting = true
        }
        val act = PluginHost.activity
        if (act == null) {
            synchronized(stateLock) { starting = false }
            reply.failure(PluginFailure("NoActivity", "Open Soryvu before starting broadcast"))
            return
        }
        val perms = mutableListOf<String>()
        if (PluginHost.context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            perms.add(Manifest.permission.RECORD_AUDIO)
        }
        if (Build.VERSION.SDK_INT >= 33 &&
            PluginHost.context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            perms.add(Manifest.permission.POST_NOTIFICATIONS)
        }
        if (perms.isEmpty()) {
            requestProjection(sid, reply)
            return
        }
        PluginHost.requestPermissions(perms.toTypedArray()) {
            // RECORD_AUDIO is mandatory; POST_NOTIFICATIONS is best-effort.
            if (PluginHost.context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
                synchronized(stateLock) { starting = false }
                reply.failure(PluginFailure("PermissionDenied", "RECORD_AUDIO permission denied"))
            } else {
                requestProjection(sid, reply)
            }
        }
    }

    private fun requestProjection(sid: String, reply: PluginReply) {
        if (cancelled(sid, reply)) return
        val mgr = PluginHost.context.getSystemService(Context.MEDIA_PROJECTION_SERVICE) as MediaProjectionManager
        val intent = try {
            mgr.createScreenCaptureIntent()
        } catch (e: Exception) {
            synchronized(stateLock) { starting = false }
            reply.failure(PluginFailure("StartFailed", e.message ?: "Cannot create capture consent intent"))
            return
        }
        try {
            PluginHost.startForResult(intent) { resultCode, data ->
                if (resultCode != Activity.RESULT_OK || data == null) {
                    synchronized(stateLock) { starting = false }
                    reply.failure(PluginFailure("Cancelled", "MediaProjection consent cancelled or denied"))
                    return@startForResult
                }
                // Android 14+ requires the mediaProjection foreground service to be
                // active BEFORE calling getMediaProjection().
                if (cancelled(sid, reply)) return@startForResult
                val failed = {
                    synchronized(stateLock) { starting = false }
                    reply.failure(PluginFailure("StartFailed", "Layanan siaran tidak dapat dimulai"))
                }
                try {
                    PlaybackCaptureService.start(PluginHost.context, buildNotification(), failed) {
                        control.execute { beginWithProjection(sid, mgr, resultCode, data, reply) }
                    }
                } catch (_: Exception) {
                    PlaybackCaptureService.stop(PluginHost.context)
                    failed()
                }
            }
        } catch (e: Exception) {
            synchronized(stateLock) { starting = false }
            reply.failure(PluginFailure("StartFailed", e.message ?: "Cannot start consent dialog"))
        }
    }

    private fun beginWithProjection(
        sid: String,
        mgr: MediaProjectionManager,
        resultCode: Int,
        data: Intent,
        reply: PluginReply,
    ) {
        if (cancelled(sid, reply)) {
            main.post { PlaybackCaptureService.stop(PluginHost.context) }
            return
        }
        var proj: MediaProjection? = null
        var rec: AudioRecord? = null
        try {
            val mp = mgr.getMediaProjection(resultCode, data)
                ?: throw IllegalStateException("MediaProjection returned null")
            proj = mp

            val cb = object : MediaProjection.Callback() {
                override fun onStop() {
                    control.execute { stopLocked(sid, "revoked") }
                }
            }
            mp.registerCallback(cb, main)
            projectionCb = cb

            val config = AudioPlaybackCaptureConfiguration.Builder(mp)
                .addMatchingUsage(AudioAttributes.USAGE_MEDIA)
                .addMatchingUsage(AudioAttributes.USAGE_GAME)
                .addMatchingUsage(AudioAttributes.USAGE_UNKNOWN)
                .excludeUid(PluginHost.context.applicationInfo.uid)
                .build()

            val fmt = AudioFormat.Builder()
                .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                .setSampleRate(PC_SAMPLE_RATE)
                .setChannelMask(AudioFormat.CHANNEL_IN_STEREO)
                .build()

            val minBuf = AudioRecord.getMinBufferSize(
                PC_SAMPLE_RATE,
                AudioFormat.CHANNEL_IN_STEREO,
                AudioFormat.ENCODING_PCM_16BIT,
            )
            if (minBuf <= 0) {
                throw IllegalStateException("Unsupported PCM16 stereo 48kHz AudioRecord format")
            }
            val bufBytes = maxOf(minBuf * 2, PC_BLOCK_BYTES * 8)

            val created = AudioRecord.Builder()
                .setAudioFormat(fmt)
                .setBufferSizeInBytes(bufBytes)
                .setAudioPlaybackCaptureConfig(config)
                .build()
            rec = created
            if (created.state != AudioRecord.STATE_INITIALIZED) {
                throw IllegalStateException("AudioRecord failed to initialize")
            }

            acquireLocks()
            stopping.set(false)
            synchronized(stateLock) {
                projection = mp
                recorder = created
                activeSession = sid
                starting = false
            }

            created.startRecording()
            if (created.recordingState != AudioRecord.RECORDSTATE_RECORDING) {
                stopLocked(sid, "error")
                reply.failure(PluginFailure("StartFailed", "AudioRecord did not enter recording state"))
                return
            }

            val t = Thread({
                try {
                    readLoop(sid, created)
                } catch (_: Exception) {
                    // AudioRecord and the event bridge may fail during route changes.
                } finally {
                    control.execute { stopLocked(sid, "readError") }
                }
            }, "soryvu-pc-read")
            worker = t
            t.start()
            pcEmitState(sid, "running", "")
            reply.success(JSONObject().put("session", sid).put("sampleRate", PC_SAMPLE_RATE).put("channels", PC_CHANNELS))
        } catch (e: Exception) {
            if (activeSession == sid) {
                stopLocked(sid, "error")
                reply.failure(PluginFailure("StartFailed", "AudioRecord gagal dimulai"))
                return
            }
            try { rec?.release() } catch (_: Exception) {}
            try {
                projectionCb?.let { proj?.unregisterCallback(it) }
                proj?.stop()
            } catch (_: Exception) {}
            projectionCb = null
            releaseLocks()
            main.post { PlaybackCaptureService.stop(PluginHost.context) }
            synchronized(stateLock) {
                starting = false
                if (activeSession == sid) activeSession = null
            }
            reply.failure(PluginFailure("StartFailed", e.message ?: "Playback capture failed"))
        }
    }

    private fun readLoop(sid: String, rec: AudioRecord) {
        val block = ByteArray(PC_BLOCK_BYTES)
        var filled = 0
        var seq = 0L
        var totalSamples = 0L
        while (!stopping.get() && activeSession == sid) {
            val need = PC_BLOCK_BYTES - filled
            val n = rec.read(block, filled, need, AudioRecord.READ_BLOCKING)
            if (n <= 0 || activeSession != sid) return
            filled += n
            if (filled < PC_BLOCK_BYTES) continue
            filled = 0
            val readEndMs = System.currentTimeMillis()

            var hasSignal = false
            var i = 0
            while (i + 1 < PC_BLOCK_BYTES) {
                val lo = block[i].toInt() and 0xFF
                val hi = block[i + 1].toInt()
                val sample = ((hi shl 8) or lo).toShort().toInt()
                if (abs(sample) > 24) {
                    hasSignal = true
                    break
                }
                i += 2
            }

            seq++
            totalSamples += PC_FRAMES_PER_BLOCK
            val payload = JSONObject()
                .put("session", sid)
                .put("seq", seq)
                .put("samples", totalSamples)
                .put("readEndMs", readEndMs)
                .put("signal", hasSignal)
                .put("pcm", Base64.encodeToString(block, Base64.NO_WRAP))
            PluginHost.emit(PC_PLUGIN_ID, "chunk", payload)
        }
    }

    private fun stopLocked(expectedSession: String, reason: String) {
        val sid: String?
        val rec: AudioRecord?
        val proj: MediaProjection?
        val cb: MediaProjection.Callback?
        val t: Thread?
        synchronized(stateLock) {
            val cur = activeSession
            if (cur == null) {
                if (starting && (expectedSession.isEmpty() || expectedSession == pendingSession)) {
                    pendingSession = null
                }
                return
            }
            if (expectedSession.isNotEmpty() && cur != expectedSession) {
                return
            }
            sid = cur
            activeSession = null
            starting = false
            stopping.set(true)
            rec = recorder
            recorder = null
            proj = projection
            projection = null
            cb = projectionCb
            projectionCb = null
            t = worker
            worker = null
        }
        try { rec?.stop() } catch (_: Exception) {}
        try { t?.join(800) } catch (_: Exception) {}
        try { rec?.release() } catch (_: Exception) {}
        try { if (cb != null) proj?.unregisterCallback(cb) } catch (_: Exception) {}
        try { proj?.stop() } catch (_: Exception) {}
        releaseLocks()
        main.post { PlaybackCaptureService.stop(PluginHost.context) }
        if (sid != null) {
            pcEmitState(sid, "stopped", reason)
        }
    }

    private fun acquireLocks() {
        try {
            val wm = PluginHost.context.applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager
            val mode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                WifiManager.WIFI_MODE_FULL_LOW_LATENCY
            } else {
                @Suppress("DEPRECATION")
                WifiManager.WIFI_MODE_FULL_HIGH_PERF
            }
            val wl = wm.createWifiLock(mode, "Soryvu:PlaybackCapture").apply {
                setReferenceCounted(false)
                acquire()
            }
            wifiLock = wl
        } catch (_: Exception) {}
        try {
            val pm = PluginHost.context.getSystemService(Context.POWER_SERVICE) as PowerManager
            val pwl = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "Soryvu:PlaybackCapture").apply {
                setReferenceCounted(false)
                acquire(PC_MAX_WAKELOCK_MS)
            }
            wakeLock = pwl
        } catch (_: Exception) {}
    }

    private fun releaseLocks() {
        try {
            wifiLock?.let { if (it.isHeld) it.release() }
        } catch (_: Exception) {}
        wifiLock = null
        try {
            wakeLock?.let { if (it.isHeld) it.release() }
        } catch (_: Exception) {}
        wakeLock = null
    }

    private fun buildNotification(): Notification {
        val ctx = PluginHost.context
        val nm = ctx.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val ch = NotificationChannel(
            PC_CHANNEL_ID,
            "Siaran Audio HP",
            NotificationManager.IMPORTANCE_LOW,
        ).apply {
            description = "Menampilkan status siaran audio HP Soryvu"
            setShowBadge(false)
        }
        nm.createNotificationChannel(ch)

        val open = Intent(ctx, MyGoActivity::class.java).apply {
            action = PC_ACTION_OPEN
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val openPI = PendingIntent.getActivity(ctx, 1, open, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)

        val stop = Intent(ctx, PlaybackCaptureAction::class.java).apply { action = PC_ACTION_STOP }
        val stopPI = PendingIntent.getBroadcast(ctx, 2, stop, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)

        return Notification.Builder(ctx, PC_CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_sys_headset)
            .setContentTitle("Soryvu · Siaran Audio HP")
            .setContentText("Menyiarkan audio aplikasi ke speaker LAN")
            .setContentIntent(openPI)
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null, "Hentikan siaran", stopPI).build())
            .build()
    }
}

class PlaybackCaptureAction : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action == PC_ACTION_STOP) {
            PlaybackCapturePlugin.instance?.stopFromNotification()
        }
    }
}

class PlaybackCaptureService : Service() {
    companion object {
        private var active: PlaybackCaptureService? = null
        private var pendingNotice: Notification? = null
        private var onPromoted: (() -> Unit)? = null

        private var onFailure: (() -> Unit)? = null

        fun start(context: Context, notice: Notification, failed: () -> Unit, promoted: () -> Unit) {
            onFailure = failed
            pendingNotice = notice
            onPromoted = promoted
            val svc = active
            if (svc != null) {
                svc.promote(notice)
            } else {
                context.startForegroundService(Intent(context, PlaybackCaptureService::class.java))
            }
        }

        fun stop(context: Context) {
            pendingNotice = null
            onFailure = null
            onPromoted = null
            val svc = active
            if (svc != null) {
                svc.stopForeground(STOP_FOREGROUND_REMOVE)
                active = null
                svc.stopSelf()
            } else {
                context.stopService(Intent(context, PlaybackCaptureService::class.java))
            }
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        active = this
        val notice = pendingNotice
        if (notice == null) {
            stopSelf(startId)
            return START_NOT_STICKY
        }
        try {
            promote(notice)
        } catch (_: Exception) {
            val failed = onFailure
            stop(this)
            failed?.invoke()
        }
        return START_NOT_STICKY
    }

    private fun promote(notice: Notification) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(PC_NOTIF_ID, notice, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION)
        } else {
            startForeground(PC_NOTIF_ID, notice)
        }
        onFailure = null
        val cb = onPromoted
        onPromoted = null
        cb?.invoke()
    }

    override fun onDestroy() {
        if (active === this) {
            active = null
            PlaybackCapturePlugin.instance?.stopFromNotification()
        }
        super.onDestroy()
    }
}
