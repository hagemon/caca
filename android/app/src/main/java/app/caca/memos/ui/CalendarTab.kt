package app.caca.memos.ui

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.rememberScrollableState
import androidx.compose.foundation.gestures.scrollable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Velocity
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.lerp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.YearMonth
import kotlin.math.roundToInt

private data class CalCell(val date: LocalDate, val inCurrentMonth: Boolean)

private fun buildMonthGrid(ym: YearMonth): List<CalCell> {
    val firstDay = ym.atDay(1)
    val leading = firstDay.dayOfWeek.value - 1
    val totalDays = ym.lengthOfMonth()
    val rows = if (leading + totalDays > 35) 6 else 5
    val totalCells = rows * 7
    val startDate = firstDay.minusDays(leading.toLong())
    return List(totalCells) { idx ->
        val d = startDate.plusDays(idx.toLong())
        CalCell(date = d, inCurrentMonth = YearMonth.from(d) == ym)
    }
}

private fun modeToProgress(mode: CalendarGestureMode): Float = when (mode) {
    CalendarGestureMode.WEEK -> 0f
    CalendarGestureMode.MONTH -> 1f
    CalendarGestureMode.EXPANDED -> 2f
}

private fun progressToMode(p: Float): CalendarGestureMode = when (p.roundToInt().coerceIn(0, 2)) {
    0 -> CalendarGestureMode.WEEK
    2 -> CalendarGestureMode.EXPANDED
    else -> CalendarGestureMode.MONTH
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun CalendarTab(state: CacaAppState) {
    val p = LocalSunbeam.current
    val density = LocalDensity.current
    val scope = rememberCoroutineScope()
    val today = remember { LocalDate.now() }
    val ym = state.calMonth
    val cells = remember(ym) { buildMonthGrid(ym) }
    val rows = remember(cells) { cells.chunked(7) }
    val selectedDay = state.calSelectedDay
    val visibleMemos = state.calendarVisibleMemos()
    val weekdays = remember(state.language) {
        if (state.language == "en") listOf("M", "T", "W", "T", "F", "S", "S")
        else listOf("一", "二", "三", "四", "五", "六", "日")
    }

    val anchorDay = selectedDay ?: today
    val selectedRowIdx = remember(rows, anchorDay) {
        rows.indexOfFirst { row -> row.any { it.date == anchorDay } }.coerceAtLeast(0)
    }

    // Continuous 3-state progress: 0f = WEEK, 1f = MONTH, 2f = EXPANDED
    val progress = remember { Animatable(modeToProgress(state.calGestureMode)) }
    val listState = rememberLazyListState()
    var hDragAccum by remember { mutableFloatStateOf(0f) }

    LaunchedEffect(state.calGestureMode) {
        val target = modeToProgress(state.calGestureMode)
        if (kotlin.math.abs(progress.value - target) > 0.01f && !progress.isRunning) {
            progress.animateTo(target, spring(dampingRatio = 0.88f, stiffness = Spring.StiffnessMediumLow))
        }
    }

    BoxWithConstraints(modifier = Modifier.fillMaxSize()) {
        val totalHeight = maxHeight
        val compactRowH = 44.dp
        val rowCount = rows.size
        // Reserve top header + weekdays + drag handle + subtle bottom peek so expanded calendar fits seamlessly
        val expandedRowH = remember(totalHeight, rowCount) {
            val usable = (totalHeight - 178.dp).coerceAtLeast(320.dp)
            (usable / rowCount).coerceIn(72.dp, 128.dp)
        }
        val stepPx = with(density) { (compactRowH * (rowCount - 1)).toPx().coerceAtLeast(220f) }

        fun snapToNearest(velocityY: Float) {
            val cur = progress.value
            val target = when {
                velocityY < -550f -> (kotlin.math.ceil(cur.toDouble()).toFloat() - 1f).coerceIn(0f, 2f)
                velocityY > 550f -> (kotlin.math.floor(cur.toDouble()).toFloat() + 1f).coerceIn(0f, 2f)
                else -> cur.roundToInt().coerceIn(0, 2).toFloat()
            }
            state.calGestureMode = progressToMode(target)
            scope.launch {
                progress.animateTo(
                    targetValue = target,
                    animationSpec = spring(dampingRatio = 0.86f, stiffness = 380f),
                )
            }
        }

        // Whole-page NestedScrollConnection:
        // - Swipe UP anywhere: collapses EXPANDED -> MONTH -> WEEK first, then scrolls memo list.
        // - Swipe DOWN anywhere: scrolls memo list to top first, then expands WEEK -> MONTH -> EXPANDED (no refresh spinner!).
        val nestedScrollConn = remember(stepPx) {
            object : NestedScrollConnection {
                override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                    val dy = available.y
                    if (dy == 0f) return Offset.Zero
                    val cur = progress.value

                    // Swiping UP: collapse calendar toward WEEK (0f) before scrolling list
                    if (dy < 0f && cur > 0f) {
                        val next = (cur + dy / stepPx).coerceIn(0f, 2f)
                        val consumedY = (next - cur) * stepPx
                        scope.launch { progress.snapTo(next) }
                        return Offset(0f, consumedY)
                    }

                    // Swiping DOWN when list is already at top: expand calendar toward EXPANDED (2f)
                    val atListTop = listState.firstVisibleItemIndex == 0 && listState.firstVisibleItemScrollOffset == 0
                    if (dy > 0f && atListTop && cur < 2f) {
                        val next = (cur + dy / stepPx).coerceIn(0f, 2f)
                        val consumedY = (next - cur) * stepPx
                        scope.launch { progress.snapTo(next) }
                        return Offset(0f, consumedY)
                    }
                    return Offset.Zero
                }

                override fun onPostScroll(
                    consumed: Offset,
                    available: Offset,
                    source: NestedScrollSource,
                ): Offset {
                    val dy = available.y
                    val cur = progress.value
                    // Unconsumed downward drag after list reaches top seamlessly expands calendar!
                    if (dy > 0f && cur < 2f) {
                        val next = (cur + dy / stepPx).coerceIn(0f, 2f)
                        val consumedY = (next - cur) * stepPx
                        scope.launch { progress.snapTo(next) }
                        return Offset(0f, consumedY)
                    }
                    return Offset.Zero
                }

                override suspend fun onPreFling(available: Velocity): Velocity {
                    val cur = progress.value
                    val atListTop = listState.firstVisibleItemIndex == 0 && listState.firstVisibleItemScrollOffset == 0
                    // If currently between states or swiping across calendar states, snap cleanly and consume fling
                    if (cur > 0.01f && cur < 1.99f) {
                        snapToNearest(available.y)
                        return available
                    }
                    if (cur >= 1.99f && available.y < -300f) {
                        snapToNearest(available.y)
                        return available
                    }
                    if (cur <= 0.01f && atListTop && available.y > 300f) {
                        snapToNearest(available.y)
                        return available
                    }
                    return Velocity.Zero
                }

                override suspend fun onPostFling(consumed: Velocity, available: Velocity): Velocity {
                    val cur = progress.value
                    if (cur > 0.01f && cur < 1.99f) {
                        snapToNearest(available.y)
                    }
                    return Velocity.Zero
                }
            }
        }

        // Scrollable state for the calendar header/grid/empty areas so dragging vertically on ANY part of the
        // calendar drives the same NestedScrollConnection (and prevents accidental taps on dates during drags!).
        val calendarDragState = rememberScrollableState { delta ->
            val cur = progress.value
            val next = (cur + delta / stepPx).coerceIn(0f, 2f)
            val consumed = (next - cur) * stepPx
            scope.launch { progress.snapTo(next) }
            consumed
        }

        val pVal = progress.value
        val weekToMonth = pVal.coerceIn(0f, 1f)
        val monthToExpanded = (pVal - 1f).coerceIn(0f, 1f)
        val dotAlpha = (1f - monthToExpanded * 2.6f).coerceIn(0f, 1f)
        val pillAlpha = ((monthToExpanded - 0.18f) / 0.65f).coerceIn(0f, 1f)

        Column(
            modifier = Modifier
                .fillMaxSize()
                .nestedScroll(nestedScrollConn),
        ) {
            // Unified Calendar Sheet extending seamlessly behind the system status bar
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(bottomStart = 24.dp, bottomEnd = 24.dp))
                    .background(p.card)
                    .scrollable(
                        state = calendarDragState,
                        orientation = Orientation.Vertical,
                    )
                    .pointerInput(ym) {
                        detectHorizontalDragGestures(
                            onDragStart = { hDragAccum = 0f },
                            onHorizontalDrag = { _, dragAmount -> hDragAccum += dragAmount },
                            onDragEnd = {
                                if (hDragAccum < -80f) state.switchCalendarMonth(ym.plusMonths(1))
                                else if (hDragAccum > 80f) state.switchCalendarMonth(ym.minusMonths(1))
                                hDragAccum = 0f
                            },
                        )
                    },
            ) {
                // Top Month Bar
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .statusBarsPadding()
                        .padding(start = 18.dp, end = 10.dp, top = 6.dp, bottom = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(8.dp))
                            .clickable { state.jumpCalendarToday() }
                            .padding(vertical = 4.dp, horizontal = 2.dp),
                        verticalAlignment = Alignment.Bottom,
                    ) {
                        Text(
                            text = if (state.language == "en") {
                                ym.month.name.take(3).lowercase().replaceFirstChar { it.uppercase() }
                            } else {
                                "${ym.monthValue}月"
                            },
                            fontSize = 21.sp,
                            fontWeight = FontWeight.Bold,
                            color = p.text,
                        )
                        Spacer(Modifier.width(6.dp))
                        Text(
                            text = if (state.language == "en") "${ym.year}" else "${ym.year}年",
                            fontSize = 12.5.sp,
                            color = p.textFaint,
                            modifier = Modifier.padding(bottom = 2.dp),
                        )
                    }
                    Spacer(Modifier.width(4.dp))
                    IconButton(onClick = { state.switchCalendarMonth(ym.minusMonths(1)) }, modifier = Modifier.size(30.dp)) {
                        Icon(CacaIcons.ChevronLeft, contentDescription = null, tint = p.textMuted, modifier = Modifier.size(16.dp))
                    }
                    IconButton(onClick = { state.switchCalendarMonth(ym.plusMonths(1)) }, modifier = Modifier.size(30.dp)) {
                        Icon(CacaIcons.ChevronRight, contentDescription = null, tint = p.textMuted, modifier = Modifier.size(16.dp))
                    }
                    Spacer(Modifier.weight(1f))

                    if (state.updateResult.hasUpdate) {
                        UpdateHeaderPill(version = state.updateResult.latestVersion) {
                            state.settingsOpen = true
                        }
                        Spacer(Modifier.width(4.dp))
                    }
                    IconButton(onClick = { state.settingsOpen = true }, modifier = Modifier.size(36.dp)) {
                        Icon(CacaIcons.Settings, contentDescription = state.tr("settings.title"), tint = p.textMuted, modifier = Modifier.size(19.dp))
                    }
                }

                // Weekday Labels
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 10.dp, vertical = 4.dp),
                ) {
                    for (w in weekdays) {
                        Text(
                            text = w,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            color = p.textFaint,
                            textAlign = TextAlign.Center,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }

                // Continuously Morphing Calendar Grid (WEEK <-> MONTH <-> EXPANDED)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 10.dp),
                ) {
                    rows.forEachIndexed { rowIdx, week ->
                        val isSelectedRow = rowIdx == selectedRowIdx
                        val rowHeight = if (isSelectedRow) {
                            lerp(compactRowH, expandedRowH, monthToExpanded)
                        } else if (pVal <= 1f) {
                            compactRowH * weekToMonth
                        } else {
                            lerp(compactRowH, expandedRowH, monthToExpanded)
                        }
                        val rowAlpha = if (isSelectedRow) 1f else weekToMonth

                        if (rowHeight > 0.5.dp) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(rowHeight)
                                    .alpha(rowAlpha),
                                horizontalArrangement = Arrangement.spacedBy(2.dp),
                            ) {
                                for (cell in week) {
                                    val key = cell.date.toString()
                                    val dayMemos = if (cell.inCurrentMonth) state.monthMemosByDay[key].orEmpty() else emptyList()
                                    val hasMemo = (state.calDayCounts[key] ?: 0) > 0 || dayMemos.isNotEmpty()
                                    val isToday = cell.date == today
                                    val isSelected = cell.date == selectedDay

                                    val cellBg = when {
                                        monthToExpanded > 0.5f -> Color.Transparent
                                        isSelected -> p.accent.copy(alpha = 1f - monthToExpanded)
                                        isToday -> p.accentSoft.copy(alpha = 1f - monthToExpanded)
                                        else -> Color.Transparent
                                    }

                                    Column(
                                        modifier = Modifier
                                            .weight(1f)
                                            .fillMaxSize()
                                            .clip(RoundedCornerShape(11.dp))
                                            .background(cellBg)
                                            .combinedClickable(
                                                onClick = { state.onTapCalendarDay(cell.date) },
                                                onLongClick = { state.openNewEditor(cell.date) },
                                            )
                                            .padding(top = lerp(5.dp, 3.dp, monthToExpanded), start = 2.dp, end = 2.dp),
                                        horizontalAlignment = Alignment.CenterHorizontally,
                                    ) {
                                        // Date number badge (clean pill in expanded state, unified cell in compact state)
                                        Box(
                                            modifier = Modifier
                                                .size(width = 28.dp, height = 24.dp)
                                                .clip(RoundedCornerShape(8.dp))
                                                .background(
                                                    when {
                                                        monthToExpanded <= 0.1f -> Color.Transparent
                                                        isSelected -> p.accent.copy(alpha = monthToExpanded)
                                                        isToday -> p.accentSoft.copy(alpha = monthToExpanded)
                                                        else -> Color.Transparent
                                                    },
                                                ),
                                            contentAlignment = Alignment.Center,
                                        ) {
                                            Text(
                                                text = "${cell.date.dayOfMonth}",
                                                fontSize = lerp(15f, 13f, monthToExpanded).sp,
                                                fontWeight = if (isSelected || isToday) FontWeight.SemiBold else FontWeight.Medium,
                                                color = when {
                                                    !cell.inCurrentMonth -> p.textFaint.copy(alpha = 0.32f)
                                                    isSelected -> p.accentFg
                                                    isToday -> p.accentInk
                                                    else -> p.text
                                                },
                                            )
                                        }

                                        // Compact memo dot (fades out smoothly during expansion)
                                        if (dotAlpha > 0.02f) {
                                            Spacer(Modifier.height(2.dp))
                                            Box(
                                                modifier = Modifier
                                                    .size(4.5.dp)
                                                    .alpha(dotAlpha)
                                                    .clip(CircleShape)
                                                    .background(
                                                        when {
                                                            !hasMemo || !cell.inCurrentMonth -> Color.Transparent
                                                            isSelected -> p.accentFg.copy(alpha = 0.88f)
                                                            else -> p.accent.copy(alpha = 0.85f)
                                                        },
                                                    ),
                                            )
                                        }

                                        // Expanded inline memo title pills (fade in smoothly during expansion)
                                        if (pillAlpha > 0.02f && dayMemos.isNotEmpty()) {
                                            Column(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .padding(top = 2.dp)
                                                    .alpha(pillAlpha),
                                                verticalArrangement = Arrangement.spacedBy(2.dp),
                                            ) {
                                                for (m in dayMemos.take(3)) {
                                                    val (bg, fg) = when {
                                                        m.isTodo() -> p.todoBg to p.todo
                                                        m.isDone() -> p.doneBg to p.done
                                                        m.pinned -> p.accentSoft to p.accentInk
                                                        else -> p.flat to p.text
                                                    }
                                                    Box(
                                                        modifier = Modifier
                                                            .fillMaxWidth()
                                                            .clip(RoundedCornerShape(4.dp))
                                                            .background(bg)
                                                            .padding(horizontal = 3.dp, vertical = 1.5.dp),
                                                    ) {
                                                        Text(
                                                            text = m.shortPillTitle(),
                                                            fontSize = 9.5.sp,
                                                            lineHeight = 12.sp,
                                                            color = fg,
                                                            maxLines = 1,
                                                            overflow = TextOverflow.Ellipsis,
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
                }

                // Minimal gesture handle pill
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(20.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        modifier = Modifier
                            .width(34.dp)
                            .height(4.dp)
                            .clip(RoundedCornerShape(999.dp))
                            .background(p.border),
                    )
                }
            }

            // Memo List Below Calendar — NO PullToRefreshBox!
            // Dragging down at the top smoothly transitions WEEK -> MONTH -> EXPANDED;
            // dragging up smoothly transitions EXPANDED -> MONTH -> WEEK -> scrolls list!
            LazyColumn(
                state = listState,
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f),
                contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 10.dp, bottom = 92.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                item(key = "header") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 2.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = if (selectedDay == null) {
                                state.tr("cal.monthLabel", ym.monthValue)
                            } else {
                                state.tr("cal.dayLabel", selectedDay.monthValue, selectedDay.dayOfMonth)
                            },
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = p.textMuted,
                        )
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(p.accentSoft)
                                .padding(horizontal = 9.dp, vertical = 2.dp),
                        ) {
                            Text(
                                text = state.tr("cal.countBadge", visibleMemos.size),
                                fontSize = 11.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = p.accentInk,
                            )
                        }
                    }
                }

                if (visibleMemos.isEmpty()) {
                    item(key = "empty") {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 36.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = state.tr("cal.emptyDay"),
                                fontSize = 13.sp,
                                color = p.textFaint,
                                textAlign = TextAlign.Center,
                            )
                        }
                    }
                } else {
                    items(visibleMemos, key = { it.name }) { memo ->
                        MemoCard(memo = memo, state = state, showDate = selectedDay == null)
                    }
                }
            }
        }
    }
}

private fun lerp(start: Float, stop: Float, fraction: Float): Float =
    start + (stop - start) * fraction

@Composable
fun UpdateHeaderPill(version: String, onClick: () -> Unit) {
    val p = LocalSunbeam.current
    Row(
        modifier = Modifier
            .height(24.dp)
            .clip(RoundedCornerShape(999.dp))
            .background(p.accentSoft)
            .clickable(onClick = onClick)
            .padding(start = 6.dp, end = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        Icon(CacaIcons.ArrowUp, contentDescription = null, tint = p.accentInk, modifier = Modifier.size(11.dp))
        Text(
            text = "v$version",
            fontSize = 10.5.sp,
            fontFamily = FontFamily.Monospace,
            fontWeight = FontWeight.SemiBold,
            color = p.accentInk,
        )
    }
}
