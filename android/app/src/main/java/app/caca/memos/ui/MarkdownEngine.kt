package app.caca.memos.ui

import android.graphics.Bitmap
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.OffsetMapping
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.input.TransformedText
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.caca.memos.data.Attachment
import app.caca.memos.data.MemosClient

/**
 * Live Markdown Syntax-Styled VisualTransformation for native BasicTextField.
 * Keeps 1:1 character offsets (OffsetMapping.Identity) so Chinese/CJK IME composition is 100% silky
 * with zero cursor jumps, while styling headings, bold, italic, code, math, checkboxes, and tags live!
 */
class MarkdownVisualTransformation(private val p: SunbeamPalette) : VisualTransformation {
    override fun filter(text: AnnotatedString): TransformedText {
        val raw = text.text
        val styled = buildAnnotatedString {
            append(raw)
            val dimMarker = SpanStyle(color = p.textFaint.copy(alpha = 0.55f), fontWeight = FontWeight.Normal)

            // Line-level formatting (headings, blockquotes, checkboxes, code fences)
            var idx = 0
            var inFence = false
            val lines = raw.split("\n")
            for (line in lines) {
                val end = idx + line.length
                val trimmed = line.trimStart()
                if (trimmed.startsWith("```")) {
                    inFence = !inFence
                    addStyle(SpanStyle(color = p.textFaint, fontFamily = FontFamily.Monospace, fontSize = 13.sp), idx, end)
                } else if (inFence) {
                    addStyle(
                        SpanStyle(
                            fontFamily = FontFamily.Monospace,
                            fontSize = 13.5.sp,
                            background = p.flat,
                            color = p.text,
                        ),
                        idx,
                        end,
                    )
                } else {
                    val headingMatch = Regex("""^(#{1,5})\s+""").find(line)
                    if (headingMatch != null) {
                        val hashesEnd = idx + headingMatch.value.length
                        val level = headingMatch.groupValues[1].length
                        val sz = when (level) {
                            1 -> 21.sp
                            2 -> 19.sp
                            3 -> 17.5.sp
                            4 -> 16.sp
                            else -> 15.sp
                        }
                        addStyle(SpanStyle(fontSize = sz, fontWeight = FontWeight.Bold, color = p.text), idx, end)
                        addStyle(dimMarker, idx, hashesEnd)
                    } else if (trimmed.startsWith("> ")) {
                        addStyle(SpanStyle(color = p.textMuted, fontStyle = FontStyle.Italic), idx, end)
                        val qPos = idx + line.indexOf('>')
                        addStyle(SpanStyle(color = p.accentInk, fontWeight = FontWeight.Bold), qPos, qPos + 1)
                    } else {
                        val checkMatch = Regex("""^(\s*[-*]\s+\[([ xX])]\s+)""").find(line)
                        if (checkMatch != null) {
                            val checked = checkMatch.groupValues[2].equals("x", ignoreCase = true)
                            val markEnd = idx + checkMatch.value.length
                            addStyle(
                                SpanStyle(
                                    color = if (checked) p.done else p.todo,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Bold,
                                ),
                                idx,
                                markEnd,
                            )
                            if (checked) {
                                addStyle(
                                    SpanStyle(color = p.textFaint, textDecoration = TextDecoration.LineThrough),
                                    markEnd,
                                    end,
                                )
                            }
                        }
                    }

                    // Inline styles on non-fence lines
                    applyInlineLiveStyles(line, idx, dimMarker)
                }
                idx = end + 1
            }
        }
        return TransformedText(styled, OffsetMapping.Identity)
    }

