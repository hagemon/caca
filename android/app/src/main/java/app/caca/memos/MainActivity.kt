package app.caca.memos

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

private val CacaCanvas = Color(0xFFF3F0E9)
private val CacaCard = Color(0xFFFFFFFF)
private val CacaPine = Color(0xFF2D5E4C)
private val CacaInk = Color(0xFF161412)
private val CacaMuted = Color(0xFF6B6661)
private val CacaBorder = Color(0xFFDED9D0)
private val ConsoleBg = Color(0xFF141210)
private val ConsoleFg = Color(0xFFE6E1D8)

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            MaterialTheme(
                colorScheme = lightColorScheme(
                    primary = CacaPine,
                    onPrimary = Color.White,
                    background = CacaCanvas,
                    surface = CacaCard,
                    onBackground = CacaInk,
                    onSurface = CacaInk,
                ),
            ) {
                Surface(
                    modifier = Modifier.fillMaxSize(),
                    color = CacaCanvas,
                ) {
                    ProbeScreen()
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ProbeScreen() {
    val context = LocalContext.current
    val prefs = remember { context.getSharedPreferences("caca_probe_prefs", Context.MODE_PRIVATE) }
    val scope = rememberCoroutineScope()

    var serverUrl by remember { mutableStateOf(prefs.getString("serverUrl", "https://memos.hagemon.org") ?: "https://memos.hagemon.org") }
    var token by remember { mutableStateOf(prefs.getString("token", "") ?: "") }
    var username by remember { mutableStateOf(prefs.getString("username", "") ?: "") }
    var password by remember { mutableStateOf(prefs.getString("password", "") ?: "") }
    var inputsExpanded by remember { mutableStateOf(true) }
    var running by remember { mutableStateOf(false) }
    var activeJob by remember { mutableStateOf<Job?>(null) }

    val logLines = remember { mutableStateListOf<String>() }
    val stepResults = remember { mutableStateListOf<ProbeItemResult>() }
    val logScrollState = rememberScrollState()

    LaunchedEffect(logLines.size) {
        if (logLines.isNotEmpty()) {
            logScrollState.animateScrollTo(logScrollState.maxValue)
        }
    }

    fun persistInputs() {
        prefs.edit()
            .putString("serverUrl", serverUrl.trim())
            .putString("token", token.trim())
            .putString("username", username.trim())
            .putString("password", password)
            .apply()
    }

    fun startProbe(publicOnly: Boolean) {
        if (running) return
        persistInputs()
        logLines.clear()
        stepResults.clear()
        running = true

        val probe = MemosProbe(
            context = context.applicationContext,
            onLog = { line ->
                scope.launch(Dispatchers.Main) {
                    logLines.add(line)
                }
            },
            onStepResult = { res ->
                scope.launch(Dispatchers.Main) {
                    stepResults.add(res)
                }
            },
        )
        activeJob = scope.launch {
            try {
                probe.runAll(
                    ProbeConfig(
                        serverUrl = serverUrl,
                        token = token,
                        username = username,
                        password = password,
                        publicOnly = publicOnly,
                    ),
                )
            } finally {
                running = false
                activeJob = null
            }
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .safeDrawingPadding()
            .imePadding()
            .padding(horizontal = 14.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        // Header
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "Caca API Probe",
                fontSize = 18.sp,
                fontWeight = FontWeight.SemiBold,
                color = CacaInk,
            )
            Spacer(Modifier.width(8.dp))
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .background(CacaPine.copy(alpha = 0.12f))
                    .padding(horizontal = 8.dp, vertical = 2.dp),
            ) {
                Text(
                    text = "v${BuildConfig.VERSION_NAME}",
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.SemiBold,
                    color = CacaPine,
                )
            }
            Spacer(Modifier.weight(1f))
            TextButton(
                onClick = { inputsExpanded = !inputsExpanded },
                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
            ) {
                Text(
                    text = if (inputsExpanded) "收起配置" else "展开配置",
                    fontSize = 12.sp,
                    color = CacaMuted,
                )
            }
        }

        // Config Card
        if (inputsExpanded) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(14.dp))
                    .background(CacaCard)
                    .border(1.dp, CacaBorder, RoundedCornerShape(14.dp))
                    .padding(12.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                OutlinedTextField(
                    value = serverUrl,
                    onValueChange = { serverUrl = it },
                    label = { Text("Memos 服务器地址", fontSize = 12.sp) },
                    placeholder = { Text("https://memos.hagemon.org") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = token,
                    onValueChange = { token = it },
                    label = { Text("PAT 鉴权令牌（可选，优先用于鉴权接口）", fontSize = 12.sp) },
                    placeholder = { Text("memos_pat_...") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    OutlinedTextField(
                        value = username,
                        onValueChange = { username = it },
                        label = { Text("用户名（可选）", fontSize = 12.sp) },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                    )
                    OutlinedTextField(
                        value = password,
                        onValueChange = { password = it },
                        label = { Text("密码（可选）", fontSize = 12.sp) },
                        singleLine = true,
                        visualTransformation = PasswordVisualTransformation(),
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }

        // Action Buttons
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Button(
                onClick = { startProbe(publicOnly = false) },
                enabled = !running,
                colors = ButtonDefaults.buttonColors(containerColor = CacaPine),
                shape = RoundedCornerShape(10.dp),
                modifier = Modifier.weight(1f),
            ) {
                Text(if (running) "检测中..." else "全量接口检测", fontSize = 13.sp)
            }
            OutlinedButton(
                onClick = { startProbe(publicOnly = true) },
                enabled = !running,
                shape = RoundedCornerShape(10.dp),
            ) {
                Text("仅公开接口", fontSize = 13.sp)
            }
            if (running) {
                OutlinedButton(
                    onClick = { activeJob?.cancel() },
                    shape = RoundedCornerShape(10.dp),
                ) {
                    Text("停止", fontSize = 13.sp, color = Color(0xFFD43C24))
                }
            }
        }

        // Result Status Chips
        if (stepResults.isNotEmpty()) {
            FlowRow(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                for (item in stepResults) {
                    val (bg, fg, prefix) = when (item.status) {
                        ProbeStatus.PASS -> Triple(Color(0x221F9D5A), Color(0xFF1A7F49), "✓")
                        ProbeStatus.FAIL -> Triple(Color(0x22D43C24), Color(0xFFC2321C), "✕")
                        ProbeStatus.SKIP -> Triple(Color(0x186B6661), CacaMuted, "–")
                    }
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(999.dp))
                            .background(bg)
                            .padding(horizontal = 8.dp, vertical = 3.dp),
                    ) {
                        Text(
                            text = "$prefix ${item.name}",
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Medium,
                            color = fg,
                        )
                    }
                }
            }
        }

        // Log Console Header + Output
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .clip(RoundedCornerShape(12.dp))
                .background(ConsoleBg)
                .padding(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "详细日志 (${logLines.size} 行 · Logcat: CacaProbe)",
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    color = Color(0xFF96918B),
                )
                Spacer(Modifier.weight(1f))
                TextButton(
                    onClick = {
                        val full = logLines.joinToString("\n")
                        if (full.isNotEmpty()) {
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                            cm.setPrimaryClip(ClipData.newPlainText("Caca Probe Logs", full))
                            Toast.makeText(context, "已复制全部日志 (${logLines.size} 行)", Toast.LENGTH_SHORT).show()
                        }
                    },
                    enabled = logLines.isNotEmpty(),
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                ) {
                    Text("复制日志", fontSize = 11.5.sp, color = Color(0xFF6CC0A1))
                }
                TextButton(
                    onClick = {
                        logLines.clear()
                        stepResults.clear()
                    },
                    enabled = logLines.isNotEmpty() && !running,
                    contentPadding = PaddingValues(horizontal = 6.dp, vertical = 0.dp),
                ) {
                    Text("清空", fontSize = 11.5.sp, color = Color(0xFF96918B))
                }
            }

            Spacer(Modifier.height(4.dp))

            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(logScrollState)
                    .horizontalScroll(rememberScrollState()),
            ) {
                if (logLines.isEmpty()) {
                    Text(
                        text = "点击上方「全量接口检测」或「仅公开接口」开始测试。\n将输出：网络环境、DNS、TCP/TLS 证书、HTTP 协议、请求/响应头体及 SSE 探测日志。",
                        fontSize = 11.5.sp,
                        lineHeight = 17.sp,
                        fontFamily = FontFamily.Monospace,
                        color = Color(0xFF8E8880),
                    )
                } else {
                    SelectionContainer {
                        Text(
                            text = logLines.joinToString("\n"),
                            fontSize = 11.sp,
                            lineHeight = 16.sp,
                            fontFamily = FontFamily.Monospace,
                            color = ConsoleFg,
                        )
                    }
                }
            }
        }
    }
}
