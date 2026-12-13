package org.itom.preview

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.view.WindowManager
import androidx.activity.compose.LocalActivity
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.LifecycleOwner
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import java.io.File
import kotlinx.coroutines.*

internal object NativeTrial {
    init { System.loadLibrary("itomfield") }
    external fun revision(): String
    external fun begin(): Long
    external fun cancel(id: Long)
    external fun execute(
        id: Long, dir: ByteArray, user: ByteArray, password: ByteArray,
        code: ByteArray, provision: Boolean
    ): String
}

// UI state is confined to the main thread. The process keeps only the
// redacted report across navigation. A stopped activity cancels its owner.
internal object TrialBinding : FieldView {
    override val title = "IMAP field test"
    override val subtitle = "Tap the planet to measure latency · no routing"
    private val worker = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var active by mutableLongStateOf(0L)
    private var stopping by mutableStateOf(false)
    private var report by mutableStateOf("")
    private var revision by mutableStateOf<String?>(null)

    fun stop() {
        if (active != 0L && !stopping) {
            stopping = true
            NativeTrial.cancel(active)
        }
    }

    private fun start(directory: File, user: String, password: String, code: String, provision: Boolean) {
        if (active != 0L) return
        val id = try {
            NativeTrial.begin()
        } catch (_: LinkageError) {
            report = "The field engine could not load on this device."
            return
        }
        if (id == 0L) {
            report = "The previous trial is still closing."
            return
        }
        active = id
        stopping = false
        report = ""
        val account = user.encodeToByteArray()
        val secret = password.encodeToByteArray()
        val pairing = code.encodeToByteArray()
        val path = directory.absolutePath.encodeToByteArray()
        worker.launch {
            try {
                report = withContext(Dispatchers.IO) {
                    NativeTrial.execute(id, path, account, secret, pairing, provision)
                }
            } catch (_: LinkageError) {
                report = "Unable to call the field engine."
            } finally {
                account.fill(0)
                secret.fill(0)
                pairing.fill(0)
                NativeTrial.cancel(id)
                if (active == id) {
                    active = 0L
                    stopping = false
                }
            }
        }
    }

    @Composable override fun Screen(foreground: Boolean) {
        val ctx = LocalContext.current
        var user by remember { mutableStateOf("") }
        var password by remember { mutableStateOf("") }
        var code by remember { mutableStateOf("") }
        var first by remember { mutableStateOf(false) }
        var feedback by remember(report) { mutableStateOf("") }
        val busy = active != 0L
        LaunchedEffect(Unit) {
            if (revision == null) {
                revision = withContext(Dispatchers.IO) {
                    try {
                        NativeTrial.revision().takeIf { it.matches(Regex("[0-9a-f]{40}")) }.orEmpty()
                    } catch (_: LinkageError) {
                        ""
                    }
                }
            }
        }
        DisposableEffect(foreground) {
            if (!foreground) {
                password = ""
                code = ""
                stop()
            }
            onDispose { stop() }
        }
        Column(
            Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(bottom = 20.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Panel {
                Text(title, style = MaterialTheme.typography.titleLarge)
                val build = revision
                if (build.isNullOrEmpty()) {
                    Text(if (build == null) "Loading engine…" else "Field engine unavailable. Check your APK.")
                } else {
                    Text("Engine " + build.take(12), fontFamily = FontFamily.Monospace)
                }
                Text("One Rambler test account • 20 paired samples each way • no VPN",
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text("Use only your dedicated ITOM-Field-Up and ITOM-Field-Down folders. " +
                    "Each end adds 22 test messages. Nothing is deleted. Leaving this screen stops the test.")
                if (busy) {
                    LinearProgressIndicator(Modifier.fillMaxWidth())
                    Text(if (stopping) "Closing connections…" else "Waiting for verified replies…")
                    OutlinedButton(onClick = { stop() }, enabled = !stopping,
                        modifier = Modifier.fillMaxWidth()) { Text("Cancel test") }
                }
            }
            if (report.isNotEmpty()) {
                Panel {
                    Button(onClick = {
                        feedback = runCatching {
                            val clipboard = ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                            clipboard.setPrimaryClip(ClipData.newPlainText("ITOM field report", report))
                            "Copied"
                        }.getOrDefault("Copy failed")
                    }, modifier = Modifier.fillMaxWidth()) { Text(feedback.ifEmpty { "Copy report" }) }
                    SelectionContainer {
                        Text(report, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
            if (!busy && !revision.isNullOrEmpty()) {
                Panel {
                    Text("Start the Linux peer first. Account details stay in memory and are excluded from the report.")
                    OutlinedTextField(user, { if (it.length <= 254) user = it }, Modifier.fillMaxWidth(),
                        singleLine = true, label = { Text("Rambler address") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email))
                    OutlinedTextField(password, { if (it.length <= 512) password = it }, Modifier.fillMaxWidth(),
                        singleLine = true, label = { Text("IMAP app password") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        visualTransformation = PasswordVisualTransformation())
                    OutlinedTextField(code, { if (it.trim().length <= 32) code = it.trim() }, Modifier.fillMaxWidth(),
                        singleLine = true, label = { Text("One-time pairing code") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        visualTransformation = PasswordVisualTransformation())
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(checked = first, onCheckedChange = { first = it })
                        Text("Create the phone ledger (first run only)")
                    }
                    Button(onClick = {
                        start(File(ctx.noBackupFilesDir, "imap-trial"), user.trim(), password, code, first)
                        user = ""
                        password = ""
                        code = ""
                        first = false
                    }, enabled = foreground && user.isNotBlank() && password.isNotEmpty() &&
                        code.matches(Regex("[0-9a-fA-F]{32}")), modifier = Modifier.fillMaxWidth()) {
                        Text("Run paired test")
                    }
                }
            }
        }
    }
}

internal fun variantInitialData(data: LocalData) = data

@Composable internal fun rememberVariantSession(data: LocalData, foreground: Boolean): VariantSession {
    val activity = LocalActivity.current
    DisposableEffect(activity) {
        activity?.window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        val owner = activity as? LifecycleOwner
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_STOP) TrialBinding.stop()
        }
        owner?.lifecycle?.addObserver(observer)
        onDispose {
            owner?.lifecycle?.removeObserver(observer)
            TrialBinding.stop()
        }
    }
    return remember { VariantSession(ConnectionPresentation(), false, { false }, {}, TrialBinding) }
}

@Composable internal fun VariantNotification(
    data: LocalData, connection: ConnectionPresentation, foreground: Boolean
) = Unit

@Composable internal fun VariantNotificationControls() = Unit