    private fun AnnotatedString.Builder.applyInlineLiveStyles(
        line: String,
        baseOffset: Int,
        dimMarker: SpanStyle,
    ) {
        // Inline code: `code`
        for (m in Regex("""`([^`]+)`""").findAll(line)) {
            val s = baseOffset + m.range.first
            val e = baseOffset + m.range.last + 1
            addStyle(SpanStyle(fontFamily = FontFamily.Monospace, fontSize = 13.5.sp, background = p.flat, color = p.accentInk), s, e)
            addStyle(dimMarker, s, s + 1)
            addStyle(dimMarker, e - 1, e)
        }
        // Bold: **text**
        for (m in Regex("""\*\*([^*]+)\*\*""").findAll(line)) {
            val s = baseOffset + m.range.first
            val e = baseOffset + m.range.last + 1
            addStyle(SpanStyle(fontWeight = FontWeight.Bold), s, e)
            addStyle(dimMarker, s, s + 2)
            addStyle(dimMarker, e - 2, e)
        }
        // Italic: *text* (not **)
        for (m in Regex("""(?<!\*)\*([^*]+)\*(?!\*)""").findAll(line)) {
            val s = baseOffset + m.range.first
            val e = baseOffset + m.range.last + 1
            addStyle(SpanStyle(fontStyle = FontStyle.Italic), s, e)
            addStyle(dimMarker, s, s + 1)
            addStyle(dimMarker, e - 1, e)
        }
        // Strikethrough: ~~text~~
        for (m in Regex("""~~([^~]+)~~""").findAll(line)) {
            val s = baseOffset + m.range.first
            val e = baseOffset + m.range.last + 1
            addStyle(SpanStyle(textDecoration = TextDecoration.LineThrough, color = p.textFaint), s, e)
            addStyle(dimMarker, s, s + 2)
            addStyle(dimMarker, e - 2, e)
        }
        // Inline math: $...$
        for (m in Regex("""\$\$?([^$]+)\$\$?""").findAll(line)) {
            val s = baseOffset + m.range.first
            val e = baseOffset + m.range.last + 1
            addStyle(SpanStyle(fontFamily = FontFamily.Serif, fontStyle = FontStyle.Italic, background = p.accentSoft, color = p.accentInk), s, e)
        }
        // Hashtags: #tag
        for (m in Regex("""(?<=^|\s)#([^\s#]+)""").findAll(line)) {
            val s = baseOffset + m.range.first
            val e = baseOffset + m.range.last + 1
            val tagName = m.groupValues[1].lowercase()
            val (fg, bg) = when (tagName) {
                "todo" -> p.todo to p.todoBg
                "done" -> p.done to p.doneBg
                else -> p.accentInk to p.accentSoft
            }
            addStyle(SpanStyle(color = fg, background = bg, fontWeight = FontWeight.Medium), s, e)
        }
    }
}

/** Converts common LaTeX math expressions to clean Unicode mathematical typography (lightweight, zero WebView). */
fun formatLatexPretty(raw: String): String {
    var s = raw.trim()
    // Fractions: \frac{a}{b} -> (a)/(b) or a/b
    val fracRegex = Regex("""\\frac\{([^{}]+)\}\{([^{}]+)\}""")
    repeat(3) {
        s = fracRegex.replace(s) { m ->
            val num = m.groupValues[1].trim()
            val den = m.groupValues[2].trim()
            if (num.length <= 3 && den.length <= 3) "$num/$den" else "($num)/($den)"
        }
    }
    // Square roots: \sqrt{x} -> √(x)
    s = Regex("""\\sqrt\{([^{}]+)\}""").replace(s) { m ->
        val inner = m.groupValues[1].trim()
        if (inner.length <= 2) "√$inner" else "√($inner)"
    }
    val replacements = listOf(
        "\\infty" to "∞",
        "\\int" to "∫",
        "\\sum" to "∑",
        "\\prod" to "∏",
        "\\partial" to "∂",
        "\\nabla" to "∇",
        "\\sqrt" to "√",
        "\\pm" to "±",
        "\\mp" to "∓",
        "\\times" to "×",
        "\\cdot" to "·",
        "\\div" to "÷",
        "\\neq" to "≠",
        "\\ne" to "≠",
        "\\leq" to "≤",
        "\\le" to "≤",
        "\\geq" to "≥",
        "\\ge" to "≥",
        "\\approx" to "≈",
        "\\equiv" to "≡",
        "\\rightarrow" to "→",
        "\\to" to "→",
        "\\leftarrow" to "←",
        "\\Rightarrow" to "⇒",
        "\\Leftarrow" to "⇐",
        "\\iff" to "⇔",
        "\\in" to "∈",
        "\\notin" to "∉",
        "\\subset" to "⊂",
        "\\subseteq" to "⊆",
        "\\cup" to "∪",
        "\\cap" to "∩",
        "\\forall" to "∀",
        "\\exists" to "∃",
        "\\alpha" to "α",
        "\\beta" to "β",
        "\\gamma" to "γ",
        "\\delta" to "δ",
        "\\Delta" to "Δ",
        "\\epsilon" to "ε",
        "\\varepsilon" to "ε",
        "\\theta" to "θ",
        "\\lambda" to "λ",
        "\\mu" to "μ",
        "\\pi" to "π",
        "\\sigma" to "σ",
        "\\Sigma" to "Σ",
        "\\tau" to "τ",
        "\\phi" to "φ",
        "\\omega" to "ω",
        "\\Omega" to "Ω",
        "\\," to " ",
        "\\;" to " ",
        "\\!" to "",
        "\\left" to "",
        "\\right" to "",
    )
    for ((k, v) in replacements) {
        s = s.replace(k, v)
    }
    // Superscripts & subscripts for common chars
    s = Regex("""\^\{([^{}]+)\}""").replace(s) { toSuperscript(it.groupValues[1]) }
    s = Regex("""\^([0-9a-zA-Z+\-])""").replace(s) { toSuperscript(it.groupValues[1]) }
    s = Regex("""_\{([^{}]+)\}""").replace(s) { toSubscript(it.groupValues[1]) }
    s = Regex("""_([0-9a-zA-Z+\-])""").replace(s) { toSubscript(it.groupValues[1]) }
    return s.replace(Regex("""\s{2,}"""), " ").trim()
}

