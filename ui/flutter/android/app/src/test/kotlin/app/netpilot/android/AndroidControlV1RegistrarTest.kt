package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.LoadUiPreferencesRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import io.flutter.plugin.common.BinaryMessenger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.ByteBuffer
import java.util.concurrent.CompletableFuture
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

class AndroidControlV1RegistrarTest {
    @Test
    fun `registrar admits on Flutter queue and preserves execution ordering off queue`() {
        val messenger = FakeBackgroundBinaryMessenger()
        val mainThread = Thread.currentThread().name
        val order = mutableListOf<String>()
        val active = AtomicInteger(0)
        var concurrent = false
        val dispatcher = AndroidControlV1Dispatcher(
            providers = AndroidControlV1ReadProviders(
                uiPreferences = AndroidUiPreferencesProvider {
                    if (active.incrementAndGet() != 1) {
                        concurrent = true
                    }
                    try {
                        order += Thread.currentThread().name
                        Thread.sleep(20)
                        mapOf("language" to "zh", "smart_routing" to true)
                    } finally {
                        active.decrementAndGet()
                    }
                },
                notificationPermission = AndroidNotificationPermissionStatusProvider {
                    mapOf("granted" to true, "required" to false, "requested" to false)
                },
                tunnelStatus = AndroidTunnelStatusProvider {
                    error("unused")
                },
            ),
            hostInfo = AndroidControlV1HostInfo("android-test", "core-test", 11),
            nowMs = { NOW },
        )

        val registration = AndroidControlV1Registrar.register(
            messenger,
            dispatcher,
            AndroidControlV1HostCoordinator(dispatcher, nowMs = { NOW }),
        )
        val negotiation = messenger.deliver(negotiationRequest())
        assertEquals(
            ResponseEnvelope.ResponseCase.NEGOTIATE,
            negotiation.get(5, TimeUnit.SECONDS).responseCase,
        )
        val first = messenger.deliver(request("ordered-1"))
        val second = messenger.deliver(request("ordered-2"))

        assertEquals("ordered-1", first.get(5, TimeUnit.SECONDS).requestId)
        assertEquals("ordered-2", second.get(5, TimeUnit.SECONDS).requestId)
        assertEquals(AndroidControlV1Registrar.CHANNEL, messenger.registeredChannel)
        assertNotNull(messenger.registeredTaskQueue)
        assertTrue(messenger.taskQueueOptions?.isSerial == true)
        assertEquals(2, order.size)
        assertFalse(concurrent)
        assertTrue(order.all { it == "netpilot-control-v1-execution" })
        assertTrue(order.all { it != mainThread })
        assertEquals(3, AndroidControlV1Dispatcher.MAX_IN_FLIGHT_REQUESTS)
        assertEquals(2, AndroidControlV1Dispatcher.ADVERTISED_MAX_IN_FLIGHT_REQUESTS)
        registration.close()
        messenger.close()
    }

    private fun request(id: String): ByteArray =
        RequestEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(id)
            .setDeadlineUnixMs(NOW + 5_000)
            .setExecute(
                ExecuteRequest.newBuilder()
                    .setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance()),
            )
            .build()
            .toByteArray()

    private fun negotiationRequest(): ByteArray =
        RequestEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("registrar-negotiate")
            .setDeadlineUnixMs(NOW + 5_000)
            .setNegotiate(
                app.netpilot.contract.v1.NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(1)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("netpilot-flutter")
                    .setClientVersion("0.1.0")
                    .setPlatform(app.netpilot.contract.v1.Platform.PLATFORM_ANDROID)
                    .addRequestedOperations(
                        app.netpilot.contract.v1.Operation.OPERATION_LOAD_UI_PREFERENCES,
                    ),
            )
            .build()
            .toByteArray()

    private class FakeBackgroundBinaryMessenger : BinaryMessenger, AutoCloseable {
        private val executor = Executors.newSingleThreadExecutor { runnable ->
            Thread(runnable, "control-v1-background")
        }
        private val taskQueue = object : BinaryMessenger.TaskQueue {}
        var taskQueueOptions: BinaryMessenger.TaskQueueOptions? = null
        var registeredChannel: String? = null
        var registeredTaskQueue: BinaryMessenger.TaskQueue? = null
        private var handler: BinaryMessenger.BinaryMessageHandler? = null

        override fun makeBackgroundTaskQueue(
            options: BinaryMessenger.TaskQueueOptions,
        ): BinaryMessenger.TaskQueue {
            taskQueueOptions = options
            return taskQueue
        }

        override fun setMessageHandler(
            channel: String,
            handler: BinaryMessenger.BinaryMessageHandler?,
            taskQueue: BinaryMessenger.TaskQueue?,
        ) {
            registeredChannel = channel
            registeredTaskQueue = taskQueue
            this.handler = handler
        }

        override fun setMessageHandler(
            channel: String,
            handler: BinaryMessenger.BinaryMessageHandler?,
        ) {
            registeredChannel = channel
            this.handler = handler
        }

        fun deliver(request: ByteArray): CompletableFuture<ResponseEnvelope> {
            val result = CompletableFuture<ResponseEnvelope>()
            executor.execute {
                handler?.onMessage(ByteBuffer.wrap(request)) { reply ->
                    try {
                        checkNotNull(reply)
                        // DartMessenger sends bytes in [0, position). Mirror the real embedding
                        // contract so a flipped reply cannot silently become a zero-byte response.
                        val source = reply.duplicate()
                        check(source.isDirect)
                        check(source.position() > 0 && source.position() == source.limit())
                        source.flip()
                        val bytes = ByteArray(source.remaining())
                        source.get(bytes)
                        result.complete(ResponseEnvelope.parseFrom(bytes))
                    } catch (error: Throwable) {
                        result.completeExceptionally(error)
                    }
                } ?: result.completeExceptionally(IllegalStateException("handler not registered"))
            }
            return result
        }

        override fun send(channel: String, message: ByteBuffer?) = Unit

        override fun send(
            channel: String,
            message: ByteBuffer?,
            callback: BinaryMessenger.BinaryReply?,
        ) {
            callback?.reply(null)
        }

        override fun close() {
            executor.shutdownNow()
        }
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
    }
}
