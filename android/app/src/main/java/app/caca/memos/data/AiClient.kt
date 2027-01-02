package app.caca.memos.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.format.DateTimeFormatter
import java.time.format.TextStyle
import java.util.Locale
import java.util.concurrent.TimeUnit

object AiClient {
    const val DEFAULT_TASK_TIME = "17:30"
    private val JSON_MEDIA = "application/json; charset=utf-8".toMediaType()
    private val FMT_DT = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm")
    private val FMT_HM = DateTimeFormatter.ofPattern("HH:mm")

    private val http: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(45, TimeUnit.SECONDS)
        .writeTimeout(25, TimeUnit.SECONDS)
        .build()

    fun normalizeTime(raw: String): String? {
        val s = raw.trim().replace('：', ':')
        if (s.isEmpty()) return null
        val patterns = listOf("HH:mm", "H:mm", "HH:mm:ss", "H:mm:ss")
        for (p in patterns) {
            val parsed = runCatching { LocalTime.parse(s, DateTimeFormatter.ofPattern(p)) }.getOrNull()
            if (parsed != null) return parsed.format(FMT_HM)
        }
        return null
    }

    suspend fun testConnection(cfg: AiConfig) = withContext(Dispatchers.IO) {
        if (!cfg.isReady()) throw IOException("请完整填写接口地址、模型与 API Key")
        chatComplete(cfg, "Reply with OK.", "ping")
    }

    suspend fun decomposeTasks(
        cfg: AiConfig,
        inputText: String,
        baseDate: LocalDate = LocalDate.now(),
        now: LocalDateTime = LocalDateTime.now(),
        todoTag: String = "todo",
    ): List<DecomposedTask> = withContext(Dispatchers.IO) {
        if (!cfg.isReady()) throw IOException("请先在设置中配置 AI 模型")
        val cleanInput = inputText.trim()
        if (cleanInput.isEmpty()) throw IOException("请先输入需要拆解的内容")

        val baseDateStr = baseDate.toString()
        val baseWeekday = baseDate.dayOfWeek.getDisplayName(TextStyle.FULL, Locale.ENGLISH)
        val currentDtStr = now.format(FMT_DT)
        val currentWeekday = now.dayOfWeek.getDisplayName(TextStyle.FULL, Locale.ENGLISH)

        val systemPrompt = """
You are a concise task planner assistant for a personal Memos client.
Current local date and time: $currentDtStr ($currentWeekday).
Reference base date: $baseDateStr ($baseWeekday).

Given the user's free-form note, extract and decompose it into concrete, independent actionable todo items, each assigned to the right calendar date (YYYY-MM-DD) and 24-hour time (HH:mm).
Rules:
1. Resolve relative dates ("今天/today", "明天/tomorrow", "后天", "周五/Friday", "下周一", "1月5日", etc.) strictly relative to the reference base date $baseDateStr and current time $currentDtStr.
2. Resolve explicit or relative times ("上午10点" -> "10:00", "下午3点半" -> "15:30", "中午12点前" -> "12:00", "两小时后" -> compute from $currentDtStr, "今晚8点" -> "20:00", "下班前" -> "17:30", etc.) in 24-hour HH:mm format.
3. If a task has no specific date mentioned, assign "date" to $baseDateStr.
4. If a task has no specific time mentioned, ALWAYS default "time" to "$DEFAULT_TASK_TIME" (5:30 PM).
5. Split each task into concise fields in the same language as the user's input:
   - "title": Keep ONLY the most essential, ultra-concise core action (verb + core object, e.g., 4-10 Chinese characters or 2-5 English words). Strip out dates, times, recipients, departments, locations, and secondary details from "title".
   - "content": Put the remaining details (who to hand it to, department, location, requirements, notes, etc.) here. If there are no extra details beyond the title, set "content" to "".
   Example: Input "1月5日下午3点前将专家考评表交给综合部小张" -> {"date":"YYYY-01-05","time":"15:00","title":"提交专家考评表","content":"交给综合部小张"}
6. Do NOT include any hashtags or #tags (not even "#$todoTag") in "title" or "content"; the todo tag will be added automatically.
7. Return ONLY a valid JSON array with no extra prose or explanation, formatted exactly as:
[{"date":"YYYY-MM-DD","time":"HH:mm","title":"...","content":"..."}]
        """.trimIndent()

        val raw = chatComplete(cfg, systemPrompt, cleanInput)
        val tasks = parseDecomposedJson(raw, baseDateStr)
        if (tasks.isEmpty()) throw IOException("未从内容中识别出可拆解的任务")
        tasks
    }

    private fun chatComplete(cfg: AiConfig, systemPrompt: String, userPrompt: String): String {
        val pType = cfg.providerType.trim().uppercase()
        val endpoint = cfg.endpoint.trim().trimEnd('/')
        val model = cfg.model.trim()
        val apiKey = cfg.apiKey.trim()

        val isAnthropic = pType == "ANTHROPIC" || endpoint.lowercase().contains("anthropic.com")
        return if (isAnthropic) {
            anthropicComplete(endpoint, model, apiKey, systemPrompt, userPrompt)
        } else {
            openAiCompatComplete(endpoint, model, apiKey, systemPrompt, userPrompt)
        }
    }

