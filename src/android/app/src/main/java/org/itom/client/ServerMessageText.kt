package org.itom.client

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withStyle
import org.itom.domain.ServerMessageFormatting

internal fun serverMessageText(raw: String): AnnotatedString = buildAnnotatedString {
    for (run in ServerMessageFormatting.parse(raw)) {
        val style = run.style
        val decorations = buildList {
            if (style.underline) add(TextDecoration.Underline)
            if (style.strikethrough) add(TextDecoration.LineThrough)
        }
        withStyle(SpanStyle(
            color = style.colorRgb?.let { Color(0xFF000000.toInt() or it) } ?: Color.Unspecified,
            fontWeight = if (style.bold) FontWeight.Bold else null,
            fontStyle = if (style.italic) FontStyle.Italic else null,
            textDecoration = if (decorations.isEmpty()) TextDecoration.None else TextDecoration.combine(decorations),
        )) { append(run.text) }
    }
}

/** A deliberately bounded Markdown subset. Never interprets HTML or launches links. */
internal fun chatMarkdownText(raw: String): AnnotatedString {
    val colored = serverMessageText(raw)
    val marks = listOf("**" to SpanStyle(fontWeight = FontWeight.Bold), "~~" to SpanStyle(textDecoration = TextDecoration.LineThrough), "`" to SpanStyle(fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace), "*" to SpanStyle(fontStyle = FontStyle.Italic), "_" to SpanStyle(fontStyle = FontStyle.Italic))
    return buildAnnotatedString {
        var cursor = 0
        var plainStart = 0
        while (cursor < colored.length) {
            val mark = marks.firstOrNull { colored.text.startsWith(it.first, cursor) && colored.text.indexOf(it.first, cursor + it.first.length) > cursor + it.first.length }
            if (mark == null) { cursor++ }
            else { if (plainStart < cursor) append(colored.subSequence(plainStart,cursor)); val start = cursor + mark.first.length; val end = colored.text.indexOf(mark.first, start); withStyle(mark.second) { append(colored.subSequence(start,end)) }; cursor = end + mark.first.length; plainStart=cursor }
        }
        if (plainStart < colored.length) append(colored.subSequence(plainStart,colored.length))
    }
}
