package app.caca.memos.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Bitmap
import androidx.compose.animation.Crossfade
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.caca.memos.data.Memo
import app.caca.memos.data.MemoView
import app.caca.memos.data.extractInlineTags
import app.caca.memos.data.formatCompactDate
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.format.TextStyle as TimeTextStyle
import java.util.Locale

private fun formatEditorialDayHeader(date: LocalDate?, today: LocalDate, lang: String): String {
    if (date == null) return if (lang == "en") "Earlier" else "更早"
    if (lang == "en") {
        val wd = date.dayOfWeek.getDisplayName(TimeTextStyle.SHORT, Locale.ENGLISH)
        return when (date) {
            today -> "Today · ${date.monthValue}/${date.dayOfMonth}"
            today.minusDays(1) -> "Yesterday · ${date.monthValue}/${date.dayOfMonth}"
            else -> if (date.year == today.year) "${date.monthValue}/${date.dayOfMonth} · $wd"
            else "${date.year}/${date.monthValue}/${date.dayOfMonth}"
        }
    }
    val wd = when (date.dayOfWeek.value) {
        1 -> "周一"
        2 -> "周二"
        3 -> "周三"
        4 -> "周四"
        5 -> "周五"
        6 -> "周六"
        else -> "周日"
    }
    return when (date) {
        today -> "今天 · ${date.monthValue}月${date.dayOfMonth}日"
        today.minusDays(1) -> "昨天 · ${date.monthValue}月${date.dayOfMonth}日"
        else -> if (date.year == today.year) "${date.monthValue}月${date.dayOfMonth}日 · $wd"
        else "${date.year}年${date.monthValue}月${date.dayOfMonth}日"
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun TimelineTab(state: CacaAppState) {
    val p = LocalSunbeam.current
    val today = remember { LocalDate.now() }
    var searchOpen by remember { mutableStateOf(state.timelineSearch.isNotEmpty()) }
    val searchFocus = remember { FocusRequester() }
    val keyboard = LocalSoftwareKeyboardController.current

    val groupedByDay = remember(state.timelineMemos) {
        val map = LinkedHashMap<LocalDate?, MutableList<Memo>>()
        for (m in state.timelineMemos) {
            map.getOrPut(m.localDate()) { mutableListOf() }.add(m)
        }
        map.entries.map { it.key to it.value.toList() }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(p.background)
            .statusBarsPadding(),
    ) {
        // Editorial Top Bar: Title | expandable Search icon + Settings (zero permanent search box bloat!)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(50.dp)
                .padding(start = 18.dp, end = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (searchOpen) {
                LaunchedEffect(Unit) {
                    delay(40)
                    searchFocus.requestFocus()
                    keyboard?.show()
                }
                Icon(CacaIcons.Search, contentDescription = null, tint = p.textFaint, modifier = Modifier.size(17.dp))
                Spacer(Modifier.width(8.dp))
                Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                    if (state.timelineSearch.isEmpty()) {
                        Text(state.tr("timeline.search"), fontSize = 14.sp, color = p.textFaint)
                    }
                    BasicTextField(
                        value = state.timelineSearch,
                        onValueChange = { state.setSearchQuery(it) },
                        singleLine = true,
                        textStyle = TextStyle(color = p.text, fontSize = 14.5.sp),
                        cursorBrush = SolidColor(p.accent),
                        modifier = Modifier
                            .fillMaxWidth()
                            .focusRequester(searchFocus),
                    )
                }
                IconButton(
                    onClick = {
                        if (state.timelineSearch.isNotEmpty()) state.setSearchQuery("")
                        searchOpen = false
                        keyboard?.hide()
                    },
                    modifier = Modifier.size(34.dp),
                ) {
                    Icon(CacaIcons.Close, contentDescription = null, tint = p.textMuted, modifier = Modifier.size(17.dp))
                }
            } else {
                Text(
                    text = state.tr("nav.timeline"),
                    fontSize = 21.sp,
                    fontWeight = FontWeight.Bold,
                    color = p.text,
                )
                Spacer(Modifier.weight(1f))
                if (state.updateResult.hasUpdate) {
                    UpdateHeaderPill(version = state.updateResult.latestVersion) { state.settingsOpen = true }
                    Spacer(Modifier.width(4.dp))
                }
                IconButton(onClick = { searchOpen = true }, modifier = Modifier.size(36.dp)) {
                    Icon(CacaIcons.Search, contentDescription = state.tr("timeline.search"), tint = p.textMuted, modifier = Modifier.size(18.5.dp))
                }
                IconButton(onClick = { state.settingsOpen = true }, modifier = Modifier.size(36.dp)) {
                    Icon(CacaIcons.Settings, contentDescription = state.tr("settings.title"), tint = p.textMuted, modifier = Modifier.size(19.dp))
                }
            }
        }

        // Minimal Editorial Text-Only Filter Tabs (no pill box clutter!)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 18.dp),
            horizontalArrangement = Arrangement.spacedBy(18.dp),
            verticalAlignment = Alignment.Bottom,
        ) {
            val allSelected = state.timelineFilterView == null && state.timelineFilterTag == null
            EditorialFilterTab(
                label = state.tr("timeline.all"),
                selected = allSelected,
                onClick = { state.setTimelineFilter(null, null) },
            )
            for (v in state.memoViews) {
                EditorialFilterTab(
                    label = v.title,
                    selected = state.timelineFilterView?.name == v.name,
                    onClick = { state.setTimelineFilter(view = v, tag = null) },
                )
            }
            for (ts in state.tagStats.take(10)) {
                EditorialFilterTab(
                    label = "#${ts.name}",
                    selected = state.timelineFilterTag == ts.name,
                    onClick = { state.setTimelineFilter(view = null, tag = ts.name) },
                )
            }
        }
        HorizontalDivider(color = p.borderSoft, thickness = 0.6.dp)

        // Seamless Editorial Paper Stream (Day sections + Left time gutter + Pure typography)
        PullToRefreshBox(
            isRefreshing = state.timelineRefreshing,
            onRefresh = { state.scope.launch { state.loadTimeline(reset = true) } },
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f),
        ) {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 18.dp, end = 18.dp, top = 8.dp, bottom = 92.dp),
            ) {
                if (state.timelineMemos.isEmpty() && !state.timelineRefreshing) {
                    item(key = "empty") {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 56.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(state.tr("timeline.empty"), fontSize = 13.sp, color = p.textFaint)
                        }
                    }
                } else {
                    groupedByDay.forEachIndexed { groupIdx, (dayDate, dayMemos) ->
                        item(key = "hdr_${dayDate?.toString() ?: "none"}") {
                            Text(
                                text = formatEditorialDayHeader(dayDate, today, state.language),
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = p.textFaint,
                                modifier = Modifier.padding(
                                    top = if (groupIdx == 0) 6.dp else 18.dp,
                                    bottom = 6.dp,
                                ),
                            )
                        }
                        itemsIndexed(dayMemos, key = { _, m -> m.name }) { idx, memo ->
                            EditorialTimelineRow(
                                memo = memo,
                                state = state,
                                showDivider = idx < dayMemos.lastIndex,
                            )
                        }
                    }
                    if (state.timelineNextToken.isNotBlank()) {
                        item(key = "loadMore") {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 12.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                TextButton(
                                    enabled = !state.timelineLoadingMore,
                                    onClick = { state.scope.launch { state.loadTimeline(reset = false) } },
                                ) {
                                    Text(
                                        text = if (state.timelineLoadingMore) "..." else state.tr("timeline.loadMore"),
                                        color = p.accentInk,
                                        fontSize = 13.sp,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun EditorialFilterTab(label: String, selected: Boolean, onClick: () -> Unit) {
    val p = LocalSunbeam.current
    Column(
        modifier = Modifier
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = onClick,
            )
            .padding(top = 4.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            text = label,
            fontSize = 13.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            color = if (selected) p.text else p.textFaint,
            maxLines = 1,
            modifier = Modifier.padding(bottom = 8.dp),
        )
        Box(
            modifier = Modifier
                .width(if (selected) 20.dp else 0.dp)
                .height(2.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(if (selected) p.accent else Color.Transparent),
        )
    }
}

@OptIn(ExperimentalFoundationApi::class, ExperimentalLayoutApi::class)
@Composable
private fun EditorialTimelineRow(
    memo: Memo,
    state: CacaAppState,
    showDivider: Boolean,
) {
    val p = LocalSunbeam.current
    val allTags = remember(memo.tags, memo.content) {
        (memo.tags + extractInlineTags(memo.content)).distinctBy { it.lowercase() }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .combinedClickable(
                onClick = { state.openEditEditor(memo) },
                onLongClick = { state.actionSheetMemo = memo },
            ),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = 12.dp),
            verticalAlignment = Alignment.Top,
        ) {
            // Left quiet time column + subtle pin dot
            Column(
                modifier = Modifier
                    .width(46.dp)
                    .padding(top = 2.dp),
                verticalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                Text(
                    text = memo.timeLabel(),
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    color = p.textFaint,
                )
                if (memo.pinned) {
                    Box(
                        modifier = Modifier
                            .size(5.dp)
                            .clip(CircleShape)
                            .background(p.accent),
                    )
                }
            }

            Spacer(Modifier.width(6.dp))

            // Right pure typography & inline whisper tags (no card frame, no action icon spam!)
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                MarkdownContent(
                    content = memo.content,
                    attachments = memo.attachments,
                    client = state.client,
                    onToggleCheckbox = { lineIdx -> state.toggleMemoCheckbox(memo, lineIdx) },
                    onOpenImage = { url, title -> state.lightboxImage = url to title },
                )
                if (allTags.isNotEmpty()) {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(9.dp),
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        for (t in allTags) {
                            val color = when (t.lowercase()) {
                                "todo" -> p.todo
                                "done" -> p.done
                                else -> p.textFaint
                            }
                            Text(
                                text = "#$t",
                                fontSize = 11.5.sp,
                                fontWeight = if (t.equals("todo", true) || t.equals("done", true)) FontWeight.SemiBold else FontWeight.Normal,
                                color = color,
                                modifier = Modifier.clickable {
                                    when (t.lowercase()) {
                                        "todo" -> {
                                            state.tasksTabMode = "todo"
                                            state.activeTab = BottomTab.TASKS
                                        }
                                        "done" -> {
                                            state.tasksTabMode = "done"
                                            state.activeTab = BottomTab.TASKS
                                        }
                                        else -> state.setTimelineFilter(view = null, tag = t)
                                    }
                                },
                            )
                        }
                    }
                }
            }
        }
        if (showDivider) {
            HorizontalDivider(
                color = p.borderSoft,
                thickness = 0.6.dp,
                modifier = Modifier.padding(start = 52.dp),
            )
        }
    }
}

private data class TaskSection(val key: String, val label: String, val items: List<Memo>)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TasksTab(state: CacaAppState) {
    val p = LocalSunbeam.current
    val scope = rememberCoroutineScope()
    val today = remember { LocalDate.now() }
    val pagerState = rememberPagerState(
        initialPage = if (state.tasksTabMode == "done") 1 else 0,
        pageCount = { 2 },
    )

    LaunchedEffect(pagerState.currentPage) {
        val nextMode = if (pagerState.currentPage == 1) "done" else "todo"
        if (state.tasksTabMode != nextMode) {
            state.tasksTabMode = nextMode
        }
    }
    LaunchedEffect(state.tasksTabMode) {
        val wantPage = if (state.tasksTabMode == "done") 1 else 0
        if (pagerState.currentPage != wantPage && !pagerState.isScrollInProgress) {
            pagerState.animateScrollToPage(wantPage)
        }
    }

    val slideFrac = (pagerState.currentPage + pagerState.currentPageOffsetFraction).coerceIn(0f, 1f)
    val todoSections = remember(state.todoMemos, state.language, today) {
        val overdue = mutableListOf<Memo>()
        val todayList = mutableListOf<Memo>()
        val upcoming = mutableListOf<Memo>()
        for (m in state.todoMemos) {
            val d = m.localDate()
            when {
                d == null || d.isAfter(today) -> upcoming.add(m)
                d.isBefore(today) -> overdue.add(m)
                else -> todayList.add(m)
            }
        }
        val isEn = state.language == "en"
        buildList {
            if (overdue.isNotEmpty()) add(TaskSection("overdue", if (isEn) "Earlier" else "更早", overdue))
            if (todayList.isNotEmpty()) add(TaskSection("today", if (isEn) "Today" else "今天", todayList))
            if (upcoming.isNotEmpty()) add(TaskSection("upcoming", if (isEn) "Upcoming" else "即将到来", upcoming))
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(p.background)
            .statusBarsPadding(),
    ) {
        // Editorial Things-3 Header: Large clean Todo / Done title switch (NO bulky segmented pill box!)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 18.dp, end = 10.dp, top = 8.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(20.dp),
                verticalAlignment = Alignment.Bottom,
            ) {
                EditorialTasksHeaderTab(
                    title = state.tr("tasks.todo"),
                    count = state.todoMemos.size,
                    activeFraction = (1f - slideFrac).coerceIn(0f, 1f),
                    onClick = { scope.launch { pagerState.animateScrollToPage(0) } },
                )
                EditorialTasksHeaderTab(
                    title = state.tr("tasks.done"),
                    count = state.doneMemos.size,
                    activeFraction = slideFrac,
                    onClick = { scope.launch { pagerState.animateScrollToPage(1) } },
                )
            }
            Spacer(Modifier.weight(1f))
            if (state.updateResult.hasUpdate) {
                UpdateHeaderPill(version = state.updateResult.latestVersion) { state.settingsOpen = true }
                Spacer(Modifier.width(4.dp))
            }
            IconButton(onClick = { state.settingsOpen = true }, modifier = Modifier.size(36.dp)) {
                Icon(CacaIcons.Settings, contentDescription = state.tr("settings.title"), tint = p.textMuted, modifier = Modifier.size(19.dp))
            }
        }

        HorizontalPager(
            state = pagerState,
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f),
        ) { page ->
            val pageIsTodo = page == 0

            PullToRefreshBox(
                isRefreshing = state.tasksRefreshing,
                onRefresh = { state.scope.launch { state.loadTasks() } },
                modifier = Modifier.fillMaxSize(),
            ) {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 18.dp, end = 18.dp, top = 4.dp, bottom = 92.dp),
                ) {
                    if (pageIsTodo) {
                        if (state.todoMemos.isEmpty()) {
                            item(key = "emptyTodo") {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .animateItem(fadeInSpec = tween(220), fadeOutSpec = tween(180))
                                        .padding(vertical = 56.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(state.tr("tasks.emptyTodo"), fontSize = 13.sp, color = p.textFaint)
                                }
                            }
                        } else {
                            todoSections.forEachIndexed { secIdx, section ->
                                item(key = "sec_${section.key}") {
                                    Text(
                                        text = section.label,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = p.textFaint,
                                        modifier = Modifier
                                            .animateItem(fadeInSpec = tween(200), fadeOutSpec = tween(160))
                                            .padding(top = if (secIdx == 0) 6.dp else 18.dp, bottom = 4.dp),
                                    )
                                }
                                itemsIndexed(section.items, key = { _, m -> m.name }) { idx, memo ->
                                    val pendingTarget = state.pendingTaskFlips[memo.name]
                                    val displayAsTodo = when (pendingTarget) {
                                        "done" -> false
                                        "todo" -> true
                                        else -> true
                                    }
                                    val isUrgentTime = section.key == "today" || section.key == "overdue"
                                    EditorialTaskRow(
                                        memo = memo,
                                        displayAsTodo = displayAsTodo,
                                        isPendingFlip = pendingTarget != null,
                                        highlightTime = isUrgentTime,
                                        showDivider = idx < section.items.lastIndex,
                                        onToggleStatus = { state.toggleTaskWithDelay(memo, "done") },
                                        onOpenEdit = { state.openEditEditor(memo) },
                                        modifier = Modifier.animateItem(
                                            fadeInSpec = tween(220),
                                            fadeOutSpec = tween(200),
                                            placementSpec = spring(dampingRatio = 0.88f, stiffness = 420f),
                                        ),
                                    )
                                }
                            }
                        }
                    } else {
                        if (state.doneMemos.isEmpty()) {
                            item(key = "emptyDone") {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .animateItem(fadeInSpec = tween(220), fadeOutSpec = tween(180))
                                        .padding(vertical = 56.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(state.tr("tasks.emptyDone"), fontSize = 13.sp, color = p.textFaint)
                                }
                            }
                        } else {
                            itemsIndexed(state.doneMemos, key = { _, m -> m.name }) { idx, memo ->
                                val pendingTarget = state.pendingTaskFlips[memo.name]
                                val displayAsTodo = when (pendingTarget) {
                                    "done" -> false
                                    "todo" -> true
                                    else -> false
                                }
                                EditorialTaskRow(
                                    memo = memo,
                                    displayAsTodo = displayAsTodo,
                                    isPendingFlip = pendingTarget != null,
                                    highlightTime = false,
                                    showDivider = idx < state.doneMemos.lastIndex,
                                    onToggleStatus = { state.toggleTaskWithDelay(memo, "todo") },
                                    onOpenEdit = { state.openEditEditor(memo) },
                                    modifier = Modifier.animateItem(
                                        fadeInSpec = tween(220),
                                        fadeOutSpec = tween(200),
                                        placementSpec = spring(dampingRatio = 0.88f, stiffness = 420f),
                                    ),
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun EditorialTasksHeaderTab(
    title: String,
    count: Int,
    activeFraction: Float,
    onClick: () -> Unit,
) {
    val p = LocalSunbeam.current
    val active = activeFraction >= 0.5f
    val textColor by animateColorAsState(
        targetValue = if (active) p.text else p.textFaint.copy(alpha = 0.7f),
        animationSpec = tween(160),
        label = "taskHeaderColor",
    )
    val countColor by animateColorAsState(
        targetValue = if (active) p.accentInk else p.textFaint.copy(alpha = 0.55f),
        animationSpec = tween(160),
        label = "taskHeaderCountColor",
    )
    Column(
        modifier = Modifier.clickable(
            interactionSource = remember { MutableInteractionSource() },
            indication = null,
            onClick = onClick,
        ),
        horizontalAlignment = Alignment.Start,
    ) {
        Row(
            verticalAlignment = Alignment.Bottom,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
            modifier = Modifier.padding(bottom = 5.dp),
        ) {
            Text(
                text = title,
                fontSize = 21.sp,
                fontWeight = FontWeight.Bold,
                color = textColor,
            )
            if (count > 0) {
                Text(
                    text = "$count",
                    fontSize = 12.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.SemiBold,
                    color = countColor,
                    modifier = Modifier.padding(bottom = 2.dp),
                )
            }
        }
        Box(
            modifier = Modifier
                .width(24.dp * activeFraction)
                .height(2.5.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(p.accent.copy(alpha = activeFraction)),
        )
    }
}

@Composable
private fun EditorialTaskRow(
    memo: Memo,
    displayAsTodo: Boolean,
    isPendingFlip: Boolean,
    highlightTime: Boolean,
    showDivider: Boolean,
    onToggleStatus: () -> Unit,
    onOpenEdit: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val p = LocalSunbeam.current
    val (title, details) = remember(memo.content) { memo.splitTitleAndDetails() }
    val timeText = remember(memo.effectiveTime) { formatCompactDate(memo.effectiveTime) }

    val ringColor by animateColorAsState(
        targetValue = if (displayAsTodo) p.todo.copy(alpha = 0.78f) else p.done,
        animationSpec = tween(180),
        label = "taskRingColor",
    )
    val fillBg by animateColorAsState(
        targetValue = if (displayAsTodo) Color.Transparent else p.doneBg,
        animationSpec = tween(180),
        label = "taskFillBg",
    )
    val titleColor by animateColorAsState(
        targetValue = if (displayAsTodo) p.text else p.textMuted,
        animationSpec = tween(180),
        label = "taskTitleColor",
    )
    val ringScale by animateFloatAsState(
        targetValue = if (isPendingFlip) 1.12f else 1f,
        animationSpec = spring(dampingRatio = 0.62f, stiffness = 500f),
        label = "taskRingScale",
    )

    Column(modifier = modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(onClick = onOpenEdit)
                .padding(vertical = 12.dp),
            verticalAlignment = Alignment.Top,
        ) {
            // Refined 19dp hollow ring checkbox (Things 3 editorial restraint!)
            Box(
                modifier = Modifier
                    .padding(top = 1.dp)
                    .size(20.dp)
                    .graphicsLayer {
                        scaleX = ringScale
                        scaleY = ringScale
                    }
                    .clip(CircleShape)
                    .background(fillBg)
                    .border(1.7.dp, ringColor, CircleShape)
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        onClick = onToggleStatus,
                    ),
                contentAlignment = Alignment.Center,
            ) {
                if (!displayAsTodo) {
                    Icon(
                        imageVector = CacaIcons.Check,
                        contentDescription = null,
                        tint = p.done,
                        modifier = Modifier.size(11.5.dp),
                    )
                }
            }
            Spacer(Modifier.width(12.dp))
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = title,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        color = titleColor,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    if (timeText.isNotEmpty()) {
                        Spacer(Modifier.width(10.dp))
                        Text(
                            text = timeText,
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = if (highlightTime && displayAsTodo) FontWeight.SemiBold else FontWeight.Normal,
                            color = if (highlightTime && displayAsTodo) p.todo else p.textFaint,
                        )
                    }
                }
                if (details.isNotBlank()) {
                    Spacer(Modifier.height(2.dp))
                    Text(
                        text = details,
                        fontSize = 12.5.sp,
                        lineHeight = 17.sp,
                        color = p.textMuted,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
        if (showDivider) {
            HorizontalDivider(
                color = p.borderSoft,
                thickness = 0.6.dp,
                modifier = Modifier.padding(start = 32.dp),
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun OrganizeTab(state: CacaAppState) {
    val p = LocalSunbeam.current
    var showNewViewDialog by remember { mutableStateOf(false) }
    var newViewTitle by remember { mutableStateOf("") }
    var newViewFilter by remember { mutableStateOf("") }

    Column(modifier = Modifier.fillMaxSize().statusBarsPadding()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 18.dp, end = 10.dp, top = 6.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = state.tr("nav.organize"),
                fontSize = 20.sp,
                fontWeight = FontWeight.Bold,
                color = p.text,
            )
            Spacer(Modifier.weight(1f))
            if (state.updateResult.hasUpdate) {
                UpdateHeaderPill(version = state.updateResult.latestVersion) { state.settingsOpen = true }
                Spacer(Modifier.width(4.dp))
            }
            IconButton(onClick = { state.settingsOpen = true }, modifier = Modifier.size(36.dp)) {
                Icon(CacaIcons.Settings, contentDescription = state.tr("settings.title"), tint = p.textMuted, modifier = Modifier.size(19.dp))
            }
        }

        PullToRefreshBox(
            isRefreshing = state.organizeRefreshing,
            onRefresh = { state.scope.launch { state.loadStatsAndViews() } },
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f),
        ) {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 8.dp, bottom = 92.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                // Custom Views Section
                item(key = "viewsHeader") {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(state.tr("org.views"), fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = p.textFaint)
                        Text(
                            text = "+ ${state.tr("org.newView")}",
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = p.accentInk,
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .clickable { showNewViewDialog = true }
                                .padding(horizontal = 6.dp, vertical = 2.dp),
                        )
                    }
                }

                item(key = "viewsList") {
                    if (state.memoViews.isEmpty()) {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(16.dp))
                                .background(p.card)
                                .border(1.dp, p.borderSoft, RoundedCornerShape(16.dp))
                                .padding(18.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(state.tr("org.noViews"), fontSize = 13.sp, color = p.textFaint)
                        }
                    } else {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(16.dp))
                                .background(p.card)
                                .border(1.dp, p.borderSoft, RoundedCornerShape(16.dp)),
                        ) {
                            state.memoViews.forEachIndexed { idx, v ->
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable { state.setTimelineFilter(view = v, tag = null) }
                                        .padding(horizontal = 14.dp, vertical = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(30.dp)
                                            .clip(RoundedCornerShape(9.dp))
                                            .background(p.accentSoft),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(CacaIcons.Filter, contentDescription = null, tint = p.accentInk, modifier = Modifier.size(15.dp))
                                    }
                                    Spacer(Modifier.width(10.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(v.title, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = p.text)
                                        if (v.filter.isNotBlank()) {
                                            Text(
                                                v.filter,
                                                fontSize = 11.5.sp,
                                                fontFamily = FontFamily.Monospace,
                                                color = p.textFaint,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                        }
                                    }
                                    IconButton(onClick = { state.deleteView(v) }, modifier = Modifier.size(28.dp)) {
                                        Icon(CacaIcons.Close, contentDescription = state.tr("common.delete"), tint = p.textFaint, modifier = Modifier.size(14.dp))
                                    }
                                }
                                if (idx < state.memoViews.lastIndex) {
                                    HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)
                                }
                            }
                        }
                    }
                }

                // All Tags Section
                item(key = "tagsHeader") {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(start = 4.dp, end = 4.dp, top = 4.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(state.tr("org.tags"), fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = p.textFaint)
                        Text("${state.tagStats.size}", fontSize = 11.5.sp, fontFamily = FontFamily.Monospace, color = p.textFaint)
                    }
                }

                item(key = "tagsCloud") {
                    if (state.tagStats.isEmpty()) {
                        Text(state.tr("org.noTags"), fontSize = 13.sp, color = p.textFaint, modifier = Modifier.padding(4.dp))
                    } else {
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            for (ts in state.tagStats) {
                                val (bg, fg) = when (ts.name.lowercase()) {
                                    "todo" -> p.todoBg to p.todo
                                    "done" -> p.doneBg to p.done
                                    else -> p.card to p.text
                                }
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(12.dp))
                                        .background(bg)
                                        .border(1.dp, if (bg == p.card) p.borderSoft else Color.Transparent, RoundedCornerShape(12.dp))
                                        .clickable {
                                            when (ts.name.lowercase()) {
                                                "todo" -> {
                                                    state.tasksTabMode = "todo"
                                                    state.activeTab = BottomTab.TASKS
                                                }
                                                "done" -> {
                                                    state.tasksTabMode = "done"
                                                    state.activeTab = BottomTab.TASKS
                                                }
                                                else -> state.setTimelineFilter(view = null, tag = ts.name)
                                            }
                                        }
                                        .padding(horizontal = 12.dp, vertical = 7.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    Text("#${ts.name}", fontSize = 13.sp, fontWeight = FontWeight.Medium, color = fg)
                                    Text("${ts.count}", fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = fg.copy(alpha = 0.65f))
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showNewViewDialog) {
        AlertDialog(
            onDismissRequest = { showNewViewDialog = false },
            containerColor = p.card,
            title = { Text(state.tr("org.newView"), fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = p.text) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    OutlinedTextField(
                        value = newViewTitle,
                        onValueChange = { newViewTitle = it },
                        label = { Text(state.tr("org.viewTitle")) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    OutlinedTextField(
                        value = newViewFilter,
                        onValueChange = { newViewFilter = it },
                        label = { Text(state.tr("org.viewFilter")) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                TextButton(
                    enabled = newViewTitle.isNotBlank(),
                    onClick = {
                        state.createView(newViewTitle, newViewFilter)
                        newViewTitle = ""
                        newViewFilter = ""
                        showNewViewDialog = false
                    },
                ) {
                    Text(state.tr("common.confirm"), color = p.accentInk, fontWeight = FontWeight.SemiBold)
                }
            },
            dismissButton = {
                TextButton(onClick = { showNewViewDialog = false }) {
                    Text(state.tr("common.cancel"), color = p.textMuted)
                }
            },
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MemoCard(
    memo: Memo,
    state: CacaAppState,
    showDate: Boolean,
) {
    val p = LocalSunbeam.current
    val isTodo = memo.isTodo()
    val isDone = memo.isDone()
    val allTags = remember(memo.tags, memo.content) {
        (memo.tags + extractInlineTags(memo.content)).distinctBy { it.lowercase() }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(p.card)
            .border(1.dp, p.borderSoft, RoundedCornerShape(16.dp))
            .clickable { state.openEditEditor(memo) }
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(7.dp),
    ) {
        // Minimal Touch-First Header: timestamp (+ pin) | status toggle + more
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                if (memo.pinned) {
                    Icon(CacaIcons.Pin, contentDescription = null, tint = p.accentInk, modifier = Modifier.size(12.dp))
                }
                Text(
                    text = if (showDate) memo.dateTimeLabel() else memo.timeLabel(),
                    fontSize = 11.5.sp,
                    fontFamily = FontFamily.Monospace,
                    color = p.textFaint,
                )
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                // Status quick button
                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(
                            when {
                                isTodo -> p.todoBg
                                isDone -> p.doneBg
                                else -> Color.Transparent
                            },
                        )
                        .clickable {
                            when {
                                isTodo -> state.toggleTodoOrDone(memo, "done")
                                isDone -> state.toggleTodoOrDone(memo, "todo")
                                else -> state.toggleTodoOrDone(memo, "todo")
                            }
                        },
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = if (isDone) CacaIcons.CheckCircle else CacaIcons.TodoCircle,
                        contentDescription = null,
                        tint = when {
                            isTodo -> p.todo
                            isDone -> p.done
                            else -> p.textFaint
                        },
                        modifier = Modifier.size(15.dp),
                    )
                }

                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .clickable { state.actionSheetMemo = memo },
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CacaIcons.MoreHoriz, contentDescription = null, tint = p.textFaint, modifier = Modifier.size(16.dp))
                }
            }
        }

        // Rendered Markdown + Math + Images
        MarkdownContent(
            content = memo.content,
            attachments = memo.attachments,
            client = state.client,
            onToggleCheckbox = { lineIdx -> state.toggleMemoCheckbox(memo, lineIdx) },
            onOpenImage = { url, title -> state.lightboxImage = url to title },
        )

        // Tag chips (zero emoji reactions!)
        if (allTags.isNotEmpty()) {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(5.dp),
                verticalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                for (tag in allTags) {
                    val (bg, fg) = when (tag.lowercase()) {
                        "todo" -> p.todoBg to p.todo
                        "done" -> p.doneBg to p.done
                        else -> p.flat to p.textMuted
                    }
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(999.dp))
                            .background(bg)
                            .clickable {
                                when (tag.lowercase()) {
                                    "todo" -> {
                                        state.tasksTabMode = "todo"
                                        state.activeTab = BottomTab.TASKS
                                    }
                                    "done" -> {
                                        state.tasksTabMode = "done"
                                        state.activeTab = BottomTab.TASKS
                                    }
                                    else -> state.setTimelineFilter(view = null, tag = tag)
                                }
                            }
                            .padding(horizontal = 8.dp, vertical = 2.dp),
                    ) {
                        Text("#$tag", fontSize = 11.5.sp, fontWeight = FontWeight.Medium, color = fg)
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MemoActionSheet(memo: Memo, state: CacaAppState) {
    val p = LocalSunbeam.current
    val ctx = LocalContext.current
    var deleteArmed by remember(memo.name) { mutableStateOf(false) }

    ModalBottomSheet(
        onDismissRequest = { state.actionSheetMemo = null },
        containerColor = p.background,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 16.dp, end = 16.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            // Todo / Done actions
            SheetActionRow(
                label = if (memo.isTodo()) state.tr("memo.unmarkTodo") else state.tr("memo.markTodo"),
                icon = CacaIcons.TodoCircle,
                tint = p.todo,
            ) {
                state.actionSheetMemo = null
                state.toggleTodoOrDone(memo, "todo")
            }
            SheetActionRow(
                label = if (memo.isDone()) state.tr("memo.unmarkDone") else state.tr("memo.markDone"),
                icon = CacaIcons.CheckCircle,
                tint = p.done,
            ) {
                state.actionSheetMemo = null
                state.toggleTodoOrDone(memo, "done")
            }

            HorizontalDivider(color = p.borderSoft, modifier = Modifier.padding(vertical = 4.dp))

            SheetActionRow(
                label = state.tr("memo.copy"),
                icon = CacaIcons.Copy,
                tint = p.textMuted,
            ) {
                val cm = ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                cm.setPrimaryClip(ClipData.newPlainText("Caca Memo", memo.content))
                state.showToast(state.tr("memo.copied"))
                state.actionSheetMemo = null
            }
            SheetActionRow(
                label = if (memo.pinned) state.tr("memo.unpin") else state.tr("memo.pin"),
                icon = CacaIcons.Pin,
                tint = if (memo.pinned) p.accentInk else p.textMuted,
            ) {
                state.actionSheetMemo = null
                state.togglePin(memo)
            }
            SheetActionRow(
                label = state.tr("memo.edit"),
                icon = CacaIcons.Edit,
                tint = p.textMuted,
            ) {
                state.actionSheetMemo = null
                state.openEditEditor(memo)
            }

            HorizontalDivider(color = p.borderSoft, modifier = Modifier.padding(vertical = 4.dp))

            // In-place two-tap Delete -> Confirm (desktop parity, no extra confirmation dialog!)
            if (!deleteArmed) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(46.dp)
                        .clip(RoundedCornerShape(12.dp))
                        .clickable { deleteArmed = true }
                        .padding(horizontal = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(state.tr("memo.delete"), fontSize = 14.5.sp, fontWeight = FontWeight.Medium, color = p.danger)
                    Icon(CacaIcons.Close, contentDescription = null, tint = p.danger, modifier = Modifier.size(16.dp))
                }
            } else {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(46.dp)
                        .clip(RoundedCornerShape(12.dp))
                        .background(p.danger)
                        .clickable {
                            state.actionSheetMemo = null
                            state.deleteMemo(memo)
                        },
                    contentAlignment = Alignment.Center,
                ) {
                    Text(state.tr("memo.confirmDelete"), fontSize = 14.5.sp, fontWeight = FontWeight.SemiBold, color = Color.White)
                }
            }
        }
    }
}

@Composable
private fun SheetActionRow(
    label: String,
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    tint: Color,
    onClick: () -> Unit,
) {
    val p = LocalSunbeam.current
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(44.dp)
            .clip(RoundedCornerShape(12.dp))
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(label, fontSize = 14.5.sp, fontWeight = FontWeight.Medium, color = p.text)
        Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(17.dp))
    }
}

@Composable
fun ImageLightboxDialog(
    url: String,
    title: String,
    state: CacaAppState,
    onDismiss: () -> Unit,
) {
    var bmp by remember(url) { mutableStateOf<Bitmap?>(null) }
    var scale by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }

    LaunchedEffect(url) {
        bmp = state.client.fetchBitmap(url)
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.92f))
                .pointerInput(Unit) {
                    detectTransformGestures { _, pan, zoom, _ ->
                        val next = (scale * zoom).coerceIn(1f, 4f)
                        scale = next
                        offset = if (next > 1f) offset + pan else Offset.Zero
                    }
                }
                .clickable(onClick = onDismiss),
            contentAlignment = Alignment.Center,
        ) {
            val loaded = bmp
            if (loaded != null) {
                Image(
                    bitmap = loaded.asImageBitmap(),
                    contentDescription = title,
                    contentScale = ContentScale.Fit,
                    modifier = Modifier
                        .fillMaxWidth()
                        .graphicsLayer(
                            scaleX = scale,
                            scaleY = scale,
                            translationX = offset.x,
                            translationY = offset.y,
                        ),
                )
            } else {
                Text("Loading...", color = Color.White.copy(alpha = 0.7f), fontSize = 13.sp)
            }
            IconButton(
                onClick = onDismiss,
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = 42.dp, end = 16.dp),
            ) {
                Icon(CacaIcons.Close, contentDescription = null, tint = Color.White, modifier = Modifier.size(22.dp))
            }
        }
    }
}
