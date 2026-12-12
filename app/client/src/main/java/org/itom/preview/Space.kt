package org.itom.preview

import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.*
import androidx.compose.ui.graphics.drawscope.*
import androidx.compose.ui.unit.dp
import kotlin.math.*
import kotlin.random.Random

private data class Star(val x:Float,val y:Float,val radius:Float,val alpha:Float,val spike:Boolean)
@Composable internal fun SpaceBackdrop() {
    val stars=remember { val random=Random(26); List(86) { i -> Star(random.nextFloat(),random.nextFloat(),.35f+random.nextFloat()*.8f,.12f+random.nextFloat()*.36f,i%19==0) } }
    Canvas(Modifier.fillMaxSize()) {
        drawRect(Brush.radialGradient(listOf(Color(0xFF112A22).copy(alpha=.56f),Color.Transparent),center=Offset(size.width*.12f,size.height*.82f),radius=size.width*.9f))
        drawRect(Brush.radialGradient(listOf(Color(0xFF17272A).copy(alpha=.48f),Color.Transparent),center=Offset(size.width*.94f,size.height*.02f),radius=size.width*.85f))
        stars.forEach { s ->
            val p=Offset(s.x*size.width,s.y*size.height)
            val color=Color(0xFFE0EEE6).copy(alpha=s.alpha)
            drawCircle(color,s.radius.dp.toPx(),p)
            if(s.spike) {
                val length=3.5.dp.toPx()
                drawLine(Brush.linearGradient(listOf(Color.Transparent,color,Color.Transparent),p-Offset(length,0f),p+Offset(length,0f)),p-Offset(length,0f),p+Offset(length,0f),.65.dp.toPx())
                drawLine(Brush.linearGradient(listOf(Color.Transparent,color,Color.Transparent),p-Offset(0f,length),p+Offset(0f,length)),p-Offset(0f,length),p+Offset(0f,length),.65.dp.toPx())
            }
        }
    }
}

