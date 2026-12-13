package dev.myade.app

import android.content.Context
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import org.json.JSONObject
import java.security.KeyStore
import java.util.Base64
import java.util.concurrent.Executors
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import javax.net.ssl.SSLException

// Only remembered sessions touch disk. Keep even the desktop name and address encrypted.
private class Vault(context: Context) {
    private val prefs = context.getSharedPreferences("private_connection", Context.MODE_PRIVATE)
    private val alias = "myade.lan.v1"

    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val existing = store.getKey(alias, null) as? SecretKey
        if (existing != null) return existing
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        generator.init(KeyGenParameterSpec.Builder(alias,
            KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build())
        return generator.generateKey()
    }

    fun save(c: Connection) {
        require(c.remembered)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, key())
        val data = JSONObject().put("ip", c.ip).put("token", c.token)
            .put("desktop", c.desktop).put("version", c.version)
            .put("pin", Base64.getEncoder().encodeToString(c.pin)).toString()
        check(cipher.iv.size == 12)
        val encrypted = cipher.iv + cipher.doFinal(data.toByteArray())
        check(prefs.edit().putString("session", Base64.getEncoder().encodeToString(encrypted)).commit())
    }

    fun restore(): Connection? {
        val raw = prefs.getString("session", null) ?: return null
        val data = Base64.getDecoder().decode(raw)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, data, 0, 12))
        val obj = JSONObject(String(cipher.doFinal(data, 12, data.size - 12), Charsets.UTF_8))
        return Connection(obj.getString("ip"), Base64.getDecoder().decode(obj.getString("pin")),
            obj.getString("token"), true, obj.getString("desktop"), obj.getString("version"))
    }

    fun clear() {
        prefs.edit().remove("session").commit()
    }
}

