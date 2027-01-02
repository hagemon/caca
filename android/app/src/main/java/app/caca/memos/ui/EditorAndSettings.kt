package app.caca.memos.ui

import android.content.Intent
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imeAnimationTarget
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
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
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.caca.memos.BuildConfig
import app.caca.memos.R
import app.caca.memos.data.Attachment
import app.caca.memos.data.composeContentWithTags
import app.caca.memos.data.sanitizeTag
import app.caca.memos.data.stripTagLinesForEditor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit

@Composable
fun LoginScreen(state: CacaAppState) {
    val p = LocalSunbeam.current
    var showToken by remember { mutableStateOf(false) }
    var showPassword by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(p.canvas)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 24.dp, vertical = 36.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Image(
            painter = painterResource(id = R.drawable.caca_logo),
            contentDescription = "Caca",
            modifier = Modifier
                .size(72.dp)
                .clip(RoundedCornerShape(19.dp)),
        )
        Spacer(Modifier.height(14.dp))
        Text("Caca", fontSize = 24.sp, fontWeight = FontWeight.Bold, color = p.text)
        Spacer(Modifier.height(4.dp))
        Text(state.tr("login.subtitle"), fontSize = 13.sp, color = p.textMuted)
        Spacer(Modifier.height(28.dp))

        // Calm Sunbeam borderless grouped form (vertical full-width rows, zero heavy box borders)
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(20.dp))
                .background(p.card)
                .border(1.dp, p.borderSoft, RoundedCornerShape(20.dp)),
        ) {
            SunbeamGroupedField(
                label = state.tr("login.url"),
                value = state.serverUrlInput,
                onValueChange = { state.serverUrlInput = it },
                placeholder = state.tr("login.urlHint"),
            )
            HorizontalDivider(color = p.borderSoft, thickness = 0.7.dp, modifier = Modifier.padding(horizontal = 16.dp))
            SunbeamGroupedField(
                label = state.tr("login.token"),
                value = state.tokenInput,
                onValueChange = { state.tokenInput = it },
                placeholder = "memos_pat_...",
                isSecret = true,
                revealed = showToken,
                onToggleReveal = { showToken = !showToken },
            )
            HorizontalDivider(color = p.borderSoft, thickness = 0.7.dp, modifier = Modifier.padding(horizontal = 16.dp))
            SunbeamGroupedField(
                label = state.tr("login.username"),
                value = state.usernameInput,
                onValueChange = { state.usernameInput = it },
                placeholder = "username",
            )
            HorizontalDivider(color = p.borderSoft, thickness = 0.7.dp, modifier = Modifier.padding(horizontal = 16.dp))
            SunbeamGroupedField(
                label = state.tr("login.password"),
                value = state.passwordInput,
                onValueChange = { state.passwordInput = it },
                placeholder = "••••••••",
                isSecret = true,
                revealed = showPassword,
                onToggleReveal = { showPassword = !showPassword },
            )
        }

        if (state.loginError.isNotEmpty()) {
            Spacer(Modifier.height(12.dp))
            Text(
                text = state.loginError,
                fontSize = 12.5.sp,
                color = p.danger,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 6.dp),
            )
        }

        Spacer(Modifier.height(20.dp))

        Button(
            onClick = { state.submitLogin() },
            enabled = !state.loginBusy,
            colors = ButtonDefaults.buttonColors(containerColor = p.accent, contentColor = p.accentFg),
            shape = RoundedCornerShape(14.dp),
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp),
        ) {
            if (state.loginBusy) {
                CircularProgressIndicator(
                    color = p.accentFg,
                    strokeWidth = 2.dp,
                    modifier = Modifier.size(18.dp),
                )
                Spacer(Modifier.width(8.dp))
            }
            Text(
                text = if (state.loginBusy) state.tr("login.loggingIn") else state.tr("login.submit"),
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold,
            )
        }
    }
}