private fun toSuperscript(raw: String): String {
    val map = mapOf(
        '0' to '⁰', '1' to '¹', '2' to '²', '3' to '³', '4' to '⁴',
        '5' to '⁵', '6' to '⁶', '7' to '⁷', '8' to '⁸', '9' to '⁹',
        '+' to '⁺', '-' to '⁻', '=' to '⁼', '(' to '⁽', ')' to '⁾',
        'n' to 'ⁿ', 'i' to 'ⁱ', 'x' to 'ˣ',
    )
    return if (raw.all { it in map }) raw.map { map[it]!! }.joinToString("") else "^$raw"
}

private fun toSubscript(raw: String): String {
    val map = mapOf(
        '0' to '₀', '1' to '₁', '2' to '₂', '3' to '₃', '4' to '₄',
        '5' to '₅', '6' to '₆', '7' to '₇', '8' to '₈', '9' to '₉',
        '+' to '₊', '-' to '₋', '=' to '₌', '(' to '₍', ')' to '₎',
        'a' to 'ₐ', 'e' to 'ₑ', 'i' to 'ᵢ', 'j' to 'ⱼ', 'k' to 'ₖ',
        'n' to 'ₙ', 'o' to 'ₒ', 'r' to 'ᵣ', 't' to 'ₜ', 'x' to 'ₓ',
    )
    return if (raw.all { it in map }) raw.map { map[it]!! }.joinToString("") else "_$raw"
}

private sealed class MdBlock {
    data class Heading(val level: Int, val text: String) : MdBlock()
    data class Paragraph(val text: String) : MdBlock()
    data class Quote(val text: String) : MdBlock()
    data class Code(val lang: String, val code: String) : MdBlock()
    data class Math(val expr: String) : MdBlock()
    data class CheckItem(val lineIndex: Int, val checked: Boolean, val text: String) : MdBlock()
    data class BulletItem(val bullet: String, val text: String) : MdBlock()
    data class InlineImage(val alt: String, val url: String) : MdBlock()
    data object Divider : MdBlock()
}