internal class ConnectionState(context: Context) {
    private val vault = Vault(context.applicationContext)
    private val worker = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())
    private var foreground = false
    private var epoch = 0
    private var busy = true
    private var wire: Wire? = null
    private val next = Runnable { refresh(false) }
    private var retry = 0
    private var loaded = false

    var listener: (() -> Unit)? = null
    var connected = false; private set
    var session: Connection? = null; private set
    var notice = ""; private set
    var check = ""; private set
    var snapshot: Snapshot? = null; private set
    var detail: Chat? = null; private set
    var messages: List<Message>? = null; private set
    var detailError = ""; private set
    var syncing = false; private set
    val ready get() = loaded && !busy

    init {
        worker.execute {
            val data = runCatching { vault.restore() }.onFailure { vault.clear() }
            main.post {
                session = data.getOrNull()
                if (data.isFailure) notice = "无法读取已保存的连接，请重新配对"
                loaded = true
                busy = false
                listener?.invoke()
                if (foreground && session != null) refresh(true)
            }
        }
    }

    fun resume() {
        foreground = true
        if (session != null) refresh(true)
    }

    fun pause() {
        foreground = false
        main.removeCallbacks(next)
        // Never retain chat bodies in a background screen or fetch them on resume.
        closeDetail()
    }

    fun dispose() {
        listener = null
        pause()
        invalidate()
        worker.shutdown()
    }

    private fun invalidate() {
        epoch++
        main.removeCallbacks(next)
        val old = wire
        wire = null
        if (old != null) Thread { old.cancel() }.start()
        busy = false
        syncing = false
        check = ""
    }

    private fun schedule() {
        main.removeCallbacks(next)
        if (foreground && session != null) {
            val delay = if (connected) 10_000L else listOf(3000L, 6000L, 12_000L, 24_000L, 30_000L)[retry.coerceAtMost(4)]
            main.postDelayed(next, delay)
            if (!connected) retry++
        }
    }

    private fun <T> run(one: (Wire) -> T, finish: (Result<T>) -> Unit) {
        busy = true
        main.removeCallbacks(next)
        val generation = epoch
        val client = Wire()
        wire = client
        worker.execute {
            val result = runCatching { one(client) }
            main.post {
                if (generation != epoch) {
                    // Approval can race a phone cancellation; never adopt a stale credential.
                    if (result.getOrNull() is Connection && !worker.isShutdown && session == null) {
                        val stale = result.getOrNull() as Connection
                        worker.execute { runCatching { Wire().disconnect(stale) } }
                    }
                    return@post
                }
                wire = null
                busy = false
                syncing = false
                finish(result)
                schedule()
            }
        }
    }

    fun pair(offer: PairCode.Offer) {
        if (!ready || session != null) return
        notice = ""
        val digits = PairCode.check()
        check = digits
        run({ it.pair(offer, Build.MODEL.takeIf { model -> model.isNotBlank() } ?: "Android", digits) }) { result ->
            check = ""
            result.onFailure { failure ->
                notice = when ((failure as? Refused)?.status) {
                    403 -> "配对未获授权或已过期，请重新打开电脑上的二维码"
                    409 -> "电脑正在处理其他连接，请稍后再试"
                    429 -> "配对次数过多，请稍后再试"
                    else -> if (failure is SSLException || failure is PinMismatch)
                        "无法核对电脑身份，请重新扫码" else "连接失败，请确认两端在同一局域网，且电脑已打开配对窗口"
                }
                listener?.invoke()
            }.onSuccess { connection ->
                session = connection
                connected = true
                retry = 0
                if (connection.remembered) {
                    worker.execute {
                        runCatching { vault.save(connection) }.onFailure {
                            vault.clear()
                            main.post {
                                if (session?.token == connection.token) {
                                    notice = "本机无法安全保存连接，应用关闭后需重新配对"
                                    listener?.invoke()
                                }
                            }
                        }
                    }
                }
                listener?.invoke()
                if (foreground) refresh(true)
            }
        }
        listener?.invoke()
    }

    fun cancelPair() {
        if (check.isEmpty()) return
        invalidate()
        notice = "已取消配对"
        listener?.invoke()
    }

    private fun clear() {
        connected = false
        session = null
        snapshot = null
        retry = 0
        closeDetail()
        worker.execute { vault.clear() }
    }

    fun disconnect() {
        val old = session ?: return
        invalidate()
        clear()
        notice = "正在退出连接…"
        run({ it.disconnect(old) }) { result ->
            notice = if (result.isSuccess || (result.exceptionOrNull() as? Refused)?.status == 401)
                "已退出连接" else "已在本机清除连接。电脑未确认退出，请在电脑设置里撤销授权"
            listener?.invoke()
        }
        listener?.invoke()
    }

    private fun offline(error: Throwable) {
        connected = false
        snapshot = null
        closeDetail()
        if ((error as? Refused)?.status == 401 || (error as? Refused)?.status == 403) {
            clear()
            notice = "连接已失效，请重新配对"
        } else if (error is SSLException || error is PinMismatch) {
            notice = "无法核对电脑身份，请检查电脑证书和系统时间，或退出后重新配对"
        } else {
            notice = "未连接，正在等待电脑上线。若电脑已撤销授权或地址变化，请退出后重新配对"
        }
    }

    fun refresh(manual: Boolean) {
        val current = session ?: return
        if (!foreground || busy) return
        val update = manual || !connected || snapshot == null
        syncing = update
        run({ client ->
            val ping = client.ping(current)
            ping to if (update) runCatching { client.snapshot(ping) } else null
        }) { result ->
            result.onFailure { offline(it); listener?.invoke() }.onSuccess { (ping, data) ->
                val notify = !connected || update || current.desktop != ping.desktop
                if (current.remembered && !ping.remembered) worker.execute { vault.clear() }
                session = ping
                retry = 0
                connected = true
                if (!notice.startsWith("本机无法")) notice = ""
                data?.onFailure {
                    if (it is Refused && it.status in listOf(401, 403)) offline(it)
                    else { snapshot = null; notice = "同步失败，请点击刷新重试" }
                }?.onSuccess { snapshot = it }
                if (notify) listener?.invoke()
            }
        }
        if (manual) listener?.invoke()
    }

    fun open(chat: Chat) {
        val c = session ?: return
        if (!connected || !foreground) return
        invalidate()
        detail = chat
        detailError = ""
        messages = null
        run({ it.chat(c, chat.id) }) { result ->
            if (detail?.id != chat.id || !foreground) return@run
            result.onSuccess { messages = it }.onFailure {
                if (it is Refused && it.status == 404) detailError = "该会话已不可用"
                else if (it is Refused && it.status in listOf(401, 403)) offline(it)
                else detailError = "暂时无法读取消息，请重试"
            }
            listener?.invoke()
        }
        listener?.invoke()
    }

    fun closeDetail() {
        detail = null
        messages = null
        detailError = ""
    }
}
