package org.itom.preview

import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.size
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.platform.LocalDensity
import kotlinx.coroutines.delay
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
    Canvas(Modifier.fillMaxSize().graphicsLayer()) {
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
    LinkState.Starting->Atmosphere(0f,0f)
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
    val starting = main == LinkState.Starting
    // Keep the expensive cloud paths still during connection setup. The
    // separate orbit layer follows the display clock without redrawing them.
    val spin = !starting && orbitSpinning(main, dns, showDns, motion)
    LaunchedEffect(spin,showDns) {
        if(spin) {
            var last=0L
            var cloudElapsed=0L
            while(true) {
                withFrameNanos { now ->
                    if(last!=0L) {
                        val elapsed=(now-last).coerceIn(0L,50_000_000L)
                        if(showDns) phase.floatValue=advanceOrbit(phase.floatValue,elapsed,true)
                        cloudElapsed+=elapsed
                        if(cloudElapsed>=48_000_000L) {
                            atmospherePhase.floatValue=advanceAtmosphere( atmospherePhase.floatValue,cloudElapsed,true)
                            cloudElapsed=0L
                        }
                    }
                    last=now
                }
                delay(if(showDns)25L else 40L)
            }
        }
    }
    BoxWithConstraints(modifier,contentAlignment=Alignment.Center) {
        val diameter=minOf(maxWidth,maxHeight)
        val orbitFraction=if(showDns).408f else .425f
        val radiusFraction=if(showDns).30f else .32f
        val moonRadius=diameter*(radiusFraction*.205f)
        val orbitPixels=with(LocalDensity.current){(diameter*orbitFraction).toPx()}
        Box(Modifier.fillMaxSize().graphicsLayer().drawWithCache {
            val c=Offset(size.width/2f,size.height/2f)
            val r=size.minDimension*radiusFraction
            val orbit=size.minDimension*orbitFraction
            val geometry=GasGeometry(c,r)
            onDrawBehind {
                if(r<=0f)return@onDrawBehind
                val lit=light.value
                val failed=error.value
                val orbitTint = if (starting) ConnectingMint else lerp(lerp(Color(0xFFBBC7C6),Color(0xFF56DB91),lit),Color(0xFFFF626A),failed)
                drawCircle(orbitTint.copy(alpha=if (starting) .16f else .34f),orbit,c,style=Stroke(1.1.dp.toPx()))
                if (!starting) drawCircle(orbitTint.copy(alpha=.12f),orbit*.96f,c,style=Stroke(.7.dp.toPx()))
                drawCircle(Brush.radialGradient(listOf(orbitTint.copy(alpha=.12f*lit),Color.Transparent),c,r*1.50f),r*1.50f,c)
                if (starting) {
                    drawCircle(Brush.radialGradient(
                        .59f to Color.Transparent, .68f to ConnectingMint.copy(alpha = .07f),
                        1f to Color.Transparent, center = c, radius = orbit
                    ), orbit, c)
                }
                gasGiant(c,r,if (starting) 0f else lit,failed,atmospherePhase.floatValue,geometry)
            }
        })
        if (starting) ConnectingOrbit(orbitFraction, motion)
        if(showDns && moonRadius>0.dp) {
            Canvas(Modifier.size(moonRadius*2.8f).graphicsLayer {
                val angle=phase.floatValue
                translationX=cos(angle)*orbitPixels
                translationY=sin(angle)*orbitPixels
            }) {
                moon(center,size.minDimension/2.8f,dnsLight.value,dnsError.value)
            }
        }
    }
}

private val ConnectingMint = Color(0xFF27E6A1)

@Composable
private fun ConnectingOrbit(orbitFraction: Float, motion: Boolean) {
    val rotation = if (motion) {
        rememberInfiniteTransition(label = "Connecting").animateFloat(
            initialValue = 0f, targetValue = 360f,
            animationSpec = infiniteRepeatable(tween(1850, easing = LinearEasing)),
            label = "Orbit"
        )
    } else null
    Box(Modifier.fillMaxSize().graphicsLayer {
        rotationZ = (rotation?.value ?: 0f) - 48f
    }.drawWithCache {
        val c = Offset(size.width / 2f, size.height / 2f)
        val radius = size.minDimension * orbitFraction
        val tip = c + Offset(radius, 0f)
        val head = Color(0xFFC1FFE6)
        val haloRadius = (radius * .12f).coerceIn(5.dp.toPx(), 15.dp.toPx())
        val halo = Brush.radialGradient(
            listOf(ConnectingMint.copy(alpha = .52f), Color.Transparent), tip, haloRadius
        )
        val trail = Brush.sweepGradient(
            0f to Color.Transparent, .49f to Color.Transparent,
            .80f to ConnectingMint.copy(alpha = .44f), .97f to ConnectingMint,
            1f to head, center = c
        )
        val stroke = Stroke(1.7.dp.toPx())
        val core = 2.8.dp.toPx()
        onDrawBehind {
            drawCircle(trail, radius, c, style = stroke)
            drawCircle(halo, haloRadius, tip)
            drawCircle(head, core, tip)
        }
    })
}