    private fun openAiCompatComplete(
        endpoint: String,
        model: String,
        apiKey: String,
        systemPrompt: String,
        userPrompt: String,
    ): String {
        val target = if (endpoint.endsWith("/chat/completions")) endpoint else "$endpoint/chat/completions"
        val messages = JSONArray()
            .put(JSONObject().put("role", "system").put("content", systemPrompt))
            .put(JSONObject().put("role", "user").put("content", userPrompt))
        val payload = JSONObject()
            .put("model", model)
            .put("messages", messages)
            .put("temperature", 0.2)

        val reqBuilder = Request.Builder()
            .url(target)
            .header("Content-Type", "application/json")
            .post(payload.toString().toRequestBody(JSON_MEDIA))
        if (apiKey.isNotEmpty()) {
            reqBuilder.header("Authorization", "Bearer $apiKey")
        }

        http.newCall(reqBuilder.build()).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw IOException("AI HTTP ${resp.code}: ${raw.trim().take(160)}")
            }
            val root = JSONObject(raw)
            val content = root.optJSONArray("choices")
                ?.optJSONObject(0)
                ?.optJSONObject("message")
                ?.optString("content", "")
                .orEmpty()
                .trim()
            if (content.isEmpty()) throw IOException("模型返回内容为空")
            return content
        }
    }

    private fun anthropicComplete(
        endpoint: String,
        model: String,
        apiKey: String,
        systemPrompt: String,
        userPrompt: String,
    ): String {
        val target = when {
            endpoint.endsWith("/messages") -> endpoint
            endpoint.endsWith("/v1") -> "$endpoint/messages"
            else -> "$endpoint/v1/messages"
        }
        val messages = JSONArray()
            .put(JSONObject().put("role", "user").put("content", userPrompt))
        val payload = JSONObject()
            .put("model", model)
            .put("max_tokens", 1024)
            .put("system", systemPrompt)
            .put("messages", messages)

        val req = Request.Builder()
            .url(target)
            .header("Content-Type", "application/json")
            .header("x-api-key", apiKey)
            .header("anthropic-version", "2023-06-01")
            .post(payload.toString().toRequestBody(JSON_MEDIA))
            .build()

        http.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw IOException("AI HTTP ${resp.code}: ${raw.trim().take(160)}")
            }
            val root = JSONObject(raw)
            val arr = root.optJSONArray("content")
            val sb = StringBuilder()
            if (arr != null) {
                for (i in 0 until arr.length()) {
                    val b = arr.optJSONObject(i) ?: continue
                    if (b.optString("type") == "text") sb.append(b.optString("text", ""))
                }
            }
            val text = sb.toString().trim()
            if (text.isEmpty()) throw IOException("模型返回内容为空")
            return text
        }
    }

    private fun parseDecomposedJson(raw: String, fallbackDate: String): List<DecomposedTask> {
        var s = raw.trim()
        val fenceIdx = s.indexOf("```")
        if (fenceIdx >= 0) {
            s = s.substring(fenceIdx + 3)
            val nl = s.indexOf('\n')
            if (nl >= 0) s = s.substring(nl + 1)
            val endFence = s.lastIndexOf("```")
            if (endFence >= 0) s = s.substring(0, endFence)
            s = s.trim()
        }

        val arr: JSONArray = runCatching { JSONArray(s) }.getOrElse {
            val start = s.indexOf('[')
            val end = s.lastIndexOf(']')
            if (start >= 0 && end > start) {
                JSONArray(s.substring(start, end + 1))
            } else {
                val obj = JSONObject(s)
                obj.optJSONArray("tasks") ?: throw IOException("无法解析模型返回的任务列表")
            }
        }

        val out = mutableListOf<DecomposedTask>()
        for (i in 0 until arr.length()) {
            val o = arr.optJSONObject(i) ?: continue
            val rawTitle = o.optString("title", "").trim()
            val rawContent = o.optString("content", "").trim()
            val title = rawTitle.ifEmpty { rawContent.lineSequence().firstOrNull()?.trim().orEmpty() }
            if (title.isEmpty()) continue
            val detail = if (rawTitle.isEmpty()) {
                rawContent.lineSequence().drop(1).joinToString("\n").trim()
            } else if (rawContent == rawTitle) {
                ""
            } else {
                rawContent
            }
            val dateRaw = o.optString("date", "").trim()
            val validDate = runCatching { LocalDate.parse(dateRaw); dateRaw }.getOrDefault(fallbackDate)
            val validTime = normalizeTime(o.optString("time", "")) ?: DEFAULT_TASK_TIME
            out.add(DecomposedTask(date = validDate, time = validTime, title = title, content = detail))
        }
        return out
    }
}
