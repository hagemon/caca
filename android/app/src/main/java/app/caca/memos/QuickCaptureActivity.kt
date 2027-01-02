package app.caca.memos

import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TimePicker
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.caca.memos.data.AiClient
import app.caca.memos.data.DecomposedTask
import app.caca.memos.data.MemosClient
import app.caca.memos.data.PrefsStore
import app.caca.memos.data.composeContentWithTags
import app.caca.memos.data.localDateTimeToIsoTime
import app.caca.memos.data.sanitizeTag
import app.caca.memos.ui.CacaIcons
import app.caca.memos.ui.CacaSunbeamTheme
import app.caca.memos.ui.I18n
import app.caca.memos.ui.LocalSunbeam
import app.caca.memos.widget.TodayTodoWidgetProvider
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit

/**
 * Translucent floating Quick Capture + AI Task Decomposition sheet launched directly from Home Screen widgets
 * without opening the full Caca main activity.
 */
class QuickCaptureActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val store = PrefsStore(applicationContext)
        val cfg = store.load()

        setContent {
            CacaSunbeamTheme(themeMode = cfg.themeMode, accentId = cfg.accentId) {
                QuickCaptureSheet(
                    cfg = cfg,
                    onToast = { msg -> Toast.makeText(applicationContext, msg, Toast.LENGTH_SHORT).show() },
                    onDismiss = { finish() },
                    onPublished = {
                        TodayTodoWidgetProvider.syncTodosFromServer(applicationContext)
                    },
                )
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun QuickCaptureSheet(
    cfg: app.caca.memos.data.AppConfig,
    onToast: (String) -> Unit,
    onDismiss: () -> Unit,
    onPublished: suspend () -> Unit,
) {
    val p = LocalSunbeam.current
    val scope = rememberCoroutineScope()
    val lang = cfg.language
    fun tr(key: String, vararg args: Any) = I18n.tr(lang, key, *args)

    var content by remember { mutableStateOf("") }
    val tags = remember { mutableStateListOf<String>() }
    var selectedDate by remember { mutableStateOf(LocalDate.now()) }
    var selectedTime by remember { mutableStateOf(LocalTime.now().truncatedTo(ChronoUnit.MINUTES)) }
    var timeExplicitlySet by remember { mutableStateOf(false) }

    var decomposing by remember { mutableStateOf(false) }
    var publishing by remember { mutableStateOf(false) }
    val tasks = remember { mutableStateListOf<DecomposedTask>() }
    var errorMsg by remember { mutableStateOf("") }

    var showDatePicker by remember { mutableStateOf(false) }
    var showTimePicker by remember { mutableStateOf(false) }
    var editingTaskDateIdx by remember { mutableStateOf<Int?>(null) }
    var editingTaskTimeIdx by remember { mutableStateOf<Int?>(null) }
    var showAddTagDialog by remember { mutableStateOf(false) }
    var newTagInput by remember { mutableStateOf("") }

    val timeFmt = remember { DateTimeFormatter.ofPattern("HH:mm") }
    val focusRequester = remember { FocusRequester() }
    val keyboard = LocalSoftwareKeyboardController.current

    val aiReady = cfg.aiConfig.isReady()
    val hasAuth = cfg.serverUrl.isNotBlank() &&
        (cfg.accessToken.isNotBlank() || (cfg.username.isNotBlank() && cfg.password.isNotBlank()))

    LaunchedEffect(Unit) {
        delay(80)
        focusRequester.requestFocus()
        keyboard?.show()
    }

    fun runDecompose() {
        if (decomposing || publishing) return
        if (!aiReady) {
            onToast(tr("quick.noAi"))
            return
        }
        val clean = content.trim()
        if (clean.isEmpty()) return
        decomposing = true
        errorMsg = ""
        keyboard?.hide()
        scope.launch {
            try {
                val result = AiClient.decomposeTasks(
                    cfg = cfg.aiConfig,
                    inputText = clean,
                    baseDate = selectedDate,
                    now = LocalDateTime.now(),
                    todoTag = "todo",
                )
                tasks.clear()
                tasks.addAll(result)
            } catch (e: Exception) {
                errorMsg = e.message ?: "拆解失败"
            } finally {
                decomposing = false
            }
        }
    }

    fun publishSingle() {
        if (publishing || decomposing) return
        val full = composeContentWithTags(content, tags.toList())
        if (full.isBlank()) return
        if (!hasAuth) {
            onToast("请先在 Caca 主应用内登录")
            return
        }
        publishing = true
        errorMsg = ""
        scope.launch {
            try {
                val client = MemosClient()
                client.login(cfg.serverUrl, cfg.accessToken, cfg.username, cfg.password)
                val customDt = selectedDate != LocalDate.now() || timeExplicitlySet
                val createTime = if (customDt) localDateTimeToIsoTime(selectedDate, selectedTime) else ""
                client.createMemo(content = full, visibility = "PRIVATE", createTime = createTime)
                onPublished()
                onToast(tr("editor.publish"))
                onDismiss()
            } catch (e: Exception) {
                errorMsg = e.message ?: "发布失败"
            } finally {
                publishing = false
            }
        }
    }

    fun publishAllTasks() {
        if (publishing || tasks.isEmpty()) return
        if (!hasAuth) {
            onToast("请先在 Caca 主应用内登录")
            return
        }
        publishing = true
        errorMsg = ""
        val snapshot = tasks.toList()
        scope.launch {
            try {
                val client = MemosClient()
                client.login(cfg.serverUrl, cfg.accessToken, cfg.username, cfg.password)
                for ((idx, item) in snapshot.withIndex()) {
                    val d = runCatching { LocalDate.parse(item.date) }.getOrDefault(LocalDate.now())
                    val normT = AiClient.normalizeTime(item.time) ?: AiClient.DEFAULT_TASK_TIME
                    val t = runCatching { LocalTime.parse(normT, timeFmt) }.getOrDefault(LocalTime.of(17, 30))
                    val iso = localDateTimeToIsoTime(d, t.plusSeconds(idx.toLong()))
                    client.createMemo(
                        content = item.formattedMarkdown("todo"),
                        visibility = "PRIVATE",
                        createTime = iso,
                    )
                }
                onPublished()
                onToast(tr("quick.publishedMany", snapshot.size))
                onDismiss()
            } catch (e: Exception) {
                errorMsg = e.message ?: "发布失败"
            } finally {
                publishing = false
            }
        }
    }

    // Dim scrim over launcher; tap outside to dismiss cleanly
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = 0.36f))
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
            ) { onDismiss() }
            .imePadding()
            .navigationBarsPadding()
            .padding(horizontal = 14.dp, vertical = 14.dp),
        contentAlignment = Alignment.BottomCenter,
    ) {
        // Unified seamless floating card (NO internal divider bars!)
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(22.dp))
                .background(p.card)
                .border(1.dp, p.borderSoft, RoundedCornerShape(22.dp))
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                ) { /* consume taps inside card */ }
                .padding(horizontal = 16.dp, vertical = 14.dp),
        ) {
            AnimatedContent(
                targetState = tasks.isNotEmpty(),
                transitionSpec = { fadeIn(tween(160)) togetherWith fadeOut(tween(120)) },
                label = "quickCaptureMode",
            ) { inPreview ->
                if (!inPreview) {
                    // === WRITING MODE ===
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        // Top bar: Date | Time pill + subtle Close
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Row(
                                modifier = Modifier
                                    .height(28.dp)
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(p.flat),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = "${selectedDate.monthValue}月${selectedDate.dayOfMonth}日",
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = p.text,
                                    modifier = Modifier
                                        .clickable { showDatePicker = true }
                                        .padding(start = 10.dp, end = 7.dp, top = 4.dp, bottom = 4.dp),
                                )
                                Box(modifier = Modifier.width(0.8.dp).height(10.dp).background(p.border))
                                Text(
                                    text = selectedTime.format(timeFmt),
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = p.textMuted,
                                    modifier = Modifier
                                        .clickable { showTimePicker = true }
                                        .padding(start = 7.dp, end = 10.dp, top = 4.dp, bottom = 4.dp),
                                )
                            }
                            Box(
                                modifier = Modifier
                                    .size(28.dp)
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable { onDismiss() },
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(CacaIcons.Close, contentDescription = null, tint = p.textFaint, modifier = Modifier.size(16.dp))
                            }
                        }

                        // Borderless writing area
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 104.dp, max = 190.dp)
                                .verticalScroll(rememberScrollState()),
                        ) {
                            if (content.isEmpty()) {
                                Text(
                                    text = tr("quick.placeholder"),
                                    fontSize = 15.sp,
                                    lineHeight = 23.sp,
                                    color = p.textFaint,
                                )
                            }
                            BasicTextField(
                                value = content,
                                onValueChange = { content = it },
                                textStyle = TextStyle(color = p.text, fontSize = 15.sp, lineHeight = 23.sp),
                                cursorBrush = SolidColor(p.accent),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .focusRequester(focusRequester),
                            )
                        }

                        if (errorMsg.isNotEmpty()) {
                            Text(errorMsg, fontSize = 12.sp, color = p.danger)
                        }

                        // Tags strip (if any)
                        if (tags.isNotEmpty()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .horizontalScroll(rememberScrollState()),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                for (t in tags) {
                                    Row(
                                        modifier = Modifier
                                            .height(24.dp)
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(p.flat)
                                            .padding(start = 8.dp, end = 6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                                    ) {
                                        Text("#$t", fontSize = 11.5.sp, color = p.textMuted)
                                        Icon(
                                            CacaIcons.Close,
                                            contentDescription = null,
                                            tint = p.textFaint,
                                            modifier = Modifier
                                                .size(11.dp)
                                                .clickable { tags.remove(t) },
                                        )
                                    }
                                }
                            }
                        }

                        // Seamless fused bottom row (NO divider line!): + tag on left | [Decompose] [Publish] grouped on right!
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "+ ${tr("editor.addTag")}",
                                fontSize = 12.sp,
                                color = p.textMuted,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(p.flat)
                                    .clickable { showAddTagDialog = true }
                                    .padding(horizontal = 10.dp, vertical = 6.dp),
                            )
                            Spacer(Modifier.weight(1f))
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                // AI Decompose pill (grouped right next to Publish on bottom-right)
                                val canDecompose = content.isNotBlank() && !decomposing && !publishing
                                Row(
                                    modifier = Modifier
                                        .height(34.dp)
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(if (aiReady) p.accentSoft else p.flat)
                                        .clickable(enabled = canDecompose || !aiReady) { runDecompose() }
                                        .padding(horizontal = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                                ) {
                                    if (decomposing) {
                                        CircularProgressIndicator(color = p.accentInk, strokeWidth = 1.8.dp, modifier = Modifier.size(13.dp))
                                    } else {
                                        Icon(
                                            CacaIcons.Sparkles,
                                            contentDescription = null,
                                            tint = if (aiReady) p.accentInk else p.textFaint,
                                            modifier = Modifier.size(14.dp),
                                        )
                                    }
                                    Text(
                                        text = if (decomposing) tr("quick.decomposing") else tr("quick.decompose"),
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (aiReady) p.accentInk else p.textFaint,
                                    )
                                }

                                // Primary Publish pill
                                val canPublish = (content.isNotBlank() || tags.isNotEmpty()) && !publishing && !decomposing
                                Box(
                                    modifier = Modifier
                                        .height(34.dp)
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(if (canPublish) p.accent else p.flat)
                                        .clickable(enabled = canPublish) { publishSingle() }
                                        .padding(horizontal = 16.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = if (publishing) tr("editor.saving") else tr("editor.publish"),
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (canPublish) p.accentFg else p.textFaint,
                                    )
                                }
                            }
                        }
                    }
                } else {
                    // === AI DECOMPOSED PREVIEW MODE ===
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(
                                text = tr("quick.decomposedTitle", tasks.size),
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Bold,
                                color = p.text,
                            )
                            Box(
                                modifier = Modifier
                                    .size(28.dp)
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable { onDismiss() },
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(CacaIcons.Close, contentDescription = null, tint = p.textFaint, modifier = Modifier.size(16.dp))
                            }
                        }

                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(max = 280.dp)
                                .verticalScroll(rememberScrollState()),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            tasks.forEachIndexed { idx, item ->
                                val shortDate = item.date.removePrefix("${LocalDate.now().year}-")
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(14.dp))
                                        .background(p.flat)
                                        .padding(horizontal = 12.dp, vertical = 10.dp),
                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                ) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        Row(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(6.dp))
                                                .background(p.accentSoft),
                                            verticalAlignment = Alignment.CenterVertically,
                                        ) {
                                            Text(
                                                text = shortDate,
                                                fontSize = 10.5.sp,
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = FontWeight.SemiBold,
                                                color = p.accentInk,
                                                modifier = Modifier
                                                    .clickable { editingTaskDateIdx = idx }
                                                    .padding(start = 6.dp, end = 4.dp, top = 2.dp, bottom = 2.dp),
                                            )
                                            Text(
                                                text = item.time,
                                                fontSize = 10.5.sp,
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = FontWeight.SemiBold,
                                                color = p.accentInk,
                                                modifier = Modifier
                                                    .clickable { editingTaskTimeIdx = idx }
                                                    .padding(start = 2.dp, end = 6.dp, top = 2.dp, bottom = 2.dp),
                                            )
                                        }
                                        Text(
                                            text = "#todo",
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = p.todo,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(999.dp))
                                                .background(p.todoBg)
                                                .padding(horizontal = 6.dp, vertical = 1.dp),
                                        )
                                        Spacer(Modifier.weight(1f))
                                        Icon(
                                            CacaIcons.Close,
                                            contentDescription = null,
                                            tint = p.textFaint,
                                            modifier = Modifier
                                                .size(14.dp)
                                                .clickable { tasks.removeAt(idx) },
                                        )
                                    }
                                    Text(
                                        text = item.title,
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = p.text,
                                    )
                                    if (item.content.isNotBlank()) {
                                        Text(
                                            text = item.content,
                                            fontSize = 12.5.sp,
                                            color = p.textMuted,
                                        )
                                    }
                                }
                            }
                        }

                        if (errorMsg.isNotEmpty()) {
                            Text(errorMsg, fontSize = 12.sp, color = p.danger)
                        }

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(
                                text = tr("quick.backEdit"),
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = p.textMuted,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable { tasks.clear() }
                                    .padding(horizontal = 6.dp, vertical = 6.dp),
                            )
                            Box(
                                modifier = Modifier
                                    .height(34.dp)
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(p.accent)
                                    .clickable(enabled = !publishing) { publishAllTasks() }
                                    .padding(horizontal = 16.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(
                                    text = if (publishing) tr("editor.saving") else tr("quick.publishAll", tasks.size),
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = p.accentFg,
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    // Main Date Picker
    if (showDatePicker) {
        val initMs = selectedDate.atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli()
        val dpState = rememberDatePickerState(initialSelectedDateMillis = initMs)
        DatePickerDialog(
            onDismissRequest = { showDatePicker = false },
            confirmButton = {
                TextButton(
                    onClick = {
                        dpState.selectedDateMillis?.let { ms ->
                            val picked = Instant.ofEpochMilli(ms).atZone(ZoneOffset.UTC).toLocalDate()
                            selectedDate = picked
                            if (!timeExplicitlySet && picked != LocalDate.now()) {
                                selectedTime = LocalTime.of(17, 30)
                            }
                        }
                        showDatePicker = false
                    },
                ) { Text(tr("common.confirm"), color = p.accentInk) }
            },
            dismissButton = {
                TextButton(onClick = { showDatePicker = false }) { Text(tr("common.cancel"), color = p.textMuted) }
            },
        ) { DatePicker(state = dpState) }
    }

    // Main Time Picker
    if (showTimePicker) {
        val tpState = rememberTimePickerState(initialHour = selectedTime.hour, initialMinute = selectedTime.minute, is24Hour = true)
        AlertDialog(
            onDismissRequest = { showTimePicker = false },
            containerColor = p.card,
            text = { Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) { TimePicker(state = tpState) } },
            confirmButton = {
                TextButton(
                    onClick = {
                        selectedTime = LocalTime.of(tpState.hour, tpState.minute)
                        timeExplicitlySet = true
                        showTimePicker = false
                    },
                ) { Text(tr("common.confirm"), color = p.accentInk) }
            },
            dismissButton = {
                TextButton(onClick = { showTimePicker = false }) { Text(tr("common.cancel"), color = p.textMuted) }
            },
        )
    }

    // Per-Task Date tweak
    editingTaskDateIdx?.let { idx ->
        val item = tasks.getOrNull(idx)
        if (item != null) {
            val curD = runCatching { LocalDate.parse(item.date) }.getOrDefault(LocalDate.now())
            val dpState = rememberDatePickerState(initialSelectedDateMillis = curD.atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli())
            DatePickerDialog(
                onDismissRequest = { editingTaskDateIdx = null },
                confirmButton = {
                    TextButton(
                        onClick = {
                            dpState.selectedDateMillis?.let { ms ->
                                val picked = Instant.ofEpochMilli(ms).atZone(ZoneOffset.UTC).toLocalDate()
                                tasks[idx] = item.copy(date = picked.toString())
                            }
                            editingTaskDateIdx = null
                        },
                    ) { Text(tr("common.confirm"), color = p.accentInk) }
                },
                dismissButton = {
                    TextButton(onClick = { editingTaskDateIdx = null }) { Text(tr("common.cancel"), color = p.textMuted) }
                },
            ) { DatePicker(state = dpState) }
        }
    }

    // Per-Task Time tweak
    editingTaskTimeIdx?.let { idx ->
        val item = tasks.getOrNull(idx)
        if (item != null) {
            val curT = runCatching { LocalTime.parse(item.time, timeFmt) }.getOrDefault(LocalTime.of(17, 30))
            val tpState = rememberTimePickerState(initialHour = curT.hour, initialMinute = curT.minute, is24Hour = true)
            AlertDialog(
                onDismissRequest = { editingTaskTimeIdx = null },
                containerColor = p.card,
                text = { Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) { TimePicker(state = tpState) } },
                confirmButton = {
                    TextButton(
                        onClick = {
                            tasks[idx] = item.copy(time = LocalTime.of(tpState.hour, tpState.minute).format(timeFmt))
                            editingTaskTimeIdx = null
                        },
                    ) { Text(tr("common.confirm"), color = p.accentInk) }
                },
                dismissButton = {
                    TextButton(onClick = { editingTaskTimeIdx = null }) { Text(tr("common.cancel"), color = p.textMuted) }
                },
            )
        }
    }

    // Add Tag dialog (auto-focus + IME Done)
    if (showAddTagDialog) {
        val tagFocus = remember { FocusRequester() }
        val commit = {
            val clean = sanitizeTag(newTagInput)
            if (clean.isNotEmpty() && tags.none { it.equals(clean, ignoreCase = true) }) {
                tags.add(clean)
            }
            newTagInput = ""
            showAddTagDialog = false
        }
        AlertDialog(
            onDismissRequest = { showAddTagDialog = false },
            containerColor = p.card,
            title = { Text(tr("editor.addTag"), fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = p.text) },
            text = {
                val dlgKb = LocalSoftwareKeyboardController.current
                LaunchedEffect(Unit) {
                    delay(80)
                    tagFocus.requestFocus()
                    dlgKb?.show()
                }
                OutlinedTextField(
                    value = newTagInput,
                    onValueChange = { newTagInput = it },
                    placeholder = { Text("tag") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { commit() }),
                    modifier = Modifier.fillMaxWidth().focusRequester(tagFocus),
                )
            },
            confirmButton = { TextButton(onClick = commit) { Text(tr("common.confirm"), color = p.accentInk) } },
            dismissButton = { TextButton(onClick = { showAddTagDialog = false }) { Text(tr("common.cancel"), color = p.textMuted) } },
        )
    }
}