private fun parseMarkdownBlocks(content: String): List<MdBlock> {
    val lines = content.lines()
    val blocks = mutableListOf<MdBlock>()
    var i = 0
    while (i < lines.size) {
        val rawLine = lines[i]
        val trimmed = rawLine.trim()
        if (trimmed.isEmpty()) {
            i++
            continue
        }
        // Hide lines that are purely standalone hashtags (rendered cleanly as tag chips in card footer)
        if (Regex("""^(#[^\s#]+\s*)+$""").matches(trimmed)) {
            i++
            continue
        }
        // Fenced code block
        if (trimmed.startsWith("```")) {
            val lang = trimmed.removePrefix("```").trim()
            val buf = mutableListOf<String>()
            i++
            while (i < lines.size && !lines[i].trim().startsWith("```")) {
                buf.add(lines[i])
                i++
            }
            if (i < lines.size) i++
            blocks.add(MdBlock.Code(lang, buf.joinToString("\n")))
            continue
        }
        // Display math block $$...$$
        if (trimmed.startsWith("$$")) {
            if (trimmed.length > 4 && trimmed.endsWith("$$")) {
                blocks.add(MdBlock.Math(trimmed.removePrefix("$$").removeSuffix("$$").trim()))
                i++
                continue
            }
            val buf = mutableListOf<String>()
            val firstRest = trimmed.removePrefix("$$").trim()
            if (firstRest.isNotEmpty()) buf.add(firstRest)
            i++
            while (i < lines.size && !lines[i].trim().endsWith("$$")) {
                buf.add(lines[i])
                i++
            }
            if (i < lines.size) {
                val lastRest = lines[i].trim().removeSuffix("$$").trim()
                if (lastRest.isNotEmpty()) buf.add(lastRest)
                i++
            }
            blocks.add(MdBlock.Math(buf.joinToString("\n")))
            continue
        }
        // Horizontal rule
        if (Regex("""^([-*_])\1{2,}$""").matches(trimmed)) {
            blocks.add(MdBlock.Divider)
            i++
            continue
        }
        // Standalone markdown image ![alt](url)
        val imgMatch = Regex("""^!\[([^]]*)]\(([^)]+)\)$""").matchEntire(trimmed)
        if (imgMatch != null) {
            blocks.add(MdBlock.InlineImage(imgMatch.groupValues[1], imgMatch.groupValues[2]))
            i++
            continue
        }
        // Heading H1..H5
        val hMatch = Regex("""^(#{1,5})\s+(.+)$""").matchEntire(trimmed)
        if (hMatch != null) {
            blocks.add(MdBlock.Heading(hMatch.groupValues[1].length, hMatch.groupValues[2]))
            i++
            continue
        }
        // Checkbox list item
        val chkMatch = Regex("""^[-*]\s+\[([ xX])]\s+(.*)$""").matchEntire(trimmed)
        if (chkMatch != null) {
            blocks.add(
                MdBlock.CheckItem(
                    lineIndex = i,
                    checked = chkMatch.groupValues[1].equals("x", ignoreCase = true),
                    text = chkMatch.groupValues[2],
                ),
            )
            i++
            continue
        }
        // Bullet / numbered list
        val bulMatch = Regex("""^([-*•]|\d+\.)\s+(.*)$""").matchEntire(trimmed)
        if (bulMatch != null) {
            val b = if (bulMatch.groupValues[1] in listOf("-", "*", "•")) "•" else bulMatch.groupValues[1]
            blocks.add(MdBlock.BulletItem(b, bulMatch.groupValues[2]))
            i++
            continue
        }
        // Blockquote
        if (trimmed.startsWith(">")) {
            val qLines = mutableListOf<String>()
            while (i < lines.size && lines[i].trim().startsWith(">")) {
                qLines.add(lines[i].trim().removePrefix(">").trim())
                i++
            }
            blocks.add(MdBlock.Quote(qLines.joinToString("\n")))
            continue
        }
        // Regular paragraph (tight grouping)
        blocks.add(MdBlock.Paragraph(trimmed))
        i++
    }
    return blocks
}

