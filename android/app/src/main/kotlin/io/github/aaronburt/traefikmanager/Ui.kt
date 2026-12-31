package io.github.aaronburt.traefikmanager

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.*
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

val Bg = Color(0xFF121417)
val Nav = Color(0xFF0E1012)
val Panel1 = Color(0xFF1A1D21)
val Raise = Color(0xFF262A30)
var Rule by mutableStateOf(Color(0xFF32373E))
    private set
var Edge by mutableStateOf(Color(0xFF747C86))
    private set
val Ink = Color(0xFFE6E8EB)
var Soft by mutableStateOf(Color(0xFFA9B0B8))
    private set
val Key = Color(0xFF7CB3FF)
val KeyInk = Color(0xFF08172B)
val Add = Color(0xFF8FD19E)
val Warn = Color(0xFFE3B95C)
val Bad = Color(0xFFFF938A)
val BadBg = Color(0xFF3A2325)
val WarnBg = Color(0xFF332C1D)

fun contrasted(on: Boolean) {
    Rule = Color(if (on) 0xFF6B737E else 0xFF32373E)
    Edge = Color(if (on) 0xFFB4BCC6 else 0xFF747C86)
    Soft = Color(if (on) 0xFFD5DAE0 else 0xFFA9B0B8)
}

@OptIn(androidx.compose.ui.text.ExperimentalTextApi::class)
private fun family(res: Int) = FontFamily(
    listOf(FontWeight.Normal, FontWeight.Bold).map { Font(res, it, variationSettings = FontVariation.Settings(FontVariation.weight(it.weight))) },
)

val Sans = family(R.font.overpass)
val Mono = family(R.font.overpass_mono)

@Composable
fun AppTheme(zoom: Int = 100, content: @Composable () -> Unit) {
    val colors = darkColorScheme(
        primary = Key, onPrimary = KeyInk, background = Bg, onBackground = Ink, surface = Bg, onSurface = Ink,
        surfaceVariant = Raise, onSurfaceVariant = Soft, outline = Edge, outlineVariant = Rule, error = Bad,
        secondaryContainer = Raise, onSecondaryContainer = Ink, surfaceContainer = Nav, surfaceContainerHigh = Raise,
        surfaceContainerHighest = Raise, surfaceContainerLow = Panel1,
    )
    val t = Typography()
    fun TextStyle.sans() = copy(fontFamily = Sans, letterSpacing = 0.sp)
    val type = Typography(
        bodyLarge = t.bodyLarge.sans(), bodyMedium = t.bodyMedium.sans(), bodySmall = t.bodySmall.sans(),
        titleLarge = t.titleLarge.sans(), titleMedium = t.titleMedium.sans(), labelLarge = t.labelLarge.sans(),
        labelMedium = t.labelMedium.sans(), labelSmall = t.labelSmall.sans(), headlineMedium = t.headlineMedium.sans(),
    )
    MaterialTheme(colors, typography = type) {
        val density = LocalDensity.current
        CompositionLocalProvider(
            LocalContentColor provides Ink,
            LocalDensity provides Density(density.density * zoom / 100f, density.fontScale),
            content = content,
        )
    }
}

private fun icon(path: String): ImageVector =
    ImageVector.Builder("i", 24.dp, 24.dp, 24f, 24f).addPath(
        PathParser().parsePathString(path).toNodes(), stroke = SolidColor(Color.Black), strokeLineWidth = 2f,
        strokeLineCap = StrokeCap.Round, strokeLineJoin = StrokeJoin.Round,
    ).build()

object Icons {
    val back = icon("M19 12H5M11 6l-6 6 6 6")
    val home = icon("M4 11l8-7 8 7v9h-5v-6H9v6H4z")
    val routes = icon("M3.5 6a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0 -5 0M15.5 18a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0 -5 0M8.5 6H15a3 3 0 0 1 0 6H9a3 3 0 0 0 0 6h6.5")
    val more = icon("M4 6h16M4 12h16M4 18h16")
    val bell = icon("M6 17V11a6 6 0 0 1 12 0v6l2 2H4zM10 22h4")
    val gear = icon("M9 12a3 3 0 1 0 6 0a3 3 0 1 0 -6 0M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2")
    val warn = icon("M12 4l9 16H3zM12 10v4M12 17v.5")
    val bad = icon("M3 12a9 9 0 1 0 18 0a9 9 0 1 0 -18 0M8 12h8")
    val finger = icon("M5 11a7 7 0 0 1 14 0v3M8 20c1-2 1-4 1-9a3 3 0 0 1 6 0c0 4 0 7-1 10M12 11c0 4-.5 8-2 11M5 15v1M18 18l-.5 2")
}

fun levelColor(level: String) = when (level) {
    "bad" -> Bad
    "warn" -> Warn
    else -> Soft
}

fun levelBg(level: String) = when (level) {
    "bad" -> BadBg
    "warn" -> WarnBg
    else -> Color.Transparent
}

