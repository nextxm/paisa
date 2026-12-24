package com.paisa.android.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

private val PetalColors = listOf(
    Color(0xFF00C853),
    Color(0xFFFF5252),
    Color(0xFFFFAB00),
    Color(0xFFD500F9),
    Color(0xFF00B0FF),
)

private val CenterDotColor = Color(0xFF6366F1)

@Composable
fun PaisaLogo(
    size: Dp = 28.dp,
    modifier: Modifier = Modifier,
) {
    Canvas(modifier = modifier.size(size)) {
        val scale = this.size.minDimension / 24f
        val strokePx = 4f * scale
        val arcSize = Size(20f * scale, 20f * scale)
        val arcTopLeft = Offset(2f * scale, 6f * scale)
        val center = Offset(12f * scale, 12f * scale)

        drawCircle(
            color = CenterDotColor,
            radius = strokePx / 2f,
            center = center,
        )

        PetalColors.forEachIndexed { index, color ->
            rotate(degrees = index * 72f, pivot = center) {
                drawArc(
                    color = color,
                    startAngle = -90f,
                    sweepAngle = 72f,
                    useCenter = false,
                    topLeft = arcTopLeft,
                    size = arcSize,
                    style = Stroke(width = strokePx, cap = StrokeCap.Round),
                )
            }
        }
    }
}