private fun renderInlineStyled(raw: String, p: SunbeamPalette): AnnotatedString {
    // Strip trailing standalone tags cleanly from inline display
    val clean = raw.replace(Regex("""(?<=^|\s)#[^\s#]+""")) { m ->
        // keep inline tags styled if mid-sentence
        m.value
    }
    return buildAnnotatedString {
        var idx = 0
        val tokenRegex = Regex("""(\*\*[^*]+\*\*|~~[^~]+~~|`[^`]+`|\$[^$\n]+\$|\[[^\]]+]\([^)]+\)|(?<!\*)\*[^*]+\*(?!\*)|(?<=^|\s)#[^\s#]+)""")
        for (m in tokenRegex.findAll(clean)) {
            if (m.range.first > idx) {
                append(clean.substring(idx, m.range.first))
            }
            val tok = m.value
            when {
                tok.startsWith("**") && tok.endsWith("**") -> {
                    pushStyle(SpanStyle(fontWeight = FontWeight.SemiBold, color = p.text))
                    append(tok.drop(2).dropLast(2))
                    pop()
                }
                tok.startsWith("~~") && tok.endsWith("~~") -> {
                    pushStyle(SpanStyle(textDecoration = TextDecoration.LineThrough, color = p.textFaint))
                    append(tok.drop(2).dropLast(2))
                    pop()
                }
                tok.startsWith("`") && tok.endsWith("`") -> {
                    pushStyle(SpanStyle(fontFamily = FontFamily.Monospace, fontSize = 12.5.sp, background = p.flat, color = p.accentInk))
                    append(" ${tok.drop(1).dropLast(1)} ")
                    pop()
                }
                tok.startsWith("$") && tok.endsWith("$") -> {
                    pushStyle(SpanStyle(fontFamily = FontFamily.Serif, fontStyle = FontStyle.Italic, background = p.flat, color = p.text))
                    append(" ${formatLatexPretty(tok.drop(1).dropLast(1))} ")
                    pop()
                }
                tok.startsWith("[") && tok.contains("](") -> {
                    val label = tok.substringAfter("[").substringBefore("](")
                    pushStyle(SpanStyle(color = p.accentInk, textDecoration = TextDecoration.Underline))
                    append(label)
                    pop()
                }
                tok.startsWith("*") && tok.endsWith("*") -> {
                    pushStyle(SpanStyle(fontStyle = FontStyle.Italic))
                    append(tok.drop(1).dropLast(1))
                    pop()
                }
                tok.startsWith("#") -> {
                    val lower = tok.removePrefix("#").lowercase()
                    val fg = when (lower) {
                        "todo" -> p.todo
                        "done" -> p.done
                        else -> p.accentInk
                    }
                    pushStyle(SpanStyle(color = fg, fontWeight = FontWeight.Medium))
                    append(tok)
                    pop()
                }
                else -> append(tok)
            }
            idx = m.range.last + 1
        }
        if (idx < clean.length) {
            append(clean.substring(idx))
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MarkdownContent(
    content: String,
    attachments: List<Attachment>,
    client: MemosClient,
    onToggleCheckbox: ((lineIndex: Int) -> Unit)? = null,
    onOpenImage: ((url: String, title: String) -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val p = LocalSunbeam.current
    val blocks = remember(content) { parseMarkdownBlocks(content) }

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        for (block in blocks) {
            when (block) {
                is MdBlock.Heading -> {
                    val sz = when (block.level) {
                        1 -> 16.sp
                        2 -> 15.sp
                        else -> 14.5.sp
                    }
                    Text(
                        text = renderInlineStyled(block.text, p),
                        fontSize = sz,
                        lineHeight = (sz.value + 5f).sp,
                        fontWeight = FontWeight.SemiBold,
                        color = p.text,
                    )
                }
                is MdBlock.Paragraph -> {
                    Text(
                        text = renderInlineStyled(block.text, p),
                        fontSize = 14.sp,
                        lineHeight = 21.sp,
                        color = p.text,
                    )
                }
                is MdBlock.Quote -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(p.flat)
                            .padding(horizontal = 10.dp, vertical = 6.dp),
                    ) {
                        Box(
                            modifier = Modifier
                                .width(2.5.dp)
                                .height(18.dp)
                                .clip(RoundedCornerShape(2.dp))
                                .background(p.accent),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = renderInlineStyled(block.text, p),
                            fontSize = 13.5.sp,
                            lineHeight = 19.sp,
                            color = p.textMuted,
                            fontStyle = FontStyle.Italic,
                        )
                    }
                }
                is MdBlock.Code -> {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(p.canvas)
                            .border(1.dp, p.borderSoft, RoundedCornerShape(10.dp))
                            .padding(10.dp),
                    ) {
                        if (block.lang.isNotEmpty()) {
                            Text(
                                text = block.lang,
                                fontSize = 10.5.sp,
                                fontFamily = FontFamily.Monospace,
                                color = p.textFaint,
                                modifier = Modifier.padding(bottom = 4.dp),
                            )
                        }
                        Text(
                            text = block.code,
                            fontSize = 12.5.sp,
                            lineHeight = 18.sp,
                            fontFamily = FontFamily.Monospace,
                            color = p.text,
                            modifier = Modifier.horizontalScroll(rememberScrollState()),
                        )
                    }
                }
                is MdBlock.Math -> {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(p.canvas)
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = formatLatexPretty(block.expr),
                            fontSize = 15.sp,
                            lineHeight = 22.sp,
                            fontFamily = FontFamily.Serif,
                            fontStyle = FontStyle.Italic,
                            color = p.text,
                        )
                    }
                }
                is MdBlock.CheckItem -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(6.dp))
                            .then(
                                if (onToggleCheckbox != null) {
                                    Modifier.clickable { onToggleCheckbox(block.lineIndex) }
                                } else {
                                    Modifier
                                },
                            )
                            .padding(vertical = 1.dp),
                        verticalAlignment = Alignment.Top,
                    ) {
                        Box(
                            modifier = Modifier
                                .padding(top = 3.dp)
                                .size(15.dp)
                                .clip(RoundedCornerShape(4.dp))
                                .background(if (block.checked) p.doneBg else Color.Transparent)
                                .border(1.3.dp, if (block.checked) p.done else p.textFaint, RoundedCornerShape(4.dp)),
                            contentAlignment = Alignment.Center,
                        ) {
                            if (block.checked) {
                                Text("✓", fontSize = 10.sp, color = p.done, fontWeight = FontWeight.Bold)
                            }
                        }
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = renderInlineStyled(block.text, p),
                            fontSize = 14.sp,
                            lineHeight = 20.sp,
                            color = if (block.checked) p.textFaint else p.text,
                            textDecoration = if (block.checked) TextDecoration.LineThrough else TextDecoration.None,
                        )
                    }
                }
                is MdBlock.BulletItem -> {
                    Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
                        Text(
                            text = block.bullet,
                            fontSize = 13.5.sp,
                            color = p.textMuted,
                            modifier = Modifier.padding(end = 6.dp),
                        )
                        Text(
                            text = renderInlineStyled(block.text, p),
                            fontSize = 14.sp,
                            lineHeight = 20.sp,
                            color = p.text,
                        )
                    }
                }
                is MdBlock.InlineImage -> {
                    AuthAsyncImage(
                        url = block.url,
                        title = block.alt.ifBlank { "Image" },
                        client = client,
                        onClick = { onOpenImage?.invoke(block.url, block.alt.ifBlank { "Image" }) },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(160.dp)
                            .clip(RoundedCornerShape(10.dp)),
                    )
                }
                MdBlock.Divider -> {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 4.dp)
                            .height(1.dp)
                            .background(p.borderSoft),
                    )
                }
            }
        }

        val imageAtts = remember(attachments) { attachments.filter { it.isImage() } }
        if (imageAtts.isNotEmpty()) {
            Spacer(Modifier.height(2.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                for (att in imageAtts) {
                    val url = client.attachmentUrl(att)
                    AuthAsyncImage(
                        url = url,
                        title = att.filename,
                        client = client,
                        onClick = { onOpenImage?.invoke(url, att.filename) },
                        modifier = Modifier
                            .size(width = if (imageAtts.size == 1) 220.dp else 108.dp, height = 104.dp)
                            .clip(RoundedCornerShape(10.dp)),
                    )
                }
            }
        }
    }
}

