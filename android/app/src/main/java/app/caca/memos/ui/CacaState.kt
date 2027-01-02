package app.caca.memos.ui

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.widget.Toast
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.FileProvider
import java.io.File
import app.caca.memos.BuildConfig
import app.caca.memos.data.AiClient
import app.caca.memos.data.AiConfig
import app.caca.memos.data.AppConfig
import app.caca.memos.data.Attachment
import app.caca.memos.data.InstanceProfile
import app.caca.memos.data.Memo
import app.caca.memos.data.MemoView
import app.caca.memos.data.MemosClient
import app.caca.memos.data.PrefsStore
import app.caca.memos.data.TagStat
import app.caca.memos.data.UpdateCache
import app.caca.memos.data.UpdateResult
import app.caca.memos.data.WidgetTodoItem
import app.caca.memos.data.compareSemver
import app.caca.memos.data.formatCompactDate
import app.caca.memos.data.localDateTimeToIsoTime
import app.caca.memos.data.parseIsoLocalDate
import app.caca.memos.data.toggleStatusTagContent
import app.caca.memos.widget.CacaWidgetUpdater
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.LocalTime
import java.time.YearMonth
import java.time.ZoneId
import java.time.temporal.ChronoUnit

enum class BottomTab { CALENDAR, TIMELINE, TASKS, ORGANIZE }

enum class CalendarGestureMode { MONTH, WEEK, EXPANDED }

class CacaAppState(private val appContext: Context) {
    val store = PrefsStore(appContext)
    val client = MemosClient()
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    private var config: AppConfig = store.load()

    // Theme & i18n
    var themeMode by mutableStateOf(config.themeMode)
    var accentId by mutableStateOf(config.accentId)
    var language by mutableStateOf(config.language)

    // Auth
    var loggedIn by mutableStateOf(false)
    var autoLoggingIn by mutableStateOf(false)
    var loginBusy by mutableStateOf(false)
    var loginError by mutableStateOf("")
    var serverUrlInput by mutableStateOf(config.serverUrl)
    var tokenInput by mutableStateOf(config.accessToken)
    var usernameInput by mutableStateOf(config.username)
    var passwordInput by mutableStateOf(config.password)
    var currentUser by mutableStateOf(app.caca.memos.data.User())
    var instanceProfile by mutableStateOf(InstanceProfile())

    // Navigation & overlays
    var activeTab by mutableStateOf(BottomTab.CALENDAR)
    var settingsOpen by mutableStateOf(false)
    var aiSettingsOpen by mutableStateOf(false)
    var editorOpen by mutableStateOf(false)
    var editingMemo by mutableStateOf<Memo?>(null)
    var editorInitialDate by mutableStateOf(LocalDate.now())
    var actionSheetMemo by mutableStateOf<Memo?>(null)
    var lightboxImage by mutableStateOf<Pair<String, String>?>(null)

    // Calendar state (3-state vertical gesture + per-month cache with background neighbor prefetch!)
    var calMonth by mutableStateOf(YearMonth.now())
    var calSelectedDay by mutableStateOf(LocalDate.now())
    var calGestureMode by mutableStateOf(CalendarGestureMode.MONTH)
    var calDayCounts by mutableStateOf<Map<String, Int>>(emptyMap())
    val monthMemosCache = mutableStateMapOf<YearMonth, Map<String, List<Memo>>>()
    private val monthFetchInFlight = mutableSetOf<YearMonth>()
    var calRefreshing by mutableStateOf(false)

    // Timeline + Filter state
    var timelineMemos by mutableStateOf<List<Memo>>(emptyList())
    var timelineNextToken by mutableStateOf("")
    var timelineSearch by mutableStateOf("")
    var timelineFilterView by mutableStateOf<MemoView?>(null)
    var timelineFilterTag by mutableStateOf<String?>(null)
    var timelineRefreshing by mutableStateOf(false)
    var timelineLoadingMore by mutableStateOf(false)

    // Tasks (#todo / #done) state
    var tasksTabMode by mutableStateOf("todo") // "todo" | "done"
    var todoMemos by mutableStateOf<List<Memo>>(emptyList())
    var doneMemos by mutableStateOf<List<Memo>>(emptyList())
    var tasksRefreshing by mutableStateOf(false)
    // Pending 1-second visual flip (memo.name -> targetTag "done" | "todo") before committing & moving between lists
    val pendingTaskFlips = mutableStateMapOf<String, String>()
    private val pendingTaskJobs = HashMap<String, Job>()

