package app.caca.memos.data

import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter

data class InstanceProfile(
    val version: String = "",
    val accessMode: String = "",
)

data class User(
    val name: String = "",
    val username: String = "",
    val displayName: String = "",
    val avatarUrl: String = "",
    val role: String = "",
) {
    fun displayLabel(): String = displayName.ifBlank { username.ifBlank { name.removePrefix("users/") } }
    fun normalizedName(): String = when {
        name.startsWith("users/") -> name
        name.isNotBlank() -> "users/$name"
        username.isNotBlank() -> "users/$username"
        else -> ""
    }
}

data class Attachment(
    val name: String = "",
    val filename: String = "",
    val type: String = "",
    val size: Long = 0L,
    val externalLink: String = "",
) {
    fun uid(): String = name.removePrefix("attachments/").trim()
    fun isImage(): Boolean = type.startsWith("image/", ignoreCase = true) ||
        filename.lowercase().let {
            it.endsWith(".png") || it.endsWith(".jpg") || it.endsWith(".jpeg") ||
                it.endsWith(".webp") || it.endsWith(".gif")
        }
}

data class Memo(
    val name: String = "",
    val state: String = "NORMAL",
    val creator: String = "",
    val createTime: String = "",
    val updateTime: String = "",
    val displayTime: String = "",
    val content: String = "",
    val visibility: String = "PRIVATE",
    val tags: List<String> = emptyList(),
    val pinned: Boolean = false,
    val attachments: List<Attachment> = emptyList(),
) {
    val effectiveTime: String get() = displayTime.ifBlank { createTime }

    fun localDate(): LocalDate? = parseIsoLocalDate(effectiveTime)

    fun localDateTime(): LocalDateTime? = parseIsoLocalDateTime(effectiveTime)

    fun dayKey(): String = localDate()?.toString().orEmpty()

    fun timeLabel(): String = formatLocalTime(effectiveTime)

    fun dateTimeLabel(): String = formatLocalDateTime(effectiveTime)

    fun hasTag(tag: String): Boolean {
        val want = sanitizeTag(tag)
        if (want.isEmpty()) return false
        return tags.any { it.equals(want, ignoreCase = true) } ||
            extractInlineTags(content).any { it.equals(want, ignoreCase = true) }
    }

    fun isTodo(): Boolean = hasTag("todo")
    fun isDone(): Boolean = hasTag("done")

    /** Extracts a concise single-line title + optional supporting detail line (for compact lists & calendar pills). */
    fun splitTitleAndDetails(): Pair<String, String> {
        val lines = content.lines()
            .map { stripStandaloneTags(it).trim() }
            .filter { it.isNotEmpty() }
        if (lines.isEmpty()) return Pair(content.trim().take(40).ifEmpty { "无标题" }, "")
        val rawTitle = lines.first()
            .removePrefix("#### ")
            .removePrefix("### ")
            .removePrefix("## ")
            .removePrefix("# ")
            .removePrefix("- [ ] ")
            .removePrefix("- [x] ")
            .removePrefix("- [X] ")
            .removePrefix("- ")
            .removePrefix("* ")
            .replace("**", "")
            .replace("`", "")
            .trim()
        val detail = lines.drop(1).joinToString(" · ").take(120)
        return Pair(rawTitle.ifEmpty { "无标题" }, detail)
    }

    fun shortPillTitle(): String {
        val (title, _) = splitTitleAndDetails()
        return title.take(14)
    }
}

data class MemoView(
    val name: String = "",
    val title: String = "",
    val filter: String = "",
)

data class UserStats(
    val totalMemoCount: Int = 0,
    val tagCount: Map<String, Int> = emptyMap(),
    val memoDisplayTimestamps: List<String> = emptyList(),
)

data class TagStat(
    val name: String,
    val count: Int,
)

data class UpdateCache(
    val lastCheckedAt: Long = 0L,
    val etag: String = "",
    val latestVersion: String = "",
    val releaseUrl: String = "",
    val assetName: String = "",
    val downloadUrl: String = "",
)