private data class Atmosphere(val illumination:Float,val error:Float)
private fun target(s:LinkState)=when(s){
    LinkState.Idle,LinkState.Stopping->Atmosphere(0f,0f)
    LinkState.Starting->Atmosphere(.72f,0f)
    LinkState.Connected->Atmosphere(1f,0f)
    LinkState.Failed->Atmosphere(.76f,1f)
}
@Composable private fun planetLight(state:LinkState,motion:Boolean):Pair<State<Float>,State<Float>> {
    val t=target(state)
    val duration=when(state){LinkState.Starting->1700;LinkState.Stopping->850;LinkState.Failed->700;else->650}
    return animateFloatAsState(t.illumination,animationSpec=if(motion)tween(duration,easing=FastOutSlowInEasing) else snap(),label="sunrise") to
        animateFloatAsState(t.error,animationSpec=if(motion)tween(650) else snap(),label="dawn")
}
@Composable internal fun OrbitScene(main:LinkState,dns:LinkState,showDns:Boolean,motion:Boolean,phase:MutableFloatState,atmospherePhase:MutableFloatState,modifier:Modifier=Modifier) {
    val (light,error)=planetLight(main,motion)
    val (dnsLight,dnsError)=planetLight(dns,motion)
    val spin=orbitSpinning(main,dns,showDns,motion)
    LaunchedEffect(spin) {
        if(spin) {
            var last=0L
            while(true) withFrameNanos { now ->
                if(last!=0L) {
                    val elapsed=now-last
                    phase.floatValue=advanceOrbit(phase.floatValue,elapsed,spin)
                    atmospherePhase.floatValue=advanceAtmosphere(atmospherePhase.floatValue,elapsed,spin)
                }
                last=now
            }
        }
    }
    Canvas(modifier) {
        val c=center
        val r=size.minDimension*(if(showDns).30f else .32f)
        val orbit=size.minDimension*(if(showDns).408f else .425f)
        val lit=light.value
        val failed=error.value
        val orbitTint=lerp(lerp(Color(0xFFBBC7C6),Color(0xFF56DB91),lit),Color(0xFFFF626A),failed)
        val a=phase.floatValue
        drawCircle(orbitTint.copy(alpha=.34f),orbit,c,style=Stroke(1.1.dp.toPx()))
        drawCircle(orbitTint.copy(alpha=.12f),orbit*.96f,c,style=Stroke(.7.dp.toPx()))
        drawCircle(Brush.radialGradient(listOf(orbitTint.copy(alpha=.12f*lit),Color.Transparent),c,r*1.50f),r*1.50f,c)
        gasGiant(c,r,lit,failed,atmospherePhase.floatValue,false)
        if(showDns) {
            val p=c+Offset(cos(a)*orbit,sin(a)*orbit)
            moon(p,r*.205f,dnsLight.value,dnsError.value)
        }
    }
}
private fun DrawScope.gasGiant(c:Offset,r:Float,light:Float,error:Float,phase:Float,small:Boolean) {
    val dark=Color(0xFF101A18)
    val green=if(small) Color(0xFF398462) else Color(0xFF427A44)
    val mint=if(small) Color(0xFFA3E3BF) else Color(0xFFB5E5A0)
    val crimson=Color(0xFF8C2632)
    val redHighlight=Color(0xFFFF9C85)
    val base=lerp(dark,lerp(green,crimson,error),light)
    val highlight=lerp(Color(0xFF687771),lerp(mint,redHighlight,error),light)
    val shape=Path().apply{addOval(androidx.compose.ui.geometry.Rect(c-Offset(r,r),c+Offset(r,r)))}
    drawCircle(Brush.radialGradient(listOf(highlight.copy(alpha=.13f*light),Color.Transparent),c,r*1.15f),r*1.15f,c)
    clipPath(shape) {
        drawCircle(Brush.radialGradient(listOf(lerp(base,highlight,.28f),base,Color(0xFF0B1110)),c-Offset(r*.32f,r*.40f),r*1.85f),r,c)
        rotate(if(small) 8f else -13f,pivot=c) {
            val count=if(small) 13 else 17
            for(i in 0 until count) {
                val y=c.y-r+2*r*i/(count-1)
                val width=r*(if(small) { if(i%4==0) .16f else .045f } else if(i%3==0) .15f else .07f)
                val band=Path()
                val wave=if(small)r*.014f else r*.055f
                for(j in 0..28) {
                    val x=c.x-r*1.2f+j*r*2.4f/28
                    val u=(x-c.x)/r
                    val yy=y+r*(if(small).18f else .09f)*(1-u*u)+wave*atmosphereBandWave(u,i,phase,small)
                    if(j==0)band.moveTo(x,yy) else band.lineTo(x,yy)
                }
                val bright=if(small) i%4==0 else i%3==0
                val tint=if(bright) highlight else lerp(base,Color(0xFF050C09),if(small).48f else .65f)
                drawPath(band,tint.copy(alpha=if(bright).19f+.24f*light else .20f+.15f*light),style=Stroke(width,cap=StrokeCap.Round))
                if(!small&&i%3==0) drawPath(band,highlight.copy(alpha=.12f+.10f*light),style=Stroke(r*.012f,cap=StrokeCap.Round))
            }
            if(!small) {
                val p=c+Offset(r*.19f,r*.27f)
                drawOval(lerp(base,highlight,.3f).copy(alpha=.66f),p-Offset(r*.24f,r*.095f),Size(r*.48f,r*.19f))
                drawOval(highlight.copy(alpha=.26f),p-Offset(r*.21f,r*.073f),Size(r*.42f,r*.146f),style=Stroke(r*.012f))
                drawOval(base.copy(alpha=.8f),p-Offset(r*.12f,r*.036f),Size(r*.24f,r*.072f))
            }
        }
        // A moving terminator reveals the atmosphere from the upper left.
        val edge=(-1.0f+2.55f*light)
        val start=c-Offset(r,r*.62f)
        val end=c+Offset(r,r*.62f)
        drawCircle(Brush.linearGradient(colorStops=arrayOf(0f to Color(0xFF030706).copy(alpha=if(light<.03f).82f else .06f),
            (edge*.5f+.25f).coerceIn(.02f,.83f) to Color.Transparent,
            (edge*.5f+.44f).coerceIn(.13f,.96f) to Color(0xFF030706).copy(alpha=.77f-light*.36f),
            1f to Color(0xFF030706).copy(alpha=.91f-light*.44f)),start=start,end=end),r,c)
        drawCircle(Brush.radialGradient(colorStops=arrayOf(0f to Color.Transparent,.70f to Color.Transparent,.91f to Color(0xFF030707).copy(alpha=.18f),1f to Color(0xFF030707).copy(alpha=.57f)),center=c-Offset(r*.08f,r*.1f),radius=r*1.15f),r,c)
    }
    drawCircle(highlight.copy(alpha=.25f+.34f*light),r,c,style=Stroke(if(small).7.dp.toPx() else 1.15.dp.toPx()))
    drawArc(Brush.sweepGradient(listOf(Color.Transparent,highlight.copy(alpha=.10f),highlight.copy(alpha=.50f*light+.10f),Color.Transparent),c),192f,158f,false,c-Offset(r,r),Size(r*2,r*2),style=Stroke(if(small)1.dp.toPx() else 2.dp.toPx(),cap=StrokeCap.Round))
}

