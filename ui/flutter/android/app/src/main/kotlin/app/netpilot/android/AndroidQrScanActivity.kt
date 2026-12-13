package app.netpilot.android

import android.Manifest
import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.ContentResolver
import android.content.Intent
import android.content.pm.PackageManager
import android.content.res.ColorStateList
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.SurfaceTexture
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.hardware.camera2.CameraManager
import android.hardware.display.DisplayManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.CancellationSignal
import android.os.Handler
import android.os.HandlerThread
import android.os.Looper
import android.provider.MediaStore
import android.view.Gravity
import android.view.GestureDetector
import android.view.MotionEvent
import android.view.TextureView
import android.view.View
import android.view.WindowInsets
import android.widget.Button
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.ToggleButton
import java.io.File
import java.io.FileDescriptor
import java.io.InputStream
import java.io.RandomAccessFile
import java.util.Locale
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import kotlin.math.roundToInt

internal fun launchQrImagePicker(sdk: Int, launch: (String) -> Unit) {
    if (sdk >= Build.VERSION_CODES.TIRAMISU) {
        try {
            launch(MediaStore.ACTION_PICK_IMAGES)
            return
        } catch (_: ActivityNotFoundException) {
            // Some system images have no Photo Picker activity.
        }
    }
    launch(Intent.ACTION_OPEN_DOCUMENT)
}

/** This private screen returns validated import fields to the form that opened it. */
class AndroidQrScanActivity : Activity(), TextureView.SurfaceTextureListener {
    private val main = Handler(Looper.getMainLooper())
    private val frameWorker = lazy { HandlerThread("netpilot-qr-frames").apply { start() } }
    private lateinit var localized: android.content.Context
    private lateinit var texture: TextureView
    private lateinit var finder: QrViewfinder
    private lateinit var hint: TextView
    private lateinit var pickImage: Button
    private lateinit var flashlight: ToggleButton
    private var camera: AndroidQrCamera? = null
    private var resumed = false
    private var permissionAsked = false
    private var picking = false
    private var cameraUnavailable = false
    private var imageRead: CancellationSignal? = null