data class UpdateResult(
    val checked: Boolean = false,
    val hasUpdate: Boolean = false,
    val isLatest: Boolean = false,
    val notModified: Boolean = false,
    val latestVersion: String = "",
    val releaseUrl: String = "",
    val assetName: String = "",
    val downloadUrl: String = "",
    val etag: String = "",
    val error: String = "",
)

data class AiConfig(
    val providerType: String = "OPENAI", // OPENAI | ANTHROPIC
    val endpoint: String = "",
    val model: String = "",
    val apiKey: String = "",
) {
    fun isReady(): Boolean = endpoint.isNotBlank() && model.isNotBlank() && apiKey.isNotBlank()
}

data class DecomposedTask(
    val date: String, // YYYY-MM-DD
    val time: String = "17:30", // HH:mm
    val title: String,
    val content: String = "",
) {
    fun formattedMarkdown(todoTag: String = "todo"): String {
        val tag = sanitizeTag(todoTag).ifEmpty { "todo" }
        val cleanTitle = stripInlineTags(title)
        val cleanDetail = stripInlineTags(content)
        if (cleanTitle.isEmpty()) return "#$tag"
        return if (cleanDetail.isEmpty() || cleanDetail == cleanTitle) {
            "$cleanTitle\n#$tag"
        } else {
            "$cleanTitle\n$cleanDetail\n#$tag"
        }
    }

    private fun stripInlineTags(s: String): String {
        var out = s.trim()
        for (t in extractInlineTags(out)) {
            out = removeTagFromContent(out, t)
        }
        return out.trim()
    }
}

data class WidgetTodoItem(
    val name: String,
    val title: String,
    val timeLabel: String,
    val content: String,
)

data class AppConfig(
    val serverUrl: String = "",
    val accessToken: String = "",
    val username: String = "",
    val password: String = "",
    val themeMode: String = "system", // system | light | dark
    val accentId: String = "pine", // pine | sunbeam | cobalt | iris | vermilion
    val language: String = "zh-CN", // zh-CN | zh-TW | en
    val updateCache: UpdateCache = UpdateCache(),
    val aiConfig: AiConfig = AiConfig(),
)

private val ZONE: ZoneId = ZoneId.systemDefault()
private val FMT_HM: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm")
private val FMT_MD_HM: DateTimeFormatter = DateTimeFormatter.ofPattern("MM-dd HH:mm")
private val FMT_MD: DateTimeFormatter = DateTimeFormatter.ofPattern("MM-dd")

fun parseIsoInstant(raw: String): Instant? {
    val s = raw.trim()
    if (s.isEmpty()) return null
    return runCatching { Instant.parse(s) }.getOrNull()
}

fun parseIsoLocalDate(raw: String): LocalDate? =
    parseIsoInstant(raw)?.atZone(ZONE)?.toLocalDate()

fun parseIsoLocalDateTime(raw: String): LocalDateTime? =
    parseIsoInstant(raw)?.atZone(ZONE)?.toLocalDateTime()

fun formatLocalTime(raw: String): String {
    val z = parseIsoInstant(raw)?.atZone(ZONE) ?: return ""
    return z.format(FMT_HM)
}

fun formatLocalDateTime(raw: String): String {
    val z = parseIsoInstant(raw)?.atZone(ZONE) ?: return ""
    val today = LocalDate.now(ZONE)
    return when (z.toLocalDate()) {
        today -> z.format(FMT_HM)
        today.minusDays(1) -> "昨天 ${z.format(FMT_HM)}"
        else -> z.format(FMT_MD_HM)
    }
}

fun formatCompactDate(raw: String): String {
    val z = parseIsoInstant(raw)?.atZone(ZONE) ?: return ""
    val today = LocalDate.now(ZONE)
    return when (z.toLocalDate()) {
        today -> z.format(FMT_HM)
        else -> z.format(FMT_MD)
    }
}