    // Organize (Views & Tags)
    var memoViews by mutableStateOf<List<MemoView>>(emptyList())
    var tagStats by mutableStateOf<List<TagStat>>(emptyList())
    var organizeRefreshing by mutableStateOf(false)

    // AI Model settings
    var aiProviderType by mutableStateOf(config.aiConfig.providerType)
    var aiEndpoint by mutableStateOf(config.aiConfig.endpoint)
    var aiModel by mutableStateOf(config.aiConfig.model)
    var aiApiKey by mutableStateOf(config.aiConfig.apiKey)
    var aiTesting by mutableStateOf(false)
    var aiTestMsg by mutableStateOf("")
    var aiTestOk by mutableStateOf(false)

    // Update checker (1-hour throttled + ETag 304 + in-app APK installer)
    var updateChecking by mutableStateOf(false)
    var updateInstalling by mutableStateOf(false)
    var updateProgress by mutableStateOf("")
    var updateProgressFraction by mutableFloatStateOf(0f)
    var updateResult by mutableStateOf(hydrateUpdateCache(config.updateCache))
    private var lastUpdateAttemptMs: Long = config.updateCache.lastCheckedAt
    private var updateInFlight = false
    private val startedAtMs = System.currentTimeMillis()

    init {
        if (config.serverUrl.isNotBlank() &&
            (config.accessToken.isNotBlank() || (config.username.isNotBlank() && config.password.isNotBlank()))
        ) {
            autoLoggingIn = true
            scope.launch {
                performLogin(config.serverUrl, config.accessToken, config.username, config.password, silent = false)
                autoLoggingIn = false
            }
        }
        scope.launch {
            delay(3000)
            maybeAutoCheckUpdates()
        }
    }

    fun tr(key: String, vararg args: Any): String = I18n.tr(language, key, *args)

    fun showToast(msg: String) {
        if (msg.isNotBlank()) {
            Toast.makeText(appContext, msg, Toast.LENGTH_SHORT).show()
        }
    }

    private fun persistConfig() {
        config = config.copy(
            serverUrl = serverUrlInput.trim(),
            accessToken = tokenInput.trim(),
            username = usernameInput.trim(),
            password = passwordInput,
            themeMode = themeMode,
            accentId = accentId,
            language = language,
            aiConfig = currentAiConfig(),
        )
        store.save(config)
        CacaWidgetUpdater.refreshAll(appContext)
    }

    fun currentAiConfig(): AiConfig = AiConfig(
        providerType = aiProviderType.trim().ifEmpty { "OPENAI" },
        endpoint = aiEndpoint.trim(),
        model = aiModel.trim(),
        apiKey = aiApiKey.trim(),
    )

    fun saveAiSettings() {
        persistConfig()
        showToast(tr("settings.aiSaved"))
    }

    fun testAiConnection() {
        if (aiTesting) return
        val cfg = currentAiConfig()
        aiTesting = true
        aiTestMsg = ""
        aiTestOk = false
        scope.launch {
            try {
                AiClient.testConnection(cfg)
                aiTestOk = true
                aiTestMsg = tr("settings.aiTestOk")
            } catch (e: Exception) {
                aiTestOk = false
                aiTestMsg = e.message ?: "连接失败"
            } finally {
                aiTesting = false
            }
        }
    }

    private fun syncWidgetsFromTodos(todos: List<Memo>) {
        val items = todos.take(5).map { m ->
            val (title, _) = m.splitTitleAndDetails()
            WidgetTodoItem(
                name = m.name,
                title = title,
                timeLabel = formatCompactDate(m.effectiveTime),
                content = m.content,
            )
        }
        store.saveWidgetTodos(items, todos.size)
        CacaWidgetUpdater.refreshAll(appContext)
    }

    fun updateThemeMode(mode: String) {
        themeMode = mode
        persistConfig()
    }

    fun updateAccent(id: String) {
        accentId = id
        persistConfig()
    }

    fun updateLanguage(lang: String) {
        language = lang
        persistConfig()
    }

