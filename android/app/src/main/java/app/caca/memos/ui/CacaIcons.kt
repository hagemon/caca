package app.caca.memos.ui

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.PathBuilder
import androidx.compose.ui.graphics.vector.path
import androidx.compose.ui.unit.dp

/** Lightweight monochrome Lucide/Sunbeam-style icons matching Caca desktop (zero material-icons-extended bloat). */
object CacaIcons {
    private fun strokeIcon(
        name: String,
        strokeWidth: Float = 1.9f,
        block: ImageVector.Builder.() -> Unit,
    ): ImageVector = ImageVector.Builder(
        name = name,
        defaultWidth = 24.dp,
        defaultHeight = 24.dp,
        viewportWidth = 24f,
        viewportHeight = 24f,
    ).apply(block).build()

    private fun ImageVector.Builder.sPath(
        strokeWidth: Float = 1.9f,
        builder: PathBuilder.() -> Unit,
    ) {
        path(
            fill = null,
            stroke = SolidColor(Color.Black),
            strokeLineWidth = strokeWidth,
            strokeLineCap = StrokeCap.Round,
            strokeLineJoin = StrokeJoin.Round,
            pathFillType = PathFillType.NonZero,
            pathBuilder = builder,
        )
    }

    val Calendar: ImageVector by lazy {
        strokeIcon("Calendar") {
            sPath { moveTo(8f, 2f); verticalLineTo(6f) }
            sPath { moveTo(16f, 2f); verticalLineTo(6f) }
            sPath {
                moveTo(5f, 4f); horizontalLineTo(19f)
                arcToRelative(2f, 2f, 0f, false, true, 2f, 2f)
                verticalLineTo(20f)
                arcToRelative(2f, 2f, 0f, false, true, -2f, 2f)
                horizontalLineTo(5f)
                arcToRelative(2f, 2f, 0f, false, true, -2f, -2f)
                verticalLineTo(6f)
                arcToRelative(2f, 2f, 0f, false, true, 2f, -2f)
                close()
            }
            sPath { moveTo(3f, 10f); horizontalLineTo(21f) }
        }
    }

    val Timeline: ImageVector by lazy {
        strokeIcon("Timeline") {
            sPath { moveTo(4f, 6f); horizontalLineTo(20f) }
            sPath { moveTo(4f, 12f); horizontalLineTo(20f) }
            sPath { moveTo(4f, 18f); horizontalLineTo(14f) }
        }
    }

    val CheckCircle: ImageVector by lazy {
        strokeIcon("CheckCircle") {
            sPath {
                moveTo(21f, 12f)
                arcToRelative(9f, 9f, 0f, true, true, -18f, 0f)
                arcToRelative(9f, 9f, 0f, true, true, 18f, 0f)
                close()
            }
            sPath { moveTo(9f, 12f); lineTo(11f, 14f); lineTo(15f, 10f) }
        }
    }

    val TodoCircle: ImageVector by lazy {
        strokeIcon("TodoCircle") {
            sPath {
                moveTo(21f, 12f)
                arcToRelative(9f, 9f, 0f, true, true, -18f, 0f)
                arcToRelative(9f, 9f, 0f, true, true, 18f, 0f)
                close()
            }
            sPath { moveTo(12f, 7.5f); verticalLineTo(12f); lineTo(15f, 14f) }
        }
    }

    val Hash: ImageVector by lazy {
        strokeIcon("Hash") {
            sPath { moveTo(4f, 9f); horizontalLineTo(20f) }
            sPath { moveTo(4f, 15f); horizontalLineTo(20f) }
            sPath { moveTo(10f, 3f); lineTo(8f, 21f) }
            sPath { moveTo(16f, 3f); lineTo(14f, 21f) }
        }
    }

    val Plus: ImageVector by lazy {
        strokeIcon("Plus", 2.3f) {
            sPath(2.3f) { moveTo(5f, 12f); horizontalLineTo(19f) }
            sPath(2.3f) { moveTo(12f, 5f); verticalLineTo(19f) }
        }
    }

    val Settings: ImageVector by lazy {
        strokeIcon("Settings") {
            sPath {
                moveTo(15f, 12f)
                arcToRelative(3f, 3f, 0f, true, true, -6f, 0f)
                arcToRelative(3f, 3f, 0f, true, true, 6f, 0f)
                close()
            }
            sPath {
                moveTo(19.4f, 15f)
                lineTo(21f, 13.8f); verticalLineTo(10.2f); lineTo(19.4f, 9f)
                lineTo(19.9f, 7f); lineTo(17.5f, 4.6f); lineTo(15.5f, 5.1f)
                lineTo(14.3f, 3.5f); horizontalLineTo(9.7f); lineTo(8.5f, 5.1f)
                lineTo(6.5f, 4.6f); lineTo(4.1f, 7f); lineTo(4.6f, 9f)
                lineTo(3f, 10.2f); verticalLineTo(13.8f); lineTo(4.6f, 15f)
                lineTo(4.1f, 17f); lineTo(6.5f, 19.4f); lineTo(8.5f, 18.9f)
                lineTo(9.7f, 20.5f); horizontalLineTo(14.3f); lineTo(15.5f, 18.9f)
                lineTo(17.5f, 19.4f); lineTo(19.9f, 17f); close()
            }
        }
    }