fun localDateTimeToIsoTime(date: LocalDate, time: LocalTime): String =
    date.atTime(time).atZone(ZONE).toInstant().toString()

fun localDateToIsoTime(date: LocalDate): String {
    val nowTime = LocalTime.now(ZONE)
    val t = if (date == LocalDate.now(ZONE)) nowTime else LocalTime.of(17, 30)
    return localDateTimeToIsoTime(date, t)
}

fun sanitizeTag(raw: String): String =
    raw.trim().removePrefix("#").trim().replace(Regex("\\s+"), "")

private val TAG_REGEX = Regex("""(?<=^|\s)#([^\s#]+)""")

fun extractInlineTags(content: String): List<String> {
    val seen = LinkedHashSet<String>()
    for (m in TAG_REGEX.findAll(content)) {
        val t = m.groupValues[1].trimEnd('.', ',', ';', '!', '?', '。', '，', '、')
        if (t.isNotEmpty() && !t.all { it == '#' }) {
            seen.add(t)
        }
    }
    return seen.toList()
}

fun stripStandaloneTags(line: String): String =
    line.replace(Regex("""(^|\s)#[^\s#]+"""), " ").trim()

/** Adds or removes #tag cleanly, matching Caca Desktop behavior. */
fun toggleStatusTagContent(content: String, targetTag: String, oppositeTag: String): String {
    val hasTarget = extractInlineTags(content).any { it.equals(targetTag, ignoreCase = true) }
    var cleaned = removeTagFromContent(content, targetTag)
    cleaned = removeTagFromContent(cleaned, oppositeTag)
    if (hasTarget) {
        return cleaned.trimEnd()
    }
    val base = cleaned.trimEnd()
    return if (base.isEmpty()) "#$targetTag" else "$base\n#$targetTag"
}

fun removeTagFromContent(content: String, tag: String): String {
    val escaped = Regex.escape(tag)
    val pattern = Regex("""(?i)(^|[ \t])#$escaped(?=$|\s)""")
    return content.lines()
        .map { line -> line.replace(pattern, "$1").trimEnd() }
        .dropLastWhile { it.isBlank() }
        .joinToString("\n")
}

fun stripTagLinesForEditor(content: String): Pair<String, List<String>> {
    val tags = extractInlineTags(content)
    val cleanedLines = content.lines().mapNotNull { line ->
        val trimmed = line.trim()
        if (trimmed.isNotEmpty() && Regex("""^(#[^\s#]+\s*)+$""").matches(trimmed)) {
            null
        } else {
            line
        }
    }
    val body = cleanedLines.dropLastWhile { it.isBlank() }.joinToString("\n")
    return Pair(body, tags)
}

fun composeContentWithTags(body: String, tags: List<String>): String {
    val cleanBody = body.trimEnd()
    val cleanTags = tags.map { sanitizeTag(it) }.filter { it.isNotEmpty() }.distinctBy { it.lowercase() }
    if (cleanTags.isEmpty()) return cleanBody
    val existingInline = extractInlineTags(cleanBody).map { it.lowercase() }.toSet()
    val toAppend = cleanTags.filter { it.lowercase() !in existingInline }
    if (toAppend.isEmpty()) return cleanBody
    val tagLine = toAppend.joinToString(" ") { "#$it" }
    return if (cleanBody.isEmpty()) tagLine else "$cleanBody\n$tagLine"
}

fun compareSemver(a: String, b: String): Int {
    fun parse(v: String): List<Int> = v.trim().removePrefix("v")
        .substringBefore("-")
        .split(".")
        .map { it.toIntOrNull() ?: 0 }
        .let { listOf(it.getOrElse(0) { 0 }, it.getOrElse(1) { 0 }, it.getOrElse(2) { 0 }) }
    val pa = parse(a)
    val pb = parse(b)
    for (i in 0..2) {
        if (pa[i] != pb[i]) return pa[i].compareTo(pb[i])
    }
    return 0
}
