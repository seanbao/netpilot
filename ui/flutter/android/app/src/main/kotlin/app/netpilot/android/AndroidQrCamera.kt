package app.netpilot.android

import android.annotation.SuppressLint
import android.graphics.ImageFormat
import android.graphics.Matrix
import android.graphics.Rect
import android.graphics.SurfaceTexture
import android.hardware.display.DisplayManager
import android.hardware.camera2.CameraCaptureSession
import android.hardware.camera2.CameraCharacteristics
import android.hardware.camera2.CameraDevice
import android.hardware.camera2.CameraManager
import android.hardware.camera2.CaptureRequest
import android.hardware.camera2.params.MeteringRectangle
import android.media.Image
import android.media.ImageReader
import android.os.Handler
import android.os.SystemClock
import android.view.Surface
import android.view.TextureView
import java.nio.ByteBuffer
import kotlin.math.abs

/** Camera2 resources are main-thread confined. Only the bounded Y-plane scan runs on the worker. */
internal class AndroidQrCamera(
    private val manager: CameraManager,
    private val displays: DisplayManager?,
    private val view: TextureView,
    private val main: Handler,
    private val decoder: Handler,
    private val onDecoded: (AndroidQrScanResult) -> Unit,
    private val onFlashAvailabilityChanged: (Boolean) -> Unit,
    private val onUnavailable: () -> Unit,
) : AutoCloseable {
    private var closed = false
    private var device: CameraDevice? = null
    private var session: CameraCaptureSession? = null
    private var preview: Surface? = null
    private var reader: ImageReader? = null
    private var previewGeometry: QrPreviewGeometry? = null
    private var torch: QrPreviewTorch? = null
    private var focusAt: ((Float, Float) -> Unit)? = null
    private var restoreFocus: Runnable? = null
    private val displayListener = object : DisplayManager.DisplayListener {
        override fun onDisplayAdded(displayId: Int) = Unit
        override fun onDisplayRemoved(displayId: Int) = Unit
        override fun onDisplayChanged(displayId: Int) {
            if (view.display?.displayId == displayId) updateTransform()
        }
    }
    // Confined to the decoder looper, including release after the last frame.
    private var nextFrameMs = 0L
    private var luminanceBuffer: ByteArray? = null

    @SuppressLint("MissingPermission")
    fun open() {
        val texture = view.surfaceTexture ?: return
        try {
            val candidates = manager.cameraIdList.map { it to manager.getCameraCharacteristics(it) }
            val (id, camera) = candidates.firstOrNull { (_, characteristics) ->
                characteristics.get(CameraCharacteristics.LENS_FACING) == CameraCharacteristics.LENS_FACING_BACK
            } ?: candidates.firstOrNull() ?: return unavailable()
            val config = camera.get(CameraCharacteristics.SCALER_STREAM_CONFIGURATION_MAP) ?: return unavailable()
            val frame = config.getOutputSizes(ImageFormat.YUV_420_888)
                ?.filter { it.width in 21..AndroidQrDecoder.MAX_SIDE && it.height in 21..AndroidQrDecoder.MAX_SIDE }
                ?.minByOrNull { abs(maxOf(it.width, it.height) - 960) } ?: return unavailable()
            val display = config.getOutputSizes(SurfaceTexture::class.java)
                ?.filter { maxOf(it.width, it.height) <= 1_920 }
                ?.minByOrNull {
                    val aspectError = abs(it.width.toDouble() / it.height - frame.width.toDouble() / frame.height)
                    aspectError * 1_000 + abs(maxOf(it.width, it.height) - maxOf(frame.width, frame.height))
                } ?: return unavailable()
            previewGeometry = QrPreviewGeometry(display.width, display.height,
                camera.get(CameraCharacteristics.SENSOR_ORIENTATION) ?: 0) {
                manager.getCameraCharacteristics(id).get(CameraCharacteristics.SENSOR_ORIENTATION)
            }
            val flashAvailable = camera.get(CameraCharacteristics.FLASH_INFO_AVAILABLE) == true
            val continuousFocus = camera.get(CameraCharacteristics.CONTROL_AF_AVAILABLE_MODES)
                ?.contains(CaptureRequest.CONTROL_AF_MODE_CONTINUOUS_PICTURE) == true
            texture.setDefaultBufferSize(display.width, display.height)
            val surface = Surface(texture).also { preview = it }
            val frames = ImageReader.newInstance(frame.width, frame.height, ImageFormat.YUV_420_888, 2)
                .also { reader = it }
            frames.setOnImageAvailableListener(::scanFrame, decoder)
            updateTransform()
            displays?.registerDisplayListener(displayListener, main)
            manager.openCamera(id, object : CameraDevice.StateCallback() {
                override fun onOpened(opened: CameraDevice) {
                    if (closed) {
                        opened.close()
                        return
                    }
                    device = opened
                    startPreview(opened, surface, frames.surface, continuousFocus, flashAvailable, camera)
                }

                override fun onDisconnected(disconnected: CameraDevice) {
                    disconnected.close()
                    unavailable()
                }

                override fun onError(failed: CameraDevice, error: Int) {
                    failed.close()
                    unavailable()
                }
            }, main)
        } catch (_: Exception) {
            unavailable()
        }
    }

    @Suppress("DEPRECATION")
    private fun startPreview(
        device: CameraDevice, surface: Surface, frames: Surface, continuousFocus: Boolean, flashAvailable: Boolean,
        camera: CameraCharacteristics,
    ) {
        try {
            device.createCaptureSession(listOf(surface, frames), object : CameraCaptureSession.StateCallback() {
                override fun onConfigured(configured: CameraCaptureSession) {
                    if (closed) {
                        configured.close()
                        return
                    }
                    session = configured
                    try {
                        val capture = device.createCaptureRequest(CameraDevice.TEMPLATE_PREVIEW).apply {
                            addTarget(surface)
                            addTarget(frames)
                            if (flashAvailable) set(CaptureRequest.FLASH_MODE, CaptureRequest.FLASH_MODE_OFF)
                            if (continuousFocus) {
                                set(CaptureRequest.CONTROL_AF_MODE, CaptureRequest.CONTROL_AF_MODE_CONTINUOUS_PICTURE)
                            }
                        }
                        configured.setRepeatingRequest(capture.build(), null, main)
                        configureTapFocus(camera, capture, configured)
                        if (flashAvailable) {
                            torch = QrPreviewTorch { enabled ->
                                capture.set(CaptureRequest.FLASH_MODE,
                                    if (enabled) CaptureRequest.FLASH_MODE_TORCH else CaptureRequest.FLASH_MODE_OFF)
                                configured.setRepeatingRequest(capture.build(), null, main)
                            }
                        }
                        onFlashAvailabilityChanged(flashAvailable)
                    } catch (_: Exception) {
                        unavailable()
                    }
                }

                override fun onConfigureFailed(failed: CameraCaptureSession) {
                    failed.close()
                    unavailable()
                }
            }, main)
        } catch (_: Exception) {
            unavailable()
        }
    }

    fun setTorchEnabled(enabled: Boolean): Boolean = torch?.setEnabled(enabled) == true

    fun tapToFocus(x: Float, y: Float) { focusAt?.invoke(x, y) }

    private fun configureTapFocus(
        camera: CameraCharacteristics, capture: CaptureRequest.Builder, session: CameraCaptureSession,
    ) {
        val normalMode = capture.get(CaptureRequest.CONTROL_AF_MODE)
        val modes = camera.get(CameraCharacteristics.CONTROL_AF_AVAILABLE_MODES) ?: return
        val mode = when {
            CaptureRequest.CONTROL_AF_MODE_AUTO in modes -> CaptureRequest.CONTROL_AF_MODE_AUTO
            CaptureRequest.CONTROL_AF_MODE_CONTINUOUS_PICTURE in modes -> CaptureRequest.CONTROL_AF_MODE_CONTINUOUS_PICTURE
            else -> return
        }
        val supportsRegions = (camera.get(CameraCharacteristics.CONTROL_MAX_REGIONS_AF) ?: 0) > 0
        val originalRegions = capture.get(CaptureRequest.CONTROL_AF_REGIONS)
        val active = camera.get(CameraCharacteristics.SENSOR_INFO_ACTIVE_ARRAY_SIZE)
        val front = camera.get(CameraCharacteristics.LENS_FACING) == CameraCharacteristics.LENS_FACING_FRONT
        val restore = Runnable {
            if (closed) return@Runnable
            runCatching {
                capture.set(CaptureRequest.CONTROL_AF_TRIGGER, CaptureRequest.CONTROL_AF_TRIGGER_CANCEL)
                session.capture(capture.build(), null, main)
            }
            capture.set(CaptureRequest.CONTROL_AF_TRIGGER, CaptureRequest.CONTROL_AF_TRIGGER_IDLE)
            capture.set(CaptureRequest.CONTROL_AF_MODE, normalMode)
            if (supportsRegions) capture.set(CaptureRequest.CONTROL_AF_REGIONS, originalRegions)
            runCatching { session.setRepeatingRequest(capture.build(), null, main) }
        }
        restoreFocus = restore
        focusAt = { x, y ->
            main.removeCallbacks(restore)
            runCatching {
                capture.set(CaptureRequest.CONTROL_AF_TRIGGER, CaptureRequest.CONTROL_AF_TRIGGER_CANCEL)
                session.capture(capture.build(), null, main)
                val crop = capture.get(CaptureRequest.SCALER_CROP_REGION) ?: active
                if (supportsRegions && crop != null) {
                    focusRegion(x, y, crop, front)?.let { capture.set(CaptureRequest.CONTROL_AF_REGIONS, arrayOf(it)) }
                }
                capture.set(CaptureRequest.CONTROL_AF_MODE, mode)
                capture.set(CaptureRequest.CONTROL_AF_TRIGGER, CaptureRequest.CONTROL_AF_TRIGGER_START)
                session.capture(capture.build(), null, main)
                capture.set(CaptureRequest.CONTROL_AF_TRIGGER, CaptureRequest.CONTROL_AF_TRIGGER_IDLE)
                session.setRepeatingRequest(capture.build(), null, main)
                main.postDelayed(restore, 1_500)
            }.onFailure { restore.run() }
        }
    }

    private fun focusRegion(x: Float, y: Float, crop: Rect, front: Boolean): MeteringRectangle? {
        val inverse = Matrix()
        if (view.width <= 0 || view.height <= 0 || !view.getTransform(Matrix()).invert(inverse)) return null
        val point = floatArrayOf(x, y)
        inverse.mapPoints(point)
        val (u, v) = previewGeometry?.sensorPoint(point[0] / view.width, point[1] / view.height,
            crop.width(), crop.height(), front) ?: return null
        val size = (minOf(crop.width(), crop.height()) / 8).coerceAtLeast(1)
        val left = (crop.left + u * crop.width() - size / 2).toInt().coerceIn(crop.left, crop.right - size)
        val top = (crop.top + v * crop.height() - size / 2).toInt().coerceIn(crop.top, crop.bottom - size)
        return MeteringRectangle(left, top, size, size, MeteringRectangle.METERING_WEIGHT_MAX)
    }

    fun updateTransform() {
        val geometry = previewGeometry ?: return
        val width = view.width.toFloat()
        val height = view.height.toFloat()
        if (width <= 0 || height <= 0) return
        val degrees = when (view.display?.rotation) {
            Surface.ROTATION_90 -> 90
            Surface.ROTATION_180 -> 180
            Surface.ROTATION_270 -> 270
            else -> 0
        }
        // The preview buffer already includes sensor orientation. Undo the TextureView's
        // stretch, compensate for display rotation, and then uniformly center-crop.
        val (scaleX, scaleY) = geometry.previewScale(width, height, degrees)
        view.setTransform(Matrix().apply {
            setTranslate(-width / 2, -height / 2)
            postScale(scaleX, scaleY)
            postRotate(-degrees.toFloat())
            postTranslate(width / 2, height / 2)
        })
    }

    private fun scanFrame(frames: ImageReader) {
        val pixels = try {
            frames.acquireLatestImage()?.use { image ->
                val now = SystemClock.elapsedRealtime()
                if (now < nextFrameMs) return
                nextFrameMs = now + 350
                copyLuminance(image)
            }
        } catch (_: RuntimeException) {
            // Closing an ImageReader can race its last queued callback.
            null
        } ?: return
        val decoded = AndroidQrDecoder.decode(frames.width, frames.height, pixels) ?: return
        val subscription = AndroidLaunchHandoffParser.scannedSubscription(decoded)
        main.post { if (!closed) onDecoded(subscription) }
    }

    private fun copyLuminance(image: Image): ByteArray? {
        val plane = image.planes.firstOrNull() ?: return null
        return copyQrLuminance(plane.buffer, image.width, image.height, plane.rowStride, plane.pixelStride,
            luminanceBuffer)?.also { luminanceBuffer = it }
    }

    private fun unavailable() {
        if (closed) return
        close()
        onUnavailable()
    }

    override fun close() {
        if (closed) return
        closed = true
        restoreFocus?.let(main::removeCallbacks)
        restoreFocus = null
        focusAt = null
        torch?.close()
        torch = null
        onFlashAvailabilityChanged(false)
        displays?.unregisterDisplayListener(displayListener)
        session?.close()
        device?.close()
        reader?.close()
        decoder.post { luminanceBuffer = null }
        preview?.release()
        session = null
        device = null
        reader = null
        preview = null
        previewGeometry = null
    }
}

