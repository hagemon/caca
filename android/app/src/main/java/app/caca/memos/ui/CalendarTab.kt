package app.caca.memos.ui

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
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
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.input.pointer.util.VelocityTracker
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
import java.time.temporal.ChronoUnit
import kotlin.math.abs
import kotlin.math.roundToInt

private const val MONTH_PAGER_BASE = 1200
private const val MONTH_PAGER_COUNT = 2401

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

// Stage 1 = EXPANDED (2f), Stage 2 = MONTH (1f), Stage 3 = WEEK (0f)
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

@Composable
fun CalendarTab(state: CacaAppState) {
    val p = LocalSunbeam.current
    val density = LocalDensity.current
    val scope = rememberCoroutineScope()
    val today = remember { LocalDate.now() }
    val baseMonth = remember { YearMonth.now() }

    val initialPage = remember {
        (MONTH_PAGER_BASE + ChronoUnit.MONTHS.between(baseMonth, state.calMonth).toInt())
            .coerceIn(0, MONTH_PAGER_COUNT - 1)
    }
    val monthPagerState = rememberPagerState(initialPage = initialPage, pageCount = { MONTH_PAGER_COUNT })

    // Sync HorizontalPager settled month -> CacaAppState (fetches memos for that month)
    LaunchedEffect(monthPagerState.settledPage) {
        val targetYm = baseMonth.plusMonths((monthPagerState.settledPage - MONTH_PAGER_BASE).toLong())
        if (state.calMonth != targetYm) {
            state.switchCalendarMonth(targetYm)
        }
    }

    val displayedMonth = baseMonth.plusMonths((monthPagerState.currentPage - MONTH_PAGER_BASE).toLong())
    val selectedDay = state.calSelectedDay
    val visibleMemos = state.calendarVisibleMemos()
    val weekdays = remember(state.language) {
        if (state.language == "en") listOf("M", "T", "W", "T", "F", "S", "S")
        else listOf("一", "二", "三", "四", "五", "六", "日")
    }

    // Continuous 3-stage progress: 2f = Stage 1 (Expanded), 1f = Stage 2 (Month), 0f = Stage 3 (Week)
    val progress = remember { Animatable(modeToProgress(state.calGestureMode)) }
    val listState = rememberLazyListState()

    fun animateToStage(targetStage: Int) {
        val clamped = targetStage.coerceIn(0, 2)
        state.calGestureMode = progressToMode(clamped.toFloat())
        scope.launch {
            progress.animateTo(
                targetValue = clamped.toFloat(),
                animationSpec = spring(dampingRatio = 0.88f, stiffness = 360f),
            )
        }
    }

    BoxWithConstraints(modifier = Modifier.fillMaxSize()) {
        val totalHeight = maxHeight
        val compactRowH = 44.dp
        val stepPx = with(density) { 180.dp.toPx() }
        val triggerThresholdPx = with(density) { 16.dp.toPx() }
        val latestStepPx by rememberUpdatedState(stepPx)

        // Shared tracking for list-driven vertical swipe so even a light swipe commits cleanly to next stage!
        val listDragTracker = remember {
            object {
                var active = false
                var startStage = 1
                var netDy = 0f

                fun beginIfNeeded(currentProgress: Float) {
                    if (!active) {
                        active = true
                        startStage = currentProgress.roundToInt().coerceIn(0, 2)
                        netDy = 0f
                    }
                }

                fun settle(velocityY: Float) {
                    if (!active) return
                    val s = startStage
                    val dy = netDy
                    active = false
                    netDy = 0f
                    val target = when {
                        dy < -triggerThresholdPx || velocityY < -140f -> (s - 1).coerceIn(0, 2)
                        dy > triggerThresholdPx || velocityY > 140f -> (s + 1).coerceIn(0, 2)
                        else -> progress.value.roundToInt().coerceIn(0, 2)
                    }
                    animateToStage(target)
                }
            }
        }

        // Whole-page NestedScrollConnection for the memo list below the calendar (NO PullToRefreshBox!)
        val nestedScrollConn = remember(stepPx) {
            object : NestedScrollConnection {
                override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                    val dy = available.y
                    if (dy == 0f || source != NestedScrollSource.UserInput) return Offset.Zero
                    val cur = progress.value

                    // Swiping UP while not yet at Stage 3 (WEEK): smoothly transition 2 -> 1 -> 0
                    if (dy < 0f && cur > 0f) {
                        listDragTracker.beginIfNeeded(cur)
                        listDragTracker.netDy += dy
                        val minStage = (listDragTracker.startStage - 1).coerceAtLeast(0).toFloat()
                        val next = (cur + dy / stepPx).coerceIn(minStage, 2f)
                        val consumedY = (next - cur) * stepPx
                        scope.launch { progress.snapTo(next) }
                        return Offset(0f, consumedY)
                    }

                    // Swiping DOWN when list is at top while not yet at Stage 1 (EXPANDED): smoothly transition 0 -> 1 -> 2
                    val atListTop = listState.firstVisibleItemIndex == 0 && listState.firstVisibleItemScrollOffset == 0
                    if (dy > 0f && atListTop && cur < 2f) {
                        listDragTracker.beginIfNeeded(cur)
                        listDragTracker.netDy += dy
                        val maxStage = (listDragTracker.startStage + 1).coerceAtMost(2).toFloat()
                        val next = (cur + dy / stepPx).coerceIn(0f, maxStage)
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
                    if (source != NestedScrollSource.UserInput) return Offset.Zero
                    val dy = available.y
                    val cur = progress.value
                    // List reached top mid-drag -> seamlessly continue expanding calendar!
                    if (dy > 0f && cur < 2f) {
                        listDragTracker.beginIfNeeded(cur)
                        listDragTracker.netDy += dy
                        val maxStage = (listDragTracker.startStage + 1).coerceAtMost(2).toFloat()
                        val next = (cur + dy / stepPx).coerceIn(0f, maxStage)
                        val consumedY = (next - cur) * stepPx
                        scope.launch { progress.snapTo(next) }
                        return Offset(0f, consumedY)
                    }
                    return Offset.Zero
                }

                override suspend fun onPreFling(available: Velocity): Velocity {
                    if (listDragTracker.active) {
                        listDragTracker.settle(available.y)
                        return available
                    }
                    return Velocity.Zero
                }

                override suspend fun onPostFling(consumed: Velocity, available: Velocity): Velocity {
                    if (listDragTracker.active) {
                        listDragTracker.settle(available.y)
                    }
                    return Velocity.Zero
                }
            }
        }

        val pVal = progress.value
        val weekToMonth = pVal.coerceIn(0f, 1f)
        val monthToExpanded = (pVal - 1f).coerceIn(0f, 1f)
        val dotAlpha = (1f - monthToExpanded * 2.6f).coerceIn(0f, 1f)
        val pillAlpha = ((monthToExpanded - 0.15f) / 0.65f).coerceIn(0f, 1f)

        Column(
            modifier = Modifier
                .fillMaxSize()
                .nestedScroll(nestedScrollConn),
        ) {
            // Unified Calendar Sheet (works for vertical swipe anywhere on the calendar AND horizontal month pager!)
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(bottomStart = 24.dp, bottomEnd = 24.dp))
                    .background(p.card)
                    // Intercept vertical swipes at Initial pass BEFORE child day clickable / HorizontalPager
                    // so vertical dragging works reliably in Stage 1, 2, AND 3 and NEVER accidentally selects a day!
                    .pointerInput(Unit) {
                        val touchSlop = viewConfiguration.touchSlop
                        awaitEachGesture {
                            val down = awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
                            val tracker = VelocityTracker()
                            tracker.addPosition(down.uptimeMillis, down.position)
                            var totalDx = 0f
                            var totalDy = 0f
                            var lockedVertical = false
                            var lockedHorizontal = false
                            var startStage = progress.value.roundToInt().coerceIn(0, 2)

                            while (true) {
                                val event = awaitPointerEvent(PointerEventPass.Initial)
                                val change = event.changes.firstOrNull { it.id == down.id } ?: break
                                if (!change.pressed) {
                                    if (lockedVertical) {
                                        change.consume()
                                        val velY = tracker.calculateVelocity().y
                                        val target = when {
                                            totalDy < -triggerThresholdPx || velY < -140f -> (startStage - 1).coerceIn(0, 2)
                                            totalDy > triggerThresholdPx || velY > 140f -> (startStage + 1).coerceIn(0, 2)
                                            else -> progress.value.roundToInt().coerceIn(0, 2)
                                        }
                                        animateToStage(target)
                                    }
                                    break
                                }
                                val delta = change.positionChange()
                                totalDx += delta.x
                                totalDy += delta.y
                                tracker.addPosition(change.uptimeMillis, change.position)

                                if (!lockedVertical && !lockedHorizontal) {
                                    if (abs(totalDy) > touchSlop && abs(totalDy) > abs(totalDx) * 1.15f) {
                                        lockedVertical = true
                                        startStage = progress.value.roundToInt().coerceIn(0, 2)
                                    } else if (abs(totalDx) > touchSlop && abs(totalDx) > abs(totalDy) * 1.15f) {
                                        lockedHorizontal = true
                                    }
                                }

                                if (lockedVertical) {
                                    // Consume so child clickable & HorizontalPager ignore vertical drag completely
                                    change.consume()
                                    val minStage = (startStage - 1).coerceAtLeast(0).toFloat()
                                    val maxStage = (startStage + 1).coerceAtMost(2).toFloat()
                                    val next = (startStage + totalDy / latestStepPx).coerceIn(minStage, maxStage)
                                    scope.launch { progress.snapTo(next) }
                                }
                            }
                        }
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
                            .clickable {
                                state.jumpCalendarToday()
                                scope.launch { monthPagerState.animateScrollToPage(MONTH_PAGER_BASE) }
                            }
                            .padding(vertical = 4.dp, horizontal = 2.dp),
                        verticalAlignment = Alignment.Bottom,
                    ) {
                        Text(
                            text = if (state.language == "en") {
                                displayedMonth.month.name.take(3).lowercase().replaceFirstChar { it.uppercase() }
                            } else {
                                "${displayedMonth.monthValue}月"
                            },
                            fontSize = 21.sp,
                            fontWeight = FontWeight.Bold,
                            color = p.text,
                        )
                        Spacer(Modifier.width(6.dp))
                        Text(
                            text = if (state.language == "en") "${displayedMonth.year}" else "${displayedMonth.year}年",
                            fontSize = 12.5.sp,
                            color = p.textFaint,
                            modifier = Modifier.padding(bottom = 2.dp),
                        )
                    }
                    Spacer(Modifier.width(4.dp))
                    IconButton(
                        onClick = {
                            scope.launch {
                                monthPagerState.animateScrollToPage((monthPagerState.currentPage - 1).coerceAtLeast(0))
                            }
                        },
                        modifier = Modifier.size(30.dp),
                    ) {
                        Icon(CacaIcons.ChevronLeft, contentDescription = null, tint = p.textMuted, modifier = Modifier.size(16.dp))
                    }
                    IconButton(
                        onClick = {
                            scope.launch {
                                monthPagerState.animateScrollToPage((monthPagerState.currentPage + 1).coerceAtMost(MONTH_PAGER_COUNT - 1))
                            }
                        },
                        modifier = Modifier.size(30.dp),
                    ) {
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

                // Horizontally Scrollable Month Pager (smooth sliding animation when switching months!)
                val currentMonthRowCount = remember(displayedMonth) {
                    val firstDay = displayedMonth.atDay(1)
                    val leading = firstDay.dayOfWeek.value - 1
                    if (leading + displayedMonth.lengthOfMonth() > 35) 6 else 5
                }
                val animatedRowCount by animateFloatAsState(
                    targetValue = currentMonthRowCount.toFloat(),
                    animationSpec = spring(dampingRatio = 0.9f, stiffness = 380f),
                    label = "calMonthRows",
                )
                val targetExpandedRowH = ((totalHeight - 178.dp).coerceAtLeast(320.dp) / animatedRowCount).coerceIn(72.dp, 128.dp)
                val visibleRows = 1f + (animatedRowCount - 1f) * weekToMonth
                val pagerHeight = lerp(compactRowH, targetExpandedRowH, monthToExpanded) * visibleRows

                HorizontalPager(
                    state = monthPagerState,
                    beyondViewportPageCount = 1,
                    verticalAlignment = Alignment.Top,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(pagerHeight),
                ) { pageIdx ->
                    val pageYm = baseMonth.plusMonths((pageIdx - MONTH_PAGER_BASE).toLong())
                    val pageCells = remember(pageYm) { buildMonthGrid(pageYm) }
                    val pageRows = remember(pageCells) { pageCells.chunked(7) }
                    val pageRowCount = pageRows.size
                    val pageExpandedRowH = remember(totalHeight, pageRowCount) {
                        val usable = (totalHeight - 178.dp).coerceAtLeast(320.dp)
                        (usable / pageRowCount).coerceIn(72.dp, 128.dp)
                    }

                    val anchorDay = when {
                        selectedDay != null && YearMonth.from(selectedDay) == pageYm -> selectedDay
                        YearMonth.from(today) == pageYm -> today
                        else -> pageYm.atDay(1)
                    }
                    val selectedRowIdx = remember(pageRows, anchorDay) {
                        pageRows.indexOfFirst { row -> row.any { it.date == anchorDay } }.coerceAtLeast(0)
                    }

                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 10.dp),
                    ) {
                        pageRows.forEachIndexed { rowIdx, week ->
                            val isSelectedRow = rowIdx == selectedRowIdx
                            val rowHeight = if (isSelectedRow) {
                                lerp(compactRowH, pageExpandedRowH, monthToExpanded)
                            } else if (pVal <= 1f) {
                                compactRowH * weekToMonth
                            } else {
                                lerp(compactRowH, pageExpandedRowH, monthToExpanded)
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

                                        // Single morphing highlight rect: smoothly interpolates size, position, and corner radius
                                        // from full cell (Stage 2/3) <-> compact 28x24 date badge (Stage 1) with zero discontinuity.
                                        val highlightColor = when {
                                            isSelected -> p.accent
                                            isToday -> p.accentSoft
                                            else -> Color.Transparent
                                        }

                                        Column(
                                            modifier = Modifier
                                                .weight(1f)
                                                .fillMaxSize()
                                                .clip(RoundedCornerShape(11.dp))
                                                .drawBehind {
                                                    if (highlightColor != Color.Transparent) {
                                                        val targetW = 28.dp.toPx()
                                                        val targetH = 24.dp.toPx()
                                                        val compactH = compactRowH.toPx()
                                                        val rectW = lerp(size.width, targetW, monthToExpanded)
                                                        val rectH = lerp(compactH, targetH, monthToExpanded).coerceAtMost(size.height)
                                                        val rectX = (size.width - rectW) * 0.5f
                                                        val rectY = lerp(0f, 3.dp.toPx(), monthToExpanded)
                                                        val radius = lerp(11.dp.toPx(), 8.dp.toPx(), monthToExpanded)
                                                        drawRoundRect(
                                                            color = highlightColor,
                                                            topLeft = Offset(rectX, rectY),
                                                            size = Size(rectW, rectH),
                                                            cornerRadius = CornerRadius(radius, radius),
                                                        )
                                                    }
                                                }
                                                .clickable {
                                                    val targetYm = YearMonth.from(cell.date)
                                                    state.calSelectedDay = cell.date
                                                    if (targetYm != state.calMonth) {
                                                        val destPage = (MONTH_PAGER_BASE + ChronoUnit.MONTHS.between(baseMonth, targetYm).toInt())
                                                            .coerceIn(0, MONTH_PAGER_COUNT - 1)
                                                        scope.launch { monthPagerState.animateScrollToPage(destPage) }
                                                    }
                                                    // Tapping any day in Stage 1 (Expanded) or Stage 2 (Month) smoothly transitions straight to Stage 3 (Week)!
                                                    if (progress.value > 0.05f) {
                                                        animateToStage(0)
                                                    }
                                                }
                                                .padding(top = lerp(5.dp, 3.dp, monthToExpanded), start = 2.dp, end = 2.dp),
                                            horizontalAlignment = Alignment.CenterHorizontally,
                                        ) {
                                            Box(
                                                modifier = Modifier.size(width = 28.dp, height = 24.dp),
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
                }

                // Minimal drag indicator pill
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

            // Memo List Below Calendar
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
                                state.tr("cal.monthLabel", displayedMonth.monthValue)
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
