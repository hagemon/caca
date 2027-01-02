package app.caca.memos.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.view.View
import android.widget.RemoteViews
import app.caca.memos.MainActivity
import app.caca.memos.QuickCaptureActivity
import app.caca.memos.R
import app.caca.memos.data.MemosClient
import app.caca.memos.data.PrefsStore
import app.caca.memos.data.WidgetTodoItem
import app.caca.memos.data.formatCompactDate
import app.caca.memos.data.toggleStatusTagContent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch

object CacaWidgetUpdater {
    const val ACTION_COMPLETE_TODO = "app.caca.memos.widget.ACTION_COMPLETE_TODO"
    const val EXTRA_MEMO_NAME = "memo_name"
    const val EXTRA_MEMO_CONTENT = "memo_content"

    fun refreshAll(context: Context) {
        val mgr = AppWidgetManager.getInstance(context)
        val providers = listOf(
            QuickBarWidgetProvider::class.java to { ids: IntArray -> QuickBarWidgetProvider.updateAll(context, mgr, ids) },
            TodayTodoWidgetProvider::class.java to { ids: IntArray -> TodayTodoWidgetProvider.updateAll(context, mgr, ids) },
            MiniCapsuleWidgetProvider::class.java to { ids: IntArray -> MiniCapsuleWidgetProvider.updateAll(context, mgr, ids) },
        )
        for ((cls, updater) in providers) {
            val ids = mgr.getAppWidgetIds(ComponentName(context, cls))
            if (ids.isNotEmpty()) updater(ids)
        }
    }

    fun quickCapturePendingIntent(context: Context, requestCode: Int): PendingIntent {
        val intent = Intent(context, QuickCaptureActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(
            context,
            requestCode,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    fun openAppPendingIntent(context: Context, requestCode: Int): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(
            context,
            requestCode,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }
}

class QuickBarWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        updateAll(context, appWidgetManager, appWidgetIds)
    }

    companion object {
        fun updateAll(context: Context, mgr: AppWidgetManager, ids: IntArray) {
            val cfg = PrefsStore(context).load()
            val isEn = cfg.language == "en"
            val piCapture = CacaWidgetUpdater.quickCapturePendingIntent(context, 101)
            for (id in ids) {
                val views = RemoteViews(context.packageName, R.layout.widget_quick_bar)
                views.setTextViewText(R.id.widget_placeholder, if (isEn) "Write a note..." else "记一笔…")
                views.setOnClickPendingIntent(R.id.widget_root, piCapture)
                views.setOnClickPendingIntent(R.id.widget_ai_btn, piCapture)
                mgr.updateAppWidget(id, views)
            }
        }
    }
}

class MiniCapsuleWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        updateAll(context, appWidgetManager, appWidgetIds)
    }

    companion object {
        fun updateAll(context: Context, mgr: AppWidgetManager, ids: IntArray) {
            val cfg = PrefsStore(context).load()
            val isEn = cfg.language == "en"
            val piCapture = CacaWidgetUpdater.quickCapturePendingIntent(context, 102)
            for (id in ids) {
                val views = RemoteViews(context.packageName, R.layout.widget_mini_capsule)
                views.setTextViewText(R.id.widget_label, if (isEn) "Quick" else "速记")
                views.setOnClickPendingIntent(R.id.widget_root, piCapture)
                views.setOnClickPendingIntent(R.id.widget_ai_btn, piCapture)
                mgr.updateAppWidget(id, views)
            }
        }
    }
}

class TodayTodoWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        updateAll(context, appWidgetManager, appWidgetIds)
        // Silently refresh latest todos from server in background if logged in
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                syncTodosFromServer(context)
            } finally {
                pending.finish()
            }
        }
    }

    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        if (intent.action == CacaWidgetUpdater.ACTION_COMPLETE_TODO) {
            val memoName = intent.getStringExtra(CacaWidgetUpdater.EXTRA_MEMO_NAME).orEmpty()
            val memoContent = intent.getStringExtra(CacaWidgetUpdater.EXTRA_MEMO_CONTENT).orEmpty()
            if (memoName.isBlank()) return
            val pending = goAsync()
            CoroutineScope(Dispatchers.IO).launch {
                try {
                    val store = PrefsStore(context)
                    val (cached, count) = store.loadWidgetTodos()
                    val remaining = cached.filterNot { it.name == memoName }
                    store.saveWidgetTodos(remaining, (count - 1).coerceAtLeast(0))
                    CacaWidgetUpdater.refreshAll(context)

                    val cfg = store.load()
                    if (cfg.serverUrl.isNotBlank()) {
                        val client = MemosClient()
                        client.login(cfg.serverUrl, cfg.accessToken, cfg.username, cfg.password)
                        val nextContent = toggleStatusTagContent(memoContent, "done", "todo")
                        client.updateMemo(memoName = memoName, content = nextContent)
                        syncTodosFromServer(context)
                    }
                } catch (_: Exception) {
                    runCatching { syncTodosFromServer(context) }
                } finally {
                    pending.finish()
                }
            }
        }
    }

    companion object {
        private val ROW_IDS = intArrayOf(R.id.todo_row_0, R.id.todo_row_1, R.id.todo_row_2)
        private val DOT_IDS = intArrayOf(R.id.todo_dot_0, R.id.todo_dot_1, R.id.todo_dot_2)
        private val TITLE_IDS = intArrayOf(R.id.todo_title_0, R.id.todo_title_1, R.id.todo_title_2)
        private val TIME_IDS = intArrayOf(R.id.todo_time_0, R.id.todo_time_1, R.id.todo_time_2)

        fun updateAll(context: Context, mgr: AppWidgetManager, ids: IntArray) {
            val store = PrefsStore(context)
            val cfg = store.load()
            val isEn = cfg.language == "en"
            val (todos, totalCount) = store.loadWidgetTodos()
            val piCapture = CacaWidgetUpdater.quickCapturePendingIntent(context, 103)
            val piOpenApp = CacaWidgetUpdater.openAppPendingIntent(context, 104)

            for (id in ids) {
                val views = RemoteViews(context.packageName, R.layout.widget_today_todo)
                views.setTextViewText(R.id.widget_title, if (isEn) "Tasks" else "今日待办")
                views.setTextViewText(R.id.widget_todo_count, totalCount.toString())
                views.setTextViewText(R.id.widget_quick_input, if (isEn) "Write a note..." else "记一笔…")
                views.setTextViewText(R.id.widget_ai_label, if (isEn) "Split" else "拆解")
                views.setTextViewText(R.id.widget_empty, if (isEn) "No active tasks" else "暂无待办")

                views.setOnClickPendingIntent(R.id.widget_header, piOpenApp)
                views.setOnClickPendingIntent(R.id.widget_quick_input, piCapture)
                views.setOnClickPendingIntent(R.id.widget_ai_btn, piCapture)

                if (todos.isEmpty()) {
                    views.setViewVisibility(R.id.widget_empty, View.VISIBLE)
                    for (i in 0..2) views.setViewVisibility(ROW_IDS[i], View.GONE)
                } else {
                    views.setViewVisibility(R.id.widget_empty, View.GONE)
                    for (i in 0..2) {
                        val item = todos.getOrNull(i)
                        if (item == null) {
                            views.setViewVisibility(ROW_IDS[i], View.GONE)
                        } else {
                            views.setViewVisibility(ROW_IDS[i], View.VISIBLE)
                            views.setTextViewText(TITLE_IDS[i], item.title)
                            views.setTextViewText(TIME_IDS[i], item.timeLabel)
                            views.setOnClickPendingIntent(ROW_IDS[i], piOpenApp)
                            val completeIntent = Intent(context, TodayTodoWidgetProvider::class.java).apply {
                                action = CacaWidgetUpdater.ACTION_COMPLETE_TODO
                                putExtra(CacaWidgetUpdater.EXTRA_MEMO_NAME, item.name)
                                putExtra(CacaWidgetUpdater.EXTRA_MEMO_CONTENT, item.content)
                            }
                            val completePi = PendingIntent.getBroadcast(
                                context,
                                200 + i,
                                completeIntent,
                                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
                            )
                            views.setOnClickPendingIntent(DOT_IDS[i], completePi)
                        }
                    }
                }
                mgr.updateAppWidget(id, views)
            }
        }

        suspend fun syncTodosFromServer(context: Context) {
            val store = PrefsStore(context)
            val cfg = store.load()
            if (cfg.serverUrl.isBlank()) return
            if (cfg.accessToken.isBlank() && (cfg.username.isBlank() || cfg.password.isBlank())) return
            runCatching {
                val client = MemosClient()
                client.login(cfg.serverUrl, cfg.accessToken, cfg.username, cfg.password)
                val (todos, _) = client.listMemos(pageSize = 30, filter = """parent == null && "todo" in tags""")
                val sorted = todos.sortedBy { it.effectiveTime }
                val items = sorted.take(5).map { m ->
                    val (title, _) = m.splitTitleAndDetails()
                    WidgetTodoItem(
                        name = m.name,
                        title = title,
                        timeLabel = formatCompactDate(m.effectiveTime),
                        content = m.content,
                    )
                }
                store.saveWidgetTodos(items, sorted.size)
                CacaWidgetUpdater.refreshAll(context)
            }
        }
    }
}
