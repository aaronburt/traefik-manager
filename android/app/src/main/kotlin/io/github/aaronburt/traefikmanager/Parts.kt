package io.github.aaronburt.traefikmanager

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.os.PersistableBundle
import android.text.format.DateUtils
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

@Composable
fun Page(title: String, m: Model, action: @Composable RowScope.() -> Unit = {}, bottom: (@Composable RowScope.() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize()) {
        Header(title, m::back, action)
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            Problem(m.error)
            if (m.notice.isNotEmpty()) Text(m.notice, Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(Raise).padding(12.dp))
            content()
            Spacer(Modifier.height(12.dp))
        }
        if (bottom != null) BottomBar(bottom)
    }
}

@Composable
fun Waiting(r: Remote) {
    if (r.error.isNotEmpty()) Problem(r.error) else if (r.data == null) Text("Loading", color = Soft)
}

@Composable
fun Entry(title: String, detail: String = "", value: String = "", level: String = "", onClick: (() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit = {}) {
    Column(Modifier.fillMaxWidth().background(levelBg(level)).then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)) {
        Row(Modifier.fillMaxWidth().heightIn(min = 56.dp).padding(vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f).padding(end = 10.dp)) {
                Text(title, fontWeight = FontWeight.Bold)
                if (detail.isNotEmpty()) Text(detail, color = levelColor(level), fontSize = 13.sp)
                content()
            }
            if (value.isNotEmpty()) Text(value, fontSize = 13.sp, color = Soft)
        }
        HorizontalDivider(color = Rule)
    }
}

@Composable
fun Sure(text: String, modifier: Modifier = Modifier, enabled: Boolean = true, color: Color = Bad, onClick: () -> Unit) {
    var sure by remember(text) { mutableStateOf(false) }
    Secondary(if (sure) "Press again to confirm" else text, modifier, enabled, color) {
        if (sure) {
            sure = false
            onClick()
        } else sure = true
    }
}

@Composable
fun Check(label: String, on: Boolean, enabled: Boolean = true, onChange: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth().heightIn(min = 48.dp).toggleable(on, enabled = enabled, role = Role.Checkbox, onValueChange = onChange), verticalAlignment = Alignment.CenterVertically) {
        Checkbox(on, null, enabled = enabled)
        Text(label, Modifier.padding(start = 10.dp))
    }
}

@Composable
fun CodeField(code: String, onCode: (String) -> Unit) {
    Field("Code from your authenticator app", code, onCode, mono = true, keyboard = KeyboardType.NumberPassword)
}

fun copy(context: Context, text: String, secret: Boolean = false) {
    val clip = ClipData.newPlainText("Traefik Manager", text)
    if (secret) clip.description.extras = PersistableBundle().apply { putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true) }
    context.getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
}

@Composable
fun Code(text: String, copyLabel: String = "", secret: Boolean = false) {
    val context = LocalContext.current
    SelectionContainer {
        Text(text, Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(Panel1).padding(12.dp), fontFamily = Mono, fontSize = 13.sp)
    }
    if (copyLabel.isNotEmpty()) Secondary(copyLabel) { copy(context, text, secret) }
}

private fun instant(at: String): Instant? = runCatching { Instant.parse(at) }.getOrNull()

fun ago(at: String): String {
    val t = instant(at)?.toEpochMilli() ?: return "Never"
    if (t <= 0) return "Never"
    val now = System.currentTimeMillis()
    return if (now - t < 60_000) "just now" else DateUtils.getRelativeTimeSpanString(t, now, DateUtils.MINUTE_IN_MILLIS).toString()
}

fun day(at: String): String = instant(at)?.let { DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withZone(ZoneId.systemDefault()).format(it) }.orEmpty()

fun clock(at: String): String = instant(at)?.let { DateTimeFormatter.ofPattern("d MMM HH:mm:ss").withZone(ZoneId.systemDefault()).format(it) }.orEmpty()

fun count(n: Int, one: String, many: String = one + "s") = "$n ${if (n == 1) one else many}"
