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
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.Velocity
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.caca.memos.data.Memo
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.YearMonth
import java.time.temporal.ChronoUnit
import kotlin.math.abs
import kotlin.math.roundToInt

private const val MONTH_PAGER_BASE = 1200
private const val MONTH_PAGER_COUNT = 2401
private const val WEEK_PAGER_BASE = 2000
private const val WEEK_PAGER_COUNT = 4001
private const val DAY_PAGER_BASE = 10_000
private const val DAY_PAGER_COUNT = 20_001

private data class CalCell(val date: LocalDate, val inCurrentMonth: Boolean, val key: String)

private fun weekMondayOf(date: LocalDate): LocalDate =
    date.minusDays((date.dayOfWeek.value - 1).toLong())

private fun buildMonthGrid(ym: YearMonth): List<CalCell> {
    val firstDay = ym.atDay(1)
    val leading = firstDay.dayOfWeek.value - 1
    val totalDays = ym.lengthOfMonth()
    val rows = if (leading + totalDays > 35) 6 else 5
    val totalCells = rows * 7
    val startDate = firstDay.minusDays(leading.toLong())
    return List(totalCells) { idx ->
        val d = startDate.plusDays(idx.toLong())
        CalCell(date = d, inCurrentMonth = YearMonth.from(d) == ym, key = d.toString())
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
    val baseWeekMonday = remember { weekMondayOf(today) }

    fun monthPageFor(ym: YearMonth): Int =
        (MONTH_PAGER_BASE + ChronoUnit.MONTHS.between(baseMonth, ym).toInt())
            .coerceIn(0, MONTH_PAGER_COUNT - 1)

    fun weekPageFor(date: LocalDate): Int =
        (WEEK_PAGER_BASE + ChronoUnit.WEEKS.between(baseWeekMonday, weekMondayOf(date)).toInt())
            .coerceIn(0, WEEK_PAGER_COUNT - 1)

    fun dayPageFor(date: LocalDate): Int =
        (DAY_PAGER_BASE + ChronoUnit.DAYS.between(today, date).toInt())
            .coerceIn(0, DAY_PAGER_COUNT - 1)

    val monthPagerState = rememberPagerState(
        initialPage = remember { monthPageFor(state.calMonth) },
        pageCount = { MONTH_PAGER_COUNT },
    )
    val weekPagerState = rememberPagerState(
        initialPage = remember { weekPageFor(state.calSelectedDay) },
        pageCount = { WEEK_PAGER_COUNT },
    )
    val dayPagerState = rememberPagerState(
        initialPage = remember { dayPageFor(state.calSelectedDay) },
        pageCount = { DAY_PAGER_COUNT },
    )

    // Continuous 3-stage progress: 2f = Stage 1 (Expanded), 1f = Stage 2 (Month), 0f = Stage 3 (Week).
    // IMPORTANT: progress.value is NEVER read in Composition — ONLY in layout / draw / graphicsLayer phases,
    // guaranteeing 0 recompositions per frame during 120Hz vertical swipe & spring transitions!
    val progress = remember { Animatable(modeToProgress(state.calGestureMode)) }
    val progressProvider = remember(progress) { { progress.value } }

    // Flips ONLY on stage-3 entry/exit (not per frame!) so Stage 3 swaps to week-by-week HorizontalPager
    val isSettledWeek by remember { derivedStateOf { progress.value <= 0.001f } }
    // Remember the week the user swiped to in Stage 3 so expanding Stage 3 -> Stage 2 anchors smoothly on that exact row
    var weekAnchorDate by remember { mutableStateOf<LocalDate?>(null) }
    // Guards dayPagerState programmatic multi-day jumps (calendar tap -> list) so intermediate pages don't hijack selection
    var programmaticDayTarget by remember { mutableStateOf<Int?>(null) }

    val selectedDay = state.calSelectedDay

    // Displayed header month: tracks Week pager when settled in Stage 3, Month pager in Stage 1 & 2
    val displayedMonth = if (isSettledWeek) {
        val wMon = baseWeekMonday.plusWeeks((weekPagerState.currentPage - WEEK_PAGER_BASE).toLong())
        val wSun = wMon.plusDays(6)
        if (!selectedDay.isBefore(wMon) && !selectedDay.isAfter(wSun)) {
            YearMonth.from(selectedDay)
        } else {
            YearMonth.from(wMon.plusDays(3))
        }
    } else {
        baseMonth.plusMonths((monthPagerState.currentPage - MONTH_PAGER_BASE).toLong())
    }

    // 1. Month pager settled -> fetch month & prefetch neighbors (keeps calSelectedDay & bottom list untouched!)
    LaunchedEffect(monthPagerState.settledPage) {
        if (!isSettledWeek) {
            val targetYm = baseMonth.plusMonths((monthPagerState.settledPage - MONTH_PAGER_BASE).toLong())
            if (state.calMonth != targetYm) {
                weekAnchorDate = null
                state.switchCalendarMonth(targetYm)
            }
        }
    }

    // 2. Entering Stage 3 -> align weekPagerState silently to the exact row just collapsed onto
    LaunchedEffect(isSettledWeek) {
        if (isSettledWeek) {
            val curYm = baseMonth.plusMonths((monthPagerState.currentPage - MONTH_PAGER_BASE).toLong())
            val anchor = when {
                weekAnchorDate != null && YearMonth.from(weekAnchorDate) == curYm -> weekAnchorDate!!
                YearMonth.from(state.calSelectedDay) == curYm -> state.calSelectedDay
                YearMonth.from(today) == curYm -> today
                else -> curYm.atDay(1)
            }
            val wantWeekPage = weekPageFor(anchor)
            if (weekPagerState.currentPage != wantWeekPage) {
                weekPagerState.scrollToPage(wantWeekPage)
            }
        }
    }

    // 3. Week pager settled in Stage 3 -> ensure cross-month weeks are loaded & silently keep monthPager aligned
    LaunchedEffect(weekPagerState.settledPage, isSettledWeek) {
        if (isSettledWeek) {
            val wMon = baseWeekMonday.plusWeeks((weekPagerState.settledPage - WEEK_PAGER_BASE).toLong())
            val wSun = wMon.plusDays(6)
            val monYm = YearMonth.from(wMon)
            val sunYm = YearMonth.from(wSun)
            val focusYm = if (!state.calSelectedDay.isBefore(wMon) && !state.calSelectedDay.isAfter(wSun)) {
                YearMonth.from(state.calSelectedDay)
            } else {
                YearMonth.from(wMon.plusDays(3))
            }
            weekAnchorDate = wMon.plusDays(3)
            state.ensureMonthLoaded(monYm, prefetchNeighbors = true)
            if (sunYm != monYm) state.ensureMonthLoaded(sunYm, prefetchNeighbors = true)
            if (state.calMonth != focusYm) {
                state.switchCalendarMonth(focusYm)
            }
            val wantMonthPage = monthPageFor(focusYm)
            if (monthPagerState.currentPage != wantMonthPage) {
                monthPagerState.scrollToPage(wantMonthPage)
            }
        }
    }

    // 4. Bottom day list pager -> sync INSTANTLY on targetPage (the moment user flicks or crosses midpoint!)
    // so the calendar highlight and week/month pager animate in lockstep with the bottom list!
    LaunchedEffect(dayPagerState.targetPage) {
        if (programmaticDayTarget != null) return@LaunchedEffect
        val targetDay = today.plusDays((dayPagerState.targetPage - DAY_PAGER_BASE).toLong())
        if (state.calSelectedDay != targetDay) {
            state.calSelectedDay = targetDay
            weekAnchorDate = null
            val targetYm = YearMonth.from(targetDay)
            state.ensureMonthLoaded(targetYm, prefetchNeighbors = true)
            if (state.calMonth != targetYm) {
                state.switchCalendarMonth(targetYm)
            }
            val wantMonthPage = monthPageFor(targetYm)
            if (monthPagerState.currentPage != wantMonthPage && !monthPagerState.isScrollInProgress) {
                launch { monthPagerState.animateScrollToPage(wantMonthPage) }
            }
            val wantWeekPage = weekPageFor(targetDay)
            if (weekPagerState.currentPage != wantWeekPage && !weekPagerState.isScrollInProgress) {
                launch {
                    if (isSettledWeek) {
                        weekPagerState.animateScrollToPage(wantWeekPage)
                    } else {
                        weekPagerState.scrollToPage(wantWeekPage)
                    }
                }
            }
        }
    }

    // Reconcile once swipe settles (e.g. if user started a drag and cancelled back)
    LaunchedEffect(dayPagerState.settledPage) {
        if (programmaticDayTarget == dayPagerState.settledPage) {
            programmaticDayTarget = null
        }
        if (programmaticDayTarget == null) {
            val settledDay = today.plusDays((dayPagerState.settledPage - DAY_PAGER_BASE).toLong())
            if (state.calSelectedDay != settledDay) {
                state.calSelectedDay = settledDay
                weekAnchorDate = null
                val targetYm = YearMonth.from(settledDay)
                if (state.calMonth != targetYm) {
                    state.switchCalendarMonth(targetYm)
                }
            }
        }
    }

    // 5. External selectedDay changes -> smoothly scroll bottom day pager
    LaunchedEffect(selectedDay) {
        val wantDayPage = dayPageFor(selectedDay)
        if (dayPagerState.currentPage != wantDayPage && !dayPagerState.isScrollInProgress && dayPagerState.targetPage != wantDayPage) {
            programmaticDayTarget = wantDayPage
            try {
                dayPagerState.animateScrollToPage(wantDayPage)
            } finally {
                if (programmaticDayTarget == wantDayPage) programmaticDayTarget = null
            }
        }
    }

    val weekdays = remember(state.language) {
        if (state.language == "en") listOf("M", "T", "W", "T", "F", "S", "S")
        else listOf("一", "二", "三", "四", "五", "六", "日")
    }

    // Per-page LazyListStates so vertical drag-down accurately checks if the active day page is at top
    val dayListStates = remember { mutableMapOf<Int, LazyListState>() }

    fun animateToStage(targetStage: Int, initialVelocityStagesPerSec: Float = 0f) {
        val clamped = targetStage.coerceIn(0, 2)
        state.calGestureMode = progressToMode(clamped.toFloat())
        scope.launch {
            progress.animateTo(
                targetValue = clamped.toFloat(),
                initialVelocity = initialVelocityStagesPerSec.coerceIn(-6f, 6f),
                animationSpec = spring(dampingRatio = 0.92f, stiffness = 460f),
            )
        }
    }

    fun selectCalendarDate(date: LocalDate) {
        val targetYm = YearMonth.from(date)
        state.calSelectedDay = date
        weekAnchorDate = null
        state.ensureMonthLoaded(targetYm, prefetchNeighbors = true)
        if (targetYm != state.calMonth) {
            state.switchCalendarMonth(targetYm)
            val destMonth = monthPageFor(targetYm)
            if (monthPagerState.currentPage != destMonth) {
                scope.launch { monthPagerState.animateScrollToPage(destMonth) }
            }
        }
        val destWeek = weekPageFor(date)
        if (isSettledWeek && weekPagerState.currentPage != destWeek) {
            scope.launch { weekPagerState.animateScrollToPage(destWeek) }
        }
        val destDay = dayPageFor(date)
        if (dayPagerState.currentPage != destDay) {
            programmaticDayTarget = destDay
            scope.launch {
                try {
                    dayPagerState.animateScrollToPage(destDay)
                } finally {
                    if (programmaticDayTarget == destDay) programmaticDayTarget = null
                }
            }
        }
        // Intentionally KEEP current stage — let the user adjust stage on their own!
    }

    BoxWithConstraints(modifier = Modifier.fillMaxSize()) {
        val totalHeight = maxHeight
        val compactRowH = 44.dp
        val compactRowHPx = with(density) { compactRowH.toPx() }
        val stepPx = with(density) { 180.dp.toPx() }
        val triggerThresholdPx = with(density) { 16.dp.toPx() }
        val latestStepPx by rememberUpdatedState(stepPx)

        // Shared tracking for list-driven vertical swipe so even a light swipe commits cleanly to next stage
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
                    animateToStage(target, velocityY / latestStepPx)
                }
            }
        }

        // Whole-page NestedScrollConnection for the day memo list below the calendar
        val nestedScrollConn = remember(stepPx) {
            object : NestedScrollConnection {
                override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                    val dy = available.y
                    if (dy == 0f || source != NestedScrollSource.UserInput) return Offset.Zero
                    val cur = progress.value

                    // Swiping UP while not yet at Stage 3 (WEEK): 2 -> 1 -> 0
                    if (dy < 0f && cur > 0f) {
                        listDragTracker.beginIfNeeded(cur)
                        listDragTracker.netDy += dy
                        val minStage = (listDragTracker.startStage - 1).coerceAtLeast(0).toFloat()
                        val next = (cur + dy / stepPx).coerceIn(minStage, 2f)
                        val consumedY = (next - cur) * stepPx
                        scope.launch(start = CoroutineStart.UNDISPATCHED) { progress.snapTo(next) }
                        return Offset(0f, consumedY)
                    }

                    // Swiping DOWN when active day list is at top while not yet at Stage 1 (EXPANDED): 0 -> 1 -> 2
                    val activeListState = dayListStates[dayPagerState.currentPage]
                    val atListTop = activeListState == null ||
                        (activeListState.firstVisibleItemIndex == 0 && activeListState.firstVisibleItemScrollOffset == 0)
                    if (dy > 0f && atListTop && cur < 2f) {
                        listDragTracker.beginIfNeeded(cur)
                        listDragTracker.netDy += dy
                        val maxStage = (listDragTracker.startStage + 1).coerceAtMost(2).toFloat()
                        val next = (cur + dy / stepPx).coerceIn(0f, maxStage)
                        val consumedY = (next - cur) * stepPx
                        scope.launch(start = CoroutineStart.UNDISPATCHED) { progress.snapTo(next) }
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
                    if (dy > 0f && cur < 2f) {
                        listDragTracker.beginIfNeeded(cur)
                        listDragTracker.netDy += dy
                        val maxStage = (listDragTracker.startStage + 1).coerceAtMost(2).toFloat()
                        val next = (cur + dy / stepPx).coerceIn(0f, maxStage)
                        val consumedY = (next - cur) * stepPx
                        scope.launch(start = CoroutineStart.UNDISPATCHED) { progress.snapTo(next) }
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

        Column(
            modifier = Modifier
                .fillMaxSize()
                .nestedScroll(nestedScrollConn),
        ) {
            // Unified Calendar Sheet
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(bottomStart = 24.dp, bottomEnd = 24.dp))
                    .background(p.card)
                    // Intercept vertical swipes at Initial pass BEFORE child day clickable / Month & Week HorizontalPagers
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
                                        animateToStage(target, velY / latestStepPx)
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
                                    change.consume()
                                    val minStage = (startStage - 1).coerceAtLeast(0).toFloat()
                                    val maxStage = (startStage + 1).coerceAtMost(2).toFloat()
                                    val next = (startStage + totalDy / latestStepPx).coerceIn(minStage, maxStage)
                                    scope.launch(start = CoroutineStart.UNDISPATCHED) { progress.snapTo(next) }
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
                                weekAnchorDate = null
                                state.jumpCalendarToday()
                                scope.launch {
                                    if (isSettledWeek) {
                                        weekPagerState.animateScrollToPage(WEEK_PAGER_BASE)
                                        monthPagerState.scrollToPage(MONTH_PAGER_BASE)
                                    } else {
                                        monthPagerState.animateScrollToPage(MONTH_PAGER_BASE)
                                    }
                                    programmaticDayTarget = DAY_PAGER_BASE
                                    try {
                                        dayPagerState.animateScrollToPage(DAY_PAGER_BASE)
                                    } finally {
                                        if (programmaticDayTarget == DAY_PAGER_BASE) programmaticDayTarget = null
                                    }
                                }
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
                                if (isSettledWeek) {
                                    weekPagerState.animateScrollToPage((weekPagerState.currentPage - 1).coerceAtLeast(0))
                                } else {
                                    monthPagerState.animateScrollToPage((monthPagerState.currentPage - 1).coerceAtLeast(0))
                                }
                            }
                        },
                        modifier = Modifier.size(30.dp),
                    ) {
                        Icon(CacaIcons.ChevronLeft, contentDescription = null, tint = p.textMuted, modifier = Modifier.size(16.dp))
                    }
                    IconButton(
                        onClick = {
                            scope.launch {
                                if (isSettledWeek) {
                                    weekPagerState.animateScrollToPage((weekPagerState.currentPage + 1).coerceAtMost(WEEK_PAGER_COUNT - 1))
                                } else {
                                    monthPagerState.animateScrollToPage((monthPagerState.currentPage + 1).coerceAtMost(MONTH_PAGER_COUNT - 1))
                                }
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

                // Stage 1 & 2 -> Month-by-month HorizontalPager; Stage 3 (settled) -> Week-by-week HorizontalPager!
                val currentMonthRowCount = remember(displayedMonth) {
                    val firstDay = displayedMonth.atDay(1)
                    val leading = firstDay.dayOfWeek.value - 1
                    if (leading + displayedMonth.lengthOfMonth() > 35) 6 else 5
                }
                val animatedRowCountState = animateFloatAsState(
                    targetValue = currentMonthRowCount.toFloat(),
                    animationSpec = spring(dampingRatio = 0.92f, stiffness = 420f),
                    label = "calMonthRows",
                )
                val usableExpandedDp = (totalHeight - 178.dp).coerceAtLeast(320.dp)

                if (isSettledWeek) {
                    HorizontalPager(
                        state = weekPagerState,
                        beyondViewportPageCount = 1,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(compactRowH),
                    ) { weekIdx ->
                        val weekMon = remember(weekIdx) { baseWeekMonday.plusWeeks((weekIdx - WEEK_PAGER_BASE).toLong()) }
                        CalendarWeekRowPage(
                            weekMonday = weekMon,
                            today = today,
                            selectedDay = selectedDay,
                            state = state,
                            compactRowHPx = compactRowHPx,
                            progressProvider = progressProvider,
                            onSelectDate = ::selectCalendarDate,
                        )
                    }
                } else {
                    HorizontalPager(
                        state = monthPagerState,
                        beyondViewportPageCount = 0,
                        verticalAlignment = Alignment.Top,
                        modifier = Modifier
                            .fillMaxWidth()
                            .layout { measurable, constraints ->
                                val pVal = progressProvider()
                                val w2m = pVal.coerceIn(0f, 1f)
                                val m2e = (pVal - 1f).coerceIn(0f, 1f)
                                val rowsF = animatedRowCountState.value
                                val expRowPx = (usableExpandedDp / rowsF).coerceIn(72.dp, 128.dp).toPx()
                                val rowH = lerp(compactRowHPx, expRowPx, m2e)
                                val visibleRows = 1f + (rowsF - 1f) * w2m
                                val targetH = (rowH * visibleRows).roundToInt().coerceAtLeast(1)
                                val placeable = measurable.measure(constraints.copy(minHeight = targetH, maxHeight = targetH))
                                layout(placeable.width, targetH) {
                                    placeable.placeRelative(0, 0)
                                }
                            },
                    ) { pageIdx ->
                        val pageYm = remember(pageIdx) { baseMonth.plusMonths((pageIdx - MONTH_PAGER_BASE).toLong()) }
                        CalendarMonthPage(
                            pageYm = pageYm,
                            today = today,
                            selectedDay = selectedDay,
                            weekAnchorDate = weekAnchorDate,
                            state = state,
                            usableExpandedDp = usableExpandedDp,
                            compactRowHPx = compactRowHPx,
                            progressProvider = progressProvider,
                            onSelectDate = ::selectCalendarDate,
                        )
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

            // Bottom Day-by-Day HorizontalPager Memo List (swipe left/right to switch prev/next day!)
            HorizontalPager(
                state = dayPagerState,
                beyondViewportPageCount = 1,
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f),
            ) { dayPageIdx ->
                val pageDate = remember(dayPageIdx) { today.plusDays((dayPageIdx - DAY_PAGER_BASE).toLong()) }
                val pageMemos = state.memosForDate(pageDate)
                val pageListState = remember(dayPageIdx) {
                    if (dayListStates.size > 16) {
                        val cur = dayPagerState.currentPage
                        dayListStates.keys.filter { abs(it - cur) > 4 }.forEach { dayListStates.remove(it) }
                    }
                    dayListStates.getOrPut(dayPageIdx) { LazyListState() }
                }

                LazyColumn(
                    state = pageListState,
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
                                text = state.tr("cal.dayLabel", pageDate.monthValue, pageDate.dayOfMonth),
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
                                    text = state.tr("cal.countBadge", pageMemos.size),
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = p.accentInk,
                                )
                            }
                        }
                    }

                    if (pageMemos.isEmpty()) {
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
                        items(pageMemos, key = { it.name }) { memo ->
                            MemoCard(memo = memo, state = state, showDate = false)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CalendarWeekRowPage(
    weekMonday: LocalDate,
    today: LocalDate,
    selectedDay: LocalDate,
    state: CacaAppState,
    compactRowHPx: Float,
    progressProvider: () -> Float,
    onSelectDate: (LocalDate) -> Unit,
) {
    val cells = remember(weekMonday) {
        List(7) { offset ->
            val d = weekMonday.plusDays(offset.toLong())
            CalCell(date = d, inCurrentMonth = true, key = d.toString())
        }
    }
    Row(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 10.dp),
        horizontalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        for (cell in cells) {
            val dayMemos = state.memosForDate(cell.date)
            val hasMemo = (state.calDayCounts[cell.key] ?: 0) > 0 || dayMemos.isNotEmpty()
            CalendarDayCell(
                cell = cell,
                dayMemos = emptyList(),
                hasMemo = hasMemo,
                isToday = cell.date == today,
                isSelected = cell.date == selectedDay,
                compactRowHPx = compactRowHPx,
                progressProvider = progressProvider,
                onClick = { onSelectDate(cell.date) },
                modifier = Modifier.weight(1f).fillMaxSize(),
            )
        }
    }
}

@Composable
private fun CalendarMonthPage(
    pageYm: YearMonth,
    today: LocalDate,
    selectedDay: LocalDate,
    weekAnchorDate: LocalDate?,
    state: CacaAppState,
    usableExpandedDp: Dp,
    compactRowHPx: Float,
    progressProvider: () -> Float,
    onSelectDate: (LocalDate) -> Unit,
) {
    val density = LocalDensity.current
    val pageCells = remember(pageYm) { buildMonthGrid(pageYm) }
    val pageRows = remember(pageCells) { pageCells.chunked(7) }
    val expandedRowHPx = remember(usableExpandedDp, pageRows.size, density) {
        with(density) { (usableExpandedDp / pageRows.size).coerceIn(72.dp, 128.dp).toPx() }
    }

    val anchorDay = when {
        weekAnchorDate != null && YearMonth.from(weekAnchorDate) == pageYm -> weekAnchorDate
        YearMonth.from(selectedDay) == pageYm -> selectedDay
        YearMonth.from(today) == pageYm -> today
        else -> pageYm.atDay(1)
    }
    val selectedRowIdx = remember(pageRows, anchorDay) {
        pageRows.indexOfFirst { row -> row.any { it.date == anchorDay } }.coerceAtLeast(0)
    }

    val pageMemosByDay = state.monthMemosCache[pageYm].orEmpty()

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 10.dp),
    ) {
        pageRows.forEachIndexed { rowIdx, week ->
            val isSelectedRow = rowIdx == selectedRowIdx
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .layout { measurable, constraints ->
                        val pVal = progressProvider()
                        val w2m = pVal.coerceIn(0f, 1f)
                        val m2e = (pVal - 1f).coerceIn(0f, 1f)
                        val targetH = when {
                            isSelectedRow -> lerp(compactRowHPx, expandedRowHPx, m2e)
                            pVal <= 1f -> compactRowHPx * w2m
                            else -> lerp(compactRowHPx, expandedRowHPx, m2e)
                        }.roundToInt().coerceAtLeast(0)
                        val placeable = measurable.measure(constraints.copy(minHeight = targetH, maxHeight = targetH))
                        layout(placeable.width, targetH) {
                            if (targetH > 0) {
                                placeable.placeRelative(0, 0)
                            }
                        }
                    }
                    .graphicsLayer {
                        alpha = if (isSelectedRow) 1f else progressProvider().coerceIn(0f, 1f)
                        clip = true
                    },
                horizontalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                for (cell in week) {
                    val dayMemos = if (cell.inCurrentMonth) pageMemosByDay[cell.key].orEmpty() else emptyList()
                    val hasMemo = cell.inCurrentMonth && ((state.calDayCounts[cell.key] ?: 0) > 0 || dayMemos.isNotEmpty())
                    CalendarDayCell(
                        cell = cell,
                        dayMemos = dayMemos,
                        hasMemo = hasMemo,
                        isToday = cell.date == today,
                        isSelected = cell.date == selectedDay,
                        compactRowHPx = compactRowHPx,
                        progressProvider = progressProvider,
                        onClick = { onSelectDate(cell.date) },
                        modifier = Modifier.weight(1f).fillMaxSize(),
                    )
                }
            }
        }
    }
}

@Composable
private fun CalendarDayCell(
    cell: CalCell,
    dayMemos: List<Memo>,
    hasMemo: Boolean,
    isToday: Boolean,
    isSelected: Boolean,
    compactRowHPx: Float,
    progressProvider: () -> Float,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val p = LocalSunbeam.current
    val highlightColor = when {
        isSelected -> p.accent
        isToday -> p.accentSoft
        else -> Color.Transparent
    }
    val textColor = when {
        !cell.inCurrentMonth -> p.textFaint.copy(alpha = 0.32f)
        isSelected -> p.accentFg
        isToday -> p.accentInk
        else -> p.text
    }

    Column(
        modifier = modifier
            .clip(RoundedCornerShape(11.dp))
            // Single GPU drawBehind morphing highlight rect (0 recompositions per frame!)
            .drawBehind {
                if (highlightColor != Color.Transparent) {
                    val m2e = (progressProvider() - 1f).coerceIn(0f, 1f)
                    val targetW = 28.dp.toPx()
                    val targetH = 24.dp.toPx()
                    val rectW = lerp(size.width, targetW, m2e)
                    val rectH = lerp(compactRowHPx, targetH, m2e).coerceAtMost(size.height)
                    val rectX = (size.width - rectW) * 0.5f
                    val rectY = lerp(0f, 3.dp.toPx(), m2e)
                    val radius = lerp(11.dp.toPx(), 8.dp.toPx(), m2e)
                    drawRoundRect(
                        color = highlightColor,
                        topLeft = Offset(rectX, rectY),
                        size = Size(rectW, rectH),
                        cornerRadius = CornerRadius(radius, radius),
                    )
                }
            }
            .clickable(onClick = onClick)
            .padding(top = 3.dp, start = 2.dp, end = 2.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        // Fixed fontSize + GPU scale/translation -> ZERO TextLayout re-shaping during 120Hz animation!
        Box(
            modifier = Modifier
                .size(width = 28.dp, height = 24.dp)
                .graphicsLayer {
                    val m2e = (progressProvider() - 1f).coerceIn(0f, 1f)
                    translationY = lerp(2.dp.toPx(), 0f, m2e)
                    val sc = lerp(1f, 0.87f, m2e)
                    scaleX = sc
                    scaleY = sc
                },
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = "${cell.date.dayOfMonth}",
                fontSize = 15.sp,
                fontWeight = if (isSelected || isToday) FontWeight.SemiBold else FontWeight.Medium,
                color = textColor,
            )
        }

        // Memo indicator dot (fades via GPU graphicsLayer, never added/removed mid-animation)
        if (hasMemo) {
            Spacer(Modifier.height(2.dp))
            Box(
                modifier = Modifier
                    .size(4.5.dp)
                    .graphicsLayer {
                        val m2e = (progressProvider() - 1f).coerceIn(0f, 1f)
                        translationY = lerp(2.dp.toPx(), 0f, m2e)
                        alpha = (1f - m2e * 2.6f).coerceIn(0f, 1f)
                    }
                    .clip(CircleShape)
                    .background(if (isSelected) p.accentFg.copy(alpha = 0.88f) else p.accent.copy(alpha = 0.85f)),
            )
        }

        // Expanded memo title pills (always kept mounted for days with memos, GPU alpha fade = 0 layout churn!)
        if (dayMemos.isNotEmpty()) {
            val pills = remember(dayMemos) { dayMemos.take(3) }
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .graphicsLayer {
                        val m2e = (progressProvider() - 1f).coerceIn(0f, 1f)
                        alpha = ((m2e - 0.18f) / 0.62f).coerceIn(0f, 1f)
                        translationY = if (hasMemo) lerp(0f, -4.dp.toPx(), m2e) else 2.dp.toPx()
                    },
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                for (m in pills) {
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
