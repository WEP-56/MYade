package dev.myade.app

import android.animation.ValueAnimator
import android.content.Context
import android.graphics.*
import android.os.SystemClock
import android.view.*
import android.view.animation.PathInterpolator
import android.widget.FrameLayout
import kotlin.math.*

internal fun Context.dp(value: Int) = (resources.displayMetrics.density * value).roundToInt()

internal class Palette(val dark: Boolean) {
    val base = (if (dark) 0xff10131f else 0xfff2f5fc).toInt()
    val surface = (if (dark) 0xff1d2232 else 0xffffffff).toInt()
    val raised = (if (dark) 0xff2a3146 else 0xffe8eefb).toInt()
    val edge = (if (dark) 0xff303749 else 0xffdce3f0).toInt()
    val text = (if (dark) 0xfff3f5ff else 0xff19223b).toInt()
    val soft = (if (dark) 0xffa8b1ca else 0xff52617e).toInt()
    val blue = (if (dark) 0xff8aa1ff else 0xff3956c9).toInt()
    val action = 0xff5269df.toInt()
    val good = (if (dark) 0xff67d9a1 else 0xff087958).toInt()
    val warn = (if (dark) 0xffffb55d else 0xffa34e00).toInt()
}

internal class Glyph(context: Context, private val kind: String, private val ink: Int) : View(context) {
    override fun onDraw(canvas: Canvas) {
        val p = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = ink; style = Paint.Style.STROKE; strokeCap = Paint.Cap.ROUND
            strokeJoin = Paint.Join.ROUND; strokeWidth = 1.7f
        }
        canvas.save()
        val scale = min(width, height) / 24f
        canvas.translate((width - 24 * scale) / 2, (height - 24 * scale) / 2)
        canvas.scale(scale, scale)
        fun path(vararg xy: Int) {
            val line = Path()
            line.moveTo(xy[0].toFloat(),xy[1].toFloat())
            for (i in 2 until xy.size step 2) line.lineTo(xy[i].toFloat(), xy[i+1].toFloat())
            canvas.drawPath(line, p)
        }
        fun box(x: Int, y: Int, w: Int, h: Int, radius: Float = 2f) =
            canvas.drawRoundRect(x.toFloat(),y.toFloat(),x+w.toFloat(),y+h.toFloat(),radius,radius,p)
        when (kind) {
            "send" -> { path(5,11,12,4,19,11);path(12,4,12,21) }
            "conversation" -> { box(2,3,20,15,4f); path(6,18,6,22,11,18) }
            "overview" -> for (x in listOf(3,13)) for (y in listOf(3,13)) box(x,y,7,7,1.5f)
            "settings" -> {
                canvas.drawCircle(12f,12f,3.2f,p)
                val border = Path()
                for (i in 0 until 32) {
                    val a = i * Math.PI / 16
                    val r = if (i % 4 in 1..2) 10.3 else 8.0
                    val x = 12f+(r*cos(a)).toFloat()
                    val y = 12f+(r*sin(a)).toFloat()
                    if (i==0) border.moveTo(x,y) else border.lineTo(x,y)
                }
                border.close()
                canvas.drawPath(border,p)
            }
            "folder" -> { p.style = Paint.Style.FILL; box(1,6,22,14); path(1,9,1,4,10,4,14,9) }
            "up" -> path(6,15,12,9,18,15)
            "down" -> path(6,9,12,15,18,9)
            "right" -> path(9,5,16,12,9,19)
            "left" -> path(15,5,8,12,15,19)
            "back" -> { path(10,4,2,12,10,20); path(2,12,22,12) }
            "computer" -> { box(2,3,20,14); path(12,17,12,21);path(6,21,18,21) }
            "qr" -> { box(2,2,8,8,1f);box(14,2,8,8,1f);box(2,14,8,8,1f);path(14,14,18,14,18,18,22,18,22,22);path(14,19,14,22,17,22) }
            "need" -> { box(4,5,16,17);box(9,2,6,5);path(8,14,11,17,16,11) }
            "working", "refresh" -> {
                canvas.drawArc(3f,3f,21f,21f,132f,175f,false,p)
                canvas.drawArc(3f,3f,21f,21f,312f,175f,false,p)
                path(12,5,18,5,18,0);path(12,19,6,19,6,24)
            }
            "done" -> {canvas.drawCircle(12f,12f,9.5f,p); path(8,12,11,15,16,9)}
            "info" -> {
                canvas.drawCircle(12f,12f,9.5f,p)
                path(12,11,12,17)
                canvas.drawPoint(12f,7f,p)
            }
            "appearance" -> { canvas.drawCircle(12f,12f,9.5f,p); p.style=Paint.Style.FILL; canvas.drawArc(5f,5f,19f,19f,90f,180f,true,p) }
            "search" -> { canvas.drawCircle(10.5f,10.5f,7f,p); path(16,16,21,21) }
            "link" -> {
                canvas.rotate(45f,12f,12f)
                box(8,1,8,10,4f);box(8,13,8,10,4f);path(12,8,12,16)
            }
        }
        canvas.restore()
    }
}