/** A rocky satellite, not another gas giant. Its fragments separate/rejoin as DNS fails/recovers. */
private fun DrawScope.moon(c:Offset,r:Float,light:Float,fracture:Float) {
    val gray=lerp(Color(0xFF293332),Color(0xFFB8C2BE),light)
    val rim=lerp(Color(0xFF53605B),Color(0xFFE0E7DF),light)
    val disk=Path().apply { addOval(androidx.compose.ui.geometry.Rect(c-Offset(r,r),c+Offset(r,r))) }
    fun surface() {
        clipPath(disk) {
            drawCircle(Brush.radialGradient(listOf(rim,gray,lerp(Color(0xFF111918),Color(0xFF45514D),light)),c-Offset(r*.43f,r*.48f),r*1.65f),r,c)
            listOf(Triple(-.33f,-.35f,.23f),Triple(.37f,-.12f,.18f),Triple(-.12f,.43f,.27f),Triple(.48f,.48f,.10f),Triple(-.64f,.13f,.12f)).forEach{(x,y,k)->
                val p=c+Offset(x*r,y*r)
                drawCircle(gray.copy(alpha=.72f),k*r,p)
                drawCircle(Color(0xFF172321).copy(alpha=.31f+.16f*light),k*r*.80f,p+Offset(r*.025f,r*.03f))
                drawArc(rim.copy(alpha=.50f*light+.09f),25f,140f,false,p-Offset(k*r,k*r),Size(k*r*2,k*r*2),style=Stroke(r*.055f,cap=StrokeCap.Round))
            }
        }
        drawCircle(rim.copy(alpha=.55f),r,c,style=Stroke(r*.045f))
    }
    if(fracture<.015f) { surface(); return }
    // Complementary polygons share an irregular Y-shaped fracture.
    val vertices=listOf(
        listOf(Offset(-1.3f,-1.3f),Offset(.1f,-1.3f),Offset(-.16f,-.38f),Offset(.14f,.02f),Offset(-.26f,.39f),Offset(-.64f,1.3f),Offset(-1.3f,1.3f)),
        listOf(Offset(.1f,-1.3f),Offset(1.3f,-1.3f),Offset(1.3f,.30f),Offset(.66f,.22f),Offset(.14f,.02f),Offset(-.16f,-.38f)),
        listOf(Offset(.14f,.02f),Offset(.66f,.22f),Offset(1.3f,.30f),Offset(1.3f,1.3f),Offset(-.64f,1.3f),Offset(-.26f,.39f))
    )
    val offsets=listOf(Offset(-.25f,-.06f),Offset(.23f,-.20f),Offset(.10f,.26f))
    vertices.forEachIndexed{i,points->
        val p=Path().apply {points.forEachIndexed{j,q->val x=c.x+q.x*r;val y=c.y+q.y*r;if(j==0)moveTo(x,y)else lineTo(x,y)};close()}
        translate(offsets[i].x*r*fracture,offsets[i].y*r*fracture) {
            clipPath(p) { surface() }
        }
    }
    drawCircle(Color(0xFF8C9691).copy(alpha=fracture*.8f),r*.09f,c+Offset(r*.07f,-r*1.18f))
    drawCircle(Color(0xFF78837D).copy(alpha=fracture*.7f),r*.07f,c+Offset(r*1.16f,r*.72f))
}