    fun submitLogin() {
        if (loginBusy) return
        scope.launch {
            performLogin(serverUrlInput, tokenInput, usernameInput, passwordInput, silent = false)
        }
    }

    private suspend fun performLogin(
        url: String,
        token: String,
        username: String,
        password: String,
        silent: Boolean,
    ) {
        loginBusy = true
        loginError = ""
        try {
            val (user, profile) = client.login(url, token, username, password)
            currentUser = user
            instanceProfile = profile
            serverUrlInput = client.currentBaseUrl()
            tokenInput = token.trim()
            usernameInput = username.trim()
            passwordInput = password
            loggedIn = true
            persistConfig()
            refreshAllData()
        } catch (e: Exception) {
            if (!silent) {
                loginError = e.message ?: e.javaClass.simpleName
            }
            loggedIn = false
        } finally {
            loginBusy = false
        }
    }

    fun logout() {
        scope.launch {
            client.signOut()
            loggedIn = false
            settingsOpen = false
            editorOpen = false
            tokenInput = ""
            passwordInput = ""
            currentUser = app.caca.memos.data.User()
            monthMemosCache.clear()
            monthFetchInFlight.clear()
            timelineMemos = emptyList()
            todoMemos = emptyList()
            doneMemos = emptyList()
            pendingTaskJobs.values.forEach { it.cancel() }
            pendingTaskJobs.clear()
            pendingTaskFlips.clear()
            memoViews = emptyList()
            tagStats = emptyList()
            calDayCounts = emptyMap()
            persistConfig()
        }
    }

    fun refreshAllData(silent: Boolean = false) {
        if (!loggedIn) return
        // Invalidate cached non-active months so moved/edited memos stay consistent,
        // while keeping both viewed month and selected-day month fresh!
        val viewMonth = calMonth
        val selMonth = YearMonth.from(calSelectedDay)
        val staleKeys = monthMemosCache.keys.filter { it != viewMonth && it != selMonth }
        for (k in staleKeys) {
            monthMemosCache.remove(k)
        }
        scope.launch { loadStatsAndViews(silent = silent) }
        scope.launch { loadCalendarMonth(viewMonth, force = true, prefetchNeighbors = true, silent = silent) }
        if (selMonth != viewMonth) {
            scope.launch { loadCalendarMonth(selMonth, force = true, prefetchNeighbors = false, silent = true) }
        }
        scope.launch { loadTimeline(reset = true, silent = silent) }
        scope.launch { loadTasks(silent = silent) }
    }

    suspend fun loadStatsAndViews(silent: Boolean = false) {
        val uName = currentUser.normalizedName()
        if (uName.isEmpty()) return
        if (!silent) organizeRefreshing = true
        try {
            val stats = runCatching { client.getUserStats(uName) }.getOrNull()
            if (stats != null) {
                val counts = HashMap<String, Int>()
                for (ts in stats.memoDisplayTimestamps) {
                    val d = parseIsoLocalDate(ts)?.toString() ?: continue
                    counts[d] = (counts[d] ?: 0) + 1
                }
                calDayCounts = counts
                tagStats = stats.tagCount.entries
                    .map { TagStat(it.key, it.value) }
                    .sortedWith(compareByDescending<TagStat> { it.count }.thenBy { it.name.lowercase() })
            }
            val views = runCatching { client.listMemoViews(uName) }.getOrNull()
            if (views != null) {
                memoViews = views
            }
        } finally {
            if (!silent) organizeRefreshing = false
        }
    }

    fun switchCalendarMonth(target: YearMonth) {
        calMonth = target
        // Mobile design: swiping months left/right ONLY browses the calendar grid;
        // calSelectedDay (and the bottom memo list) stays unchanged until user taps a specific day!
        scope.launch { loadCalendarMonth(target, force = false, prefetchNeighbors = true) }
    }

    fun jumpCalendarToday() {
        val today = LocalDate.now()
        calMonth = YearMonth.from(today)
        calSelectedDay = today
        scope.launch { loadCalendarMonth(calMonth, force = false, prefetchNeighbors = true) }
    }

    fun memosForDate(date: LocalDate): List<Memo> {
        val byDay = monthMemosCache[YearMonth.from(date)].orEmpty()
        return byDay[date.toString()].orEmpty()
    }

