package dev.myade.app

import org.json.JSONObject
import org.json.JSONArray
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.net.Proxy
import java.net.URL
import java.net.URLEncoder
import java.security.MessageDigest
import java.security.SecureRandom
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.Base64
import java.util.Locale
import javax.net.ssl.HttpsURLConnection
import javax.net.ssl.SSLContext
import javax.net.ssl.X509TrustManager

internal object PairCode {
    private const val prefix = "myade://pair/v1?code="
    private val valid = Regex("[A-Za-z0-9_-]{24}")

    class Offer(val value: String, val ip: String, val pin: ByteArray)

    fun parse(input: String, scanned: Boolean = false): Offer {
        val raw = if (scanned) {
            require(input.startsWith(prefix))
            input.removePrefix(prefix)
        } else input.filterNot { it.isWhitespace() }
        require(valid.matches(raw))
        val bytes = Base64.getUrlDecoder().decode(raw)
        val address = bytes.take(4).map { it.toInt() and 255 }
        require(address[0] == 10 || address[0] == 172 && address[1] in 16..31 ||
            address[0] == 192 && address[1] == 168)
        return Offer(raw, address.joinToString("."), bytes.copyOfRange(4, 14))
    }

    fun check() = String.format(Locale.ROOT, "%06d", SecureRandom().nextInt(1_000_000))
}

internal class Connection(
    val ip: String, val pin: ByteArray, val token: String, val remembered: Boolean,
    val desktop: String, val version: String,
    val sendEnabled: Boolean = false, val resolveEnabled: Boolean = false
) {
    init {
        require(pin.size == 32 && token.matches(Regex("[A-Za-z0-9_-]{43}")))
    }
}

internal data class Agent(val id: String, val name: String)
internal data class Project(val id: String, val name: String)
internal data class Chat(
    val id: String, val project: String, val agent: String, val title: String,
    val state: String, val stamp: String, val badge: String
)
internal data class Message(val role: String, val text: String)
internal data class Snapshot(val agents: List<Agent>, val projects: List<Project>, val chats: List<Chat>)

internal data class Choice(val id: String, val label: String)
internal data class Answers(val choices: List<String> = emptyList(), val text: String = "")
internal data class Pending(
    val id: String, val kind: String, val title: String, val details: String, val choices: List<Choice>,
    val freeText: Boolean, val multi: Boolean, val supported: Boolean
) {
    val actionable get() = supported && id.isNotEmpty() && title.isNotBlank() && when (kind) {
        "approval" -> details.isNotBlank() && choices.isEmpty() && !freeText && !multi
        "question" -> (freeText || choices.isNotEmpty()) &&
            choices.all { it.id.isNotEmpty() && it.label.isNotBlank() } &&
            choices.map { it.id }.distinct().size == choices.size
        else -> false
    }

    fun accepts(decision: String, answers: Answers?): Boolean {
        if (!actionable) return false
        if (kind == "approval") return decision in setOf("allow", "deny") && answers == null
        if (decision != "answer" || answers == null) return false
        val ids = answers.choices
        if (ids.size > 32 || ids.distinct().size != ids.size || ids.any { id -> choices.none { it.id == id } }) return false
        if (answers.text.isNotEmpty() && (!freeText || !validText(answers.text))) return false
        val n = ids.size + if (answers.text.isBlank()) 0 else 1
        return if(multi) n > 0 else n == 1
    }
}
internal data class ThreadView(val messages: List<Message>, val sendReady: Boolean, val pending: List<Pending>, val sendReason: String)

internal fun validText(value: String): Boolean = value.isNotBlank() &&
    value.codePointCount(0, value.length) <= 4000 &&
    value.none { it.isISOControl() && it !in "\r\n\t" } &&
    Charsets.UTF_8.newEncoder().canEncode(value)

internal fun validPrompt(value: String) = validText(value) && !value.trimStart().startsWith('/')

internal class Refused(val status: Int) : IOException()
internal class PinMismatch : CertificateException()

// The printed code pins the first 80 bits of a specific DER leaf. After approval
// the full SHA-256 digest is required. Never change global trust or follow redirects.
internal class LeafTrust(private val expected: ByteArray) : X509TrustManager {
    init { require(expected.size == 10 || expected.size == 32) }

    fun check(cert: X509Certificate): ByteArray {
        cert.checkValidity()
        val digest = MessageDigest.getInstance("SHA-256").digest(cert.encoded)
        if (!MessageDigest.isEqual(expected, digest.copyOf(expected.size))) throw PinMismatch()
        return digest
    }
    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) =
        throw CertificateException()
    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {
        check(chain.firstOrNull() ?: throw CertificateException())
    }
    override fun getAcceptedIssuers() = emptyArray<X509Certificate>()
}

internal class Wire {
    @Volatile private var active: HttpsURLConnection? = null
    @Volatile private var cancelled = false
    fun cancel() {
        cancelled = true
        active?.disconnect()
    }