/** Logical camera orientation can change when a foldable switches posture. */
internal class QrPreviewGeometry(
    private val width: Int,
    private val height: Int,
    private var sensorRotation: Int,
    private val readOrientation: () -> Int?,
) {
    // Input is normalized in the untransformed TextureView. Undo sensor orientation,
    // front-camera mirroring and the sensor-to-stream aspect crop.
    fun sensorPoint(x: Float, y: Float, cropWidth: Int, cropHeight: Int, front: Boolean): Pair<Float, Float> {
        val u = if (front) 1f - x else x
        val (sx, sy) = when (sensorRotation) {
            90 -> y to (1f - u)
            180 -> (1f - u) to (1f - y)
            270 -> (1f - y) to u
            else -> u to y
        }
        val ratio = (width.toFloat() / height) / (cropWidth.toFloat() / cropHeight)
        return (0.5f + (sx - 0.5f) * minOf(1f, ratio)) to (0.5f + (sy - 0.5f) * minOf(1f, 1f / ratio))
    }

    fun previewScale(viewWidth: Float, viewHeight: Float, displayDegrees: Int): Pair<Float, Float> {
        sensorRotation = runCatching(readOrientation).getOrNull() ?: sensorRotation
        val (naturalWidth, naturalHeight) = if (sensorRotation % 180 == 0) width to height else height to width
        val (rotatedWidth, rotatedHeight) =
            if (displayDegrees % 180 == 0) naturalWidth to naturalHeight else naturalHeight to naturalWidth
        val crop = maxOf(viewWidth / rotatedWidth, viewHeight / rotatedHeight)
        return crop * naturalWidth / viewWidth to crop * naturalHeight / viewHeight
    }
}

internal fun copyQrLuminance(
    buffer: ByteBuffer, width: Int, height: Int, rowStride: Int, pixelStride: Int, reuse: ByteArray?,
): ByteArray? {
    val start = buffer.position()
    val last = start.toLong() + (height - 1L) * rowStride + (width - 1L) * pixelStride
    if (last >= buffer.limit()) return null
    val size = width * height
    val pixels = if (reuse?.size == size) reuse else ByteArray(size)
    for (y in 0 until height) {
        val row = start + y * rowStride
        if (pixelStride == 1) {
            buffer.position(row)
            buffer.get(pixels, y * width, width)
        } else {
            for (x in 0 until width) pixels[y * width + x] = buffer.get(row + x * pixelStride)
        }
    }
    return pixels
}

internal class QrPreviewTorch(private val submit: (Boolean) -> Unit) : AutoCloseable {
    var enabled = false
        private set

    fun setEnabled(value: Boolean): Boolean = runCatching {
        submit(value)
        enabled = value
    }.isSuccess

    override fun close() {
        if (enabled) setEnabled(false)
        enabled = false
    }
}
