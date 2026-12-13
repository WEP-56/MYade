@file:Suppress("DEPRECATION")

package dev.myade.app

import android.app.Activity
import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.os.Bundle
import android.view.Gravity
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.widget.Button
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView

private const val RELEASES = "https://github.com/WEP-56/MYade/releases"

internal fun Context.installedVersion(): String =
    packageManager.getPackageInfo(packageName, 0).versionName.orEmpty()

// This page is available offline, with or without a paired desktop.
class AboutActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val colors = Palette(when (getSharedPreferences("appearance", MODE_PRIVATE).getInt("mode", 0)) {
            1 -> true
            2 -> false
            else -> resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
        })
        if (!colors.dark) setTheme(android.R.style.Theme_Material_Light_NoActionBar)
        window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_LAYOUT_STABLE or
            View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN or View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION or
            if (colors.dark) 0 else View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR or View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR

        fun text(value: String, size: Int, ink: Int, bold: Boolean = false) = TextView(this).apply {
            text = value
            textSize = size.toFloat()
            setTextColor(ink)
            gravity = Gravity.CENTER
            if (bold) typeface = Typeface.DEFAULT_BOLD
        }
        fun rounded(ink: Int, radius: Int) = GradientDrawable().apply {
            setColor(ink)
            cornerRadius = dp(radius).toFloat()
        }
        val page = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            setPadding(dp(20),dp(12),dp(20),dp(24))
        }
        val back = Glyph(this,"back",colors.text).apply {
            contentDescription = "返回设置"
            isFocusable = true
            background = rounded(colors.surface,24)
            setPadding(dp(12),dp(12),dp(12),dp(12))
            setOnClickListener { finish() }
        }
        page.addView(LinearLayout(this).apply {
            gravity = Gravity.CENTER_VERTICAL
            addView(back,dp(48),dp(48))
            addView(text("关于",22,colors.text,true).apply {
                setPadding(dp(14),0,0,0)
            })
        },MATCH_PARENT,dp(60))
        page.addView(ImageView(this).apply {
            setImageDrawable(applicationInfo.loadIcon(packageManager))
        }, LinearLayout.LayoutParams(dp(92),dp(92)).apply { setMargins(0,dp(52),0,dp(16)) })
        page.addView(text("MYade",28,colors.text,true))
        page.addView(text("Android · 当前版本 ${installedVersion()}",15,colors.soft).apply {
            setPadding(0,dp(6),0,dp(34))
        })
        page.addView(Button(this).apply {
            text = "检查更新"
            textSize = 16f
            setTextColor(Color.WHITE)
            background = rounded(colors.action,18)
            minHeight = dp(54)
            setOnClickListener { openReleases() }
        },MATCH_PARENT,WRAP_CONTENT)
        page.addView(text("在浏览器中查看 GitHub 发布记录",13,colors.soft).apply {
            setPadding(0,dp(12),0,0)
        })
        setContentView(ScrollView(this).apply {
            setBackgroundColor(colors.base)
            setOnApplyWindowInsetsListener { _, insets ->
                setPadding(insets.systemWindowInsetLeft,insets.systemWindowInsetTop,
                    insets.systemWindowInsetRight,insets.systemWindowInsetBottom)
                insets
            }
            addView(page,MATCH_PARENT,WRAP_CONTENT)
        })
    }

    private fun openReleases() {
        // Resolve a browser, not an installed app claiming github.com links.
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(RELEASES)).apply {
            addCategory(Intent.CATEGORY_BROWSABLE)
            selector = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_APP_BROWSER)
        }
        try {
            startActivity(intent)
        } catch (_: ActivityNotFoundException) {
            // Some browsers register only generic HTTPS intents.
            intent.selector = Intent(Intent.ACTION_VIEW,Uri.parse("https:")).addCategory(Intent.CATEGORY_BROWSABLE)
            try {
                startActivity(intent)
            } catch (_: ActivityNotFoundException) {
                showAddress()
            } catch (_: SecurityException) {
                showAddress()
            }
        } catch (_: SecurityException) {
            showAddress()
        }
    }

    private fun showAddress() {
        val address = TextView(this).apply {
            text = RELEASES
            setTextIsSelectable(true)
            setPadding(dp(24),dp(16),dp(24),0)
        }
        AlertDialog.Builder(this).setTitle("无法打开浏览器，请复制地址")
            .setView(address).setPositiveButton("关闭",null).show()
    }
}
