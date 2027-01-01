package app.caca.memos.data

import android.content.Context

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
            .apply()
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
