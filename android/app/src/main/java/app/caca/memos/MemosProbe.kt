package app.caca.memos

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Build
import android.util.Log
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.Call
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.EventListener
import okhttp3.Handshake
import okhttp3.HttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.io.PrintWriter
import java.io.StringWriter
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.URI
import java.security.cert.X509Certificate
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

enum class ProbeStatus {
    PASS,
    FAIL,
    SKIP,
}

data class ProbeItemResult(
    val name: String,
    val status: ProbeStatus,
    val detail: String,
    val durationMs: Long,
)

data class ProbeConfig(
    val serverUrl: String,
    val token: String,
    val username: String,
    val password: String,
    val publicOnly: Boolean = false,
)

class MemosProbe(
    private val context: Context,
    private val onLog: (String) -> Unit,
    private val onStepResult: (ProbeItemResult) -> Unit,
) {
    companion object {
        private const val TAG = "CacaProbe"
        private const val MAX_BODY_LOG_CHARS = 2400
    }

    private val timeFmt = SimpleDateFormat("HH:mm:ss.SSS", Locale.US)

    private fun log(msg: String) {
        val line = "[${timeFmt.format(Date())}] $msg"
        Log.i(TAG, msg)
        onLog(line)
    }

    private fun logSection(title: String) {
        log("════════════════════════════════════════════")
        log("▶ $title")
        log("════════════════════════════════════════════")
    }

    private fun maskSecret(secret: String): String {
        val s = secret.trim()
        if (s.isEmpty()) return "<empty>"
        if (s.length <= 10) return "***(${s.length} chars)"
        return "${s.take(6)}...${s.takeLast(4)} (${s.length} chars)"
    }

    private fun normalizeServerUrl(raw: String): String {
        var s = raw.trim()
        if (s.isEmpty()) return ""
        if (!s.startsWith("http://") && !s.startsWith("https://")) {
            s = if (s.startsWith("localhost") || s.startsWith("127.0.0.1")) {
                "http://$s"
            } else {
                "https://$s"
            }
        }
        return s.trimEnd('/')
    }

    private fun formatStackTrace(t: Throwable): String {
        val sw = StringWriter()
        t.printStackTrace(PrintWriter(sw))
        return sw.toString().lines().take(12).joinToString("\n")
    }

    private fun prettyBody(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return "<empty>"
        val formatted = try {
            when {
                trimmed.startsWith("{") -> JSONObject(trimmed).toString(2)
                trimmed.startsWith("[") -> JSONArray(trimmed).toString(2)
                else -> trimmed
            }
        } catch (_: Exception) {
            trimmed
        }
        return if (formatted.length > MAX_BODY_LOG_CHARS) {
            formatted.take(MAX_BODY_LOG_CHARS) + "\n... <truncated, total ${formatted.length} chars>"
        } else {
            formatted
        }
    }

    private class MemoryCookieJar(private val logFn: (String) -> Unit) : CookieJar {
        private val store = ConcurrentHashMap<String, MutableList<Cookie>>()

        override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
            if (cookies.isEmpty()) return
            val list = store.computeIfAbsent(url.host) { mutableListOf() }
            synchronized(list) {
                for (c in cookies) {
                    list.removeAll { it.name == c.name && it.path == c.path }
                    list.add(c)
                    logFn("  [Cookie SAVE] ${c.name} (domain=${c.domain}, path=${c.path}, secure=${c.secure}, httpOnly=${c.httpOnly})")
                }
            }
        }

        override fun loadForRequest(url: HttpUrl): List<Cookie> {
            val list = store[url.host] ?: return emptyList()
            val now = System.currentTimeMillis()
            synchronized(list) {
                val valid = list.filter { it.expiresAt > now && it.matches(url) }
                if (valid.isNotEmpty()) {
                    logFn("  [Cookie SEND] ${valid.joinToString(", ") { it.name }}")
                }
                return valid
            }
        }
    }

    private fun createVerboseEventListener(): EventListener {
        return object : EventListener() {
            private var callStartNs = 0L
            private var dnsStartNs = 0L
            private var connectStartNs = 0L
            private var tlsStartNs = 0L
            private var reqEndNs = 0L

            private fun msSince(startNs: Long): Long =
                if (startNs == 0L) 0L else (System.nanoTime() - startNs) / 1_000_000L

            override fun callStart(call: Call) {
                callStartNs = System.nanoTime()
                log("  [Net] callStart -> ${call.request().method} ${call.request().url}")
            }

            override fun dnsStart(call: Call, domainName: String) {
                dnsStartNs = System.nanoTime()
                log("  [DNS] resolving $domainName ...")
            }

            override fun dnsEnd(call: Call, domainName: String, inetAddressList: List<InetAddress>) {
                val ips = inetAddressList.joinToString(", ") { "${it.hostAddress}(${it.javaClass.simpleName})" }
                log("  [DNS] resolved in ${msSince(dnsStartNs)}ms -> [$ips]")
            }

            override fun connectStart(call: Call, inetSocketAddress: InetSocketAddress, proxy: Proxy) {
                connectStartNs = System.nanoTime()
                log("  [TCP] connecting to $inetSocketAddress via proxy=${proxy.type()}(${proxy.address() ?: "DIRECT"})")
            }

            override fun secureConnectStart(call: Call) {
                tlsStartNs = System.nanoTime()
                log("  [TLS] handshake start...")
            }

            override fun secureConnectEnd(call: Call, handshake: Handshake?) {
                val elapsed = msSince(tlsStartNs)
                if (handshake == null) {
                    log("  [TLS] handshake end in ${elapsed}ms (no handshake object)")
                    return
                }
                log("  [TLS] handshake OK in ${elapsed}ms | version=${handshake.tlsVersion} | cipher=${handshake.cipherSuite}")
                val peer = handshake.peerCertificates.firstOrNull() as? X509Certificate
                if (peer != null) {
                    val sans = runCatching {
                        peer.subjectAlternativeNames?.mapNotNull { it.getOrNull(1)?.toString() }?.take(6)
                    }.getOrNull().orEmpty()
                    log("  [TLS] cert subject=${peer.subjectX500Principal.name}")
                    log("  [TLS] cert issuer=${peer.issuerX500Principal.name}")
                    log("  [TLS] cert valid=${peer.notBefore} .. ${peer.notAfter} | SANs=$sans")
                }
            }

            override fun connectEnd(
                call: Call,
                inetSocketAddress: InetSocketAddress,
                proxy: Proxy,
                protocol: Protocol?,
            ) {
                log("  [TCP] connected in ${msSince(connectStartNs)}ms | protocol=${protocol ?: "unknown"}")
            }

            override fun connectFailed(
                call: Call,
                inetSocketAddress: InetSocketAddress,
                proxy: Proxy,
                protocol: Protocol?,
                ioe: IOException,
            ) {
                log("  [TCP] CONNECT FAILED after ${msSince(connectStartNs)}ms to $inetSocketAddress: ${ioe.javaClass.simpleName}: ${ioe.message}")
            }

            override fun requestHeadersEnd(call: Call, request: Request) {
                reqEndNs = System.nanoTime()
            }

            override fun responseHeadersStart(call: Call) {
                log("  [HTTP] TTFB=${msSince(reqEndNs)}ms (total ${msSince(callStartNs)}ms)")
            }

            override fun responseBodyEnd(call: Call, byteCount: Long) {
                log("  [HTTP] body read=${byteCount}B | total=${msSince(callStartNs)}ms")
            }

            override fun callFailed(call: Call, ioe: IOException) {
                log("  [Net] CALL FAILED after ${msSince(callStartNs)}ms: ${ioe.javaClass.simpleName}: ${ioe.message}")
            }
        }
    }

    private fun logEnvironmentInfo(baseUrl: String) {
        logSection("0. Device & Network Environment")
        log("App: app.caca.memos v${BuildConfig.VERSION_NAME} (code=${BuildConfig.VERSION_CODE})")
        log("Device: ${Build.MANUFACTURER} ${Build.MODEL} | Android ${Build.VERSION.RELEASE} (SDK ${Build.VERSION.SDK_INT})")
        log("Target Base URL: $baseUrl")

        val httpProxy = System.getProperty("http.proxyHost")
        val httpPort = System.getProperty("http.proxyPort")
        val httpsProxy = System.getProperty("https.proxyHost")
        val httpsPort = System.getProperty("https.proxyPort")
        log("JVM Proxy: http=${httpProxy ?: "none"}:${httpPort ?: "-"} | https=${httpsProxy ?: "none"}:${httpsPort ?: "-"}")

        try {
            val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
            val net = cm?.activeNetwork
            val caps = if (net != null) cm.getNetworkCapabilities(net) else null
            val lp = if (net != null) cm.getLinkProperties(net) else null
            if (caps == null) {
                log("Active Network: NONE (no active network capabilities)")
            } else {
                val transports = buildList {
                    if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) add("WIFI")
                    if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) add("CELLULAR")
                    if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) add("VPN")
                    if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) add("ETHERNET")
                }
                val validated = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                val internet = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                log("Active Network: transports=$transports | internet=$internet | validated=$validated")
                if (lp != null) {
                    val dnsServers = lp.dnsServers.joinToString(", ") { it.hostAddress ?: "?" }
                    val privateDns = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                        "privateDns=${lp.isPrivateDnsActive}(${lp.privateDnsServerName ?: "auto"})"
                    } else {
                        "privateDns=n/a"
                    }
                    log("Link: iface=${lp.interfaceName} | dns=[$dnsServers] | $privateDns | proxy=${lp.httpProxy ?: "none"}")
                }
            }
        } catch (e: Exception) {
            log("Network inspection warning: ${e.javaClass.simpleName}: ${e.message}")
        }
    }

    private fun runDnsCheck(baseUrl: String): ProbeItemResult {
        logSection("1. Direct DNS Lookup")
        val start = System.nanoTime()
        return try {
            val host = URI(baseUrl).host ?: throw IllegalArgumentException("Invalid URL host: $baseUrl")
            log("Resolving host via InetAddress.getAllByName($host)...")
            val addrs = InetAddress.getAllByName(host)
            val ms = (System.nanoTime() - start) / 1_000_000L
            for ((idx, addr) in addrs.withIndex()) {
                log("  [$idx] ${addr.hostAddress} (${addr.javaClass.simpleName}, canonical=${addr.canonicalHostName})")
            }
            ProbeItemResult("DNS", ProbeStatus.PASS, "${addrs.size} IPs (${ms}ms)", ms)
        } catch (e: Exception) {
            val ms = (System.nanoTime() - start) / 1_000_000L
            log("DNS FAILED (${ms}ms): ${e.javaClass.simpleName}: ${e.message}")
            log(formatStackTrace(e))
            ProbeItemResult("DNS", ProbeStatus.FAIL, e.message ?: e.javaClass.simpleName, ms)
        }
    }

    private data class HttpCallOutput(
        val ok: Boolean,
        val statusCode: Int,
        val body: String,
        val durationMs: Long,
        val error: String?,
    )

    private fun executeRequest(
        client: OkHttpClient,
        method: String,
        fullUrl: String,
        bearerToken: String?,
        jsonBody: String? = null,
        extraHeaders: Map<String, String> = emptyMap(),
    ): HttpCallOutput {
        val start = System.nanoTime()
        val reqBuilder = Request.Builder()
            .url(fullUrl)
            .header("Accept", "application/json")
            .header("User-Agent", "Caca-Android-Probe/${BuildConfig.VERSION_NAME}")

        if (!bearerToken.isNullOrBlank()) {
            reqBuilder.header("Authorization", "Bearer ${bearerToken.trim()}")
        }
        for ((k, v) in extraHeaders) {
            reqBuilder.header(k, v)
        }

        val mediaType = "application/json; charset=utf-8".toMediaType()
        when (method) {
            "POST" -> reqBuilder.post((jsonBody ?: "{}").toRequestBody(mediaType))
            else -> reqBuilder.get()
        }

        val req = reqBuilder.build()
        log("→ $method $fullUrl")
        for (i in 0 until req.headers.size) {
            val name = req.headers.name(i)
            val rawVal = req.headers.value(i)
            val shown = if (name.equals("Authorization", ignoreCase = true)) {
                "Bearer ${maskSecret(rawVal.removePrefix("Bearer "))}"
            } else {
                rawVal
            }
            log("  Req-Header: $name: $shown")
        }

        return try {
            client.newCall(req).execute().use { resp ->
                val ms = (System.nanoTime() - start) / 1_000_000L
                logRedirectChain(resp)
                val bodyStr = resp.body?.string().orEmpty()
                log("← HTTP ${resp.code} ${resp.message} | protocol=${resp.protocol} | ${ms}ms | body=${bodyStr.length} chars")
                for (i in 0 until resp.headers.size) {
                    val name = resp.headers.name(i)
                    val value = if (name.equals("Set-Cookie", ignoreCase = true)) {
                        resp.headers.value(i).substringBefore(";") + "; <redacted>"
                    } else {
                        resp.headers.value(i)
                    }
                    log("  Resp-Header: $name: $value")
                }
                log("  Resp-Body:\n${prettyBody(bodyStr)}")
                HttpCallOutput(
                    ok = resp.isSuccessful,
                    statusCode = resp.code,
                    body = bodyStr,
                    durationMs = ms,
                    error = if (resp.isSuccessful) null else "HTTP ${resp.code}",
                )
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val ms = (System.nanoTime() - start) / 1_000_000L
            log("✖ EXCEPTION after ${ms}ms: ${e.javaClass.name}: ${e.message}")
            var cause = e.cause
            var depth = 1
            while (cause != null && depth <= 5) {
                log("  Caused by[$depth]: ${cause.javaClass.name}: ${cause.message}")
                cause = cause.cause
                depth++
            }
            log(formatStackTrace(e))
            HttpCallOutput(
                ok = false,
                statusCode = -1,
                body = "",
                durationMs = ms,
                error = "${e.javaClass.simpleName}: ${e.message}",
            )
        }
    }

    private fun logRedirectChain(resp: Response) {
        val hops = mutableListOf<String>()
        var prior = resp.priorResponse
        while (prior != null) {
            hops.add("${prior.code} ${prior.request.url} -> ${prior.header("Location") ?: "?"}")
            prior = prior.priorResponse
        }
        if (hops.isNotEmpty()) {
            log("  [Redirects] ${hops.reversed().joinToString(" | ")}")
        }
    }

    private fun runSseProbe(client: OkHttpClient, baseUrl: String, token: String): ProbeItemResult {
        logSection("9. SSE Stream Probe (GET /api/sse, 3s window)")
        val start = System.nanoTime()
        val sseClient = client.newBuilder()
            .readTimeout(3, TimeUnit.SECONDS)
            .callTimeout(5, TimeUnit.SECONDS)
            .build()

        val req = Request.Builder()
            .url("$baseUrl/api/sse")
            .header("Accept", "text/event-stream")
            .header("Authorization", "Bearer $token")
            .header("User-Agent", "Caca-Android-Probe/${BuildConfig.VERSION_NAME}")
            .build()
        log("→ GET $baseUrl/api/sse (readTimeout=3s)")

        return try {
            sseClient.newCall(req).execute().use { resp ->
                val connectMs = (System.nanoTime() - start) / 1_000_000L
                val contentType = resp.header("Content-Type").orEmpty()
                log("← HTTP ${resp.code} ${resp.message} | protocol=${resp.protocol} | Content-Type=$contentType | ${connectMs}ms")
                for (i in 0 until resp.headers.size) {
                    log("  Resp-Header: ${resp.headers.name(i)}: ${resp.headers.value(i)}")
                }
                if (!resp.isSuccessful) {
                    val errBody = runCatching { resp.body?.string().orEmpty() }.getOrDefault("")
                    log("  Resp-Body: ${prettyBody(errBody)}")
                    return ProbeItemResult("SSE", ProbeStatus.FAIL, "HTTP ${resp.code}", connectMs)
                }
                val source = resp.body?.source()
                var linesRead = 0
                try {
                    while (source != null && linesRead < 5) {
                        val line = source.readUtf8Line() ?: break
                        linesRead++
                        log("  [SSE line #$linesRead] $line")
                    }
                } catch (timeout: IOException) {
                    log("  [SSE] stream stayed open until 3s probe window ended (${timeout.javaClass.simpleName}: ${timeout.message}) — expected for idle SSE!")
                }
                val totalMs = (System.nanoTime() - start) / 1_000_000L
                ProbeItemResult(
                    "SSE",
                    ProbeStatus.PASS,
                    "HTTP ${resp.code} ($contentType, $linesRead lines)",
                    totalMs,
                )
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val ms = (System.nanoTime() - start) / 1_000_000L
            log("✖ SSE FAILED (${ms}ms): ${e.javaClass.name}: ${e.message}")
            log(formatStackTrace(e))
            ProbeItemResult("SSE", ProbeStatus.FAIL, "${e.javaClass.simpleName}: ${e.message}", ms)
        }
    }

    suspend fun runAll(cfg: ProbeConfig): List<ProbeItemResult> = withContext(Dispatchers.IO) {
        val results = mutableListOf<ProbeItemResult>()
        val totalStart = System.nanoTime()

        fun record(r: ProbeItemResult) {
            results.add(r)
            onStepResult(r)
        }

        val baseUrl = normalizeServerUrl(cfg.serverUrl)
        if (baseUrl.isEmpty()) {
            log("✖ 服务器地址为空，请填写例如 https://memos.hagemon.org")
            return@withContext results
        }

        logEnvironmentInfo(baseUrl)
        log("Auth Input: PAT=${maskSecret(cfg.token)} | username=${cfg.username.ifBlank { "<empty>" }} | password=${if (cfg.password.isEmpty()) "<empty>" else "***(${cfg.password.length})"}")

        val cookieJar = MemoryCookieJar(::log)
        val client = OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(20, TimeUnit.SECONDS)
            .writeTimeout(15, TimeUnit.SECONDS)
            .callTimeout(25, TimeUnit.SECONDS)
            .followRedirects(true)
            .followSslRedirects(true)
            .cookieJar(cookieJar)
            .eventListenerFactory { createVerboseEventListener() }
            .build()

        // 1. Direct DNS lookup
        record(runDnsCheck(baseUrl))

        // 2. Public endpoint: GET /api/instance/profile
        logSection("2. Public Instance Profile (GET /api/instance/profile)")
        val profileOut = executeRequest(client, "GET", "$baseUrl/api/instance/profile", bearerToken = null)
        if (profileOut.ok) {
            val ver = runCatching { JSONObject(profileOut.body).optString("version", "?") }.getOrDefault("?")
            val mode = runCatching { JSONObject(profileOut.body).optString("accessMode", "") }.getOrDefault("")
            record(ProbeItemResult("profile", ProbeStatus.PASS, "v$ver $mode (${profileOut.durationMs}ms)".trim(), profileOut.durationMs))
        } else {
            record(ProbeItemResult("profile", ProbeStatus.FAIL, profileOut.error ?: "failed", profileOut.durationMs))
        }

        if (cfg.publicOnly) {
            logSection("Summary (Public-Only Mode)")
            log("Finished in ${(System.nanoTime() - totalStart) / 1_000_000L}ms")
            return@withContext results
        }

        // 3. Optional password sign-in: POST /api/auth/signin
        var activeToken = cfg.token.trim()
        var userName = ""
        if (cfg.username.isNotBlank() && cfg.password.isNotEmpty()) {
            logSection("3. Password SignIn (POST /api/auth/signin)")
            val payload = JSONObject().put(
                "passwordCredentials",
                JSONObject()
                    .put("username", cfg.username.trim())
                    .put("password", cfg.password),
            ).toString()
            val signInOut = executeRequest(client, "POST", "$baseUrl/api/auth/signin", bearerToken = null, jsonBody = payload)
            if (signInOut.ok) {
                val root = runCatching { JSONObject(signInOut.body) }.getOrNull()
                val jwt = root?.optString("accessToken", "").orEmpty()
                val uObj = root?.optJSONObject("user")
                val uName = uObj?.optString("name", "").orEmpty()
                if (uName.isNotEmpty()) userName = uName
                if (activeToken.isEmpty() && jwt.isNotEmpty()) {
                    activeToken = jwt
                    log("  [Auth] Using JWT from signin: ${maskSecret(jwt)}")
                } else if (activeToken.isNotEmpty()) {
                    log("  [Auth] Password signin OK; keeping PAT for subsequent requests.")
                }
                record(ProbeItemResult("signin", ProbeStatus.PASS, "user=$uName (${signInOut.durationMs}ms)", signInOut.durationMs))
            } else {
                record(ProbeItemResult("signin", ProbeStatus.FAIL, signInOut.error ?: "failed", signInOut.durationMs))
            }
        } else {
            record(ProbeItemResult("signin", ProbeStatus.SKIP, "no username/password", 0))
        }

        if (activeToken.isEmpty()) {
            log("⚠ 未提供 PAT 令牌且未通过密码登录获取 Token，跳过需要鉴权的接口测试。")
            for (ep in listOf("auth/me", "getStats", "memos", "views", "settings/AI", "settings/STORAGE", "SSE")) {
                record(ProbeItemResult(ep, ProbeStatus.SKIP, "no auth token", 0))
            }
            return@withContext results
        }

        // 4. GET /api/auth/me
        logSection("4. Current User (GET /api/auth/me)")
        val meOut = executeRequest(client, "GET", "$baseUrl/api/auth/me", bearerToken = activeToken)
        if (meOut.ok) {
            val uObj = runCatching { JSONObject(meOut.body).optJSONObject("user") }.getOrNull()
            val name = uObj?.optString("name", "").orEmpty()
            val uname = uObj?.optString("username", "").orEmpty()
            if (name.isNotEmpty()) userName = name
            else if (uname.isNotEmpty()) userName = "users/$uname"
            log("  [Parsed] user.name=$userName | username=$uname | role=${uObj?.optString("role", "")}")
            record(ProbeItemResult("auth/me", ProbeStatus.PASS, "$userName (${meOut.durationMs}ms)", meOut.durationMs))
        } else {
            record(ProbeItemResult("auth/me", ProbeStatus.FAIL, meOut.error ?: "failed", meOut.durationMs))
        }

        // 5. GET /api/{userName}:getStats
        if (userName.isNotEmpty()) {
            val normUser = if (userName.startsWith("users/")) userName else "users/$userName"
            logSection("5. User Stats (GET /api/$normUser:getStats)")
            val statsOut = executeRequest(client, "GET", "$baseUrl/api/$normUser:getStats", bearerToken = activeToken)
            if (statsOut.ok) {
                val root = runCatching { JSONObject(statsOut.body) }.getOrNull()
                val totalCount = root?.optInt("totalMemoCount", -1) ?: -1
                val tagCount = root?.optJSONObject("tagCount")?.length() ?: 0
                val tsCount = root?.optJSONArray("memoDisplayTimestamps")?.length() ?: 0
                log("  [Parsed] totalMemoCount=$totalCount | tags=$tagCount | timestamps=$tsCount")
                record(ProbeItemResult("getStats", ProbeStatus.PASS, "memos=$totalCount, tags=$tagCount (${statsOut.durationMs}ms)", statsOut.durationMs))
            } else {
                record(ProbeItemResult("getStats", ProbeStatus.FAIL, statsOut.error ?: "failed", statsOut.durationMs))
            }
        } else {
            record(ProbeItemResult("getStats", ProbeStatus.SKIP, "unknown userName", 0))
        }

        // 6. GET /api/memos?pageSize=5&state=NORMAL
        logSection("6. List Memos (GET /api/memos?pageSize=5&state=NORMAL)")
        val memosOut = executeRequest(client, "GET", "$baseUrl/api/memos?pageSize=5&state=NORMAL", bearerToken = activeToken)
        if (memosOut.ok) {
            val root = runCatching { JSONObject(memosOut.body) }.getOrNull()
            val arr = root?.optJSONArray("memos")
            val count = arr?.length() ?: 0
            val nextTok = root?.optString("nextPageToken", "").orEmpty()
            log("  [Parsed] fetched=$count memos | hasNextPage=${nextTok.isNotEmpty()}")
            if (arr != null && count > 0) {
                val first = arr.optJSONObject(0)
                val firstName = first?.optString("name", "").orEmpty()
                val firstTime = first?.optString("displayTime", "").orEmpty()
                val firstSnippet = first?.optString("content", "").orEmpty().replace("\n", " ").take(60)
                log("  [Sample #0] name=$firstName | displayTime=$firstTime | snippet=\"$firstSnippet\"")
            }
            record(ProbeItemResult("memos", ProbeStatus.PASS, "$count items (${memosOut.durationMs}ms)", memosOut.durationMs))
        } else {
            record(ProbeItemResult("memos", ProbeStatus.FAIL, memosOut.error ?: "failed", memosOut.durationMs))
        }

        // 7. GET /api/{userName}/views
        if (userName.isNotEmpty()) {
            val normUser = if (userName.startsWith("users/")) userName else "users/$userName"
            logSection("7. Custom Views (GET /api/$normUser/views)")
            val viewsOut = executeRequest(client, "GET", "$baseUrl/api/$normUser/views", bearerToken = activeToken)
            if (viewsOut.ok) {
                val count = runCatching { JSONObject(viewsOut.body).optJSONArray("memoViews")?.length() ?: 0 }.getOrDefault(0)
                log("  [Parsed] memoViews=$count")
                record(ProbeItemResult("views", ProbeStatus.PASS, "$count views (${viewsOut.durationMs}ms)", viewsOut.durationMs))
            } else {
                record(ProbeItemResult("views", ProbeStatus.FAIL, viewsOut.error ?: "failed", viewsOut.durationMs))
            }
        } else {
            record(ProbeItemResult("views", ProbeStatus.SKIP, "unknown userName", 0))
        }

        // 8a. GET /api/instance/settings/AI
        logSection("8a. AI Settings (GET /api/instance/settings/AI)")
        val aiOut = executeRequest(client, "GET", "$baseUrl/api/instance/settings/AI", bearerToken = activeToken)
        if (aiOut.ok) {
            val providers = runCatching {
                JSONObject(aiOut.body).optJSONObject("aiSetting")?.optJSONArray("providers")?.length() ?: 0
            }.getOrDefault(0)
            record(ProbeItemResult("settings/AI", ProbeStatus.PASS, "$providers providers (${aiOut.durationMs}ms)", aiOut.durationMs))
        } else {
            record(ProbeItemResult("settings/AI", ProbeStatus.FAIL, aiOut.error ?: "failed", aiOut.durationMs))
        }

        // 8b. GET /api/instance/settings/STORAGE
        logSection("8b. Storage Settings (GET /api/instance/settings/STORAGE)")
        val storageOut = executeRequest(client, "GET", "$baseUrl/api/instance/settings/STORAGE", bearerToken = activeToken)
        if (storageOut.ok) {
            val stType = runCatching {
                JSONObject(storageOut.body).optJSONObject("storageSetting")?.optString("storageType", "") ?: ""
            }.getOrDefault("")
            record(ProbeItemResult("settings/STORAGE", ProbeStatus.PASS, "${stType.ifBlank { "OK" }} (${storageOut.durationMs}ms)", storageOut.durationMs))
        } else {
            record(ProbeItemResult("settings/STORAGE", ProbeStatus.FAIL, storageOut.error ?: "failed", storageOut.durationMs))
        }

        // 9. GET /api/sse
        record(runSseProbe(client, baseUrl, activeToken))

        // Final Summary
        val totalMs = (System.nanoTime() - totalStart) / 1_000_000L
        logSection("Summary (${totalMs}ms total)")
        for (r in results) {
            val icon = when (r.status) {
                ProbeStatus.PASS -> "PASS"
                ProbeStatus.FAIL -> "FAIL"
                ProbeStatus.SKIP -> "SKIP"
            }
            log("  [$icon] ${r.name.padEnd(16)} -> ${r.detail}")
        }
        results
    }
}