    fun ensureMonthLoaded(ym: YearMonth, prefetchNeighbors: Boolean = false) {
        if (!loggedIn) return
        if (!monthMemosCache.containsKey(ym) && !monthFetchInFlight.contains(ym)) {
            scope.launch { loadCalendarMonth(ym, force = false, prefetchNeighbors = prefetchNeighbors, silent = true) }
        } else if (prefetchNeighbors) {
            scope.launch { loadCalendarMonth(ym, force = false, prefetchNeighbors = true, silent = true) }
        }
    }

    fun calendarVisibleMemos(): List<Memo> = memosForDate(calSelectedDay)

    suspend fun loadCalendarMonth(
        ym: YearMonth,
        force: Boolean = false,
        prefetchNeighbors: Boolean = true,
        silent: Boolean = false,
    ) {
        if (!loggedIn) return
        val needsFetch = force || !monthMemosCache.containsKey(ym)
        if (needsFetch && monthFetchInFlight.add(ym)) {
            if (!silent) calRefreshing = true
            try {
                val zone = ZoneId.systemDefault()
                val startIso = ym.atDay(1).atStartOfDay(zone).toInstant().toString()
                val endIso = ym.plusMonths(1).atDay(1).atStartOfDay(zone).toInstant().toString()
                val filter = """parent == null && created_ts >= timestamp("$startIso") && created_ts < timestamp("$endIso")"""
                val collected = mutableListOf<Memo>()
                var pageTok = ""
                var guard = 0
                while (guard < 6) {
                    val (batch, next) = client.listMemos(
                        pageSize = 100,
                        pageToken = pageTok,
                        filter = filter,
                        orderBy = "pinned desc, create_time desc",
                    )
                    collected.addAll(batch)
                    if (next.isBlank() || batch.isEmpty()) break
                    pageTok = next
                    guard++
                }
                val grouped = HashMap<String, MutableList<Memo>>()
                for (m in collected) {
                    val key = m.dayKey()
                    if (key.isNotEmpty()) {
                        grouped.computeIfAbsent(key) { mutableListOf() }.add(m)
                    }
                }
                grouped.values.forEach { list ->
                    list.sortWith(compareByDescending<Memo> { it.pinned }.thenByDescending { it.effectiveTime })
                }
                monthMemosCache[ym] = grouped
            } catch (e: Exception) {
                if (!silent) showToast(e.message ?: "加载月历失败")
            } finally {
                monthFetchInFlight.remove(ym)
                if (!silent) calRefreshing = false
            }
        }
        if (prefetchNeighbors) {
            val prev = ym.minusMonths(1)
            val next = ym.plusMonths(1)
            if (!monthMemosCache.containsKey(prev) && !monthFetchInFlight.contains(prev)) {
                scope.launch { loadCalendarMonth(prev, force = false, prefetchNeighbors = false, silent = true) }
            }
            if (!monthMemosCache.containsKey(next) && !monthFetchInFlight.contains(next)) {
                scope.launch { loadCalendarMonth(next, force = false, prefetchNeighbors = false, silent = true) }
            }
        }
    }

    fun setTimelineFilter(view: MemoView? = null, tag: String? = null) {
        timelineFilterView = view
        timelineFilterTag = tag
        activeTab = BottomTab.TIMELINE
        scope.launch { loadTimeline(reset = true) }
    }

    fun setSearchQuery(q: String) {
        timelineSearch = q
        scope.launch { loadTimeline(reset = true) }
    }

    suspend fun loadTimeline(reset: Boolean, silent: Boolean = false) {
        if (!loggedIn) return
        if (reset) {
            if (!silent) timelineRefreshing = true
        } else {
            if (timelineLoadingMore || timelineNextToken.isBlank()) return
            timelineLoadingMore = true
        }
        try {
            val filters = mutableListOf("parent == null")
            timelineFilterView?.filter?.trim()?.takeIf { it.isNotEmpty() }?.let { filters.add("($it)") }
            timelineFilterTag?.trim()?.takeIf { it.isNotEmpty() }?.let {
                val esc = it.replace("\"", "\\\"")
                filters.add(""""$esc" in tags""")
            }
            timelineSearch.trim().takeIf { it.isNotEmpty() }?.let {
                val esc = it.replace("\"", "\\\"")
                filters.add("content.contains(\"$esc\")")
            }
            val combined = filters.joinToString(" && ")
            val (batch, next) = client.listMemos(
                pageSize = 30,
                pageToken = if (reset) "" else timelineNextToken,
                filter = combined,
                orderBy = "pinned desc, create_time desc",
            )
            timelineMemos = if (reset) batch else (timelineMemos + batch).distinctBy { it.name }
            timelineNextToken = next
        } catch (e: Exception) {
            if (!silent) showToast(e.message ?: "加载时间线失败")
        } finally {
            if (!silent) timelineRefreshing = false
            timelineLoadingMore = false
        }
    }

