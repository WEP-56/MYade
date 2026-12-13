@file:Suppress("DEPRECATION")

package dev.myade.app

import android.Manifest
import android.app.Activity
import android.app.AlertDialog
import android.content.Context
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.*
import android.graphics.drawable.*
import android.os.Bundle
import android.text.*
import android.view.*
import android.widget.*
import android.view.ViewGroup.LayoutParams.MATCH_PARENT as FILL
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT as WRAP

class MainActivity : Activity() {
    private val prefs by lazy { getSharedPreferences("appearance", Context.MODE_PRIVATE) }
    private lateinit var palette: Palette
    private lateinit var link: ConnectionState
    private lateinit var base: FrameLayout
    private lateinit var scroll: ScrollView
    private lateinit var body: LinearLayout
    private lateinit var bar: LiquidBar
    private lateinit var header: LinearLayout
    private lateinit var footer: LinearLayout
    private var consent: AlertDialog? = null
    private var scanner: Scanner? = null
    private var scanDialog: AlertDialog? = null
    private var manual: AlertDialog? = null
    private val frames by lazy { bitmap("campers.png") }
    private val scene by lazy { bitmap(if(palette.dark) "dusk.png" else "dawn.png") }
    private var tab = 0
    private var agentID = ""
    private val openProjects = mutableSetOf<String>()
    private val openStates = mutableSetOf("need")
    private var initialized = false
    private var query = ""
    private var reduced = false
    private var lastDetail = ""
    private var previousScroll = 0
    private var attached = false
    private val pages = listOf("对话", "看板", "设置")

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        tab = savedInstanceState?.getInt("tab") ?: 0
        agentID = savedInstanceState?.getString("agent").orEmpty()
        reduced = prefs.getBoolean("reduced",false)
        palette = Palette(when (prefs.getInt("mode",0)) {
            0 -> resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
            1 -> true
            else -> false
        })
        if (!palette.dark) setTheme(android.R.style.Theme_Material_Light_NoActionBar)
        link = lastNonConfigurationInstance as? ConnectionState ?: ConnectionState(this)
        link.listener = { if (attached) render() }
        base = FrameLayout(this).apply { setBackgroundColor(palette.base) }
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_LAYOUT_STABLE or
            View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN or View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION or
            if (palette.dark) 0 else (View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR or View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR)
        base.setOnApplyWindowInsetsListener { _, i ->
            base.setPadding(i.systemWindowInsetLeft,i.systemWindowInsetTop,i.systemWindowInsetRight,i.systemWindowInsetBottom)
            i
        }
        body = column().apply { setPadding(dp(16),dp(12),dp(16),dp(126)) }
        scroll = ScrollView(this).apply {
            isVerticalScrollBarEnabled = false
            addView(body, FrameLayout.LayoutParams(FILL,WRAP))
        }
        header = column()
        footer = column()
        base.addView(column().apply {
            put(header)
            put(scroll,FILL,0,0,1f)
            put(footer)
        },FrameLayout.LayoutParams(FILL,FILL))
        bar = LiquidBar(this,palette)
        base.addView(bar,FrameLayout.LayoutParams(FILL,dp(84),Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL).apply {
            setMargins(dp(14),0,dp(14),dp(12))
        })
        base.addOnLayoutChangeListener { _,l,_,r,_,ol,_,or,_ ->
            if (r-l != or-ol) {
                val w = (r-l-base.paddingLeft-base.paddingRight-dp(28)).coerceAtMost(dp(474))
                if (w > 0) bar.layoutParams = (bar.layoutParams as FrameLayout.LayoutParams).apply { width=w }
            }
        }
        setContentView(base)
    }

    override fun onRetainNonConfigurationInstance(): Any = link

    override fun onStart() {
        super.onStart()
        attached = true
        render()
        link.resume()
    }

    override fun onStop() {
        attached = false
        scanDialog?.dismiss()
        manual?.dismiss()
        consent?.dismiss()
        header.removeAllViews()
        footer.removeAllViews()
        link.pause()
        if (lastDetail.isNotBlank()) body.removeAllViews()
        super.onStop()
    }

    override fun onDestroy() {
        link.listener = null
        if (!isChangingConfigurations) link.dispose()
        super.onDestroy()
    }

    override fun onSaveInstanceState(out: Bundle) {
        super.onSaveInstanceState(out)
        out.putInt("tab",tab)
        out.putString("agent",agentID)
    }

    override fun onBackPressed() {
        when {
            link.detail != null -> { link.leaveChat(); render() }
            link.check.isNotEmpty() -> link.cancelPair()
            query.isNotEmpty() && tab == 0 -> { query=""; render() }
            tab != 0 -> switch(0)
            else -> super.onBackPressed()
        }
    }

    private fun bitmap(file: String): Bitmap = assets.open(file).use { BitmapFactory.decodeStream(it)!! }

    private fun column() = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
    private fun row() = LinearLayout(this).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
    }
    private fun rounded(color:Int, radius:Int=16, border:Boolean=false) = GradientDrawable().apply {
        setColor(color)
        cornerRadius = dp(radius).toFloat()
        if (border) setStroke(dp(1),palette.edge)
    }
    private fun LinearLayout.put(child:View, w:Int=FILL, h:Int=WRAP, gap:Int=0, weight:Float=0f) {
        addView(child, LinearLayout.LayoutParams(w,h,weight).apply { topMargin=dp(gap) })
    }
    private fun label(value:String, size:Int=15, ink:Int=palette.text, bold:Boolean=false) =
        TextView(this).apply {
            text = value
            textSize=size.toFloat()
            setTextColor(ink)
            if (bold) typeface=Typeface.DEFAULT_BOLD
            includeFontPadding=false
            setLineSpacing(dp(3).toFloat(),1f)
        }
    private fun TextView.one() = apply {
        maxLines=1
        ellipsize=TextUtils.TruncateAt.END
    }
    private fun View.action(title:String?=null, block:()->Unit) {
        if (title != null) contentDescription=title
        isFocusable=true
        setOnClickListener { block() }
        foreground=RippleDrawable(android.content.res.ColorStateList.valueOf(0x337791ff),null,rounded(Color.WHITE,14))
    }
    private fun icon(kind:String, ink:Int=palette.text) = Glyph(this,kind,ink)
    private fun iconButton(kind:String, title:String, f:()->Unit) = FrameLayout(this).apply {
        background=rounded(palette.raised,24)
        addView(icon(kind), FrameLayout.LayoutParams(dp(21),dp(21),Gravity.CENTER))
        action(title,f)
    }
    private fun button(title:String, primary:Boolean=true, f:()->Unit) =
        label(title,15,if(primary) Color.WHITE else palette.blue,true).apply {
            background=rounded(if(primary) palette.action else palette.raised,14)
            gravity=Gravity.CENTER
            minimumHeight=dp(50)
            setPadding(dp(8),dp(12),dp(8),dp(12))
            action(block=f)
        }
    private fun card() = column().apply {
        background=rounded(palette.surface,18,true)
        setPadding(dp(10),dp(4),dp(10),dp(4))
    }
    private fun note(text:String) = label(text,14,palette.soft).apply {
        setPadding(dp(6),dp(8),dp(6),dp(8))
    }

    private fun switch(which:Int) {
        if (tab == which) { scroll.smoothScrollTo(0,0); return }
        tab=which; scroll.scrollTo(0,0)
        render(true)
    }
    private fun navigation(animated:Boolean) {
        bar.removeAllViews()
        bar.select(tab,animated && !reduced)
        val buttons = row()
        for ((i,kind) in listOf("conversation","overview","settings").withIndex()) {
            val ink = if (i == tab) Color.WHITE else palette.text
            val item = if (i==2) column() else row()
            item.gravity=Gravity.CENTER
            item.put(icon(kind,ink),dp(22),dp(22))
            val text = label(pages[i],if(i==2) 12 else 16,ink,i==tab)
            text.setPadding(if(i==2) 0 else dp(9),0,0,0)
            item.put(text,WRAP,WRAP,if(i==2) 2 else 0)
            item.action(pages[i]) { switch(i) }
            item.isSelected = i==tab
            buttons.put(item,0,dp(62),0,if(i==2) .60f else 1f)
        }
        bar.addView(buttons,FrameLayout.LayoutParams(FILL,WRAP,Gravity.CENTER))
    }

    private fun render(animated:Boolean=false) {
        val detail = link.detail
        consent?.dismiss()
        header.removeAllViews()
        footer.removeAllViews()
        val closing = lastDetail.isNotEmpty() && detail == null
        if (closing) {
            val manager = getSystemService(INPUT_METHOD_SERVICE) as android.view.inputmethod.InputMethodManager
            manager.hideSoftInputFromWindow(base.windowToken,0)
        }
        if (lastDetail.isBlank() && detail != null) previousScroll=scroll.scrollY
        val target = if(closing) previousScroll else scroll.scrollY
        lastDetail = detail?.id.orEmpty()
        body.removeAllViews()
        body.setPadding(dp(16),dp(12),dp(16),dp(if(detail==null) 126 else 14))
        bar.visibility=if (detail==null) View.VISIBLE else View.GONE
        if (detail != null) {
            renderChat(detail)
            scroll.post {
                if (link.detail?.id == detail.id) {
                    val pending = body.findViewWithTag<View>("pending")
                    scroll.scrollTo(0, pending?.let { it.top-dp(12) } ?: body.height)
                }
            }
            return
        }
        navigation(animated)
        val title = row().apply {
            setPadding(dp(6),0,dp(4),0)
            put(label(pages[tab],29,palette.text,true),0,WRAP,0,1f)
            if (tab==0 && link.snapshot != null) {
                put(iconButton("search","搜索会话标题") { search() },dp(42),dp(42))
            }
            if (tab != 2 && link.session != null) {
                put(View(context),dp(8),1)
                put(iconButton("refresh","刷新") { link.refresh(true) },dp(42),dp(42))
            }
        }
        body.put(title,FILL,dp(62))
        if (link.check.isNotEmpty()) {
            val wait = card().apply {
                setPadding(dp(18),dp(24),dp(18),dp(18))
                put(label("请在电脑上确认连接",20,palette.text,true))
                put(note("核对两端显示的数字，一致后在电脑上允许连接。无需再次输入。"),gap=10)
                put(label(link.check.chunked(3).joinToString("  "),36,palette.blue,true).apply {
                    gravity = Gravity.CENTER; letterSpacing=.10f
                },gap=16)
                put(button("取消配对",false) { link.cancelPair() },gap=26)
            }
            body.put(wait,gap=24)
        } else {
            if (link.notice.isNotBlank()) body.put(note(link.notice),gap=4)
            if (tab==2) settings()
            else if (!link.connected) {
                if (tab == 1) hero(null,"")
                connectSection()
            } else if (link.snapshot == null) {
                body.put(note(if(link.syncing) "正在同步桌面端…" else "尚未获取数据，请点击刷新"),gap=16)
            } else if (tab==0) projects(link.snapshot!!) else overview(link.snapshot!!)
        }
        scroll.post { if(link.detail==null) scroll.scrollTo(0,target) }
    }

    private fun connectSection() {
        val current = link.session
        body.put(card().apply {
            setPadding(dp(18),dp(22),dp(18),dp(18))
            put(icon("computer",palette.blue),dp(34),dp(34))
            put(label(if (current==null) "连接你的电脑" else current.desktop,21,palette.text,true),gap=16)
            if (current==null) {
                put(note("手机和电脑连接同一局域网，在电脑左下角点「连接你的手机」，扫码或输入授权码。"),gap=5)
                if (link.ready) {
                    put(button("扫描二维码") { requestScan() },gap=12)
                    put(button("输入授权码",false) { enterCode() },gap=10)
                } else put(note("正在检查本机连接…"))
            } else {
                put(note("等待电脑上线  ·  ${current.ip}"),gap=4)
                put(button("重试") { link.refresh(true) },gap=10)
                put(button("退出连接",false) { exit() },gap=8)
            }
        },gap=14)
    }

    private fun entry(kind:String,name:String,value:String="",ink:Int=palette.soft, tap:(()->Unit)?=null) = row().apply {
        setPadding(dp(10),dp(12),dp(10),dp(12))
        minimumHeight=dp(58)
        put(icon(kind),dp(22),dp(22))
        put(label(name,16,palette.text,true).one().apply { setPadding(dp(14),0,dp(4),0) },0,WRAP,0,1f)
        if(value.isNotEmpty()) put(label(value,13,ink).one(),WRAP)
        if(tap!=null) {
            put(icon("right",palette.soft),dp(17),dp(17))
            action(block=tap)
        }
    }
    private fun divider() = View(this).apply { setBackgroundColor(palette.edge) }

    private fun settings() {
        val c = link.session
        body.put(note("连接"),gap=6)
        if (c == null || !link.connected) connectSection()
        else {
            body.put(card().apply {
                put(entry("computer",c.desktop,"●  已连接",palette.good))
                put(divider(),FILL,dp(1))
                put(entry("link","连接设置",if(c.remembered) "已记住" else "仅本次") {
                    AlertDialog.Builder(this@MainActivity).setTitle(c.desktop)
                        .setMessage("${c.ip}  ·  Windows ${c.version}\n\n续聊：${if (c.sendEnabled) "已允许" else "未允许"}\n审批与回答：${if(c.resolveEnabled) "已允许" else "未允许"}\n\n授权与撤销由电脑「设置 → 连接」管理。")
                        .setPositiveButton("完成",null).setNegativeButton("退出连接") { _,_->exit() }.show()
                })
            })
        }
        body.put(note("外观"),gap=20)
        val mode = prefs.getInt("mode",0)
        val names=arrayOf("跟随系统","深色","浅色")
        body.put(card().apply {
            put(entry("appearance","主题",names[mode]) {
                AlertDialog.Builder(this@MainActivity).setTitle("外观").setSingleChoiceItems(names,mode) { dlg,i ->
                    prefs.edit().putInt("mode",i).apply()
                    dlg.dismiss(); recreate()
                }.show()
            })
            put(divider(),FILL,dp(1))
            val compact=entry("overview","减少动态效果")
            val toggle = Switch(this@MainActivity).apply {
                isChecked=reduced
                contentDescription="减少动态效果"
                setOnCheckedChangeListener { _,b ->
                    reduced=b
                    prefs.edit().putBoolean("reduced",b).apply()
                }
            }
            compact.put(toggle,WRAP,WRAP)
            compact.action { toggle.toggle() }
            put(compact)
        })
        if (link.connected) {
            body.put(entry("refresh","与桌面端同步", if(link.syncing) "同步中…" else "") {
                link.refresh(true)
            },gap=14)
        }
        body.put(card().apply {
            put(entry("info","关于",installedVersion()) {
                startActivity(android.content.Intent(this@MainActivity, AboutActivity::class.java))
            })
        },gap=16)
    }

    private fun exit() {
        AlertDialog.Builder(this).setTitle("退出连接？")
            .setMessage("退出后不会自动重连，下次需要重新配对。")
            .setNegativeButton("取消",null)
            .setPositiveButton("退出连接") { _,_->link.disconnect() }.show()
    }

    private fun requestScan() {
        if (checkSelfPermission(Manifest.permission.CAMERA)==PackageManager.PERMISSION_GRANTED) scan()
        else requestPermissions(arrayOf(Manifest.permission.CAMERA),42)
    }
    override fun onRequestPermissionsResult(code:Int, permissions:Array<out String>, results:IntArray) {
        super.onRequestPermissionsResult(code,permissions,results)
        if (code!=42 || isFinishing) return
        if (results.firstOrNull()==PackageManager.PERMISSION_GRANTED) scan()
        else enterCode("未获得相机权限，可直接输入授权码。")
    }
    private fun scan() {
        if (scanner!=null) return
        val finder=Scanner(this) { text ->
            scanDialog?.dismiss()
            val parsed = text?.let { runCatching { PairCode.parse(it,true) }.getOrNull() }
            if (parsed==null) enterCode(if(text==null) "无法使用相机，请输入授权码。" else "这不是 MYade 配对码，请重试或手动输入。")
            else link.pair(parsed)
        }
        scanner=finder
        val box=FrameLayout(this)
        box.addView(finder,FrameLayout.LayoutParams(FILL,(resources.displayMetrics.heightPixels*.45f).toInt()))
        val dialog=AlertDialog.Builder(this).setTitle("扫描电脑上的二维码").setView(box)
            .setNegativeButton("取消",null)
            .setPositiveButton("输入授权码") { _,_-> enterCode() }.create()
        scanDialog=dialog
        dialog.setOnDismissListener {
            finder.release()
            if (scanner===finder) { scanner=null; scanDialog=null }
        }
        dialog.show()
    }
    private fun enterCode(hint:String="输入电脑上显示的 24 位授权码，区分大小写。") {
        val edit = EditText(this).apply {
            isSingleLine = true
            isSaveEnabled = false
            importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
            inputType=InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
            imeOptions = android.view.inputmethod.EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING
            filters = arrayOf(InputFilter.LengthFilter(64))
            textSize=15f; typeface=Typeface.MONOSPACE
        }
        val dlg=AlertDialog.Builder(this).setTitle("输入授权码").setMessage(hint)
            .setView(column().apply { setPadding(dp(22),dp(6),dp(22),0); put(edit) }).setNegativeButton("取消",null).setPositiveButton("连接",null).create()
        dlg.window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        dlg.show()
        manual=dlg
        dlg.setOnDismissListener { edit.text.clear(); manual=null }
        dlg.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener {
            val parsed=runCatching { PairCode.parse(edit.text.toString()) }.getOrNull()
            if (parsed==null) edit.error="请检查 24 位授权码和大小写"
            else { dlg.dismiss(); link.pair(parsed) }
        }
    }

    private fun search() {
        val edit=EditText(this).apply { isSingleLine=true; setText(query); hint="项目或会话标题" }
        AlertDialog.Builder(this).setTitle("搜索").setView(column().apply { setPadding(dp(20),0,dp(20),0); put(edit) })
            .setPositiveButton("查找") { _,_-> query=edit.text.toString().trim(); render() }
            .setNegativeButton("取消",null).show()
    }

    private fun projects(model:Snapshot) {
        if (!initialized && model.projects.isNotEmpty()) {
            openProjects.add(model.projects.first().id)
            initialized=true
        }
        if (query.isNotEmpty()) body.put(button("清除筛选  ·  $query",false) { query=""; render() },gap=8)
        var count=0
        val byProject=model.chats.groupBy { it.project }
        for(project in model.projects) {
            val chats = byProject[project.id].orEmpty().filter { query.isEmpty() ||
                it.title.contains(query,true) || project.name.contains(query,true) }
            if (query.isNotEmpty() && chats.isEmpty() && !project.name.contains(query,true)) continue
            count++
            val expanded=project.id in openProjects || query.isNotEmpty()
            val box=card()
            box.put(expander("folder",project.name,expanded) {
                if (query.isNotEmpty()) query=""
                if(expanded) openProjects.remove(project.id) else openProjects.add(project.id)
                render()
            })
            if(expanded) {
                chats.forEach { box.put(chatRow(it,model)) }
                if(chats.isEmpty()) box.put(note("暂无会话"))
            }
            body.put(box,gap=12)
        }
        if(count==0) body.put(note(if(query.isNotEmpty()) "没有匹配的会话" else "电脑上暂无项目"),gap=20)
    }

    private fun expander(kind:String, title:String, expanded:Boolean, onTap:()->Unit) = row().apply {
        minimumHeight=dp(54)
        setPadding(dp(7),dp(8),dp(6),dp(8))
        put(icon(kind,if (kind=="folder") palette.blue else palette.text),dp(23),dp(23))
        put(label(title,17,palette.text,true).one().apply { setPadding(dp(12),0,dp(6),0) },0,WRAP,0,1f)
        put(icon(if(expanded) "down" else "right"),dp(17),dp(17))
        action(title+if(expanded) "，收起" else "，展开",onTap)
    }

    private fun chatRow(chat:Chat,model:Snapshot) = row().apply {
        setPadding(dp(8),dp(8),dp(10),dp(8))
        minimumHeight=dp(66)
        if(chat.state=="need") background=rounded(palette.raised,12)
        val inBoard = tab == 1
        val agent=model.agents.firstOrNull { it.id==chat.agent }?.name ?: chat.agent
        val sprite = when(chat.agent) {
            "claude","claude-code" -> 1; "pi" -> 2; "opencode" -> 3; "antigravity" -> 4; else -> 0
        }
        val avatar = ImageView(context).apply {
            setImageBitmap(Bitmap.createBitmap(frames,0,sprite*28,28,28))
            setPadding(dp(6),dp(6),dp(6),dp(6))
            background=rounded(palette.base,24)
        }
        if (!inBoard) put(avatar,dp(39),dp(39))
        else put(View(context).apply { background=rounded(when(chat.state) {
            "need" -> palette.warn; "working" -> palette.blue; else -> palette.good
        }, 2) },dp(3),dp(30))
        val description = chat.badge.ifBlank { when(chat.state) {
            "need" -> "需要你"; "working" -> "工作中"; "done" -> "已完成"; else -> "空闲"
        }}
        put(column().apply {
            setPadding(dp(12),0,dp(8),0)
            put(label(chat.title,15,palette.text,true).one())
            val origin = if (inBoard) model.projects.firstOrNull { it.id == chat.project }?.name ?: agent else agent
            put(label(listOf(origin,chat.stamp,description).filter { it.isNotBlank() }.joinToString(" · "),12,palette.soft).one(),gap=5)
        },0,WRAP,0,1f)
        if (inBoard) put(icon("right",palette.soft),dp(17),dp(17))
        else if (chat.state=="done") put(icon("done",palette.soft),dp(16),dp(16))
        else {
            val dot=View(context).apply { background=rounded(when (chat.state) {
                "need" -> palette.warn; "working" -> palette.blue; else -> palette.soft
            },9) }
            put(dot,dp(8),dp(8))
        }
        action { link.open(chat) }
    }

    private fun overview(model: Snapshot) {
        val current = model.agents.firstOrNull { it.id==agentID } ?: model.agents.firstOrNull()
        if (current==null) {
            hero(null,"")
            body.put(note("请先在电脑启用 Agent"))
            return
        }
        agentID=current.id
        val groups = listOf("need" to "需要你","working" to "工作中","done" to "已完成")
        val chats=model.chats.filter { it.agent==current.id }
        val state=groups.firstOrNull { group -> chats.any { it.state==group.first } }?.first.orEmpty()
        hero(current,state)
        val dots=row().apply { gravity=Gravity.CENTER }
        model.agents.forEach { agent ->
            val selected = agent.id==current.id
            val dot=View(this).apply { background=rounded(if(selected) palette.blue else palette.soft,8) }
            val size=dp(if(selected) 9 else 6)
            dots.addView(dot,LinearLayout.LayoutParams(size,size).apply { setMargins(dp(6),0,dp(6),0) })
        }
        body.put(dots,FILL,dp(28))
        for((key,title) in groups) {
            val matching=chats.filter { it.state==key }
            val expanded=key in openStates
            body.put(card().apply {
                put(expander(key,"$title  ${matching.size}",expanded) {
                    if(expanded) openStates.remove(key) else openStates.add(key)
                    render()
                })
                if(expanded) {
                    if (matching.isEmpty()) put(note("暂无任务"))
                    matching.forEach { put(chatRow(it,model)) }
                }
            },gap=10)
        }
    }

    private fun hero(agent:Agent?,state:String) {
        val panel=FrameLayout(this).apply {
            background=rounded(palette.surface,22)
            clipToOutline=true
        }
        val agents=link.snapshot?.agents.orEmpty()
        fun move(delta:Int) {
            if(agents.size<2) return
            val index=agents.indexOfFirst { it.id==agentID }
            agentID=agents[(index+delta+agents.size)%agents.size].id
            render()
        }
        if (agent!=null) {
            panel.addView(CampView(this,scene,frames,agent,state,!reduced,::move),FrameLayout.LayoutParams(FILL,FILL))
            if (agents.size>1) for (dir in listOf(-1,1)) {
                val arrow=FrameLayout(this).apply {
                    background=rounded(0x95212842.toInt(),26)
                    addView(icon(if(dir<0) "left" else "right",Color.WHITE),
                        FrameLayout.LayoutParams(dp(21),dp(21),Gravity.CENTER))
                    action(if(dir<0) "上一位 Agent" else "下一位 Agent") { move(dir) }
                }
                panel.addView(arrow,FrameLayout.LayoutParams(dp(44),dp(44),
                    Gravity.CENTER_VERTICAL or if(dir<0) Gravity.START else Gravity.END).apply {
                    setMargins(dp(9),0,dp(9),0)
                })
            }
        } else panel.addView(ImageView(this).apply {
            setImageBitmap(scene)
            scaleType=ImageView.ScaleType.CENTER_CROP
        },FrameLayout.LayoutParams(FILL,FILL))
        val tag=label(agent?.name ?: if(link.connected) "暂无 Agent" else "未连接",14,Color.WHITE,true).apply {
            background=rounded(0xc0191d2e.toInt(),22)
            setPadding(dp(20),dp(6),dp(20),dp(6))
            gravity=Gravity.CENTER
        }
        panel.addView(tag, FrameLayout.LayoutParams(WRAP,WRAP,Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL).apply { bottomMargin=dp(9) })
        body.put(panel,FILL,(resources.displayMetrics.widthPixels*.56f).toInt().coerceIn(dp(184),dp(264)),6)
    }

    private fun renderChat(chat: Chat) {
        val model = link.snapshot
        val agent = model?.agents?.firstOrNull { it.id == chat.agent }?.name ?: chat.agent
        val project = model?.projects?.firstOrNull { it.id == chat.project }?.name.orEmpty()
        val host = link.session ?: return
        val target = "${host.desktop} · $project · $agent"
        val data = link.thread
        val posting = link.submitting || link.syncing
        header.put(row().apply {
            setPadding(dp(14),0,dp(14),0)
            put(iconButton("back","返回") { link.leaveChat(); render() },dp(40),dp(40))
            put(column().apply {
                setPadding(dp(12),0,dp(8),0)
                put(label(chat.title,18,palette.text,true).one())
                put(label("$project · $agent",13,palette.soft).one(),gap=4)
            },0,WRAP,0,1f)
            put(iconButton("refresh","刷新对话") { if (!posting) link.open(chat) }.apply {
                alpha = if (posting) .5f else 1f
            },dp(40),dp(40))
        },FILL,dp(66))
        header.put(divider(),FILL,dp(1))
        if(link.detailError.isNotEmpty()) body.put(note(link.detailError),gap=18)
        else if(data == null && link.syncing) body.put(note("正在读取对话…"),gap=18)
        else if(data != null) {
            if(data.messages.isEmpty()) body.put(note("暂无文字消息"),gap=18)
            data.messages.forEach { message ->
                val mine=message.role=="user"
                val cell=column().apply {
                    gravity=if(mine) Gravity.END else Gravity.START
                    setPadding(if(mine) dp(40) else 0,0,if(mine) 0 else dp(22),0)
                    if(!mine) put(label(agent,13,palette.blue,true))
                    put(label(message.text,16,if(mine) Color.WHITE else palette.text).apply {
                        background=rounded(if(mine) palette.action else palette.surface,17)
                        setPadding(dp(15),dp(13),dp(15),dp(13))
                        setTextIsSelectable(true)
                    },WRAP,WRAP,6)
                }
                body.put(cell,gap=16)
            }
            if (host.resolveEnabled) data.pending.forEachIndexed { index, pending ->
                body.put(actionCard(chat,pending,target,posting).apply {
                    if (index==0) tag="pending"
                },gap=20)
            }
        }
        footer.setPadding(dp(14),dp(6),dp(14),dp(10))
        if (link.receipt.isNotBlank()) footer.put(note(link.receipt))
        when {
            data == null -> if (!link.syncing) footer.put(button("刷新会话",false) { link.open(chat) })
            data.pending.isNotEmpty() -> Unit
            !host.sendEnabled -> footer.put(note(if(chat.state=="need" && !host.resolveEnabled)
                "请在电脑处理请求，或在「设置 → 连接」允许此手机审批与回答。"
                else "只读 · 在电脑「设置 → 连接」允许此手机续聊"))
            !data.sendReady -> footer.put(note(if (data.sendReason.isNotBlank()) data.sendReason
                else if (!host.resolveEnabled && chat.state=="need")
                "请在电脑处理请求，或开启手机审批与回答。" else "会话暂不能续聊，等待电脑更新…"))
            else -> footer.put(composer(chat,agent,posting))
        }
    }

    private fun input(initial: String, help: String, onEdit: (String) -> Unit) = EditText(this).apply {
        setText(initial)
        setSelection(initial.length)
        background=null
        setTextColor(palette.text)
        setHintTextColor(palette.soft)
        hint=help
        textSize=16f
        maxLines=5
        minHeight=dp(48)
        gravity=Gravity.CENTER_VERTICAL
        setPadding(dp(10),dp(10),dp(10),dp(10))
        isSaveEnabled=false
        importantForAutofill=View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
        inputType=InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_MULTI_LINE
        imeOptions=android.view.inputmethod.EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING or
            android.view.inputmethod.EditorInfo.IME_FLAG_NO_ENTER_ACTION
        addTextChangedListener(object: TextWatcher {
            override fun afterTextChanged(edit: Editable?) = onEdit(edit?.toString().orEmpty())
            override fun beforeTextChanged(s:CharSequence?, start:Int, count:Int, after:Int) {}
            override fun onTextChanged(s:CharSequence?, start:Int, before:Int, count:Int) {}
        })
    }

    private fun composer(chat: Chat, agent: String, posting: Boolean) = row().apply {
        background=rounded(palette.surface,24,true)
        setPadding(dp(7),dp(6),dp(7),dp(6))
        val send=FrameLayout(context).apply {
            background=rounded(palette.action,24)
            addView(icon("send",Color.WHITE),FrameLayout.LayoutParams(dp(22),dp(22),Gravity.CENTER))
        }
        val initial = link.draft(chat.id)
        val edit=input(initial,"给 $agent 留言…") {
            link.edit(chat.id,it)
            send.alpha=if (it.isBlank()) .4f else 1f
        }
        edit.isEnabled=!posting
        put(edit,0,WRAP,0,1f)
        send.alpha=if (posting || initial.isBlank()) .4f else 1f
        if (!posting) send.action("发送") {
            val text=edit.text.toString()
            when {
                text.isBlank() -> edit.requestFocus()
                text.trimStart().startsWith("/") -> edit.error="手机仅支持普通消息，不能发送斜杠命令"
                !validPrompt(text) -> edit.error="消息最多 4000 字，请检查长度和特殊字符"
                else -> link.send(chat,text)
            }
        }
        put(send,dp(44),dp(44))
    }

    private fun actionCard(chat: Chat, pending: Pending, target: String, busy: Boolean) = card().apply {
        setPadding(dp(15),dp(16),dp(15),dp(15))
        val approval=pending.kind=="approval"
        put(label(if(approval) "需要审批" else "需要回答",13,palette.warn,true))
        put(label(target,13,palette.soft),gap=6)
        if (!pending.actionable) {
            put(note("请在电脑端处理。私密问题、组合追问或内容过长时，不在手机操作。"),gap=10)
            return@apply
        }
        put(label(pending.title,17,palette.text,true),gap=14)
        if (pending.details.isNotEmpty()) put(label(pending.details,14,palette.text).apply {
            if (approval) typeface=Typeface.MONOSPACE
            background=rounded(palette.base,12)
            setPadding(dp(12),dp(12),dp(12),dp(12))
            setTextIsSelectable(true)
        },gap=12)
        if (approval) {
            put(note("允许后，电脑上的 Agent 可以执行这一次操作。"),gap=7)
            put(row().apply {
                put(button("拒绝",false) { confirmDecision(chat,pending,target,false) }.apply { isEnabled = !busy },0,WRAP,0,1f)
                put(View(context),dp(10),1)
                put(button("仅允许一次") { confirmDecision(chat,pending,target,true) }.apply { isEnabled = !busy },0,WRAP,0,1f)
            },gap=10)
        } else {
            var answer=link.answer(chat.id,pending)
            val checks=mutableListOf<CompoundButton>()
            var field: EditText?=null
            fun update(value: Answers) {
                answer=value
                link.editAnswer(chat.id,pending,value)
                checks.forEachIndexed { i,check -> check.isChecked=pending.choices[i].id in value.choices }
            }
            if (pending.choices.isNotEmpty()) {
                put(label(if(pending.multi) "可多选" else "请选择一项",13,palette.soft),gap=14)
                pending.choices.forEach { choice ->
                    val control: CompoundButton = if(pending.multi) CheckBox(context) else RadioButton(context)
                    checks.add(control)
                    control.apply {
                        isEnabled=!busy
                        isChecked=choice.id in answer.choices
                        setTextColor(palette.text)
                        text=choice.label
                        textSize=15f
                        minHeight=dp(48)
                        setOnClickListener {
                            if (pending.multi) {
                                val values=checks.indices.filter { checks[it].isChecked }.map { pending.choices[it].id }
                                update(answer.copy(choices=values))
                            } else {
                                field?.text?.clear()
                                update(Answers(listOf(choice.id)))
                            }
                        }
                    }
                    put(control,gap=4)
                }
            }
            if (pending.freeText) {
                val textField=input(answer.text,if(checks.isEmpty()) "输入你的回答…" else "其他回答…") { value ->
                    update(Answers(if (!pending.multi && value.isNotBlank()) emptyList() else answer.choices,value))
                }
                textField.background=rounded(palette.base,12)
                textField.isEnabled=!busy
                field=textField
                put(textField,gap=12)
            }
            put(button("提交回答") {
                val finalAnswer=answer.copy(text=answer.text.trim())
                if (!pending.accepts("answer",finalAnswer)) {
                    Toast.makeText(context,"请选择选项或填写有效回答（最多 4000 字）",Toast.LENGTH_SHORT).show()
                } else link.resolve(chat,pending,"answer",finalAnswer)
            }.apply { isEnabled=!busy },gap=14)
        }
    }

    private fun confirmDecision(chat: Chat, pending: Pending, target: String, allow: Boolean) {
        val decision=if(allow) "仅允许一次" else "拒绝本次请求"
        val effect=if(allow) "电脑上的 Agent 将获准执行下方这一次操作。" else "电脑上的 Agent 将收到拒绝答复。"
        val prompt="$target\n${chat.title}\n\n$effect\n\n${pending.title}\n${pending.details}"
        consent?.dismiss()
        val dialog=AlertDialog.Builder(this).setTitle("$decision？").setMessage(prompt)
            .setNegativeButton("返回",null)
            .setPositiveButton(decision) { _,_ ->
                if(attached && link.detail == chat)
                    link.resolve(chat,pending,if(allow) "allow" else "deny",null)
            }.create()
        consent=dialog
        dialog.window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        dialog.show()
    }
}
