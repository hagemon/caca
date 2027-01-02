package app.caca.memos

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.FloatingActionButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.view.WindowCompat
import app.caca.memos.ui.AiSettingsScreen
import app.caca.memos.ui.BottomTab
import app.caca.memos.ui.CacaAppState
import app.caca.memos.ui.CacaIcons
import app.caca.memos.ui.CacaSunbeamTheme
import app.caca.memos.ui.CalendarTab
import app.caca.memos.ui.EditorScreen
import app.caca.memos.ui.ImageLightboxDialog
import app.caca.memos.ui.LocalSunbeam
import app.caca.memos.ui.LoginScreen
import app.caca.memos.ui.MemoActionSheet
import app.caca.memos.ui.OrganizeTab
import app.caca.memos.ui.SettingsScreen
import app.caca.memos.ui.TasksTab
import app.caca.memos.ui.TimelineTab

class MainActivity : ComponentActivity() {
    private lateinit var appState: CacaAppState

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        appState = CacaAppState(applicationContext)
        setContent {
            CacaSunbeamTheme(
                themeMode = appState.themeMode,
                accentId = appState.accentId,
            ) {
                SyncSystemBarIcons(this)
                CacaRoot(appState)
            }
        }
    }

    override fun onResume() {
        super.onResume()
        if (::appState.isInitialized) {
            appState.maybeAutoCheckUpdates()
            if (appState.loggedIn) {
                appState.refreshAllData(silent = true)
            }
        }
    }
}

@Composable
private fun SyncSystemBarIcons(activity: ComponentActivity) {
    val p = LocalSunbeam.current
    val view = LocalView.current
    SideEffect {
        val controller = WindowCompat.getInsetsController(activity.window, view)
        controller.isAppearanceLightStatusBars = !p.isDark
        controller.isAppearanceLightNavigationBars = !p.isDark
    }
}

@Composable
private fun CacaRoot(state: CacaAppState) {
    val p = LocalSunbeam.current

    // Non-editor overlays back handling (EditorScreen handles its own BackHandler for Save/Draft prompts!)
    BackHandler(enabled = !state.editorOpen && (state.lightboxImage != null || state.actionSheetMemo != null || state.aiSettingsOpen || state.settingsOpen)) {
        when {
            state.lightboxImage != null -> state.lightboxImage = null
            state.actionSheetMemo != null -> state.actionSheetMemo = null
            state.aiSettingsOpen -> state.aiSettingsOpen = false
            state.settingsOpen -> state.settingsOpen = false
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(p.canvas),
    ) {
        when {
            state.autoLoggingIn -> {
                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(color = p.accent, strokeWidth = 2.5.dp)
                }
            }
            !state.loggedIn -> LoginScreen(state)
            else -> MainWorkspace(state)
        }

        // Material 3 Container-Rise / Shared-Y Axis Transition for Editor
        AnimatedVisibility(
            visible = state.editorOpen,
            enter = slideInVertically(
                animationSpec = spring(dampingRatio = 0.88f, stiffness = Spring.StiffnessMediumLow),
                initialOffsetY = { it / 5 },
            ) + fadeIn(tween(220)) + scaleIn(initialScale = 0.96f, animationSpec = tween(220)),
            exit = slideOutVertically(
                animationSpec = tween(190),
                targetOffsetY = { it / 6 },
            ) + fadeOut(tween(180)) + scaleOut(targetScale = 0.97f, animationSpec = tween(180)),
        ) {
            EditorScreen(state)
        }

        // Material 3 Shared-X Axis Push Transition for Settings
        AnimatedVisibility(
            visible = state.settingsOpen,
            enter = slideInHorizontally(
                animationSpec = spring(dampingRatio = 0.9f, stiffness = Spring.StiffnessMediumLow),
                initialOffsetX = { it / 3 },
            ) + fadeIn(tween(200)),
            exit = slideOutHorizontally(
                animationSpec = tween(180),
                targetOffsetX = { it / 3 },
            ) + fadeOut(tween(160)),
        ) {
            SettingsScreen(state)
        }

        // Dedicated AI Settings sub-page
        AnimatedVisibility(
            visible = state.aiSettingsOpen,
            enter = slideInHorizontally(
                animationSpec = spring(dampingRatio = 0.9f, stiffness = Spring.StiffnessMediumLow),
                initialOffsetX = { it / 3 },
            ) + fadeIn(tween(200)),
            exit = slideOutHorizontally(
                animationSpec = tween(180),
                targetOffsetX = { it / 3 },
            ) + fadeOut(tween(160)),
        ) {
            AiSettingsScreen(state)
        }

        state.actionSheetMemo?.let { memo ->
            MemoActionSheet(memo = memo, state = state)
        }
        state.lightboxImage?.let { (url, title) ->
            ImageLightboxDialog(url = url, title = title, state = state) {
                state.lightboxImage = null
            }
        }
    }
}

@Composable
private fun MainWorkspace(state: CacaAppState) {
    val p = LocalSunbeam.current

    Scaffold(
        containerColor = p.canvas,
        bottomBar = {
            NavigationBar(
                containerColor = p.navBg,
                tonalElevation = 0.dp,
            ) {
                val tabs = listOf(
                    Triple(BottomTab.CALENDAR, state.tr("nav.calendar"), CacaIcons.Calendar),
                    Triple(BottomTab.TIMELINE, state.tr("nav.timeline"), CacaIcons.Timeline),
                    Triple(BottomTab.TASKS, state.tr("nav.tasks"), CacaIcons.CheckCircle),
                    Triple(BottomTab.ORGANIZE, state.tr("nav.organize"), CacaIcons.Hash),
                )
                for ((tab, label, icon) in tabs) {
                    val selected = state.activeTab == tab
                    NavigationBarItem(
                        selected = selected,
                        onClick = { state.activeTab = tab },
                        icon = {
                            Icon(
                                imageVector = icon,
                                contentDescription = label,
                                modifier = Modifier.size(20.dp),
                            )
                        },
                        label = {
                            Text(
                                text = label,
                                fontSize = 11.sp,
                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                            )
                        },
                        colors = NavigationBarItemDefaults.colors(
                            selectedIconColor = p.accentInk,
                            selectedTextColor = p.accentInk,
                            indicatorColor = p.accentSoft,
                            unselectedIconColor = p.textMuted,
                            unselectedTextColor = p.textMuted,
                        ),
                    )
                }
            }
        },
        floatingActionButton = {
            FloatingActionButton(
                onClick = { state.openNewEditor() },
                containerColor = p.accent,
                contentColor = p.accentFg,
                shape = RoundedCornerShape(17.dp),
                elevation = FloatingActionButtonDefaults.elevation(defaultElevation = 4.dp),
                modifier = Modifier
                    .padding(bottom = 6.dp)
                    .size(52.dp),
            ) {
                Icon(CacaIcons.Plus, contentDescription = "New Memo", modifier = Modifier.size(23.dp))
            }
        },
    ) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(bottom = innerPadding.calculateBottomPadding()),
        ) {
            Crossfade(
                targetState = state.activeTab,
                animationSpec = tween(160),
                label = "bottomTabSwitch",
            ) { tab ->
                when (tab) {
                    BottomTab.CALENDAR -> CalendarTab(state)
                    BottomTab.TIMELINE -> TimelineTab(state)
                    BottomTab.TASKS -> TasksTab(state)
                    BottomTab.ORGANIZE -> OrganizeTab(state)
                }
            }
        }
    }
}
