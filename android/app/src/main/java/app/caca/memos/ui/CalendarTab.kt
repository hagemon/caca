package app.caca.memos.ui

import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.caca.memos.data.Memo
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.YearMonth

private data class CalCell(val date: LocalDate, val inCurrentMonth: Boolean)

private fun buildMonthGrid(ym: YearMonth): List<CalCell> {
    val firstDay = ym.atDay(1)
    // Monday = 1 .. Sunday = 7 -> leading count 0..6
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

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun CalendarTab(state: CacaAppState) {
    val p = LocalSunbeam.current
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

    var vDragAccum by remember { mutableFloatStateOf(0f) }
    var hDragAccum by remember { mutableFloatStateOf(0f) }

    Column(modifier = Modifier.fillMaxSize()) {
        // Top App Bar (matches v2 design: month + year, update pill to left of Settings, NO expand icon!)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(p.card)
                .padding(start = 18.dp, end = 10.dp, top = 6.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .combinedClickable(onClick = { state.jumpCalendarToday() })
                    .padding(vertical = 4.dp, horizontal = 2.dp),
                verticalAlignment = Alignment.Bottom,
            ) {
                Text(
                    text = if (state.language == "en") "${ym.month.name.take(3).lowercase().replaceFirstChar { it.uppercase() }}" else "${ym.monthValue}月",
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

        // 3-State Gesture Calendar Surface (MONTH <-> swipe up WEEK <-> swipe down EXPANDED titles)
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .then(if (state.calGestureMode == CalendarGestureMode.EXPANDED) Modifier.weight(1f) else Modifier)
                .clip(RoundedCornerShape(bottomStart = 22.dp, bottomEnd = 22.dp))
                .background(p.card)
                .animateContentSize(animationSpec = spring(stiffness = Spring.StiffnessMediumLow))
                .pointerInput(state.calGestureMode) {
                    detectVerticalDragGestures(
                        onDragStart = { vDragAccum = 0f },
                        onVerticalDrag = { _, dragAmount -> vDragAccum += dragAmount },
                        onDragEnd = {
                            if (vDragAccum < -48f) {
                                // Swipe UP
                                state.calGestureMode = when (state.calGestureMode) {
                                    CalendarGestureMode.EXPANDED -> CalendarGestureMode.MONTH
                                    CalendarGestureMode.MONTH -> CalendarGestureMode.WEEK
                                    CalendarGestureMode.WEEK -> CalendarGestureMode.WEEK
                                }
                            } else if (vDragAccum > 48f) {
                                // Swipe DOWN
                                state.calGestureMode = when (state.calGestureMode) {
                                    CalendarGestureMode.WEEK -> CalendarGestureMode.MONTH
                                    CalendarGestureMode.MONTH -> CalendarGestureMode.EXPANDED
                                    CalendarGestureMode.EXPANDED -> CalendarGestureMode.EXPANDED
                                }
                            }
                            vDragAccum = 0f
                        },
                    )
                }
                .pointerInput(ym) {
                    detectHorizontalDragGestures(
                        onDragStart = { hDragAccum = 0f },
                        onHorizontalDrag = { _, dragAmount -> hDragAccum += dragAmount },
                        onDragEnd = {
                            if (hDragAccum < -70f) state.switchCalendarMonth(ym.plusMonths(1))
                            else if (hDragAccum > 70f) state.switchCalendarMonth(ym.minusMonths(1))
                            hDragAccum = 0f
                        },
                    )
                }
                .padding(horizontal = 10.dp),
        ) {
            // Weekday header
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 4.dp),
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

            when (state.calGestureMode) {
                CalendarGestureMode.MONTH -> {
                    Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
                        for (week in rows) {
                            CalendarCompactWeekRow(
                                week = week,
                                today = today,
                                selectedDay = selectedDay,
                                counts = state.calDayCounts,
                                monthMemos = state.monthMemosByDay,
                                onTap = { state.onTapCalendarDay(it) },
                                onLongPress = { state.openNewEditor(it) },
                            )
                        }
                    }
                }

                CalendarGestureMode.WEEK -> {
                    val anchor = selectedDay ?: today
                    val weekRow = rows.firstOrNull { row -> row.any { it.date == anchor } } ?: rows.first()
                    CalendarCompactWeekRow(
                        week = weekRow,
                        today = today,
                        selectedDay = selectedDay,
                        counts = state.calDayCounts,
                        monthMemos = state.monthMemosByDay,
                        onTap = { state.onTapCalendarDay(it) },
                        onLongPress = { state.openNewEditor(it) },
                    )
                }

                CalendarGestureMode.EXPANDED -> {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f),
                        verticalArrangement = Arrangement.spacedBy(3.dp),
                    ) {
                        for (week in rows) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .weight(1f),
                                horizontalArrangement = Arrangement.spacedBy(2.dp),
                            ) {
                                for (cell in week) {
                                    val key = cell.date.toString()
                                    val dayMemos = if (cell.inCurrentMonth) state.monthMemosByDay[key].orEmpty() else emptyList()
                                    val isToday = cell.date == today
                                    val isSelected = cell.date == selectedDay
                                    Column(
                                        modifier = Modifier
                                            .weight(1f)
                                            .fillMaxSize()
                                            .clip(RoundedCornerShape(10.dp))
                                            .combinedClickable(
                                                onClick = {
                                                    state.calSelectedDay = cell.date
                                                    if (!cell.inCurrentMonth) {
                                                        state.switchCalendarMonth(YearMonth.from(cell.date))
                                                    }
                                                },
                                                onLongClick = { state.openNewEditor(cell.date) },
                                            )
                                            .padding(horizontal = 2.dp, vertical = 3.dp),
                                        horizontalAlignment = Alignment.CenterHorizontally,
                                        verticalArrangement = Arrangement.spacedBy(2.5.dp),
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .size(width = 28.dp, height = 24.dp)
                                                .clip(RoundedCornerShape(8.dp))
                                                .background(
                                                    when {
                                                        isSelected -> p.accent
                                                        isToday -> p.accentSoft
                                                        else -> Color.Transparent
                                                    },
                                                ),
                                            contentAlignment = Alignment.Center,
                                        ) {
                                            Text(
                                                text = "${cell.date.dayOfMonth}",
                                                fontSize = 13.sp,
                                                fontWeight = if (isSelected || isToday) FontWeight.Bold else FontWeight.Medium,
                                                color = when {
                                                    !cell.inCurrentMonth -> p.textFaint.copy(alpha = 0.35f)
                                                    isSelected -> p.accentFg
                                                    isToday -> p.accentInk
                                                    else -> p.text
                                                },
                                            )
                                        }
                                        for (m in dayMemos.take(3)) {
                                            val (bg, fg, strike) = when {
                                                m.isTodo() -> Triple(p.todoBg, p.todo, false)
                                                m.isDone() -> Triple(p.doneBg, p.done, true)
                                                m.pinned -> Triple(p.accentSoft, p.accentInk, false)
                                                else -> Triple(p.flat, p.text, false)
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
                                                    textDecoration = if (strike) TextDecoration.LineThrough else TextDecoration.None,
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

            // Subtle drag handle bar (tap also cycles states cleanly)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(20.dp)
                    .combinedClickable(
                        onClick = {
                            state.calGestureMode = when (state.calGestureMode) {
                                CalendarGestureMode.MONTH -> CalendarGestureMode.WEEK
                                CalendarGestureMode.WEEK -> CalendarGestureMode.EXPANDED
                                CalendarGestureMode.EXPANDED -> CalendarGestureMode.MONTH
                            }
                        },
                    ),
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

        // Bottom Content: Memo List (MONTH / WEEK) OR Subtle Peek Bar (EXPANDED)
        if (state.calGestureMode == CalendarGestureMode.EXPANDED) {
            val sel = selectedDay ?: today
            val selMemos = state.monthMemosByDay[sel.toString()].orEmpty()
            val summary = if (selMemos.isEmpty()) {
                "${sel.monthValue}月${sel.dayOfMonth}日 · 0 条"
            } else {
                "${sel.monthValue}月${sel.dayOfMonth}日 · ${selMemos.first().shortPillTitle()} (${selMemos.size})"
            }
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = 14.dp, end = 14.dp, top = 8.dp)
                    .clip(RoundedCornerShape(topStart = 14.dp, topEnd = 14.dp))
                    .background(p.card.copy(alpha = 0.8f))
                    .combinedClickable(onClick = { state.calGestureMode = CalendarGestureMode.MONTH })
                    .padding(horizontal = 14.dp, vertical = 10.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = summary,
                        fontSize = 12.sp,
                        color = p.textMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(text = state.tr("cal.swipeUpList"), fontSize = 11.5.sp, color = p.accentInk)
                }
            }
        } else {
            PullToRefreshBox(
                isRefreshing = state.calRefreshing,
                onRefresh = {
                    state.scope.launch {
                        state.loadStatsAndViews()
                        state.loadCalendarMonth(state.calMonth)
                    }
                },
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f),
            ) {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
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
                                text = if (selectedDay == null) state.tr("cal.hintMonth") else state.tr("cal.hint"),
                                fontSize = 11.5.sp,
                                color = p.textFaint,
                            )
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(p.accentSoft)
                                    .padding(horizontal = 9.dp, vertical = 2.dp),
                            ) {
                                val badgeText = if (selectedDay == null) {
                                    state.tr("cal.wholeMonth", ym.monthValue, visibleMemos.size)
                                } else {
                                    state.tr("cal.dayCount", selectedDay.monthValue, selectedDay.dayOfMonth, visibleMemos.size)
                                }
                                Text(
                                    text = badgeText,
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
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun CalendarCompactWeekRow(
    week: List<CalCell>,
    today: LocalDate,
    selectedDay: LocalDate?,
    counts: Map<String, Int>,
    monthMemos: Map<String, List<Memo>>,
    onTap: (LocalDate) -> Unit,
    onLongPress: (LocalDate) -> Unit,
) {
    val p = LocalSunbeam.current
    Row(modifier = Modifier.fillMaxWidth()) {
        for (cell in week) {
            val key = cell.date.toString()
            val hasMemo = (counts[key] ?: 0) > 0 || monthMemos[key]?.isNotEmpty() == true
            val isToday = cell.date == today
            val isSelected = cell.date == selectedDay

            Column(
                modifier = Modifier
                    .weight(1f)
                    .height(44.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(
                        when {
                            isSelected -> p.accent
                            isToday -> p.accentSoft
                            else -> Color.Transparent
                        },
                    )
                    .combinedClickable(
                        onClick = { onTap(cell.date) },
                        onLongClick = { onLongPress(cell.date) },
                    ),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                Text(
                    text = "${cell.date.dayOfMonth}",
                    fontSize = 15.sp,
                    fontWeight = if (isSelected || isToday) FontWeight.SemiBold else FontWeight.Medium,
                    color = when {
                        !cell.inCurrentMonth -> p.textFaint.copy(alpha = 0.32f)
                        isSelected -> p.accentFg
                        isToday -> p.accentInk
                        else -> p.text
                    },
                )
                Spacer(Modifier.height(2.dp))
                Box(
                    modifier = Modifier
                        .size(4.5.dp)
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
        }
    }
}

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