// Two pill tabs and a round settings lobe share a single Bézier outline.
// The leading edge moves first; the tail catches up at the destination.
internal class LiquidBar(context: Context, private val palette: Palette) : FrameLayout(context) {
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val outlinePath = Path()
    private var old = 0
    private var selected = 0
    private var progress = 1f
    private var animation: ValueAnimator? = null

    init { setWillNotDraw(false) }

    fun select(tab: Int, animated: Boolean) {
        if (tab == selected) return
        animation?.cancel()
        old = selected
        selected = tab
        if (!animated || !ValueAnimator.areAnimatorsEnabled()) {
            progress = 1f
            invalidate()
            return
        }
        animation = ValueAnimator.ofFloat(0f,1f).apply {
            duration = 340
            interpolator = PathInterpolator(.25f, .05f, .15f, 1f)
            addUpdateListener { progress = it.animatedValue as Float; invalidate() }
            start()
        }
    }

    override fun onDraw(c: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        val center = h/2
        val r = min(h/2-2f,w*.116f)
        val main = r*.84f
        val x = w-r-2f
        val neck = x - r
        val glow = sin(Math.PI * progress).toFloat()
        val slope = (.58f + .13f * glow) * r
        val top = center-main
        val bottom = center+main
        outlinePath.apply {
            reset()
            moveTo(main+2f,top)
            lineTo(neck-.72f*r,top)
            cubicTo(neck-.32f*r,top,neck-.24f*r,center-slope,neck,center-slope)
            cubicTo(neck+.25f*r,center-slope,x-.53f*r,center-r,x,center-r)
            cubicTo(x+1.33f*r,center-r,x+1.33f*r,center+r,x,center+r)
            cubicTo(x-.53f*r,center+r,neck+.25f*r,center+slope,neck,center+slope)
            cubicTo(neck-.24f*r,center+slope,neck-.32f*r,bottom,neck-.72f*r,bottom)
            lineTo(main+2f,bottom)
            arcTo(2f,top,2f+2*main,bottom,90f,180f,false)
            close()
        }
        paint.style = Paint.Style.FILL
        paint.color = palette.surface
        c.drawPath(outlinePath,paint)
        paint.style = Paint.Style.STROKE; paint.color=palette.edge; paint.strokeWidth=context.dp(1).toFloat()
        c.drawPath(outlinePath,paint)
        paint.style=Paint.Style.FILL
        fun middle(i:Int) = if (i==2) x else neck*(i+.5f)/2f
        fun halfWidth(i:Int) = if(i==2) r*.82f else neck/4-r*.21f
        fun halfHeight(i:Int) = if(i==2) r*.82f else main*.71f
        val a = middle(old)
        val b = middle(selected)
        val delta = b - a
        val mid = a + progress*delta
        val wide = halfWidth(old)*(1-progress)+halfWidth(selected)*progress+abs(delta)*.15f*glow
        val high = (halfHeight(old)*(1-progress)+halfHeight(selected)*progress)*(1-.14f*glow)
        c.save()
        c.clipPath(outlinePath)
        paint.color=palette.action
        c.drawRoundRect(mid-wide,center-high,mid+wide,center+high,high,high,paint)
        c.restore()
    }

