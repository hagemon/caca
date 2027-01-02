package app.caca.memos.data

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

class PrefsStore(context: Context) {
    private val prefs = context.getSharedPreferences("caca_android_prefs", Context.MODE_PRIVATE)

    fun load(): AppConfig = AppConfig(
        serverUrl = prefs.getString("serverUrl", "") ?: "",
        accessToken = prefs.getString("accessToken", "") ?: "",
        username = prefs.getString("username", "") ?: "",
        password = prefs.getString("password", "") ?: "",
        themeMode = prefs.getString("themeMode", "system") ?: "system",
        accentId = prefs.getString("accentId", "pine") ?: "pine",
        language = prefs.getString("language", "zh-CN") ?: "zh-CN",
        updateCache = UpdateCache(
            lastCheckedAt = prefs.getLong("updateLastCheckedAt", 0L),
            etag = prefs.getString("updateEtag", "") ?: "",
            latestVersion = prefs.getString("updateLatestVersion", "") ?: "",
            releaseUrl = prefs.getString("updateReleaseUrl", "") ?: "",
            assetName = prefs.getString("updateAssetName", "") ?: "",
            downloadUrl = prefs.getString("updateDownloadUrl", "") ?: "",
        ),
        aiConfig = AiConfig(
            providerType = prefs.getString("aiProviderType", "OPENAI") ?: "OPENAI",
            endpoint = prefs.getString("aiEndpoint", "") ?: "",
            model = prefs.getString("aiModel", "") ?: "",
            apiKey = prefs.getString("aiApiKey", "") ?: "",
        ),
    )

    fun save(cfg: AppConfig) {
        prefs.edit()
            .putString("serverUrl", cfg.serverUrl)
            .putString("accessToken", cfg.accessToken)
            .putString("username", cfg.username)
            .putString("password", cfg.password)
            .putString("themeMode", cfg.themeMode)
            .putString("accentId", cfg.accentId)
            .putString("language", cfg.language)
            .putLong("updateLastCheckedAt", cfg.updateCache.lastCheckedAt)
            .putString("updateEtag", cfg.updateCache.etag)
            .putString("updateLatestVersion", cfg.updateCache.latestVersion)
            .putString("updateReleaseUrl", cfg.updateCache.releaseUrl)
            .putString("updateAssetName", cfg.updateCache.assetName)
            .putString("updateDownloadUrl", cfg.updateCache.downloadUrl)
            .putString("aiProviderType", cfg.aiConfig.providerType)
            .putString("aiEndpoint", cfg.aiConfig.endpoint)
            .putString("aiModel", cfg.aiConfig.model)
            .putString("aiApiKey", cfg.aiConfig.apiKey)
            .apply()
    }

    fun saveWidgetTodos(items: List<WidgetTodoItem>, totalCount: Int) {
        val arr = JSONArray()
        for (item in items.take(5)) {
            arr.put(
                JSONObject()
                    .put("name", item.name)
                    .put("title", item.title)
                    .put("timeLabel", item.timeLabel)
                    .put("content", item.content),
            )
        }
        prefs.edit()
            .putString("widgetTodosJson", arr.toString())
            .putInt("widgetTodoCount", totalCount)
            .apply()
    }

    fun loadWidgetTodos(): Pair<List<WidgetTodoItem>, Int> {
        val raw = prefs.getString("widgetTodosJson", "") ?: ""
        val count = prefs.getInt("widgetTodoCount", 0)
        if (raw.isBlank()) return emptyList<WidgetTodoItem>() to count
        val out = mutableListOf<WidgetTodoItem>()
        runCatching {
            val arr = JSONArray(raw)
            for (i in 0 until arr.length()) {
                val o = arr.optJSONObject(i) ?: continue
                out.add(
                    WidgetTodoItem(
                        name = o.optString("name", ""),
                        title = o.optString("title", ""),
                        timeLabel = o.optString("timeLabel", ""),
                        content = o.optString("content", ""),
                    ),
                )
            }
        }
        return out to count
    }

    fun loadDraft(): Triple<String, List<String>, Boolean> {
        val text = prefs.getString("draftContent", "") ?: ""
        val tagsRaw = prefs.getString("draftTags", "") ?: ""
        val tags = tagsRaw.split(",").map { it.trim() }.filter { it.isNotEmpty() }
        val pinned = prefs.getBoolean("draftPinned", false)
        return Triple(text, tags, pinned)
    }

    fun saveDraft(content: String, tags: List<String>, pinned: Boolean) {
        prefs.edit()
            .putString("draftContent", content)
            .putString("draftTags", tags.joinToString(","))
            .putBoolean("draftPinned", pinned)
            .apply()
    }

    fun clearDraft() {
        prefs.edit()
            .remove("draftContent")
            .remove("draftTags")
            .remove("draftPinned")
            .apply()
    }
}