@Composable
private fun SunbeamGroupedField(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    isSecret: Boolean = false,
    revealed: Boolean = false,
    onToggleReveal: (() -> Unit)? = null,
) {
    val p = LocalSunbeam.current
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 12.dp),
    ) {
        Text(
            text = label,
            fontSize = 11.5.sp,
            fontWeight = FontWeight.Medium,
            color = p.textFaint,
        )
        Spacer(Modifier.height(4.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                if (value.isEmpty()) {
                    Text(
                        text = placeholder,
                        fontSize = 14.5.sp,
                        color = p.textFaint.copy(alpha = 0.6f),
                        maxLines = 1,
                    )
                }
                BasicTextField(
                    value = value,
                    onValueChange = onValueChange,
                    singleLine = true,
                    visualTransformation = if (isSecret && !revealed) PasswordVisualTransformation() else VisualTransformation.None,
                    textStyle = TextStyle(
                        color = p.text,
                        fontSize = 15.sp,
                    ),
                    cursorBrush = SolidColor(p.accent),
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            if (isSecret && onToggleReveal != null) {
                IconButton(onClick = onToggleReveal, modifier = Modifier.size(28.dp)) {
                    Icon(
                        imageVector = if (revealed) CacaIcons.EyeOff else CacaIcons.Eye,
                        contentDescription = null,
                        tint = p.textFaint,
                        modifier = Modifier.size(16.dp),
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun EditorScreen(state: CacaAppState) {
    val p = LocalSunbeam.current
    val ctx = LocalContext.current
    val editing = state.editingMemo

    // Separate tags from body text cleanly; restore draft when creating a new memo!
    val initBundle = remember(editing?.name) {
        if (editing != null) {
            val (cleanBody, inlineTags) = stripTagLinesForEditor(editing.content)
            val mergedTags = (editing.tags + inlineTags).map { sanitizeTag(it) }.filter { it.isNotEmpty() }.distinctBy { it.lowercase() }
            Triple(cleanBody, mergedTags, editing.pinned)
        } else {
            state.store.loadDraft()
        }
    }

    val initialBody = initBundle.first
    val initialTags = initBundle.second
    val initialPinned = initBundle.third
    val initialDate = state.editorInitialDate
    val initialTime = remember(editing?.name, state.editorInitialDate) {
        editing?.localDateTime()?.toLocalTime()?.truncatedTo(ChronoUnit.MINUTES)
            ?: if (state.editorInitialDate == LocalDate.now()) {
                LocalTime.now().truncatedTo(ChronoUnit.MINUTES)
            } else {
                LocalTime.of(17, 30)
            }
    }
    val initialAttNames = remember(editing?.name) { editing?.attachments?.map { it.name }.orEmpty() }

    var fieldValue by remember(editing?.name) { mutableStateOf(TextFieldValue(initialBody)) }
    val editorTags = remember(editing?.name) { mutableStateListOf<String>().apply { addAll(initialTags) } }
    var selectedDate by remember(editing?.name, state.editorInitialDate) { mutableStateOf(initialDate) }
    var selectedTime by remember(editing?.name, state.editorInitialDate) { mutableStateOf(initialTime) }
    var timeExplicitlySet by remember(editing?.name, state.editorInitialDate) { mutableStateOf(false) }
    var pinned by remember(editing?.name) { mutableStateOf(initialPinned) }
    val attachments = remember(editing?.name) {
        mutableStateListOf<Attachment>().apply {
            if (editing != null) addAll(editing.attachments)
        }
    }

    var previewMode by remember { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }
    var uploading by remember { mutableStateOf(false) }
    var showDatePicker by remember { mutableStateOf(false) }
    var showTimePicker by remember { mutableStateOf(false) }
    var showAddTagDialog by remember { mutableStateOf(false) }
    var newTagInput by remember { mutableStateOf("") }
    var showExitConfirm by remember { mutableStateOf(false) }
    val timeFormatter = remember { DateTimeFormatter.ofPattern("HH:mm") }

    val hasTodo = editorTags.any { it.equals("todo", ignoreCase = true) }
    val hasDone = editorTags.any { it.equals("done", ignoreCase = true) }
    val headingLevel = MarkdownEditorOps.currentHeadingLevel(fieldValue)
    val visualTransform = remember(p) { MarkdownVisualTransformation(p) }

    val canSubmit = fieldValue.text.isNotBlank() || editorTags.isNotEmpty() || attachments.isNotEmpty()

    val hasUnsavedChanges = if (editing != null) {
        fieldValue.text != initialBody ||
            editorTags.toList() != initialTags ||
            selectedDate != initialDate ||
            selectedTime != initialTime ||
            pinned != initialPinned ||
            attachments.map { it.name } != initialAttNames
    } else {
        val hasAnyContent = fieldValue.text.isNotBlank() || editorTags.isNotEmpty() || attachments.isNotEmpty()
        hasAnyContent && (
            fieldValue.text != initialBody ||
                editorTags.toList() != initialTags ||
                pinned != initialPinned ||
                attachments.isNotEmpty()
            )
    }

    fun requestCloseEditor() {
        if (hasUnsavedChanges) {
            showExitConfirm = true
        } else {
            state.editorOpen = false
        }
    }

    fun doPublishOrSave() {
        if (saving || !canSubmit) return
        saving = true
        val fullContent = composeContentWithTags(fieldValue.text, editorTags.toList())
        state.scope.launch {
            val res = state.saveMemoFromEditor(
                content = fullContent,
                date = selectedDate,
                time = selectedTime,
                timeExplicitlySet = timeExplicitlySet,
                pinned = pinned,
                attachments = attachments.toList(),
            )
            saving = false
            res.onFailure { state.showToast(it.message ?: "保存失败") }
        }
    }

    fun toggleStatusTag(target: String, opposite: String) {
        val existed = editorTags.any { it.equals(target, ignoreCase = true) }
        editorTags.removeAll { it.equals(target, ignoreCase = true) || it.equals(opposite, ignoreCase = true) }
        if (!existed) {
            editorTags.add(0, target)
        }
    }

    // Intercept Android system back gesture cleanly
    BackHandler(enabled = !showDatePicker && !showTimePicker && !showAddTagDialog && !showExitConfirm) {
        requestCloseEditor()
    }

    val photoPicker = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.PickVisualMedia(),
    ) { uri: Uri? ->
        if (uri == null) return@rememberLauncherForActivityResult
        uploading = true
        state.scope.launch {
            try {
                val (fileName, mimeType, bytes) = withContext(Dispatchers.IO) {
                    val mime = ctx.contentResolver.getType(uri) ?: "image/jpeg"
                    var name = "photo_${System.currentTimeMillis()}.jpg"
                    ctx.contentResolver.query(uri, null, null, null, null)?.use { cursor ->
                        val idx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                        if (idx >= 0 && cursor.moveToFirst()) {
                            cursor.getString(idx)?.takeIf { it.isNotBlank() }?.let { name = it }
                        }
                    }
                    val data = ctx.contentResolver.openInputStream(uri)?.use { it.readBytes() }
                        ?: throw IllegalStateException("无法读取图片")
                    Triple(name, mime, data)
                }
                val uploaded = state.client.uploadAttachment(fileName, mimeType, bytes)
                attachments.add(uploaded)
            } catch (e: Exception) {
                state.showToast(e.message ?: "图片上传失败")
            } finally {
                uploading = false
            }
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(p.background)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding(),
    ) {
        // Editor Top Bar: Back | Date pill | #todo #done preview | Publish
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(52.dp)
                .padding(horizontal = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                IconButton(onClick = { requestCloseEditor() }, modifier = Modifier.size(36.dp)) {
                    Icon(CacaIcons.ArrowBack, contentDescription = null, tint = p.text, modifier = Modifier.size(20.dp))
                }
                // Unified Date + Time selector pill (tap date or time directly!)
                Row(
                    modifier = Modifier
                        .height(30.dp)
                        .clip(RoundedCornerShape(999.dp))
                        .background(p.flat),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        modifier = Modifier
                            .clickable { showDatePicker = true }
                            .padding(start = 10.dp, end = 7.dp, top = 4.dp, bottom = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "${selectedDate.monthValue}月${selectedDate.dayOfMonth}日",
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            color = p.text,
                        )
                    }
                    Box(
                        modifier = Modifier
                            .width(0.8.dp)
                            .height(12.dp)
                            .background(p.border),
                    )
                    Row(
                        modifier = Modifier
                            .clickable { showTimePicker = true }
                            .padding(start = 7.dp, end = 9.dp, top = 4.dp, bottom = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = selectedTime.format(timeFormatter),
                            fontSize = 11.5.sp,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Medium,
                            color = p.textMuted,
                        )
                    }
                }
            }

            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                // Quick #todo toggle (updates dedicated tag bar directly, keeps text clean!)
                Box(
                    modifier = Modifier
                        .size(30.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(if (hasTodo) p.todoBg else Color.Transparent)
                        .clickable { toggleStatusTag("todo", "done") },
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CacaIcons.TodoCircle, contentDescription = null, tint = if (hasTodo) p.todo else p.textMuted, modifier = Modifier.size(16.dp))
                }

                // Quick #done toggle
                Box(
                    modifier = Modifier
                        .size(30.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(if (hasDone) p.doneBg else Color.Transparent)
                        .clickable { toggleStatusTag("done", "todo") },
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CacaIcons.CheckCircle, contentDescription = null, tint = if (hasDone) p.done else p.textMuted, modifier = Modifier.size(16.dp))
                }

                // Preview / Write toggle
                Box(
                    modifier = Modifier
                        .size(30.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(if (previewMode) p.accentSoft else Color.Transparent)
                        .clickable { previewMode = !previewMode },
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = if (previewMode) CacaIcons.Edit else CacaIcons.Eye,
                        contentDescription = null,
                        tint = if (previewMode) p.accentInk else p.textMuted,
                        modifier = Modifier.size(16.dp),
                    )
                }

                // Primary Publish / Save pill
                Box(
                    modifier = Modifier
                        .height(32.dp)
                        .clip(RoundedCornerShape(999.dp))
                        .background(if (canSubmit) p.accent else p.flat)
                        .clickable(enabled = !saving && canSubmit) { doPublishOrSave() }
                        .padding(horizontal = 14.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    val label = when {
                        saving -> state.tr("editor.saving")
                        editing != null -> state.tr("editor.save")
                        else -> state.tr("editor.publish")
                    }
                    Text(
                        text = label,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = if (canSubmit) p.accentFg else p.textFaint,
                    )
                }
            }
        }

        HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)

        // Full-Height Writing Area (tapping anywhere — including empty space below text — focuses editor!)
        val focusRequester = remember { FocusRequester() }
        val keyboardController = LocalSoftwareKeyboardController.current

        BoxWithConstraints(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
        ) {
            val viewportMinH = (maxHeight - 28.dp).coerceAtLeast(240.dp)
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(rememberScrollState())
                    .clickable(
                        enabled = !previewMode,
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                    ) {
                        focusRequester.requestFocus()
                        keyboardController?.show()
                    }
                    .padding(horizontal = 18.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                if (previewMode) {
                    MarkdownContent(
                        content = fieldValue.text,
                        attachments = attachments.toList(),
                        client = state.client,
                        onToggleCheckbox = { lineIdx ->
                            val next = toggleCheckboxAtLine(fieldValue.text, lineIdx)
                            fieldValue = TextFieldValue(next, androidx.compose.ui.text.TextRange(next.length))
                        },
                        onOpenImage = { url, title -> state.lightboxImage = url to title },
                    )
                } else {
                    val hasAtts = attachments.isNotEmpty() || uploading
                    Box(modifier = Modifier.fillMaxWidth()) {
                        if (fieldValue.text.isEmpty()) {
                            Text(
                                text = state.tr("editor.placeholder"),
                                fontSize = 15.sp,
                                lineHeight = 23.sp,
                                color = p.textFaint,
                            )
                        }
                        BasicTextField(
                            value = fieldValue,
                            onValueChange = { fieldValue = it },
                            visualTransformation = visualTransform,
                            textStyle = TextStyle(
                                color = p.text,
                                fontSize = 15.sp,
                                lineHeight = 23.sp,
                            ),
                            cursorBrush = SolidColor(p.accent),
                            modifier = Modifier
                                .fillMaxWidth()
                                .focusRequester(focusRequester)
                                .defaultMinSize(minHeight = if (hasAtts) 160.dp else viewportMinH),
                        )
                    }

                    // Uploaded image attachment thumbnails with remove button
                    if (hasAtts) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            for (att in attachments) {
                                Box(modifier = Modifier.size(72.dp)) {
                                    AuthAsyncImage(
                                        url = state.client.attachmentUrl(att),
                                        title = att.filename,
                                        client = state.client,
                                        onClick = { state.lightboxImage = state.client.attachmentUrl(att) to att.filename },
                                        modifier = Modifier
                                            .fillMaxSize()
                                            .clip(RoundedCornerShape(10.dp)),
                                    )
                                    Box(
                                        modifier = Modifier
                                            .align(Alignment.TopEnd)
                                            .padding(3.dp)
                                            .size(18.dp)
                                            .clip(CircleShape)
                                            .background(Color.Black.copy(alpha = 0.6f))
                                            .clickable { attachments.remove(att) },
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(CacaIcons.Close, contentDescription = null, tint = Color.White, modifier = Modifier.size(11.dp))
                                    }
                                }
                            }
                            if (uploading) {
                                Box(
                                    modifier = Modifier
                                        .size(72.dp)
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(p.flat),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    CircularProgressIndicator(color = p.accent, strokeWidth = 2.dp, modifier = Modifier.size(20.dp))
                                }
                            }
                        }
                    }
                }
            }
        }

        // Seamless borderless Tag Area resting quietly at the bottom of the paper surface.
        // Uses imeAnimationTarget so toolbar reacts on frame 0 when IME starts opening OR dismissing!
        val density = LocalDensity.current
        val isImeTargetVisible = WindowInsets.imeAnimationTarget.getBottom(density) > 0
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(p.background)
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = if (isImeTargetVisible) 8.dp else 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            for (tag in editorTags) {
                val (bg, fg) = when (tag.lowercase()) {
                    "todo" -> p.todoBg to p.todo
                    "done" -> p.doneBg to p.done
                    else -> p.flat to p.textMuted
                }
                Row(
                    modifier = Modifier
                        .height(26.dp)
                        .clip(RoundedCornerShape(999.dp))
                        .background(bg)
                        .padding(start = 9.dp, end = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text("#$tag", fontSize = 11.5.sp, color = fg, fontWeight = FontWeight.Medium)
                    Icon(
                        imageVector = CacaIcons.Close,
                        contentDescription = null,
                        tint = fg.copy(alpha = 0.7f),
                        modifier = Modifier
                            .size(12.dp)
                            .clickable { editorTags.remove(tag) },
                    )
                }
            }
            Row(
                modifier = Modifier
                    .height(26.dp)
                    .clip(RoundedCornerShape(999.dp))
                    .background(p.flat)
                    .clickable { showAddTagDialog = true }
                    .padding(horizontal = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("+ ${state.tr("editor.addTag")}", fontSize = 11.5.sp, color = p.textMuted)
            }
        }

        // Formatting Toolbar appears/hides immediately on IME animation start (zero lag after keyboard closes!)
        AnimatedVisibility(
            visible = !previewMode && isImeTargetVisible,
            enter = expandVertically(tween(120), expandFrom = Alignment.Top) + fadeIn(tween(100)),
            exit = shrinkVertically(tween(90), shrinkTowards = Alignment.Top) + fadeOut(tween(70)),
        ) {
            Column {
                HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(44.dp)
                        .background(p.card)
                        .padding(horizontal = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    EditorToolbarTextBtn(
                        text = if (headingLevel > 0) "H$headingLevel" else "H",
                        bold = true,
                        active = headingLevel > 0,
                    ) { fieldValue = MarkdownEditorOps.cycleHeadingLevel(fieldValue) }
                    EditorToolbarTextBtn("B", bold = true) { fieldValue = MarkdownEditorOps.wrapSelection(fieldValue, "**") }
                    EditorToolbarTextBtn("I", italic = true) { fieldValue = MarkdownEditorOps.wrapSelection(fieldValue, "*") }
                    EditorToolbarIconBtn(CacaIcons.ListTodo) { fieldValue = MarkdownEditorOps.prefixCurrentLine(fieldValue, "- [ ] ") }
                    EditorToolbarIconBtn(CacaIcons.Code) { fieldValue = MarkdownEditorOps.wrapSelection(fieldValue, "`") }
                    EditorToolbarTextBtn("∑") { fieldValue = MarkdownEditorOps.wrapSelection(fieldValue, "$", "$") }
                    EditorToolbarIconBtn(CacaIcons.Image) {
                        photoPicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
                    }
                    EditorToolbarIconBtn(CacaIcons.Pin, active = pinned) { pinned = !pinned }
                }
            }
        }
    }

    // Unsaved changes / Save Draft dialog on exiting Editor
    if (showExitConfirm) {
        val isExisting = editing != null
        AlertDialog(
            onDismissRequest = { showExitConfirm = false },
            containerColor = p.card,
            title = {
                Text(
                    text = if (isExisting) state.tr("editor.unsavedTitle") else state.tr("editor.draftTitle"),
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = p.text,
                )
            },
            text = {
                Text(
                    text = if (isExisting) state.tr("editor.unsavedMsg") else state.tr("editor.draftMsg"),
                    fontSize = 13.5.sp,
                    color = p.textMuted,
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showExitConfirm = false
                        if (isExisting) {
                            doPublishOrSave()
                        } else {
                            state.store.saveDraft(fieldValue.text, editorTags.toList(), pinned)
                            state.showToast(state.tr("editor.draftSaved"))
                            state.editorOpen = false
                        }
                    },
                ) {
                    Text(
                        text = if (isExisting) state.tr("editor.unsavedSave") else state.tr("editor.draftSave"),
                        color = p.accentInk,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            },
            dismissButton = {
                Row {
                    TextButton(
                        onClick = {
                            showExitConfirm = false
                            if (!isExisting) {
                                state.store.clearDraft()
                            }
                            state.editorOpen = false
                        },
                    ) {
                        Text(state.tr("editor.discard"), color = p.danger)
                    }
                    TextButton(onClick = { showExitConfirm = false }) {
                        Text(state.tr("common.cancel"), color = p.textMuted)
                    }
                }
            },
        )
    }

    if (showDatePicker) {
        val initMillis = selectedDate.atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli()
        val pickerState = rememberDatePickerState(initialSelectedDateMillis = initMillis)
        DatePickerDialog(
            onDismissRequest = { showDatePicker = false },
            confirmButton = {
                TextButton(
                    onClick = {
                        pickerState.selectedDateMillis?.let { ms ->
                            val picked = Instant.ofEpochMilli(ms).atZone(ZoneOffset.UTC).toLocalDate()
                            selectedDate = picked
                            // When moving a new memo to another date without a custom time, default to 17:30
                            if (editing == null && !timeExplicitlySet && picked != LocalDate.now()) {
                                selectedTime = LocalTime.of(17, 30)
                            }
                        }
                        showDatePicker = false
                    },
                ) { Text(state.tr("common.confirm"), color = p.accentInk) }
            },
            dismissButton = {
                TextButton(onClick = { showDatePicker = false }) { Text(state.tr("common.cancel"), color = p.textMuted) }
            },
        ) {
            DatePicker(state = pickerState)
        }
    }

    if (showTimePicker) {
        val tpState = rememberTimePickerState(
            initialHour = selectedTime.hour,
            initialMinute = selectedTime.minute,
            is24Hour = true,
        )
        AlertDialog(
            onDismissRequest = { showTimePicker = false },
            containerColor = p.card,
            text = {
                Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                    TimePicker(state = tpState)
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        selectedTime = LocalTime.of(tpState.hour, tpState.minute)
                        timeExplicitlySet = true
                        showTimePicker = false
                    },
                ) { Text(state.tr("common.confirm"), color = p.accentInk, fontWeight = FontWeight.SemiBold) }
            },
            dismissButton = {
                TextButton(onClick = { showTimePicker = false }) { Text(state.tr("common.cancel"), color = p.textMuted) }
            },
        )
    }

    if (showAddTagDialog) {
        val tagFocusRequester = remember { FocusRequester() }
        val commitNewTag = {
            val clean = sanitizeTag(newTagInput)
            if (clean.isNotEmpty() && editorTags.none { it.equals(clean, ignoreCase = true) }) {
                editorTags.add(clean)
            }
            newTagInput = ""
            showAddTagDialog = false
        }
        AlertDialog(
            onDismissRequest = { showAddTagDialog = false },
            containerColor = p.card,
            title = { Text(state.tr("editor.addTag"), fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = p.text) },
            text = {
                val dialogKeyboard = LocalSoftwareKeyboardController.current
                LaunchedEffect(Unit) {
                    delay(80)
                    tagFocusRequester.requestFocus()
                    dialogKeyboard?.show()
                }
                OutlinedTextField(
                    value = newTagInput,
                    onValueChange = { newTagInput = it },
                    placeholder = { Text("tag") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { commitNewTag() }),
                    modifier = Modifier
                        .fillMaxWidth()
                        .focusRequester(tagFocusRequester),
                )
            },
            confirmButton = {
                TextButton(onClick = commitNewTag) { Text(state.tr("common.confirm"), color = p.accentInk) }
            },
            dismissButton = {
                TextButton(onClick = { showAddTagDialog = false }) { Text(state.tr("common.cancel"), color = p.textMuted) }
            },
        )
    }
}

@Composable
private fun EditorToolbarTextBtn(
    text: String,
    bold: Boolean = false,
    italic: Boolean = false,
    active: Boolean = false,
    onClick: () -> Unit,
) {
    val p = LocalSunbeam.current
    Box(
        modifier = Modifier
            .height(34.dp)
            .clip(RoundedCornerShape(8.dp))
            .background(if (active) p.accentSoft else Color.Transparent)
            .clickable(onClick = onClick)
            .padding(horizontal = 9.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = text,
            fontSize = 13.5.sp,
            fontWeight = if (bold) FontWeight.Bold else FontWeight.SemiBold,
            fontStyle = if (italic) FontStyle.Italic else FontStyle.Normal,
            color = if (active) p.accentInk else p.textMuted,
        )
    }
}

@Composable
private fun EditorToolbarIconBtn(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    active: Boolean = false,
    onClick: () -> Unit,
) {
    val p = LocalSunbeam.current
    Box(
        modifier = Modifier
            .size(34.dp)
            .clip(RoundedCornerShape(8.dp))
            .background(if (active) p.accentSoft else Color.Transparent)
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = null, tint = if (active) p.accentInk else p.textMuted, modifier = Modifier.size(17.dp))
    }
}

@Composable
fun SettingsScreen(state: CacaAppState) {
    val p = LocalSunbeam.current
    val ctx = LocalContext.current

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(p.canvas)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(52.dp)
                .padding(horizontal = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = { state.settingsOpen = false }, modifier = Modifier.size(36.dp)) {
                Icon(CacaIcons.ArrowBack, contentDescription = null, tint = p.text, modifier = Modifier.size(20.dp))
            }
            Spacer(Modifier.width(4.dp))
            Text(state.tr("settings.title"), fontSize = 18.sp, fontWeight = FontWeight.Bold, color = p.text)
        }

        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(start = 14.dp, end = 14.dp, top = 6.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(11.dp),
        ) {
            // Account Card
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(p.card)
                    .border(1.dp, p.borderSoft, RoundedCornerShape(16.dp))
                    .padding(horizontal = 14.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Image(
                    painter = painterResource(id = R.drawable.caca_logo),
                    contentDescription = "Caca",
                    modifier = Modifier.size(34.dp).clip(RoundedCornerShape(9.dp)),
                )
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(state.currentUser.displayLabel(), fontSize = 14.5.sp, fontWeight = FontWeight.SemiBold, color = p.text)
                    Text(
                        text = state.serverUrlInput.removePrefix("https://").removePrefix("http://"),
                        fontSize = 11.5.sp,
                        fontFamily = FontFamily.Monospace,
                        color = p.textFaint,
                    )
                }
                Text(
                    text = state.tr("settings.logout"),
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = p.danger,
                    modifier = Modifier
                        .clip(RoundedCornerShape(8.dp))
                        .clickable { state.logout() }
                        .padding(horizontal = 8.dp, vertical = 5.dp),
                )
            }

            // Appearance & Language
            Text(state.tr("settings.appearance"), fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = p.textFaint, modifier = Modifier.padding(start = 4.dp))
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(p.card)
                    .border(1.dp, p.borderSoft, RoundedCornerShape(16.dp)),
            ) {
                Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 11.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(state.tr("settings.theme"), fontSize = 13.5.sp, fontWeight = FontWeight.Medium, color = p.text)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(p.flat)
                            .padding(3.dp),
                    ) {
                        val modes = listOf(
                            "system" to state.tr("settings.themeSystem"),
                            "light" to state.tr("settings.themeLight"),
                            "dark" to state.tr("settings.themeDark"),
                        )
                        for ((id, label) in modes) {
                            val active = state.themeMode == id
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(if (active) p.thumb else Color.Transparent)
                                    .clickable { state.updateThemeMode(id) }
                                    .padding(vertical = 6.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(label, fontSize = 12.5.sp, fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium, color = if (active) p.text else p.textMuted)
                            }
                        }
                    }
                }

                HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)

                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(state.tr("settings.accent"), fontSize = 13.5.sp, fontWeight = FontWeight.Medium, color = p.text)
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        for (spec in SunbeamAccents) {
                            val selected = state.accentId == spec.id
                            Box(
                                modifier = Modifier
                                    .size(22.dp)
                                    .clip(CircleShape)
                                    .border(
                                        width = if (selected) 2.dp else 0.dp,
                                        color = if (selected) p.text else Color.Transparent,
                                        shape = CircleShape,
                                    )
                                    .padding(if (selected) 3.dp else 0.dp)
                                    .clip(CircleShape)
                                    .background(spec.swatch)
                                    .clickable { state.updateAccent(spec.id) },
                            )
                        }
                    }
                }

                HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)

                Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 11.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(state.tr("settings.language"), fontSize = 13.5.sp, fontWeight = FontWeight.Medium, color = p.text)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(p.flat)
                            .padding(3.dp),
                    ) {
                        val langs = listOf("zh-CN" to "简体中文", "zh-TW" to "繁體中文", "en" to "English")
                        for ((id, label) in langs) {
                            val active = state.language == id
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(if (active) p.thumb else Color.Transparent)
                                    .clickable { state.updateLanguage(id) }
                                    .padding(vertical = 6.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(label, fontSize = 12.5.sp, fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium, color = if (active) p.text else p.textMuted)
                            }
                        }
                    }
                }
            }

            // Dedicated AI Model Settings Entry
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(p.card)
                    .border(1.dp, p.borderSoft, RoundedCornerShape(16.dp))
                    .clickable {
                        state.aiTestMsg = ""
                        state.aiSettingsOpen = true
                    }
                    .padding(horizontal = 14.dp, vertical = 13.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(CacaIcons.Sparkles, contentDescription = null, tint = p.accentInk, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(10.dp))
                Text(state.tr("settings.ai"), fontSize = 14.sp, fontWeight = FontWeight.Medium, color = p.text, modifier = Modifier.weight(1f))
                Text(
                    text = state.aiModel.trim().ifEmpty { state.tr("settings.aiUnconfigured") },
                    fontSize = 12.sp,
                    fontFamily = if (state.aiModel.isNotBlank()) FontFamily.Monospace else FontFamily.Default,
                    color = if (state.currentAiConfig().isReady()) p.textMuted else p.textFaint,
                    maxLines = 1,
                )
                Spacer(Modifier.width(4.dp))
                Icon(CacaIcons.ChevronRight, contentDescription = null, tint = p.textFaint, modifier = Modifier.size(16.dp))
            }

            // Compact About & Update Card: clean text action + card itself serves as smooth fill progress bar!
            Text(state.tr("settings.about"), fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = p.textFaint, modifier = Modifier.padding(start = 4.dp))
            val upd = state.updateResult
            val cardProgress by animateFloatAsState(
                targetValue = if (state.updateInstalling) state.updateProgressFraction else 0f,
                animationSpec = tween(90),
                label = "updateCardProgress",
            )
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(p.card)
                    .drawBehind {
                        if (cardProgress > 0.001f) {
                            val fillW = size.width * cardProgress.coerceIn(0f, 1f)
                            drawRect(
                                color = p.accent.copy(alpha = if (p.isDark) 0.24f else 0.14f),
                                topLeft = Offset.Zero,
                                size = Size(fillW, size.height),
                            )
                        }
                    }
                    .border(1.dp, p.borderSoft, RoundedCornerShape(16.dp))
                    .padding(horizontal = 14.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Image(
                        painter = painterResource(id = R.drawable.caca_logo),
                        contentDescription = "Caca",
                        modifier = Modifier.size(40.dp).clip(RoundedCornerShape(10.dp)),
                    )
                    Spacer(Modifier.width(12.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text("Caca Android", fontSize = 14.5.sp, fontWeight = FontWeight.SemiBold, color = p.text)
                        val statusSub = when {
                            upd.hasUpdate -> state.tr("settings.foundUpdate", upd.latestVersion)
                            upd.checked && upd.isLatest && upd.error.isEmpty() -> "v${BuildConfig.VERSION_NAME} · ${state.tr("settings.latest")}"
                            else -> "v${BuildConfig.VERSION_NAME}"
                        }
                        Text(
                            text = statusSub,
                            fontSize = 11.5.sp,
                            fontFamily = if (!upd.hasUpdate && !(upd.checked && upd.isLatest)) FontFamily.Monospace else FontFamily.Default,
                            color = if (upd.hasUpdate) p.accentInk else p.textFaint,
                        )
                    }
                    if (upd.hasUpdate) {
                        if (state.updateInstalling) {
                            Text(
                                text = state.updateProgress.ifEmpty { state.tr("settings.updating") },
                                fontSize = 12.5.sp,
                                fontFamily = FontFamily.Monospace,
                                fontWeight = FontWeight.SemiBold,
                                color = p.accentInk,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 5.dp),
                            )
                        } else {
                            Text(
                                text = if (upd.downloadUrl.isNotBlank()) state.tr("settings.updateNow") else state.tr("settings.viewRelease"),
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = p.accentInk,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable { state.installAndroidUpdate() }
                                    .padding(horizontal = 6.dp, vertical = 5.dp),
                            )
                        }
                    } else {
                        Text(
                            text = if (state.updateChecking) state.tr("settings.checking") else state.tr("settings.checkUpdate"),
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium,
                            color = if (state.updateChecking) p.textFaint else p.accentInk,
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .clickable(enabled = !state.updateChecking) { state.checkUpdatesManual() }
                                .padding(horizontal = 6.dp, vertical = 5.dp),
                        )
                    }
                }
                if (upd.error.isNotEmpty()) {
                    Text(upd.error, fontSize = 11.5.sp, color = p.danger)
                }
            }
        }
    }
}