@Composable
fun Header(title: String, back: (() -> Unit)? = null, action: @Composable RowScope.() -> Unit = {}) {
    Row(Modifier.fillMaxWidth().heightIn(min = 66.dp).padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        if (back != null) {
            IconButton(back, Modifier.offset(x = (-12).dp)) { Icon(Icons.back, "Back") }
        }
        Text(title, Modifier.weight(1f).semantics { heading() }, fontSize = 22.sp, fontWeight = FontWeight.Bold)
        action()
    }
}

@Composable
fun Heading(text: String, modifier: Modifier = Modifier) {
    Text(text, modifier.semantics { heading() }, fontSize = 17.sp, fontWeight = FontWeight.Bold)
}

@Composable
fun Primary(text: String, modifier: Modifier = Modifier, enabled: Boolean = true, onClick: () -> Unit) {
    Button(onClick, modifier.heightIn(min = 48.dp), enabled, RoundedCornerShape(8.dp)) { Text(text, fontWeight = FontWeight.Bold, fontSize = 16.sp) }
}

@Composable
fun Secondary(text: String, modifier: Modifier = Modifier, enabled: Boolean = true, color: Color = Ink, onClick: () -> Unit) {
    OutlinedButton(onClick, modifier.heightIn(min = 48.dp), enabled, RoundedCornerShape(8.dp), border = androidx.compose.foundation.BorderStroke(1.dp, Edge)) {
        Text(text, fontWeight = FontWeight.Bold, fontSize = 16.sp, color = if (enabled) color else Soft)
    }
}

@Composable
fun Segments(options: List<String>, selected: Int, onSelect: (Int) -> Unit) {
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).border(1.dp, Edge, RoundedCornerShape(8.dp))) {
        options.forEachIndexed { i, o ->
            Box(
                Modifier.weight(1f).heightIn(min = 48.dp).background(if (i == selected) Key else Color.Transparent)
                    .selectable(i == selected, role = Role.RadioButton) { onSelect(i) },
                contentAlignment = Alignment.Center,
            ) { Text(o, color = if (i == selected) KeyInk else Ink, fontWeight = FontWeight.Bold, fontSize = 14.sp) }
        }
    }
}

@Composable
fun Field(
    label: String, value: String, onChange: (String) -> Unit, modifier: Modifier = Modifier, mono: Boolean = false,
    password: Boolean = false, keyboard: KeyboardType = KeyboardType.Text, lines: Int = 1, enabled: Boolean = true, hint: String = "",
) {
    Column(modifier.fillMaxWidth()) {
        if (label.isNotEmpty()) Text(label, color = Soft, fontSize = 14.sp, modifier = Modifier.padding(bottom = 6.dp))
        OutlinedTextField(
            value, onChange, Modifier.fillMaxWidth().semantics { contentDescription = label.ifEmpty { hint } },
            placeholder = if (hint.isEmpty()) null else ({ Text(hint, color = Soft) }),
            enabled = enabled, singleLine = lines == 1, minLines = lines,
            textStyle = TextStyle(fontFamily = if (mono) Mono else Sans, fontSize = if (lines > 1) 14.sp else 16.sp, color = Ink),
            visualTransformation = if (password) PasswordVisualTransformation() else VisualTransformation.None,
            keyboardOptions = KeyboardOptions(
                capitalization = KeyboardCapitalization.None,
                autoCorrectEnabled = false,
                keyboardType = if (password) KeyboardType.Password else keyboard,
            ),
            shape = RoundedCornerShape(8.dp),
        )
    }
}

@Composable
fun Choice(label: String, options: List<Pair<String, String>>, selected: String, onSelect: (String) -> Unit) {
    var open = androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(false) }
    Column(Modifier.fillMaxWidth()) {
        Text(label, color = Soft, fontSize = 14.sp, modifier = Modifier.padding(bottom = 6.dp))
        Box {
            Row(
                Modifier.fillMaxWidth().heightIn(min = 52.dp).border(1.dp, Edge, RoundedCornerShape(8.dp))
                    .clickable(role = Role.DropdownList) { open.value = true }.padding(horizontal = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(options.firstOrNull { it.first == selected }?.second ?: selected, Modifier.weight(1f), fontFamily = Mono)
                Text("▾", color = Soft)
            }
            DropdownMenu(open.value, { open.value = false }) {
                options.forEach { (value, text) ->
                    DropdownMenuItem({ Text(text) }, { open.value = false; onSelect(value) })
                }
            }
        }
    }
}

@Composable
fun Stat(label: String, value: String, modifier: Modifier = Modifier, size: Int = 20) {
    Column(modifier) {
        Text(label, color = Soft, fontSize = 13.sp)
        Text(value, fontSize = size.sp, fontWeight = FontWeight.Bold)
    }
}

@Composable
fun Meter(fraction: Float) {
    Box(Modifier.fillMaxWidth(fraction.coerceIn(0.02f, 1f)).height(5.dp).clip(RoundedCornerShape(3.dp)).background(Key))
}

@Composable
fun Problem(text: String) {
    if (text.isNotEmpty()) {
        Text(text, Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(BadBg).padding(12.dp), color = Bad)
    }
}

@Composable
fun BottomBar(content: @Composable RowScope.() -> Unit) {
    HorizontalDivider(color = Rule)
    Row(Modifier.fillMaxWidth().padding(16.dp), horizontalArrangement = Arrangement.spacedBy(10.dp), content = content)
}