    @Suppress("DEPRECATION")
    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        permissionAsked = state?.getBoolean("permissionAsked") == true
        picking = state?.getBoolean("picking") == true
        val locale = if (intent.getBooleanExtra(LANGUAGE, false)) Locale.SIMPLIFIED_CHINESE else Locale.US
        localized = createConfigurationContext(Configuration(resources.configuration).apply { setLocale(locale) })
        cameraUnavailable = !packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) window.setDecorFitsSystemWindows(false)
        setContentView(scannerLayout())
        showCameraHint()
    }

    override fun onSaveInstanceState(state: Bundle) {
        state.putBoolean("permissionAsked", permissionAsked)
        state.putBoolean("picking", picking)
        super.onSaveInstanceState(state)
    }

    override fun onResume() {
        super.onResume()
        resumed = true
        // A permission change in system settings also changes the empty state.
        if (finder.placeholder != (cameraUnavailable || !hasPermission())) showCameraHint()
        if (!cameraUnavailable && !permissionAsked && !picking && !hasPermission()) {
            permissionAsked = true
            requestPermissions(arrayOf(Manifest.permission.CAMERA), CAMERA_PERMISSION)
        }
        startCamera()
    }

    override fun onPause() {
        resumed = false
        stopCamera()
        super.onPause()
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        camera?.updateTransform()
    }

    override fun onDestroy() {
        stopCamera()
        val read = imageRead
        imageRead = null
        // A document provider may block cancellation; keep that Binder call off the UI thread.
        if (read != null) cancelImageRead(read)
        if (frameWorker.isInitialized()) frameWorker.value.quitSafely()
        super.onDestroy()
    }

    override fun onRequestPermissionsResult(code: Int, permissions: Array<out String>, results: IntArray) {
        super.onRequestPermissionsResult(code, permissions, results)
        if (code != CAMERA_PERMISSION) return
        showCameraHint()
        startCamera()
    }

    private fun hasPermission() = checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED

    private fun startCamera() {
        if (!resumed || !texture.isAvailable || picking || imageRead != null || cameraUnavailable ||
            camera != null || !hasPermission() || isFinishing
        ) return
        val manager = getSystemService(CameraManager::class.java) ?: return cameraFailed()
        camera = AndroidQrCamera(manager, getSystemService(DisplayManager::class.java), texture,
            main, Handler(frameWorker.value.looper),
            onDecoded = { result ->
                if (!isFinishing && resumed && !picking && imageRead == null) {
                    showScanResult(result)
                }
            },
            onFlashAvailabilityChanged = { available ->
                flashlight.isChecked = false
                flashlight.contentDescription = localized.getText(R.string.qr_scan_torch_on)
                flashlight.visibility = if (available) View.VISIBLE else View.GONE
            },
            onUnavailable = ::cameraFailed,
        )
        camera?.open()
    }

    private fun cameraFailed() {
        cameraUnavailable = true
        stopCamera()
        showCameraHint()
    }

    private fun stopCamera() {
        camera?.close()
        camera = null
    }

    override fun onSurfaceTextureAvailable(surface: SurfaceTexture, width: Int, height: Int) = startCamera()
    override fun onSurfaceTextureSizeChanged(surface: SurfaceTexture, width: Int, height: Int) {
        camera?.updateTransform()
    }
    override fun onSurfaceTextureUpdated(surface: SurfaceTexture) = Unit
    override fun onSurfaceTextureDestroyed(surface: SurfaceTexture): Boolean {
        stopCamera()
        return true
    }

    @Suppress("DEPRECATION")
    private fun pickQrImage() {
        if (picking || imageRead != null) return
        picking = true
        stopCamera()
        try {
            launchQrImagePicker(Build.VERSION.SDK_INT) { action ->
                startActivityForResult(Intent(action).apply {
                    type = "image/*"
                    if (action == Intent.ACTION_OPEN_DOCUMENT) {
                        addCategory(Intent.CATEGORY_OPENABLE)
                        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    }
                }, PICK_IMAGE)
            }
        } catch (_: RuntimeException) {
            picking = false
            startCamera()
            setHint(R.string.qr_scan_image_failed)
        }
    }

    @Deprecated("Receives the result of the system document picker.")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != PICK_IMAGE) return
        picking = false
        if (resultCode != RESULT_OK) {
            startCamera()
            return
        }
        val uri = data?.data?.takeIf {
            it.scheme == ContentResolver.SCHEME_CONTENT && !it.authority.isNullOrBlank() &&
                it.toString().length <= AndroidLaunchHandoffParser.MAX_CONTENT_URI_LENGTH
        }
        if (uri == null) {
            setHint(R.string.qr_scan_image_failed)
            startCamera()
        } else {
            readImage(uri)
        }
    }

    private fun readImage(uri: Uri) {
        val read = CancellationSignal()
        val settled = AtomicBoolean(false)
        val activeInput = AtomicReference<InputStream?>()
        imageRead = read
        stopCamera()
        pickImage.isEnabled = false
        setHint(R.string.qr_scan_reading)
        val application = applicationContext
        val resolver = application.contentResolver
        val cacheDir = application.cacheDir
        val started = imageReads.execute(
            timeoutMs = AndroidActivityRequestLimits.PROFILE_FILE_READ_TIMEOUT_MS,
            action = {
                val result = try {
                    val frame = resolver.openAssetFileDescriptor(uri, "r", read)?.use { descriptor ->
                        val input = descriptor.createInputStream()
                        activeInput.set(input)
                        try {
                            read.throwIfCanceled()
                            withQrImageSnapshot(input, cacheDir, read::throwIfCanceled) { snapshot ->
                                imageLuminance(snapshot.fd, read)
                            }
                        } finally {
                            activeInput.getAndSet(null)?.close()
                        }
                    }
                    val decoded = frame?.let { AndroidQrDecoder.decode(it.width, it.height, it.pixels) }
                    when {
                        frame == null -> AndroidQrScanResult.Hint.ImageFailed
                        decoded == null -> AndroidQrScanResult.Hint.NoCode
                        else -> AndroidLaunchHandoffParser.scannedSubscription(decoded)
                    }
                } catch (_: Exception) {
                    AndroidQrScanResult.Hint.ImageFailed
                }
                if (settled.compareAndSet(false, true)) main.post { imageResult(read, result) }
            },
            commitTimeout = {
                if (settled.compareAndSet(false, true)) main.post { imageResult(read, AndroidQrScanResult.Hint.ImageFailed) }
            },
            onTimeout = {
                runCatching(read::cancel)
                runCatching { activeInput.getAndSet(null)?.close() }
            },
        )
        if (!started) imageResult(read, AndroidQrScanResult.Hint.ImageFailed)
    }

    private fun imageResult(read: CancellationSignal, result: AndroidQrScanResult) {
        if (imageRead !== read || isFinishing || isDestroyed) return
        imageRead = null
        pickImage.isEnabled = true
        showScanResult(result)
        if (result is AndroidQrScanResult.Hint) startCamera()
    }

    private fun showScanResult(result: AndroidQrScanResult) {
        when (result) {
            is AndroidLaunchHandoff.Subscription -> finishWith(result)
            is AndroidQrScanResult.Hint -> setHint(result.message)
        }
    }

    private fun finishWith(subscription: AndroidLaunchHandoff.Subscription) {
        setResult(RESULT_OK, Intent().putExtra(URL, subscription.url).putExtra(NAME, subscription.name)
            .putExtra(AndroidQrScanHandoff.REQUEST, intent.getStringExtra(AndroidQrScanHandoff.REQUEST)))
        finish()
    }

    private fun showCameraHint() {
        val message = when {
            cameraUnavailable -> R.string.qr_scan_camera_unavailable
            !hasPermission() -> R.string.qr_scan_camera_denied
            else -> R.string.qr_scan_hint
        }
        finder.placeholder = message != R.string.qr_scan_hint
        finder.invalidate()
        setHint(message)
    }

    private fun setHint(message: Int) {
        val text = localized.getText(message)
        if (hint.text != text) hint.text = text
    }

    private fun rounded(color: Int, radius: Int) = GradientDrawable().apply {
        setColor(color)
        cornerRadius = dp(radius).toFloat()
    }

    private fun actionSurface(primary: Boolean): RippleDrawable {
        val colors = ColorStateList(
            arrayOf(intArrayOf(-android.R.attr.state_enabled), intArrayOf()),
            intArrayOf(0xffa4bde8.toInt(), if (primary) ACCENT else Color.WHITE),
        )
        val surface = rounded(Color.WHITE, 16).apply { setColor(colors) }
        return RippleDrawable(
            ColorStateList.valueOf(if (primary) 0x38ffffff else 0x241762f5),
            surface, null,
        )
    }

    private fun scannerLayout(): View {
        val brand = localized.getColor(R.color.netpilot_brand_deep)
        val root = LinearLayout(localized).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(localized.getColor(R.color.netpilot_canvas))
            setPadding(dp(16), dp(12), dp(16), dp(12))
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                setOnApplyWindowInsetsListener { view, insets ->
                    val safe = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout())
                    view.setPadding(safe.left + dp(16), safe.top + dp(12), safe.right + dp(16), safe.bottom + dp(12))
                    insets
                }
            }
        }
        val header = LinearLayout(localized).apply {
            gravity = Gravity.CENTER_VERTICAL
            addView(TextView(localized).apply {
                text = localized.getText(R.string.qr_scan_title)
                textSize = 23f
                setTypeface(typeface, Typeface.BOLD)
                setTextColor(0xff0e213f.toInt())
            }, LinearLayout.LayoutParams(0, -2, 1f))
            flashlight = ToggleButton(localized).apply {
                val label = localized.getText(R.string.qr_scan_flashlight)
                textOn = label
                textOff = label
                text = label
                isAllCaps = false
                minimumWidth = dp(48)
                minimumHeight = dp(48)
                background = actionSurface(primary = false)
                setTextColor(ACCENT)
                setPadding(dp(12), 0, dp(12), 0)
                visibility = View.GONE
                setOnClickListener {
                    if (camera?.setTorchEnabled(isChecked) != true) isChecked = !isChecked
                    contentDescription = localized.getText(
                        if (isChecked) R.string.qr_scan_torch_off else R.string.qr_scan_torch_on)
                }
            }
            addView(flashlight, LinearLayout.LayoutParams(-2, -2).apply { marginEnd = dp(8) })
            addView(ImageButton(localized).apply {
                background = actionSurface(primary = false)
                setPadding(dp(10), dp(10), dp(10), dp(10))
                setImageResource(android.R.drawable.ic_menu_close_clear_cancel)
                setColorFilter(brand)
                contentDescription = localized.getText(R.string.qr_scan_close)
                setOnClickListener { finish() }
            }, LinearLayout.LayoutParams(dp(48), dp(48)))
        }
        texture = TextureView(localized).also { view ->
            view.surfaceTextureListener = this
            val taps = GestureDetector(localized, object : GestureDetector.SimpleOnGestureListener() {
                override fun onDown(e: MotionEvent) = true
                override fun onSingleTapUp(e: MotionEvent): Boolean {
                    camera?.tapToFocus(e.x, e.y)
                    view.performClick()
                    return true
                }
            })
            view.setOnTouchListener { _, event -> taps.onTouchEvent(event) }
        }
        finder = QrViewfinder()
        val viewfinder = FrameLayout(localized).apply {
            background = rounded(0xffeaf2ff.toInt(), 22)
            clipToOutline = true
            addView(texture, FrameLayout.LayoutParams(-1, -1))
            addView(finder, FrameLayout.LayoutParams(-1, -1))
        }
        hint = TextView(localized).apply {
            textSize = 15f
            setTextColor(brand)
            gravity = Gravity.CENTER
            minimumHeight = dp(60)
            setLineSpacing(0f, 1.18f)
            setPadding(dp(12), dp(12), dp(12), dp(12))
            accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
        }
        pickImage = Button(localized).apply {
            text = localized.getText(R.string.qr_scan_pick)
            isAllCaps = false
            background = actionSurface(primary = true)
            textSize = 16f
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(Color.WHITE)
            setPadding(dp(24), dp(10), dp(24), dp(10))
            minimumHeight = dp(52)
            minimumWidth = dp(360)
            setOnClickListener { pickQrImage() }
        }
        root.addView(header)
        root.addView(viewfinder, LinearLayout.LayoutParams(-1, 0, 1f).apply {
            topMargin = dp(14)
        })
        root.addView(hint)
        root.addView(pickImage, LinearLayout.LayoutParams(-2, -2).apply {
            gravity = Gravity.CENTER_HORIZONTAL
        })
        return root
    }

    private fun dp(value: Int) = (value * resources.displayMetrics.density).roundToInt()

    private inner class QrViewfinder : View(localized) {
        private val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        var placeholder = false

        // The camera grid implies a live preview. A gallery illustration is
        // more useful when selecting an image is the only available action.
        private fun drawGallery(canvas: Canvas) {
            canvas.drawColor(0xffedf4ff.toInt())
            val size = minOf(width, height, dp(320))
            if (size == 0) return
            val checkpoint = canvas.save()
            canvas.translate(width / 2f, height / 2f)
            canvas.scale(size / 240f, size / 240f)
            paint.style = Paint.Style.FILL
            paint.color = 0xffe0ecff.toInt()
            canvas.drawCircle(0f, 0f, 96f, paint)
            paint.color = Color.WHITE
            canvas.drawCircle(0f, 0f, 64f, paint)
            paint.color = ACCENT
            paint.style = Paint.Style.STROKE
            paint.strokeCap = Paint.Cap.ROUND
            paint.strokeWidth = 4f
            canvas.drawRoundRect(-29f, -26f, 29f, 26f, 9f, 9f, paint)
            canvas.drawCircle(-13f, -10f, 5f, paint)
            canvas.drawLine(-28f, 17f, -12f, 3f, paint)
            canvas.drawLine(-12f, 3f, -4f, 10f, paint)
            canvas.drawLine(-4f, 10f, 12f, -6f, paint)
            canvas.drawLine(12f, -6f, 29f, 11f, paint)
            paint.color = 0xff79a7ff.toInt()
            paint.strokeWidth = 3f
            repeat(4) {
                canvas.drawLine(-75f, -55f, -75f, -65f, paint)
                canvas.drawArc(-75f, -75f, -55f, -55f, 180f, 90f, false, paint)
                canvas.drawLine(-65f, -75f, -55f, -75f, paint)
                canvas.rotate(90f)
            }
            canvas.restoreToCount(checkpoint)
            paint.style = Paint.Style.FILL
            paint.strokeCap = Paint.Cap.BUTT
        }

        override fun onDraw(canvas: Canvas) {
            if (placeholder) return drawGallery(canvas)
            val size = minOf(width, height) * 0.78f
            val left = (width - size) / 2f
            val top = (height - size) / 2f
            val right = left + size
            val bottom = top + size
            paint.color = 0x580d2540
            canvas.drawRect(0f, 0f, width.toFloat(), top, paint)
            canvas.drawRect(0f, top, left, bottom, paint)
            canvas.drawRect(right, top, width.toFloat(), bottom, paint)
            canvas.drawRect(0f, bottom, width.toFloat(), height.toFloat(), paint)
            paint.color = 0x66a8ddff
            paint.strokeWidth = dp(1).toFloat()
            for (i in 1..3) {
                val step = size * i / 4
                canvas.drawLine(left + step, top, left + step, bottom, paint)
                canvas.drawLine(left, top + step, right, top + step, paint)
            }
            paint.color = 0xffa8ddff.toInt()
            paint.strokeWidth = dp(3).toFloat()
            val corner = size * 0.13f
            for ((x, inwardX) in listOf(left to 1, right to -1)) {
                for ((y, inwardY) in listOf(top to 1, bottom to -1)) {
                    canvas.drawLine(x, y, x + inwardX * corner, y, paint)
                    canvas.drawLine(x, y, x, y + inwardY * corner, paint)
                }
            }
        }
    }

    internal companion object {
        private const val ACCENT = 0xff1762f5.toInt()
        const val LANGUAGE = "qrScanChinese"
        const val URL = "qrSubscriptionUrl"
        const val NAME = "qrSubscriptionName"
        private const val CAMERA_PERMISSION = 1
        private const val PICK_IMAGE = 2
        private val imageReads by lazy { AndroidBoundedProfileFileReadExecutor() }

        private fun cancelImageRead(read: CancellationSignal) {
            // The read lane's deadline also owns cancellation if a provider stops responding.
            if (!read.isCanceled) {
                imageReads.execute(1_000, action = { runCatching(read::cancel) }, commitTimeout = {}, onTimeout = {})
            }
        }

        private class Luminance(val width: Int, val height: Int, val pixels: ByteArray)

        private fun imageLuminance(snapshot: FileDescriptor, read: CancellationSignal): Luminance? {
            val bitmap = try {
                val options = BitmapFactory.Options().apply { inJustDecodeBounds = true }
                BitmapFactory.decodeFileDescriptor(snapshot, null, options)
                options.inSampleSize = qrImageSampleSize(options.outWidth, options.outHeight) ?: return null
                options.inJustDecodeBounds = false
                options.inPreferredConfig = Bitmap.Config.ARGB_8888
                read.throwIfCanceled()
                BitmapFactory.decodeFileDescriptor(snapshot, null, options)
            } catch (_: OutOfMemoryError) {
                // A platform codec can still run out of scratch space on a low-memory device.
                return null
            } ?: return null
            return try {
                read.throwIfCanceled()
                if (bitmap.width !in 21..AndroidQrDecoder.MAX_SIDE ||
                    bitmap.height !in 21..AndroidQrDecoder.MAX_SIDE
                ) return null
                val pixels = ByteArray(bitmap.width * bitmap.height)
                val row = IntArray(bitmap.width)
                for (y in 0 until bitmap.height) {
                    read.throwIfCanceled()
                    bitmap.getPixels(row, 0, row.size, 0, y, row.size, 1)
                    for (x in row.indices) {
                        val color = row[x]
                        val gray = (77 * Color.red(color) + 150 * Color.green(color) + 29 * Color.blue(color)) / 256
                        val alpha = Color.alpha(color)
                        pixels[y * row.size + x] = ((gray * alpha + 255 * (255 - alpha)) / 255).toByte()
                    }
                }
                Luminance(bitmap.width, bitmap.height, pixels)
            } finally {
                bitmap.recycle()
            }
        }
    }
}