    suspend fun loadTasks(silent: Boolean = false) {
        if (!loggedIn) return
        if (!silent) tasksRefreshing = true
        try {
            val (todos, _) = client.listMemos(pageSize = 100, filter = """parent == null && "todo" in tags""")
            val (dones, _) = client.listMemos(pageSize = 100, filter = """parent == null && "done" in tags""")
            // Desktop parity: #todo earliest -> latest, #done latest -> earliest
            todoMemos = todos.sortedBy { it.effectiveTime }
            doneMemos = dones.sortedByDescending { it.effectiveTime }
            syncWidgetsFromTodos(todoMemos)
        } catch (e: Exception) {
            if (!silent) showToast(e.message ?: "加载待办失败")
        } finally {
            if (!silent) tasksRefreshing = false
        }
    }

    fun openNewEditor(date: LocalDate = calSelectedDay) {
        editingMemo = null
        editorInitialDate = date
        editorOpen = true
    }

    fun openEditEditor(memo: Memo) {
        editingMemo = memo
        editorInitialDate = memo.localDate() ?: LocalDate.now()
        editorOpen = true
    }

    suspend fun saveMemoFromEditor(
        content: String,
        date: LocalDate,
        time: LocalTime,
        timeExplicitlySet: Boolean,
        pinned: Boolean,
        attachments: List<Attachment>,
    ): Result<Memo> = runCatching {
        val editing = editingMemo
        val isoTime = localDateTimeToIsoTime(date, time)
        val saved = if (editing == null) {
            val customDateTime = date != LocalDate.now() || timeExplicitlySet
            client.createMemo(
                content = content,
                visibility = "PRIVATE",
                pinned = pinned,
                createTime = if (customDateTime) isoTime else "",
                attachments = attachments,
            )
        } else {
            val origDt = editing.localDateTime()
            val dateChanged = origDt?.toLocalDate() != date
            val timeChanged = origDt?.toLocalTime()?.truncatedTo(ChronoUnit.MINUTES) != time.truncatedTo(ChronoUnit.MINUTES)
            val updated = client.updateMemo(
                memoName = editing.name,
                content = content,
                pinned = pinned,
                createTime = if (dateChanged || timeChanged) isoTime else null,
            )
            if (attachments.map { it.name } != editing.attachments.map { it.name }) {
                client.setMemoAttachments(editing.name, attachments)
            }
            updated
        }
        if (editing == null) {
            store.clearDraft()
        }
        editorOpen = false
        editingMemo = null
        refreshAllData(silent = true)
        saved
    }

    fun toggleTodoOrDone(memo: Memo, targetTag: String) {
        val opposite = if (targetTag == "todo") "done" else "todo"
        val nextContent = toggleStatusTagContent(memo.content, targetTag, opposite)
        scope.launch {
            try {
                client.updateMemo(memoName = memo.name, content = nextContent)
                refreshAllData(silent = true)
            } catch (e: Exception) {
                showToast(e.message ?: "更新状态失败")
            }
        }
    }