@Composable
fun AiSettingsScreen(state: CacaAppState) {
    val p = LocalSunbeam.current
    var showApiKey by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(p.canvas)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding(),
    ) {
        // Header: Back | AI Model | Save
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(52.dp)
                .padding(horizontal = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = { state.aiSettingsOpen = false }, modifier = Modifier.size(36.dp)) {
                Icon(CacaIcons.ArrowBack, contentDescription = null, tint = p.text, modifier = Modifier.size(20.dp))
            }
            Spacer(Modifier.width(4.dp))
            Text(state.tr("settings.ai"), fontSize = 18.sp, fontWeight = FontWeight.Bold, color = p.text, modifier = Modifier.weight(1f))
            Text(
                text = state.tr("editor.save"),
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                color = p.accentInk,
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable {
                        state.saveAiSettings()
                        state.aiSettingsOpen = false
                    }
                    .padding(horizontal = 10.dp, vertical = 6.dp),
            )
        }

        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(start = 14.dp, end = 14.dp, top = 8.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(p.card)
                    .border(1.dp, p.borderSoft, RoundedCornerShape(16.dp)),
            ) {
                // Protocol segmented toggle
                Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(state.tr("settings.aiProvider"), fontSize = 12.5.sp, fontWeight = FontWeight.Medium, color = p.textMuted)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(p.flat)
                            .padding(3.dp),
                    ) {
                        val providers = listOf(
                            "OPENAI" to state.tr("settings.aiOpenAI"),
                            "ANTHROPIC" to state.tr("settings.aiAnthropic"),
                        )
                        for ((id, label) in providers) {
                            val active = state.aiProviderType.equals(id, ignoreCase = true)
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(if (active) p.thumb else Color.Transparent)
                                    .clickable { state.aiProviderType = id }
                                    .padding(vertical = 6.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(label, fontSize = 12.5.sp, fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium, color = if (active) p.text else p.textMuted)
                            }
                        }
                    }
                }

                HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)

                // Endpoint
                Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 11.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(state.tr("settings.aiEndpoint"), fontSize = 12.sp, color = p.textFaint)
                    Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterStart) {
                        if (state.aiEndpoint.isEmpty()) {
                            Text("https://api.deepseek.com/v1", fontSize = 13.5.sp, fontFamily = FontFamily.Monospace, color = p.textFaint.copy(alpha = 0.6f))
                        }
                        BasicTextField(
                            value = state.aiEndpoint,
                            onValueChange = { state.aiEndpoint = it },
                            singleLine = true,
                            textStyle = TextStyle(color = p.text, fontSize = 13.5.sp, fontFamily = FontFamily.Monospace),
                            cursorBrush = SolidColor(p.accent),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }

                HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)

                // Model
                Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 11.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(state.tr("settings.aiModel"), fontSize = 12.sp, color = p.textFaint)
                    Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterStart) {
                        if (state.aiModel.isEmpty()) {
                            Text("deepseek-chat", fontSize = 13.5.sp, fontFamily = FontFamily.Monospace, color = p.textFaint.copy(alpha = 0.6f))
                        }
                        BasicTextField(
                            value = state.aiModel,
                            onValueChange = { state.aiModel = it },
                            singleLine = true,
                            textStyle = TextStyle(color = p.text, fontSize = 13.5.sp, fontFamily = FontFamily.Monospace),
                            cursorBrush = SolidColor(p.accent),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }

                HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)

                // API Key
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 11.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(state.tr("settings.aiApiKey"), fontSize = 12.sp, color = p.textFaint)
                        Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterStart) {
                            if (state.aiApiKey.isEmpty()) {
                                Text("sk-...", fontSize = 13.5.sp, fontFamily = FontFamily.Monospace, color = p.textFaint.copy(alpha = 0.6f))
                            }
                            BasicTextField(
                                value = state.aiApiKey,
                                onValueChange = { state.aiApiKey = it },
                                singleLine = true,
                                visualTransformation = if (showApiKey) VisualTransformation.None else PasswordVisualTransformation(),
                                textStyle = TextStyle(color = p.text, fontSize = 13.5.sp, fontFamily = FontFamily.Monospace),
                                cursorBrush = SolidColor(p.accent),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                    IconButton(onClick = { showApiKey = !showApiKey }, modifier = Modifier.size(30.dp)) {
                        Icon(
                            imageVector = if (showApiKey) CacaIcons.EyeOff else CacaIcons.Eye,
                            contentDescription = null,
                            tint = p.textFaint,
                            modifier = Modifier.size(16.dp),
                        )
                    }
                }
            }

            // Quiet action row: Test Connection + inline feedback
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                if (state.aiTestMsg.isNotEmpty()) {
                    Text(
                        text = state.aiTestMsg,
                        fontSize = 12.5.sp,
                        color = if (state.aiTestOk) p.done else p.danger,
                        modifier = Modifier.weight(1f),
                    )
                } else {
                    Spacer(Modifier.weight(1f))
                }
                Text(
                    text = if (state.aiTesting) state.tr("settings.aiTesting") else state.tr("settings.aiTest"),
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = if (state.aiTesting) p.textFaint else p.accentInk,
                    modifier = Modifier
                        .clip(RoundedCornerShape(8.dp))
                        .clickable(enabled = !state.aiTesting) { state.testAiConnection() }
                        .padding(horizontal = 8.dp, vertical = 6.dp),
                )
            }
        }
    }
}