internal const val MAX_QR_IMAGE_BYTES = 32 * 1024 * 1024

/** The bounds check and decode must see the same bytes, even with a remote document provider. */
internal fun <T> withQrImageSnapshot(
    input: InputStream,
    cacheDir: File,
    checkCanceled: () -> Unit,
    decode: (RandomAccessFile) -> T?,
): T? {
    val path = File.createTempFile("qr-image-", ".tmp", cacheDir)
    try {
        RandomAccessFile(path, "rw").use { snapshot ->
            // Make the snapshot anonymous before writing any potentially sensitive image bytes.
            if (!path.delete()) return null
            val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
            var remaining = MAX_QR_IMAGE_BYTES
            while (true) {
                checkCanceled()
                val count = input.read(buffer, 0, minOf(buffer.size, remaining + 1))
                if (count == -1) break
                if (count > remaining) return null
                snapshot.write(buffer, 0, count)
                remaining -= count
            }
            checkCanceled()
            snapshot.seek(0)
            return decode(snapshot)
        }
    } finally {
        path.delete()
    }
}

internal fun qrImageSampleSize(width: Int, height: Int): Int? {
    if (width < 21 || height < 21 || width.toLong() * height > 100_000_000L) return null
    var scale = 1
    while ((maxOf(width, height).toLong() + scale - 1) / scale > AndroidQrDecoder.MAX_SIDE) scale *= 2
    return scale
}