    // Tasks page 1-second delayed toggle:
    // 1. Flips icon/color immediately (tap again within 1s to undo!).
    // 2. After 1s, optimistically moves the item between Todo <-> Done lists (smooth item fade/slide, NO pull-to-refresh spinner!).
    // 3. Commits to server & silently syncs all caches in background (reverts cleanly on error).
    fun toggleTaskWithDelay(memo: Memo, targetTag: String) {
        if (pendingTaskFlips.containsKey(memo.name)) {
            pendingTaskJobs.remove(memo.name)?.cancel()
            pendingTaskFlips.remove(memo.name)
            return
        }
        val opposite = if (targetTag == "todo") "done" else "todo"
        val nextContent = toggleStatusTagContent(memo.content, targetTag, opposite)
        pendingTaskFlips[memo.name] = targetTag
        val job = scope.launch {
            try {
                delay(1000L)
                // Optimistically update local lists right at 1.0s for instant smooth item disappear/appear animation
                val nextTags = memo.tags.filterNot { it.equals(opposite, ignoreCase = true) || it.equals(targetTag, ignoreCase = true) } + targetTag
                val optimistic = memo.copy(content = nextContent, tags = nextTags)
                if (targetTag == "done") {
                    todoMemos = todoMemos.filterNot { it.name == memo.name }
                    doneMemos = (doneMemos.filterNot { it.name == memo.name } + optimistic)
                        .sortedByDescending { it.effectiveTime }
                } else {
                    doneMemos = doneMemos.filterNot { it.name == memo.name }
                    todoMemos = (todoMemos.filterNot { it.name == memo.name } + optimistic)
                        .sortedBy { it.effectiveTime }
                }
                syncWidgetsFromTodos(todoMemos)
                pendingTaskFlips.remove(memo.name)

                client.updateMemo(memoName = memo.name, content = nextContent)
                refreshAllData(silent = true)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                showToast(e.message ?: "更新状态失败")
                loadTasks(silent = true)
            } finally {
                pendingTaskFlips.remove(memo.name)
                pendingTaskJobs.remove(memo.name)
            }
        }
        pendingTaskJobs[memo.name] = job
    }

    fun toggleMemoCheckbox(memo: Memo, lineIndex: Int) {
        val nextContent = toggleCheckboxAtLine(memo.content, lineIndex)
        if (nextContent == memo.content) return
        scope.launch {
            try {
                client.updateMemo(memoName = memo.name, content = nextContent)
                refreshAllData(silent = true)
            } catch (e: Exception) {
                showToast(e.message ?: "更新待办框失败")
            }
        }
    }

    fun togglePin(memo: Memo) {
        scope.launch {
            try {
                client.updateMemo(memoName = memo.name, pinned = !memo.pinned)
                refreshAllData(silent = true)
            } catch (e: Exception) {
                showToast(e.message ?: "置顶操作失败")
            }
        }
    }

    fun deleteMemo(memo: Memo) {
        scope.launch {
            try {
                client.deleteMemo(memo.name)
                refreshAllData(silent = true)
            } catch (e: Exception) {
                showToast(e.message ?: "删除失败")
            }
        }
    }

    fun createView(title: String, filter: String) {
        val uName = currentUser.normalizedName()
        if (uName.isEmpty() || title.isBlank()) return
        scope.launch {
            try {
                client.createMemoView(uName, title, filter)
                loadStatsAndViews()
            } catch (e: Exception) {
                showToast(e.message ?: "创建视图失败")
            }
        }
    }

    fun deleteView(view: MemoView) {
        scope.launch {
            try {
                client.deleteMemoView(view.name)
                if (timelineFilterView?.name == view.name) {
                    timelineFilterView = null
                }
                loadStatsAndViews()
            } catch (e: Exception) {
                showToast(e.message ?: "删除视图失败")
            }
        }
    }

    // ===== 1-hour Throttled Auto-Update Check (Desktop Parity) =====
    private fun hydrateUpdateCache(cache: UpdateCache): UpdateResult {
        if (cache.latestVersion.isBlank()) return UpdateResult()
        // Ignore stale desktop-only cached release if user upgrades from v0.1.0 probe
        if (cache.releaseUrl.isNotBlank() && !cache.releaseUrl.contains("android", ignoreCase = true) && cache.latestVersion == "0.1.7") {
            return UpdateResult()
        }
        val cmp = compareSemver(cache.latestVersion, BuildConfig.VERSION_NAME)
        return if (cmp > 0) {
            UpdateResult(
                checked = true,
                hasUpdate = true,
                latestVersion = cache.latestVersion,
                releaseUrl = cache.releaseUrl,
                assetName = cache.assetName,
                downloadUrl = cache.downloadUrl,
                etag = cache.etag,
            )
        } else {
            UpdateResult(
                checked = true,
                isLatest = true,
                latestVersion = cache.latestVersion,
                releaseUrl = cache.releaseUrl,
                assetName = cache.assetName,
                downloadUrl = cache.downloadUrl,
                etag = cache.etag,
            )
        }
    }