    val Search: ImageVector by lazy {
        strokeIcon("Search") {
            sPath {
                moveTo(19f, 11f)
                arcToRelative(8f, 8f, 0f, true, true, -16f, 0f)
                arcToRelative(8f, 8f, 0f, true, true, 16f, 0f)
                close()
            }
            sPath { moveTo(21f, 21f); lineTo(16.65f, 16.65f) }
        }
    }

    val MoreHoriz: ImageVector by lazy {
        strokeIcon("MoreHoriz") {
            sPath(2.4f) { moveTo(6f, 12f); horizontalLineTo(6.05f) }
            sPath(2.4f) { moveTo(12f, 12f); horizontalLineTo(12.05f) }
            sPath(2.4f) { moveTo(18f, 12f); horizontalLineTo(18.05f) }
        }
    }

    val ArrowBack: ImageVector by lazy {
        strokeIcon("ArrowBack", 2.0f) {
            sPath(2.0f) { moveTo(12f, 19f); lineTo(5f, 12f); lineTo(12f, 5f) }
            sPath(2.0f) { moveTo(19f, 12f); horizontalLineTo(5f) }
        }
    }

    val ArrowUp: ImageVector by lazy {
        strokeIcon("ArrowUp", 2.2f) {
            sPath(2.2f) { moveTo(12f, 19f); verticalLineTo(5f) }
            sPath(2.2f) { moveTo(5f, 12f); lineTo(12f, 5f); lineTo(19f, 12f) }
        }
    }

    val ChevronDown: ImageVector by lazy {
        strokeIcon("ChevronDown", 2.0f) {
            sPath(2.0f) { moveTo(6f, 9f); lineTo(12f, 15f); lineTo(18f, 9f) }
        }
    }

    val ChevronLeft: ImageVector by lazy {
        strokeIcon("ChevronLeft", 2.0f) {
            sPath(2.0f) { moveTo(15f, 18f); lineTo(9f, 12f); lineTo(15f, 6f) }
        }
    }

    val ChevronRight: ImageVector by lazy {
        strokeIcon("ChevronRight", 2.0f) {
            sPath(2.0f) { moveTo(9f, 18f); lineTo(15f, 12f); lineTo(9f, 6f) }
        }
    }

    val Close: ImageVector by lazy {
        strokeIcon("Close", 2.0f) {
            sPath(2.0f) { moveTo(18f, 6f); lineTo(6f, 18f) }
            sPath(2.0f) { moveTo(6f, 6f); lineTo(18f, 18f) }
        }
    }

    val Pin: ImageVector by lazy {
        strokeIcon("Pin") {
            sPath { moveTo(12f, 17f); verticalLineTo(22f) }
            sPath {
                moveTo(9f, 4f); horizontalLineTo(15f)
                lineTo(14f, 11f); lineTo(17.5f, 14.5f)
                verticalLineTo(17f); horizontalLineTo(6.5f)
                verticalLineTo(14.5f); lineTo(10f, 11f); close()
            }
        }
    }

    val Filter: ImageVector by lazy {
        strokeIcon("Filter") {
            sPath {
                moveTo(22f, 3f); horizontalLineTo(2f)
                lineTo(10f, 12.46f); verticalLineTo(19f)
                lineTo(14f, 21f); verticalLineTo(12.46f); close()
            }
        }
    }

    val Image: ImageVector by lazy {
        strokeIcon("Image") {
            sPath {
                moveTo(5f, 3f); horizontalLineTo(19f)
                arcToRelative(2f, 2f, 0f, false, true, 2f, 2f)
                verticalLineTo(19f)
                arcToRelative(2f, 2f, 0f, false, true, -2f, 2f)
                horizontalLineTo(5f)
                arcToRelative(2f, 2f, 0f, false, true, -2f, -2f)
                verticalLineTo(5f)
                arcToRelative(2f, 2f, 0f, false, true, 2f, -2f)
                close()
            }
            sPath {
                moveTo(11f, 9f)
                arcToRelative(2f, 2f, 0f, true, true, -4f, 0f)
                arcToRelative(2f, 2f, 0f, true, true, 4f, 0f)
                close()
            }
            sPath { moveTo(21f, 15f); lineTo(16f, 10f); lineTo(6f, 21f) }
        }
    }

