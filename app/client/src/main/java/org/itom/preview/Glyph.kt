package org.itom.preview

import androidx.compose.foundation.Canvas
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import kotlin.math.*

/** One coherent 24-unit outline family, designed for the preview. */
internal enum class Mark { Home, Server, Routes, Settings, Network, Dns, Port, Bell, Pulse, Spark, Apps, Search, Add, Down, Up }
@Composable internal fun Glyph(mark:Mark,tint:Color,modifier:Modifier=Modifier) {
    Canvas(modifier) {
        scale(size.width/24f,size.height/24f,pivot=Offset.Zero) {
            val stroke=Stroke(1.75f,cap=StrokeCap.Round,join=StrokeJoin.Round)
            fun line(x:Float,y:Float,a:Float,b:Float)=drawLine(tint,Offset(x,y),Offset(a,b),1.75f,StrokeCap.Round)
            fun path(vararg points:Float,close:Boolean=false) {
                val p=Path().apply { moveTo(points[0],points[1]);for(i in 2 until points.size step 2)lineTo(points[i],points[i+1]);if(close)close() }
                drawPath(p,tint,style=stroke)
            }
            fun ring(x:Float,y:Float,r:Float)=drawCircle(tint,r,Offset(x,y),style=stroke)
            fun dot(x:Float,y:Float)=drawCircle(tint,1f,Offset(x,y))
            fun rect(x:Float,y:Float,w:Float,h:Float,r:Float=2f)=drawRoundRect(tint,Offset(x,y),Size(w,h),CornerRadius(r),style=stroke)
            when(mark) {
                Mark.Home->{path(2f,11f,12f,3f,22f,11f);path(5f,10f,5f,21f,10f,21f,10f,15f,14f,15f,14f,21f,19f,21f,19f,10f)}
                Mark.Server->{rect(3f,3f,18f,7f);rect(3f,14f,18f,7f);dot(6.5f,6.5f);dot(6.5f,17.5f);line(10f,6.5f,17f,6.5f);line(10f,17.5f,17f,17.5f)}
                Mark.Routes->{path(3f,5f,7f,5f,16f,19f,21f,19f);path(17f,15f,21f,19f,17f,22f);path(3f,19f,7f,19f,16f,5f,21f,5f);path(17f,2f,21f,5f,17f,9f)}
                Mark.Settings->{val p=Path();for(i in 0 until 48){val a=i*2*PI/48;val r=if(i%6 in 1..3)10.2 else 8.0;val x=12f+(r*cos(a)).toFloat();val y=12f+(r*sin(a)).toFloat();if(i==0)p.moveTo(x,y)else p.lineTo(x,y)};p.close();drawPath(p,tint,style=stroke);ring(12f,12f,3.8f)}
                Mark.Network->{ring(12f,12f,9f);drawOval(tint,Offset(8f,3f),Size(8f,18f),style=stroke);line(3.5f,12f,20.5f,12f);drawArc(tint,35f,110f,false,Offset(3f,2f),Size(18f,12f),style=stroke);drawArc(tint,215f,110f,false,Offset(3f,10f),Size(18f,12f),style=stroke)}
                Mark.Dns->{rect(8f,2.5f,8f,5f,1.4f);rect(2.5f,16.5f,7f,5f,1.4f);rect(14.5f,16.5f,7f,5f,1.4f);path(12f,7.5f,12f,12f,6f,12f,6f,16.5f);path(12f,12f,18f,12f,18f,16.5f)}
                Mark.Port->{rect(3f,5f,18f,14f,3f);path(7f,9f,10f,12f,7f,15f);line(13f,15f,17f,15f)}
                Mark.Bell->{val p=Path().apply{moveTo(4f,17f);lineTo(6f,14f);lineTo(6f,9f);cubicTo(6f,2f,18f,2f,18f,9f);lineTo(18f,14f);lineTo(20f,17f);close()};drawPath(p,tint,style=stroke);drawArc(tint,0f,180f,false,Offset(9f,17f),Size(6f,5f),style=stroke)}
                Mark.Pulse->{path(3f,3f,3f,21f,21f,21f);path(6f,15f,10f,10f,14f,13f,21f,5f)}
                Mark.Spark->{path(12f,2f,14.5f,9.5f,22f,12f,14.5f,14.5f,12f,22f,9.5f,14.5f,2f,12f,9.5f,9.5f,close=true);dot(20f,4f)}
                Mark.Apps->{rect(3f,3f,7f,7f);rect(14f,3f,7f,7f);rect(3f,14f,7f,7f);rect(14f,14f,7f,7f)}
                Mark.Search->{ring(10f,10f,6f);line(14.5f,14.5f,21f,21f)}
                Mark.Add->{line(12f,4f,12f,20f);line(4f,12f,20f,12f)}
                Mark.Down->{line(12f,3f,12f,21f);path(5f,14f,12f,21f,19f,14f)}
                Mark.Up->{line(12f,21f,12f,3f);path(5f,10f,12f,3f,19f,10f)}
            }
        }
    }
}