    fun maybeAutoCheckUpdates() {
        val now = System.currentTimeMillis()
        if (now - startedAtMs < 2500L) return
        if (updateInFlight) return
        if (lastUpdateAttemptMs > 0L && now - lastUpdateAttemptMs < 3_600_000L) return
        runUpdateCheck(silent = true)
    }

    fun checkUpdatesManual() {
        runUpdateCheck(silent = false)
    }

    private fun runUpdateCheck(silent: Boolean) {
        if (updateInFlight) return
        updateInFlight = true
        lastUpdateAttemptMs = System.currentTimeMillis()
        if (!silent) updateChecking = true
        val cached = config.updateCache
        val etag = if (cached.latestVersion.isNotBlank()) cached.etag else ""

        scope.launch {
            try {
                val res = client.checkGithubUpdate(BuildConfig.VERSION_NAME, etag)
                val now = System.currentTimeMillis()
                if (res.notModified) {
                    val nextCache = cached.copy(lastCheckedAt = now, etag = res.etag.ifBlank { cached.etag })
                    config = config.copy(updateCache = nextCache)
                    store.save(config)
                    val hydrated = hydrateUpdateCache(nextCache)
                    if (hydrated.checked) updateResult = hydrated
                } else if (res.error.isNotEmpty()) {
                    if (!silent) updateResult = res
                } else {
                    val nextCache = UpdateCache(
                        lastCheckedAt = now,
                        etag = res.etag,
                        latestVersion = res.latestVersion,
                        releaseUrl = res.releaseUrl,
                        assetName = res.assetName,
                        downloadUrl = res.downloadUrl,
                    )
                    config = config.copy(updateCache = nextCache)
                    store.save(config)
                    updateResult = res
                }
            } finally {
                updateInFlight = false
                if (!silent) updateChecking = false
            }
        }
    }

    fun installAndroidUpdate() {
        if (updateInstalling) return
        val res = updateResult
        if (!res.hasUpdate) return
        val url = res.downloadUrl.trim()
        if (url.isEmpty()) {
            val fallback = res.releaseUrl.ifBlank { "https://github.com/hagemon/caca/releases" }
            val intent = Intent(Intent.ACTION_VIEW, Uri.parse(fallback)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            appContext.startActivity(intent)
            return
        }

        updateInstalling = true
        updateProgress = "0%"
        updateProgressFraction = 0f
        scope.launch {
            try {
                val updatesDir = File(appContext.cacheDir, "updates")
                val apkName = res.assetName.ifBlank { "caca-android-${res.latestVersion}.apk" }
                val targetFile = File(updatesDir, apkName)
                var lastUiMs = 0L
                var maxFrac = 0f
                client.downloadFile(url, targetFile) { downloaded, total ->
                    if (total > 0) {
                        val rawFrac = (downloaded.toFloat() / total.toFloat()).coerceIn(0f, 1f)
                        val monoFrac = maxOf(maxFrac, rawFrac)
                        val nowMs = System.currentTimeMillis()
                        if (monoFrac >= 1f || monoFrac - maxFrac >= 0.015f || nowMs - lastUiMs >= 40L) {
                            maxFrac = monoFrac
                            lastUiMs = nowMs
                            val pct = "${(monoFrac * 100f).toInt().coerceIn(0, 100)}%"
                            scope.launch {
                                updateProgressFraction = monoFrac
                                updateProgress = pct
                            }
                        }
                    }
                }
                updateProgressFraction = 1f
                updateProgress = "100%"
                delay(180L)
                val uri = FileProvider.getUriForFile(
                    appContext,
                    "${appContext.packageName}.fileprovider",
                    targetFile,
                )
                val installIntent = Intent(Intent.ACTION_VIEW).apply {
                    setDataAndType(uri, "application/vnd.android.package-archive")
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                }
                appContext.startActivity(installIntent)
            } catch (e: Exception) {
                showToast(e.message ?: "下载更新失败")
            } finally {
                updateInstalling = false
                updateProgress = ""
                updateProgressFraction = 0f
            }
        }
    }
}