    val Code: ImageVector by lazy {
        strokeIcon("Code") {
            sPath { moveTo(16f, 18f); lineTo(22f, 12f); lineTo(16f, 6f) }
            sPath { moveTo(8f, 6f); lineTo(2f, 12f); lineTo(8f, 18f) }
        }
    }

    val ListTodo: ImageVector by lazy {
        strokeIcon("ListTodo") {
            sPath {
                moveTo(4f, 5f); horizontalLineTo(8f); verticalLineTo(9f); horizontalLineTo(4f); close()
            }
            sPath { moveTo(3.5f, 17f); lineTo(5.5f, 19f); lineTo(9f, 15f) }
            sPath { moveTo(13f, 7f); horizontalLineTo(21f) }
            sPath { moveTo(13f, 13f); horizontalLineTo(21f) }
            sPath { moveTo(13f, 19f); horizontalLineTo(21f) }
        }
    }

    val Eye: ImageVector by lazy {
        strokeIcon("Eye") {
            sPath {
                moveTo(2f, 12f)
                curveTo(5f, 6.5f, 19f, 6.5f, 22f, 12f)
                curveTo(19f, 17.5f, 5f, 17.5f, 2f, 12f)
                close()
            }
            sPath {
                moveTo(15f, 12f)
                arcToRelative(3f, 3f, 0f, true, true, -6f, 0f)
                arcToRelative(3f, 3f, 0f, true, true, 6f, 0f)
                close()
            }
        }
    }

    val EyeOff: ImageVector by lazy {
        strokeIcon("EyeOff") {
            sPath { moveTo(3f, 3f); lineTo(21f, 21f) }
            sPath {
                moveTo(10.6f, 10.6f)
                arcToRelative(2f, 2f, 0f, false, false, 2.8f, 2.8f)
            }
            sPath {
                moveTo(9.9f, 5.1f)
                curveTo(10.6f, 5f, 11.3f, 5f, 12f, 5f)
                curveTo(16.5f, 5f, 20f, 8.2f, 22f, 12f)
                curveTo(21.3f, 13.4f, 20.4f, 14.6f, 19.3f, 15.6f)
            }
            sPath {
                moveTo(6.6f, 6.6f)
                curveTo(4.6f, 8f, 3.1f, 9.9f, 2f, 12f)
                curveTo(4f, 15.8f, 7.5f, 19f, 12f, 19f)
                curveTo(13.8f, 19f, 15.4f, 18.5f, 16.9f, 17.7f)
            }
        }
    }

    val Edit: ImageVector by lazy {
        strokeIcon("Edit") {
            sPath { moveTo(12f, 20f); horizontalLineTo(21f) }
            sPath {
                moveTo(16.5f, 3.5f); lineTo(20.5f, 7.5f); lineTo(7.5f, 20.5f)
                lineTo(3f, 21f); lineTo(3.5f, 16.5f); close()
            }
        }
    }

    val Copy: ImageVector by lazy {
        strokeIcon("Copy") {
            sPath {
                moveTo(10f, 8f); horizontalLineTo(20f)
                arcToRelative(2f, 2f, 0f, false, true, 2f, 2f)
                verticalLineTo(20f)
                arcToRelative(2f, 2f, 0f, false, true, -2f, 2f)
                horizontalLineTo(10f)
                arcToRelative(2f, 2f, 0f, false, true, -2f, -2f)
                verticalLineTo(10f)
                arcToRelative(2f, 2f, 0f, false, true, 2f, -2f)
                close()
            }
            sPath {
                moveTo(4f, 16f)
                arcToRelative(2f, 2f, 0f, false, true, -2f, -2f)
                verticalLineTo(4f)
                arcToRelative(2f, 2f, 0f, false, true, 2f, -2f)
                horizontalLineTo(14f)
                arcToRelative(2f, 2f, 0f, false, true, 2f, 2f)
            }
        }
    }

    val Check: ImageVector by lazy {
        strokeIcon("Check", 2.3f) {
            sPath(2.3f) { moveTo(5f, 12.5f); lineTo(10f, 17.5f); lineTo(19f, 7.5f) }
        }
    }

    val Sparkles: ImageVector by lazy {
        strokeIcon("Sparkles", 1.9f) {
            sPath(1.9f) {
                moveTo(12f, 3f)
                lineTo(14.2f, 9.8f)
                lineTo(21f, 12f)
                lineTo(14.2f, 14.2f)
                lineTo(12f, 21f)
                lineTo(9.8f, 14.2f)
                lineTo(3f, 12f)
                lineTo(9.8f, 9.8f)
                close()
            }
        }
    }
}