    override fun onDetachedFromWindow() {
        animation?.cancel()
        super.onDetachedFromWindow()
    }
}

internal class CampView(
    context: Context, private val landscape: Bitmap, private val frames: Bitmap,
    private val agent: Agent, private val state: String, private val motion: Boolean, val move: (Int)->Unit
) : View(context) {
    private val ink = Paint().apply { isFilterBitmap = false }
    private val rows = mapOf("codex" to 0,"claude-code" to 1,"claude" to 1,"pi" to 2,
        "opencode" to 3,"antigravity" to 4)
    private var startX = 0f
    private var startY = 0f
    private var tapped = 0L
    private val tick = Runnable { invalidate() }
    init {
        isClickable = true
        contentDescription = agent.name + "，左右滑动切换"
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN -> { startX = event.x; startY = event.y }
            MotionEvent.ACTION_MOVE -> if (abs(event.x-startX) > context.dp(10) &&
                abs(event.x-startX) > abs(event.y-startY)) parent.requestDisallowInterceptTouchEvent(true)
            MotionEvent.ACTION_UP -> {
                val delta=event.x-startX
                if (abs(delta) > context.dp(36)) move(if(delta<0) 1 else -1)
                else performClick()
            }
        }
        return true
    }

    override fun performClick(): Boolean {
        super.performClick()
        tapped = SystemClock.uptimeMillis()
        invalidate()
        return true
    }

    override fun onDraw(c: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        val scale = max(w/landscape.width,h/landscape.height)
        val dx = (w-landscape.width*scale)*.5f
        val dy = (h-landscape.height*scale)*.5f
        c.drawBitmap(landscape,null,RectF(dx,dy,w-dx,h-dy),ink)
        removeCallbacks(tick)
        val time = SystemClock.uptimeMillis()
        val live = motion && ValueAnimator.areAnimatorsEnabled() && isShown && hasWindowFocus() && getLocalVisibleRect(Rect())
        var pose = 0
        var jump = 0f
        if (live) {
            val delay = when {
                time-tapped < 450 -> {
                    pose=2; jump=sin(Math.PI*(time-tapped)/450).toFloat()*h*.09f; 40L
                }
                state=="need" -> { pose=if(time/550%2==0L) 2 else 0; 550L }
                state=="working" -> { pose=3+(time/280%2).toInt(); 280L }
                time%4200 < 150 -> { pose=1; 150L }
                else -> 4200 - time%4200
            }
            postDelayed(tick,delay)
        }
        val row = rows[agent.id] ?: 0
        val side = floor(h*.43f/28f)*28f
        val center = w*.5f
        val bottom = h*.845f - jump
        val source = Rect(pose*28,row*28,pose*28+28,row*28+28)
        c.drawBitmap(frames,source,RectF(center-side/2,bottom-side,center+side/2,bottom),ink)
        if (state.isNotEmpty()) {
            val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
                color = when(state) { "need" -> 0xffffc971.toInt(); "working" -> Color.WHITE; else -> 0xff84e3bc.toInt() }
                textSize = h*.07f; textAlign = Paint.Align.CENTER; typeface=Typeface.DEFAULT_BOLD
            }
            val x = center+side*.4f
            val y = bottom-side*.96f
            c.drawRoundRect(x-.057f*h,y-.05f*h,x+.057f*h,y+.05f*h,h*.025f,h*.025f,paint)
            paint.color=0xff1e2342.toInt()
            c.drawText(when(state) { "need" -> "!"; "working" -> "…"; else -> "✓" },x,y+.025f*h,paint)
        }
    }

    override fun onWindowFocusChanged(hasWindowFocus: Boolean) {
        super.onWindowFocusChanged(hasWindowFocus)
        if(hasWindowFocus) invalidate() else removeCallbacks(tick)
    }
    override fun onDetachedFromWindow() {
        removeCallbacks(tick)
        super.onDetachedFromWindow()
    }
}