    private fun request(
        ip: String, pin: ByteArray, path: String, token: String? = null, body: JSONObject? = null
    ): Pair<JSONObject, ByteArray> {
        val trust = LeafTrust(pin)
        val ssl = SSLContext.getInstance("TLS").apply { init(null, arrayOf(trust), null) }
        val uri = URL("https://$ip:47826/v1/$path")
        val conn = uri.openConnection(Proxy.NO_PROXY) as HttpsURLConnection
        active = conn
        try {
            if (cancelled) throw IOException()
            conn.sslSocketFactory = ssl.socketFactory
            conn.hostnameVerifier = javax.net.ssl.HostnameVerifier { host, session ->
                host == ip && runCatching { trust.check(session.peerCertificates[0] as X509Certificate) }.isSuccess
            }
            conn.useCaches = false
            conn.instanceFollowRedirects = false
            conn.connectTimeout = 5000
            conn.readTimeout = if (path == "pair") 70_000 else 7000
            conn.requestMethod = if (path == "snapshot" || path.startsWith("chat?")) "GET" else "POST"
            conn.setRequestProperty("Connection", "close")
            conn.setRequestProperty("Accept", "application/json")
            if (token != null) conn.setRequestProperty("Authorization", "Bearer $token")
            if (body != null) {
                val data = body.toString().toByteArray()
                conn.setRequestProperty("Content-Type", "application/json; charset=utf-8")
                conn.doOutput = true
                conn.setFixedLengthStreamingMode(data.size)
                conn.outputStream.use { it.write(data) }
            }
            val status = conn.responseCode
            if (status != 200) throw Refused(status)
            val fullPin = trust.check(conn.serverCertificates[0] as X509Certificate)
            val bytes = ByteArrayOutputStream()
            conn.inputStream.use { stream ->
                val buffer = ByteArray(8192)
                while (true) {
                    val n = stream.read(buffer)
                    if (n < 0) break
                    if (bytes.size() + n > 2 * 1024 * 1024) throw IOException()
                    bytes.write(buffer, 0, n)
                }
            }
            return JSONObject(bytes.toString("UTF-8")) to fullPin
        } finally {
            active = null
            conn.disconnect()
        }
    }

    fun pair(offer: PairCode.Offer, name: String, check: String): Connection {
        val body = JSONObject().put("code", offer.value).put("name", name.take(48)).put("check", check)
        val (response, pin) = request(offer.ip, offer.pin, "pair", body = body)
        return Connection(offer.ip, pin, response.getString("token"), response.getBoolean("remember"),
            response.getString("desktop"), response.optString("version"))
    }

    fun ping(c: Connection): Connection {
        val r = request(c.ip, c.pin, "ping", c.token).first
        return Connection(c.ip, c.pin, c.token, c.remembered && r.getBoolean("remember"),
            r.getString("desktop"), r.optString("version"),
            r.opt("sendEnabled") == true, r.opt("resolveEnabled") == true)
    }

    fun disconnect(c: Connection) { request(c.ip, c.pin, "disconnect", c.token) }

    fun snapshot(c: Connection): Snapshot {
        val r = request(c.ip, c.pin, "snapshot", c.token).first
        return Snapshot(
            r.items("agents") { Agent(it.getString("id"), it.getString("name")) },
            r.items("projects") { Project(it.getString("id"), it.getString("name")) },
            r.items("chats") { Chat(it.getString("id"), it.getString("project"),
                it.optString("agent"), it.optString("title").ifBlank { "新会话" },
                it.optString("state", "idle"), it.optString("stamp"), it.optString("badge")) }
        )
    }

    fun readChat(c: Connection, id: String): ThreadView {
        val encoded = URLEncoder.encode(id, "UTF-8")
        return parseChat(request(c.ip, c.pin, "chat?id=$encoded", c.token).first, c.resolveEnabled)
    }

    internal fun parseChat(r: JSONObject, resolveEnabled: Boolean): ThreadView {
        val messages = r.items("messages") { Message(it.getString("role"), it.getString("text")) }
            .filter { it.role == "user" || it.role == "assistant" }.takeLast(30)
        val pending = if (!resolveEnabled) emptyList() else r.items("pending") { p ->
            Pending(p.optString("id"), p.optString("kind"), p.optString("title"), p.optString("details"),
                p.items("choices") { Choice(it.getString("id"), it.getString("label")) },
                p.opt("freeText") == true, p.opt("multi") == true, p.opt("supported") == true)
        }
        require(pending.distinctBy { it.id }.size == pending.size)
        return ThreadView(messages, r.opt("sendReady") == true && pending.isEmpty(), pending, r.optString("sendReason"))
    }

    fun send(c: Connection, chatId: String, text: String, requestId: String) {
        require(c.sendEnabled && validPrompt(text))
        val body = JSONObject().put("id", chatId).put("text", text.trim()).put("requestId", requestId)
        accepted(c, "chat/send", body)
    }

    fun resolve(c: Connection, chatId: String, pending: Pending, decision: String,
                answers: Answers?, requestId: String) {
        require(c.resolveEnabled && pending.accepts(decision, answers))
        val body = JSONObject().put("id", chatId).put("requestId", requestId)
            .put("actionId", pending.id).put("decision", decision)
        if (answers != null) body.put("answers", JSONObject()
            .put("choices", JSONArray(answers.choices)).put("text", answers.text))
        accepted(c, "chat/resolve", body)
    }

    private fun accepted(c: Connection, path: String, body: JSONObject) {
        if (request(c.ip, c.pin, path, c.token, body).first.opt("accepted") != true) throw IOException()
    }

    private fun <T> JSONObject.items(key: String, make: (JSONObject) -> T): List<T> {
        val array = optJSONArray(key) ?: return emptyList()
        return List(array.length()) { make(array.getJSONObject(it)) }
    }
}