private class GasGeometry(c:Offset,r:Float) {
    val outline=Path().apply{addOval(androidx.compose.ui.geometry.Rect(c-Offset(r,r),c+Offset(r,r)))}
    val paths=Array(17){Path()}
    val x=FloatArray(29){j->c.x-r*1.2f+j*r*2.4f/28}
    val y=Array(17){i->FloatArray(29){j->
        val u=if(r>0f)(x[j]-c.x)/r else 0f
        c.y-r+2*r*i/16+r*.09f*(1-u*u)
    }}
    val waves=Array(17){i->Array(29){j->
        val u=if(r>0f)(x[j]-c.x)/r else 0f
        atmosphereBandCoefficients(u,i)
    }}
}

private fun DrawScope.gasGiant(c:Offset,r:Float,light:Float,error:Float,phase:Float,geometry:GasGeometry) {
    val dark=Color(0xFF101A18)
    val green=Color(0xFF427A44)
    val mint=Color(0xFFB5E5A0)
    val crimson=Color(0xFF8C2632)
    val redHighlight=Color(0xFFFF9C85)
    val base=lerp(dark,lerp(green,crimson,error),light)
    val highlight=lerp(Color(0xFF687771),lerp(mint,redHighlight,error),light)
    val shape=geometry.outline
    drawCircle(Brush.radialGradient(listOf(highlight.copy(alpha=.13f*light),Color.Transparent),c,r*1.15f),r*1.15f,c)
    clipPath(shape) {
        drawCircle(Brush.radialGradient(listOf(lerp(base,highlight,.28f),base,Color(0xFF0B1110)),c-Offset(r*.32f,r*.40f),r*1.85f),r,c)
        rotate(-13f,pivot=c) {
            val sinPhase=sin(phase)
            val cosPhase=cos(phase)
            val amplitude=r*.055f
            for(i in 0 until 17) {
                val band=geometry.paths[i]
                band.reset()
                for(j in 0..28) {
                    val yy=geometry.y[i][j]+amplitude*geometry.waves[i][j].sample(sinPhase,cosPhase)
                    if(j==0)band.moveTo(geometry.x[j],yy) else band.lineTo(geometry.x[j],yy)
                }
                val bright=i%3==0
                val tint=if(bright) highlight else lerp(base,Color(0xFF050C09),.65f)
                drawPath(band,tint.copy(alpha=if(bright).19f+.24f*light else .20f+.15f*light),style=Stroke(r*(if(bright).15f else .07f),cap=StrokeCap.Round))
                if(bright) drawPath(band,highlight.copy(alpha=.12f+.10f*light),style=Stroke(r*.012f,cap=StrokeCap.Round))
            }
            val p=c+Offset(r*.19f,r*.27f)
            drawOval(lerp(base,highlight,.3f).copy(alpha=.66f),p-Offset(r*.24f,r*.095f),Size(r*.48f,r*.19f))
            drawOval(highlight.copy(alpha=.26f),p-Offset(r*.21f,r*.073f),Size(r*.42f,r*.146f),style=Stroke(r*.012f))
            drawOval(base.copy(alpha=.8f),p-Offset(r*.12f,r*.036f),Size(r*.24f,r*.072f))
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
    drawCircle(highlight.copy(alpha=.25f+.34f*light),r,c,style=Stroke(1.15.dp.toPx()))
    drawArc(Brush.sweepGradient(listOf(Color.Transparent,highlight.copy(alpha=.10f),highlight.copy(alpha=.50f*light+.10f),Color.Transparent),c),192f,158f,false,c-Offset(r,r),Size(r*2,r*2),style=Stroke(2.dp.toPx(),cap=StrokeCap.Round))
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