@Composable
fun AuthAsyncImage(
    url: String,
    title: String,
    client: MemosClient,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val p = LocalSunbeam.current
    var bmp by remember(url) { mutableStateOf<Bitmap?>(null) }

    LaunchedEffect(url) {
        bmp = client.fetchBitmap(url)
    }

    Box(
        modifier = modifier
            .background(p.flat)
            .border(1.dp, p.borderSoft, RoundedCornerShape(10.dp))
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        val loaded = bmp
        if (loaded != null) {
            Image(
                bitmap = loaded.asImageBitmap(),
                contentDescription = title,
                contentScale = ContentScale.Crop,
                modifier = Modifier.matchParentSize(),
            )
        } else {
            Text(
                text = title.take(14).ifEmpty { "Image" },
                fontSize = 11.sp,
                color = p.textFaint,
            )
        }
    }
}

/** Toggles `- [ ]` <-> `- [x]` on a specific line index inside raw Markdown. */
fun toggleCheckboxAtLine(content: String, lineIndex: Int): String {
    val lines = content.lines().toMutableList()
    if (lineIndex !in lines.indices) return content
    val line = lines[lineIndex]
    lines[lineIndex] = when {
        line.contains("[ ]") -> line.replaceFirst("[ ]", "[x]")
        line.contains("[x]") -> line.replaceFirst("[x]", "[ ]")
        line.contains("[X]") -> line.replaceFirst("[X]", "[ ]")
        else -> line
    }
    return lines.joinToString("\n")
}

