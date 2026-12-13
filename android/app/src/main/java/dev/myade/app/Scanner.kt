@file:Suppress("DEPRECATION")

package dev.myade.app

import android.app.Activity
import android.graphics.ImageFormat
import android.hardware.Camera
import android.os.SystemClock
import android.view.Surface
import android.view.SurfaceHolder
import android.view.SurfaceView
import com.google.zxing.BinaryBitmap
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.abs

// Android's compatibility camera API gives a single NV21 buffer with no external
// camera app, Play Services, network barcode service, or persistent image files.
internal class Scanner(
    private val activity: Activity,
    private val scanned: (String?) -> Unit
) : SurfaceView(activity), SurfaceHolder.Callback {
    private var camera: Camera? = null
    private val worker = Executors.newSingleThreadExecutor()
    private val decoding = AtomicBoolean()
    private var nextFrame = 0L
    private var closed = false

    init { holder.addCallback(this) }

    override fun surfaceCreated(surface: SurfaceHolder) {
        if (closed) return
        try {
            val count = Camera.getNumberOfCameras()
            val info = Camera.CameraInfo()
            val index = (0 until count).firstOrNull {
                Camera.getCameraInfo(it,info)
                info.facing == Camera.CameraInfo.CAMERA_FACING_BACK
            } ?: 0
            Camera.getCameraInfo(index,info)
            val camera = Camera.open(index)
            this.camera = camera
            val degrees = when (activity.windowManager.defaultDisplay.rotation) {
                Surface.ROTATION_90 -> 90
                Surface.ROTATION_180 -> 180
                Surface.ROTATION_270 -> 270
                else -> 0
            }
            val rotation = if (info.facing == Camera.CameraInfo.CAMERA_FACING_FRONT)
                (360 - ((info.orientation + degrees) % 360)) % 360
            else (info.orientation - degrees + 360) % 360
            val params = camera.parameters
            val size = params.supportedPreviewSizes.minByOrNull {
                abs(it.width * it.height - 960 * 720)
            } ?: params.previewSize
            params.setPreviewSize(size.width,size.height)
            params.previewFormat = ImageFormat.NV21
            if (params.supportedFocusModes?.contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE) == true)
                params.focusMode = Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE
            camera.parameters = params
            camera.setDisplayOrientation(rotation)
            camera.setPreviewDisplay(surface)
            camera.setPreviewCallback { data, _ ->
                val now = SystemClock.elapsedRealtime()
                if (data != null && !closed && now >= nextFrame && decoding.compareAndSet(false,true)) {
                    nextFrame = now + 220
                    worker.execute {
                        val value = runCatching {
                            val source = PlanarYUVLuminanceSource(data, size.width, size.height, 0, 0,
                                size.width, size.height, false)
                            QRCodeReader().decode(BinaryBitmap(HybridBinarizer(source))).text
                        }.getOrNull()
                        decoding.set(false)
                        if (value != null) post { if (!closed) { release(); scanned(value) } }
                    }
                }
            }
            camera.startPreview()
        } catch (_: Exception) {
            release()
            post { scanned(null) }
        }
    }

    fun release() {
        if (closed) return
        closed = true
        camera?.let { cam ->
            runCatching { cam.setPreviewCallback(null); cam.stopPreview() }
            cam.release()
        }
        camera = null
        worker.shutdown()
    }

    override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) {}
    override fun surfaceDestroyed(holder: SurfaceHolder) = release()
}
