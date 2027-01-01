package app.caca.memos.data

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.util.Base64
import android.util.LruCache
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.net.URLEncoder
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

class MemosApiException(val statusCode: Int, message: String) : IOException(message)

class MemosClient {
    companion object {
        private const val GITHUB_REPO = "hagemon/caca"
        private val JSON_MEDIA = "application/json; charset=utf-8".toMediaType()
    }

    @Volatile
    private var baseUrl: String = ""

    @Volatile
    private var token: String = ""

    @Volatile
    private var usingPat: Boolean = false

    @Volatile
    private var savedUsername: String = ""

    @Volatile
    private var savedPassword: String = ""

    private val cookieStore = ConcurrentHashMap<String, MutableList<Cookie>>()

    private val cookieJar = object : CookieJar {
        override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
            if (cookies.isEmpty()) return
            val list = cookieStore.computeIfAbsent(url.host) { mutableListOf() }
            synchronized(list) {
                for (c in cookies) {
                    list.removeAll { it.name == c.name && it.path == c.path }
                    list.add(c)
                }
            }
        }

        override fun loadForRequest(url: HttpUrl): List<Cookie> {
            val list = cookieStore[url.host] ?: return emptyList()
            val now = System.currentTimeMillis()
            synchronized(list) {
                return list.filter { it.expiresAt > now && it.matches(url) }
            }
        }
    }

    private val http: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(25, TimeUnit.SECONDS)
        .writeTimeout(25, TimeUnit.SECONDS)
        .cookieJar(cookieJar)
        .build()

    // Lightweight in-memory bitmap cache (~16 MB cap) for attachment thumbnails & lightbox
    private val imageCache = object : LruCache<String, Bitmap>(16 * 1024 * 1024) {
        override fun sizeOf(key: String, value: Bitmap): Int = value.byteCount
    }

    fun normalizeServerUrl(raw: String): String {
        var s = raw.trim()
        if (s.isEmpty()) return ""
        if (!s.startsWith("http://") && !s.startsWith("https://")) {
            s = if (
                s.startsWith("localhost") ||
                s.startsWith("127.") ||
                s.startsWith("10.") ||
                s.startsWith("100.") ||
                s.startsWith("192.168.") ||
                s.startsWith("172.")
            ) {
                "http://$s"
            } else {
                "https://$s"
            }
        }
        return s.trimEnd('/')
    }

    fun setCredentials(url: String, tok: String, isPat: Boolean) {
        baseUrl = normalizeServerUrl(url)
        token = tok.trim()
        usingPat = isPat
    }

    fun currentBaseUrl(): String = baseUrl

    fun attachmentUrl(att: Attachment): String {
        if (att.externalLink.isNotBlank()) return att.externalLink.trim()
        val uid = att.uid()
        if (uid.isEmpty()) return ""
        val encodedUid = URLEncoder.encode(uid, "UTF-8").replace("+", "%20")
        return if (att.filename.isNotBlank()) {
            val encodedName = URLEncoder.encode(att.filename, "UTF-8").replace("+", "%20")
            "$baseUrl/file/attachments/$encodedUid/$encodedName"
        } else {
            "$baseUrl/file/attachments/$encodedUid"
        }
    }

    fun resolveUrl(raw: String): String {
        val s = raw.trim()
        if (s.isEmpty()) return ""
        if (s.startsWith("http://") || s.startsWith("https://")) return s
        return if (s.startsWith("/")) "$baseUrl$s" else "$baseUrl/$s"
    }

    private fun doJson(
        method: String,
        endpoint: String,
        body: JSONObject? = null,
        allowRefresh: Boolean = true,
    ): JSONObject {
        val base = baseUrl
        if (base.isEmpty()) throw IOException("未配置 Memos 服务器地址")
        val fullUrl = "$base$endpoint"

        val reqBuilder = Request.Builder()
            .url(fullUrl)
            .header("Accept", "application/json")
            .header("User-Agent", "Caca-Android/${app.caca.memos.BuildConfig.VERSION_NAME}")

        val tok = token
        if (tok.isNotEmpty()) {
            reqBuilder.header("Authorization", "Bearer $tok")
        }

        when (method) {
            "POST" -> reqBuilder.post((body?.toString() ?: "{}").toRequestBody(JSON_MEDIA))
            "PATCH" -> reqBuilder.patch((body?.toString() ?: "{}").toRequestBody(JSON_MEDIA))
            "DELETE" -> reqBuilder.delete()
            else -> reqBuilder.get()
        }

        http.newCall(reqBuilder.build()).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (resp.code == 401 && allowRefresh && !usingPat) {
                val refreshed = runCatching { refreshTokenSync() }.isSuccess ||
                    (savedUsername.isNotBlank() && savedPassword.isNotEmpty() && runCatching { signInPasswordSync(savedUsername, savedPassword) }.isSuccess)
                if (refreshed) {
                    return doJson(method, endpoint, body, allowRefresh = false)
                }
            }
            if (!resp.isSuccessful) {
                val parsedMsg = runCatching { JSONObject(raw).optString("message", "") }.getOrDefault("")
                val msg = parsedMsg.ifBlank { raw.trim().take(160).ifBlank { "HTTP ${resp.code}" } }
                throw MemosApiException(resp.code, "HTTP ${resp.code}: $msg")
            }
            val trimmed = raw.trim()
            return if (trimmed.startsWith("{")) JSONObject(trimmed) else JSONObject()
        }
    }

    private fun refreshTokenSync() {
        val resp = doJson("POST", "/api/auth/refresh", JSONObject(), allowRefresh = false)
        val newTok = resp.optString("accessToken", "")
        if (newTok.isNotEmpty()) {
            token = newTok
        }
    }

    private fun signInPasswordSync(username: String, password: String): User {
        val payload = JSONObject().put(
            "passwordCredentials",
            JSONObject().put("username", username.trim()).put("password", password),
        )
        val signResp = doJson("POST", "/api/auth/signin", payload, allowRefresh = false)
        val jwt = signResp.optString("accessToken", "")
        if (jwt.isNotEmpty()) {
            token = jwt
        }
        return parseUser(signResp.optJSONObject("user"))
    }

    suspend fun login(
        serverUrl: String,
        patToken: String,
        username: String,
        password: String,
    ): Pair<User, InstanceProfile> = withContext(Dispatchers.IO) {
        val norm = normalizeServerUrl(serverUrl)
        if (norm.isEmpty()) throw IOException("请输入 Memos 服务器地址")
        val cleanPat = patToken.trim()
        val cleanUser = username.trim()
        if (cleanPat.isEmpty() && (cleanUser.isEmpty() || password.isEmpty())) {
            throw IOException("请输入鉴权令牌，或填写用户名和密码")
        }

        cookieStore.clear()
        setCredentials(norm, "", false)

        val profileJson = doJson("GET", "/api/instance/profile", allowRefresh = false)
        val profile = InstanceProfile(
            version = profileJson.optString("version", ""),
            accessMode = profileJson.optString("accessMode", ""),
        )

        var signedUser: User? = null
        if (cleanUser.isNotEmpty() && password.isNotEmpty()) {
            val u = signInPasswordSync(cleanUser, password)
            savedUsername = cleanUser
            savedPassword = password
            usingPat = false
            signedUser = u
        }

        if (cleanPat.isNotEmpty()) {
            setCredentials(norm, cleanPat, true)
            savedUsername = cleanUser
            savedPassword = password
            val meResp = doJson("GET", "/api/auth/me", allowRefresh = false)
            val u = parseUser(meResp.optJSONObject("user"))
            if (signedUser != null && signedUser.username.isNotBlank() && u.username.isNotBlank() && signedUser.username != u.username) {
                throw IOException("令牌所属用户 (${u.username}) 与登录账号 (${signedUser.username}) 不一致")
            }
            return@withContext Pair(u, profile)
        }

        val finalUser = signedUser ?: throw IOException("登录失败，未返回用户信息")
        Pair(finalUser, profile)
    }

    suspend fun signOut() = withContext(Dispatchers.IO) {
        runCatching { doJson("POST", "/api/auth/signout", JSONObject(), allowRefresh = false) }
        cookieStore.clear()
        token = ""
        usingPat = false
        savedUsername = ""
        savedPassword = ""
        imageCache.evictAll()
    }

    suspend fun getUserStats(userName: String): UserStats = withContext(Dispatchers.IO) {
        val norm = if (userName.startsWith("users/")) userName else "users/$userName"
        val json = doJson("GET", "/api/$norm:getStats")
        val tagsObj = json.optJSONObject("tagCount")
        val tagMap = LinkedHashMap<String, Int>()
        if (tagsObj != null) {
            val keys = tagsObj.keys()
            while (keys.hasNext()) {
                val k = keys.next()
                tagMap[k] = tagsObj.optInt(k, 0)
            }
        }
        val tsArr = json.optJSONArray("memoDisplayTimestamps")
        val tsList = ArrayList<String>(tsArr?.length() ?: 0)
        if (tsArr != null) {
            for (i in 0 until tsArr.length()) {
                tsList.add(tsArr.optString(i, ""))
            }
        }
        UserStats(
            totalMemoCount = json.optInt("totalMemoCount", tsList.size),
            tagCount = tagMap,
            memoDisplayTimestamps = tsList,
        )
    }

    suspend fun listMemos(
        pageSize: Int = 50,
        pageToken: String = "",
        filter: String = "",
        orderBy: String = "",
        state: String = "NORMAL",
    ): Pair<List<Memo>, String> = withContext(Dispatchers.IO) {
        val params = mutableListOf<String>()
        if (pageSize > 0) params.add("pageSize=$pageSize")
        if (pageToken.isNotBlank()) params.add("pageToken=${enc(pageToken)}")
        if (filter.isNotBlank()) params.add("filter=${enc(filter)}")
        if (orderBy.isNotBlank()) params.add("orderBy=${enc(orderBy)}")
        if (state.isNotBlank()) params.add("state=${enc(state)}")
        val ep = if (params.isEmpty()) "/api/memos" else "/api/memos?${params.joinToString("&")}"
        val json = doJson("GET", ep)
        val arr = json.optJSONArray("memos")
        val list = ArrayList<Memo>(arr?.length() ?: 0)
        if (arr != null) {
            for (i in 0 until arr.length()) {
                arr.optJSONObject(i)?.let { list.add(parseMemo(it)) }
            }
        }
        Pair(list, json.optString("nextPageToken", ""))
    }

    suspend fun createMemo(
        content: String,
        visibility: String = "PRIVATE",
        pinned: Boolean = false,
        displayTime: String = "",
        attachments: List<Attachment> = emptyList(),
    ): Memo = withContext(Dispatchers.IO) {
        val payload = JSONObject()
            .put("content", content)
            .put("visibility", visibility.ifBlank { "PRIVATE" })
            .put("state", "NORMAL")
            .put("pinned", pinned)
        if (displayTime.isNotBlank()) {
            payload.put("displayTime", displayTime)
        }
        if (attachments.isNotEmpty()) {
            val arr = JSONArray()
            for (a in attachments) {
                if (a.name.isNotBlank()) arr.put(JSONObject().put("name", a.name))
            }
            payload.put("attachments", arr)
        }
        val created = parseMemo(doJson("POST", "/api/memos", payload))
        if (attachments.isNotEmpty() && created.attachments.isEmpty() && created.name.isNotBlank()) {
            runCatching { setMemoAttachments(created.name, attachments) }
        }
        created
    }

    suspend fun updateMemo(
        memoName: String,
        content: String? = null,
        pinned: Boolean? = null,
        visibility: String? = null,
        displayTime: String? = null,
    ): Memo = withContext(Dispatchers.IO) {
        val payload = JSONObject().put("name", memoName)
        val mask = mutableListOf<String>()
        if (content != null) {
            payload.put("content", content)
            mask.add("content")
        }
        if (pinned != null) {
            payload.put("pinned", pinned)
            mask.add("pinned")
        }
        if (visibility != null) {
            payload.put("visibility", visibility)
            mask.add("visibility")
        }
        if (!displayTime.isNullOrBlank()) {
            payload.put("displayTime", displayTime)
            mask.add("display_time")
        }
        val ep = "/api/${memoName.removePrefix("/")}?updateMask=${enc(mask.joinToString(","))}"
        parseMemo(doJson("PATCH", ep, payload))
    }

    suspend fun setMemoAttachments(memoName: String, attachments: List<Attachment>) = withContext(Dispatchers.IO) {
        val refs = JSONArray()
        for (a in attachments) {
            if (a.name.isNotBlank()) refs.put(JSONObject().put("name", a.name))
        }
        val body = JSONObject()
            .put("name", memoName)
            .put("attachments", refs)
        doJson("PATCH", "/api/${memoName.removePrefix("/")}/attachments", body)
    }

    suspend fun deleteMemo(memoName: String) = withContext(Dispatchers.IO) {
        doJson("DELETE", "/api/${memoName.removePrefix("/")}")
    }

    suspend fun uploadAttachment(filename: String, mimeType: String, bytes: ByteArray): Attachment =
        withContext(Dispatchers.IO) {
            val payload = JSONObject()
                .put("filename", filename)
                .put("type", mimeType.ifBlank { "image/jpeg" })
                .put("content", Base64.encodeToString(bytes, Base64.NO_WRAP))
            parseAttachment(doJson("POST", "/api/attachments", payload))
        }

    suspend fun listMemoViews(userName: String): List<MemoView> = withContext(Dispatchers.IO) {
        val norm = if (userName.startsWith("users/")) userName else "users/$userName"
        val json = doJson("GET", "/api/$norm/views")
        val arr = json.optJSONArray("memoViews")
        val list = ArrayList<MemoView>(arr?.length() ?: 0)
        if (arr != null) {
            for (i in 0 until arr.length()) {
                arr.optJSONObject(i)?.let {
                    list.add(
                        MemoView(
                            name = it.optString("name", ""),
                            title = it.optString("title", ""),
                            filter = it.optString("filter", ""),
                        ),
                    )
                }
            }
        }
        list
    }

    suspend fun createMemoView(userName: String, title: String, filter: String): MemoView =
        withContext(Dispatchers.IO) {
            val norm = if (userName.startsWith("users/")) userName else "users/$userName"
            val payload = JSONObject().put("title", title.trim()).put("filter", filter.trim())
            val obj = doJson("POST", "/api/$norm/views", payload)
            MemoView(
                name = obj.optString("name", ""),
                title = obj.optString("title", ""),
                filter = obj.optString("filter", ""),
            )
        }

    suspend fun deleteMemoView(viewName: String) = withContext(Dispatchers.IO) {
        doJson("DELETE", "/api/${viewName.removePrefix("/")}")
    }

    suspend fun fetchBitmap(rawUrl: String): Bitmap? = withContext(Dispatchers.IO) {
        val target = resolveUrl(rawUrl)
        if (target.isEmpty()) return@withContext null
        imageCache.get(target)?.let { return@withContext it }

        val reqBuilder = Request.Builder()
            .url(target)
            .header("User-Agent", "Caca-Android/${app.caca.memos.BuildConfig.VERSION_NAME}")
        if (baseUrl.isNotEmpty() && target.startsWith(baseUrl) && token.isNotEmpty()) {
            reqBuilder.header("Authorization", "Bearer $token")
        }
        runCatching {
            http.newCall(reqBuilder.build()).execute().use { resp ->
                if (!resp.isSuccessful) return@use null
                val bytes = resp.body?.bytes() ?: return@use null
                val opts = BitmapFactory.Options().apply { inJustDecodeBounds = true }
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)
                val maxSide = maxOf(opts.outWidth, opts.outHeight)
                var sample = 1
                while (maxSide / sample > 1600) sample *= 2
                val decodeOpts = BitmapFactory.Options().apply { inSampleSize = sample }
                val bmp = BitmapFactory.decodeByteArray(bytes, 0, bytes.size, decodeOpts)
                if (bmp != null) imageCache.put(target, bmp)
                bmp
            }
        }.getOrNull()
    }

    suspend fun checkGithubUpdate(currentVersion: String, etag: String): UpdateResult =
        withContext(Dispatchers.IO) {
            val cur = currentVersion.trim().removePrefix("v").removePrefix("android-v").ifEmpty { "0.1.0" }
            val reqBuilder = Request.Builder()
                .url("https://api.github.com/repos/$GITHUB_REPO/releases?per_page=15")
                .header("Accept", "application/vnd.github+json")
                .header("User-Agent", "Caca-Android/$cur")
            if (etag.isNotBlank()) {
                reqBuilder.header("If-None-Match", etag.trim())
            }
            try {
                http.newCall(reqBuilder.build()).execute().use { resp ->
                    val respEtag = resp.header("ETag")?.trim().orEmpty().ifEmpty { etag.trim() }
                    if (resp.code == 304) {
                        return@withContext UpdateResult(
                            checked = true,
                            notModified = true,
                            etag = respEtag,
                        )
                    }
                    if (resp.code == 404) {
                        return@withContext UpdateResult(
                            checked = true,
                            isLatest = true,
                            latestVersion = cur,
                            etag = respEtag,
                        )
                    }
                    if (!resp.isSuccessful) {
                        return@withContext UpdateResult(checked = true, error = "HTTP ${resp.code}")
                    }
                    val arr = JSONArray(resp.body?.string().orEmpty())
                    var matchedRel: JSONObject? = null
                    var matchedApkName = ""
                    var matchedApkUrl = ""
                    for (i in 0 until arr.length()) {
                        val rel = arr.optJSONObject(i) ?: continue
                        if (rel.optBoolean("draft", false)) continue
                        val tag = rel.optString("tag_name", "").trim()
                        val assets = rel.optJSONArray("assets")
                        var apkName = ""
                        var apkUrl = ""
                        if (assets != null) {
                            for (j in 0 until assets.length()) {
                                val a = assets.optJSONObject(j) ?: continue
                                val name = a.optString("name", "")
                                if (name.endsWith(".apk", ignoreCase = true)) {
                                    apkName = name
                                    apkUrl = a.optString("browser_download_url", "")
                                    break
                                }
                            }
                        }
                        if (tag.startsWith("android-v", ignoreCase = true) || apkUrl.isNotEmpty()) {
                            matchedRel = rel
                            matchedApkName = apkName
                            matchedApkUrl = apkUrl
                            break
                        }
                    }
                    if (matchedRel == null) {
                        return@withContext UpdateResult(
                            checked = true,
                            isLatest = true,
                            latestVersion = cur,
                            etag = respEtag,
                        )
                    }
                    val latest = matchedRel.optString("tag_name", "")
                        .trim()
                        .removePrefix("android-")
                        .removePrefix("v")
                    val htmlUrl = matchedRel.optString("html_url", "")
                    if (latest.isEmpty() || compareSemver(latest, cur) <= 0) {
                        UpdateResult(
                            checked = true,
                            isLatest = true,
                            latestVersion = latest.ifEmpty { cur },
                            releaseUrl = htmlUrl,
                            assetName = matchedApkName,
                            downloadUrl = matchedApkUrl,
                            etag = respEtag,
                        )
                    } else {
                        UpdateResult(
                            checked = true,
                            hasUpdate = true,
                            latestVersion = latest,
                            releaseUrl = htmlUrl,
                            assetName = matchedApkName,
                            downloadUrl = matchedApkUrl,
                            etag = respEtag,
                        )
                    }
                }
            } catch (e: Exception) {
                UpdateResult(checked = true, error = e.message ?: e.javaClass.simpleName)
            }
        }

    suspend fun downloadFile(
        url: String,
        target: File,
        onProgress: (downloaded: Long, total: Long) -> Unit,
    ) = withContext(Dispatchers.IO) {
        target.parentFile?.mkdirs()
        val req = Request.Builder()
            .url(url)
            .header("User-Agent", "Caca-Android/${app.caca.memos.BuildConfig.VERSION_NAME}")
            .build()
        val dlClient = http.newBuilder()
            .readTimeout(120, TimeUnit.SECONDS)
            .callTimeout(300, TimeUnit.SECONDS)
            .build()
        dlClient.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw IOException("HTTP ${resp.code}")
            val body = resp.body ?: throw IOException("Empty response body")
            val total = body.contentLength()
            var downloaded = 0L
            val tmp = File(target.parentFile, target.name + ".part")
            body.byteStream().use { input ->
                FileOutputStream(tmp).use { out ->
                    val buf = ByteArray(16 * 1024)
                    while (true) {
                        val n = input.read(buf)
                        if (n < 0) break
                        out.write(buf, 0, n)
                        downloaded += n
                        onProgress(downloaded, total)
                    }
                }
            }
            if (target.exists()) target.delete()
            if (!tmp.renameTo(target)) throw IOException("Failed to finalize APK file")
        }
    }

    private fun enc(s: String): String = URLEncoder.encode(s, "UTF-8")

    private fun parseUser(obj: JSONObject?): User {
        if (obj == null) return User()
        return User(
            name = obj.optString("name", ""),
            username = obj.optString("username", ""),
            displayName = obj.optString("displayName", ""),
            avatarUrl = obj.optString("avatarUrl", ""),
            role = obj.optString("role", ""),
        )
    }

    private fun parseAttachment(obj: JSONObject): Attachment = Attachment(
        name = obj.optString("name", ""),
        filename = obj.optString("filename", ""),
        type = obj.optString("type", ""),
        size = obj.optLong("size", 0L),
        externalLink = obj.optString("externalLink", ""),
    )

    private fun parseMemo(obj: JSONObject): Memo {
        val tagsArr = obj.optJSONArray("tags")
        val tags = mutableListOf<String>()
        if (tagsArr != null) {
            for (i in 0 until tagsArr.length()) {
                val t = tagsArr.optString(i, "").trim()
                if (t.isNotEmpty()) tags.add(t)
            }
        }
        val attArr = obj.optJSONArray("attachments")
        val atts = mutableListOf<Attachment>()
        if (attArr != null) {
            for (i in 0 until attArr.length()) {
                attArr.optJSONObject(i)?.let { atts.add(parseAttachment(it)) }
            }
        }
        return Memo(
            name = obj.optString("name", ""),
            state = obj.optString("state", "NORMAL"),
            creator = obj.optString("creator", ""),
            createTime = obj.optString("createTime", ""),
            updateTime = obj.optString("updateTime", ""),
            displayTime = obj.optString("displayTime", ""),
            content = obj.optString("content", ""),
            visibility = obj.optString("visibility", "PRIVATE"),
            tags = tags,
            pinned = obj.optBoolean("pinned", false),
            attachments = atts,
        )
    }
}