/** Helpers for the keyboard-docked Markdown formatting bar. */
object MarkdownEditorOps {
    fun wrapSelection(value: TextFieldValue, prefix: String, suffix: String = prefix, placeholder: String = ""): TextFieldValue {
        val text = value.text
        val start = minOf(value.selection.start, value.selection.end).coerceIn(0, text.length)
        val end = maxOf(value.selection.start, value.selection.end).coerceIn(0, text.length)
        val selected = text.substring(start, end)
        val inner = selected.ifEmpty { placeholder }
        val next = text.substring(0, start) + prefix + inner + suffix + text.substring(end)
        val cursorPos = if (selected.isEmpty()) {
            start + prefix.length + placeholder.length
        } else {
            start + prefix.length + inner.length + suffix.length
        }
        return TextFieldValue(next, TextRange(if (selected.isEmpty()) start + prefix.length else cursorPos, cursorPos))
    }

    fun prefixCurrentLine(value: TextFieldValue, prefix: String): TextFieldValue {
        val text = value.text
        val pos = value.selection.start.coerceIn(0, text.length)
        val lineStart = text.lastIndexOf('\n', (pos - 1).coerceAtLeast(0)).let { if (it < 0) 0 else it + 1 }
        val next = text.substring(0, lineStart) + prefix + text.substring(lineStart)
        return TextFieldValue(next, TextRange(pos + prefix.length))
    }

    /** Cycles the current line's heading level: None -> H1 -> H2 -> H3 -> H4 -> H5 -> None. */
    fun cycleHeadingLevel(value: TextFieldValue): TextFieldValue {
        val text = value.text
        val pos = value.selection.start.coerceIn(0, text.length)
        val lineStart = text.lastIndexOf('\n', (pos - 1).coerceAtLeast(0)).let { if (it < 0) 0 else it + 1 }
        val lineEnd = text.indexOf('\n', lineStart).let { if (it < 0) text.length else it }
        val line = text.substring(lineStart, lineEnd)

        val match = Regex("""^(#{1,5})\s+""").find(line)
        val (oldPrefixLen, newPrefix) = if (match == null) {
            0 to "# "
        } else {
            val curLevel = match.groupValues[1].length
            if (curLevel >= 5) {
                match.value.length to ""
            } else {
                match.value.length to ("#".repeat(curLevel + 1) + " ")
            }
        }
        val next = text.substring(0, lineStart) + newPrefix + line.substring(oldPrefixLen) + text.substring(lineEnd)
        val delta = newPrefix.length - oldPrefixLen
        val nextCursor = (pos + delta).coerceIn(lineStart, next.length)
        return TextFieldValue(next, TextRange(nextCursor))
    }

    /** Returns the heading level (0..5) of the line at the current cursor position. */
    fun currentHeadingLevel(value: TextFieldValue): Int {
        val text = value.text
        val pos = value.selection.start.coerceIn(0, text.length)
        val lineStart = text.lastIndexOf('\n', (pos - 1).coerceAtLeast(0)).let { if (it < 0) 0 else it + 1 }
        val lineEnd = text.indexOf('\n', lineStart).let { if (it < 0) text.length else it }
        val line = text.substring(lineStart, lineEnd)
        return Regex("""^(#{1,5})\s+""").find(line)?.groupValues?.get(1)?.length ?: 0
    }
}
