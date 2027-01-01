package app.caca.memos

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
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
                CacaRoot(appState)
            }
        }
    }

    override fun onResume() {
        super.onResume()
        if (::appState.isInitialized) {
            appState.maybeAutoCheckUpdates()
        }
    }
}

@Composable
private fun CacaRoot(state: CacaAppState) {
    val p = LocalSunbeam.current

    // Handle Android system back gesture cleanly across overlays
    BackHandler(enabled = state.lightboxImage != null || state.actionSheetMemo != null || state.editorOpen || state.settingsOpen) {
        when {
            state.lightboxImage != null -> state.lightboxImage = null
            state.actionSheetMemo != null -> state.actionSheetMemo = null
            state.editorOpen -> state.editorOpen = false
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

        if (state.editorOpen) {
            EditorScreen(state)
        }
        if (state.settingsOpen) {
            SettingsScreen(state)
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
            // Scaffold automatically positions FAB cleanly above NavigationBar with proper margin (never overlaps tabs!)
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
                .statusBarsPadding()
                .padding(bottom = innerPadding.calculateBottomPadding()),
        ) {
            when (state.activeTab) {
                BottomTab.CALENDAR -> CalendarTab(state)
                BottomTab.TIMELINE -> TimelineTab(state)
                BottomTab.TASKS -> TasksTab(state)
                BottomTab.ORGANIZE -> OrganizeTab(state)
            }
        }
    }
}
