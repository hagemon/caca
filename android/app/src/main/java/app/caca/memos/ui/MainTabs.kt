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
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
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
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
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
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TimelineTab(state: CacaAppState) {
    val p = LocalSunbeam.current

    Column(modifier = Modifier.fillMaxSize().statusBarsPadding()) {
        // Header
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 18.dp, end = 10.dp, top = 6.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = state.tr("nav.timeline"),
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

        // Inline Search Pill
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 4.dp)
                .height(40.dp)
                .clip(RoundedCornerShape(12.dp))
                .background(p.card)
                .border(1.dp, p.borderSoft, RoundedCornerShape(12.dp))
                .padding(horizontal = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(CacaIcons.Search, contentDescription = null, tint = p.textFaint, modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(8.dp))
            Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                if (state.timelineSearch.isEmpty()) {
                    Text(state.tr("timeline.search"), fontSize = 13.sp, color = p.textFaint)
                }
                BasicTextField(
                    value = state.timelineSearch,
                    onValueChange = { state.setSearchQuery(it) },
                    singleLine = true,
                    textStyle = TextStyle(color = p.text, fontSize = 13.5.sp),
                    cursorBrush = SolidColor(p.accent),
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            if (state.timelineSearch.isNotEmpty()) {
                IconButton(onClick = { state.setSearchQuery("") }, modifier = Modifier.size(26.dp)) {
                    Icon(CacaIcons.Close, contentDescription = null, tint = p.textFaint, modifier = Modifier.size(14.dp))
                }
            }
        }

        // Horizontal quick filter strip (All + Views + Top Tags)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 14.dp, vertical = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            val allSelected = state.timelineFilterView == null && state.timelineFilterTag == null
            FilterChipPill(
                label = state.tr("timeline.all"),
                selected = allSelected,
                onClick = { state.setTimelineFilter(null, null) },
            )
            for (v in state.memoViews) {
                FilterChipPill(
                    label = v.title,
                    selected = state.timelineFilterView?.name == v.name,
                    onClick = { state.setTimelineFilter(view = v, tag = null) },
                )
            }
            for (ts in state.tagStats.take(10)) {
                FilterChipPill(
                    label = "#${ts.name}",
                    selected = state.timelineFilterTag == ts.name,
                    onClick = { state.setTimelineFilter(view = null, tag = ts.name) },
                )
            }
        }

        PullToRefreshBox(
            isRefreshing = state.timelineRefreshing,
            onRefresh = { state.scope.launch { state.loadTimeline(reset = true) } },
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f),
        ) {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 6.dp, bottom = 92.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (state.timelineMemos.isEmpty() && !state.timelineRefreshing) {
                    item(key = "empty") {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 48.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(state.tr("timeline.empty"), fontSize = 13.sp, color = p.textFaint)
                        }
                    }
                } else {
                    items(state.timelineMemos, key = { it.name }) { memo ->
                        MemoCard(memo = memo, state = state, showDate = true)
                    }
                    if (state.timelineNextToken.isNotBlank()) {
                        item(key = "loadMore") {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 8.dp),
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
private fun FilterChipPill(label: String, selected: Boolean, onClick: () -> Unit) {
    val p = LocalSunbeam.current
    Box(
        modifier = Modifier
            .height(29.dp)
            .clip(RoundedCornerShape(999.dp))
            .background(if (selected) p.accent else p.flat)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            fontSize = 12.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            color = if (selected) p.accentFg else p.textMuted,
            maxLines = 1,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TasksTab(state: CacaAppState) {
    val p = LocalSunbeam.current
    val scope = rememberCoroutineScope()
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

    Column(modifier = Modifier.fillMaxSize().statusBarsPadding()) {
        // Clean Top Bar — NO AI button
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 18.dp, end = 10.dp, top = 6.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = state.tr("nav.tasks"),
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

        // Animated Sliding Segmented Todo / Done Switch synced in real time with HorizontalPager
        val slideFrac = (pagerState.currentPage + pagerState.currentPageOffsetFraction).coerceIn(0f, 1f)
        BoxWithConstraints(
            modifier = Modifier
                .padding(horizontal = 14.dp, vertical = 4.dp)
                .width(220.dp)
                .height(36.dp)
                .clip(RoundedCornerShape(11.dp))
                .background(p.flat)
                .padding(3.dp),
        ) {
            val slotW = maxWidth / 2
            // Sliding thumb tracks both swipe gestures and tap animations continuously
            Box(
                modifier = Modifier
                    .offset(x = slotW * slideFrac)
                    .width(slotW)
                    .fillMaxHeight()
                    .clip(RoundedCornerShape(8.dp))
                    .background(p.thumb),
            )
            Row(modifier = Modifier.fillMaxSize()) {
                TaskSegmentLabel(
                    label = "${state.tr("tasks.todo")} ${state.todoMemos.size}",
                    dotColor = p.todo,
                    selected = slideFrac < 0.5f,
                    modifier = Modifier.weight(1f).fillMaxHeight(),
                    onClick = { scope.launch { pagerState.animateScrollToPage(0) } },
                )
                TaskSegmentLabel(
                    label = "${state.tr("tasks.done")} ${state.doneMemos.size}",
                    dotColor = p.done,
                    selected = slideFrac >= 0.5f,
                    modifier = Modifier.weight(1f).fillMaxHeight(),
                    onClick = { scope.launch { pagerState.animateScrollToPage(1) } },
                )
            }
        }

        HorizontalPager(
            state = pagerState,
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f),
        ) { page ->
            val pageIsTodo = page == 0
            val pageItems = if (pageIsTodo) state.todoMemos else state.doneMemos

            PullToRefreshBox(
                isRefreshing = state.tasksRefreshing,
                onRefresh = { state.scope.launch { state.loadTasks() } },
                modifier = Modifier.fillMaxSize(),
            ) {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 8.dp, bottom = 92.dp),
                    verticalArrangement = Arrangement.spacedBy(0.dp),
                ) {
                    if (pageItems.isEmpty()) {
                        item(key = "empty") {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .animateItem(fadeInSpec = tween(220), fadeOutSpec = tween(180))
                                    .padding(vertical = 48.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(
                                    text = if (pageIsTodo) state.tr("tasks.emptyTodo") else state.tr("tasks.emptyDone"),
                                    fontSize = 13.sp,
                                    color = p.textFaint,
                                )
                            }
                        }
                    } else {
                        itemsIndexed(pageItems, key = { _, m -> m.name }) { idx, memo ->
                            val isFirst = idx == 0
                            val isLast = idx == pageItems.lastIndex
                            val rowShape = RoundedCornerShape(
                                topStart = if (isFirst) 16.dp else 0.dp,
                                topEnd = if (isFirst) 16.dp else 0.dp,
                                bottomStart = if (isLast) 16.dp else 0.dp,
                                bottomEnd = if (isLast) 16.dp else 0.dp,
                            )
                            val pendingTarget = state.pendingTaskFlips[memo.name]
                            val displayAsTodo = when (pendingTarget) {
                                "done" -> false
                                "todo" -> true
                                else -> pageIsTodo
                            }
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .animateItem(
                                        fadeInSpec = tween(220),
                                        fadeOutSpec = tween(200),
                                        placementSpec = spring(dampingRatio = 0.88f, stiffness = 420f),
                                    )
                                    .clip(rowShape)
                                    .background(p.card),
                            ) {
                                CompactTaskRow(
                                    memo = memo,
                                    displayAsTodo = displayAsTodo,
                                    isPendingFlip = pendingTarget != null,
                                    onToggleStatus = {
                                        state.toggleTaskWithDelay(memo, if (pageIsTodo) "done" else "todo")
                                    },
                                    onOpenEdit = { state.openEditEditor(memo) },
                                )
                                if (!isLast) {
                                    HorizontalDivider(color = p.borderSoft, thickness = 0.8.dp)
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
private fun TaskSegmentLabel(
    label: String,
    dotColor: Color,
    selected: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val p = LocalSunbeam.current
    val textColor by animateColorAsState(
        targetValue = if (selected) p.text else p.textMuted,
        animationSpec = tween(durationMillis = 160),
        label = "segLabelColor",
    )
    Row(
        modifier = modifier
            .clip(RoundedCornerShape(8.dp))
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = onClick,
            ),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally),
    ) {
        Box(modifier = Modifier.size(7.dp).clip(CircleShape).background(dotColor))
        Text(
            text = label,
            fontSize = 12.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = textColor,
            maxLines = 1,
        )
    }
}

@Composable
private fun CompactTaskRow(
    memo: Memo,
    displayAsTodo: Boolean,
    isPendingFlip: Boolean,
    onToggleStatus: () -> Unit,
    onOpenEdit: () -> Unit,
) {
    val p = LocalSunbeam.current
    val (title, details) = remember(memo.content) { memo.splitTitleAndDetails() }
    val timeText = remember(memo.effectiveTime) { formatCompactDate(memo.effectiveTime) }
    val badgeBg by animateColorAsState(
        targetValue = if (displayAsTodo) p.todoBg else p.doneBg,
        animationSpec = tween(180),
        label = "taskBadgeBg",
    )
    val badgeTint by animateColorAsState(
        targetValue = if (displayAsTodo) p.todo else p.done,
        animationSpec = tween(180),
        label = "taskBadgeTint",
    )
    val titleColor by animateColorAsState(
        targetValue = if (displayAsTodo) p.text else p.textMuted,
        animationSpec = tween(180),
        label = "taskTitleColor",
    )
    val badgeScale by animateFloatAsState(
        targetValue = if (isPendingFlip) 1.08f else 1f,
        animationSpec = spring(dampingRatio = 0.62f, stiffness = 500f),
        label = "taskBadgeScale",
    )

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onOpenEdit)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.Top,
    ) {
        // Left status icon aligned with title baseline (flips immediately with smooth color & icon transition!)
        Box(
            modifier = Modifier
                .padding(top = 1.dp)
                .size(22.dp)
                .graphicsLayer {
                    scaleX = badgeScale
                    scaleY = badgeScale
                }
                .clip(CircleShape)
                .background(badgeBg)
                .clickable(onClick = onToggleStatus),
            contentAlignment = Alignment.Center,
        ) {
            Crossfade(
                targetState = displayAsTodo,
                animationSpec = tween(160),
                label = "taskIconCrossfade",
            ) { showTodo ->
                Icon(
                    imageVector = if (showTodo) CacaIcons.TodoCircle else CacaIcons.CheckCircle,
                    contentDescription = null,
                    tint = badgeTint,
                    modifier = Modifier.size(13.5.dp),
                )
            }
        }
        Spacer(Modifier.width(10.dp))
        Column(modifier = Modifier.weight(1f)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = title,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = titleColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(8.dp))
                Text(
                    text = timeText,
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    color = p.textFaint,
                )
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
