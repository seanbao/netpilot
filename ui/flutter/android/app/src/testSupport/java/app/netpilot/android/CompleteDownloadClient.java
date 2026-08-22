package app.netpilot.android;

import java.io.BufferedInputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Collections;
import java.util.ArrayList;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Set;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import javax.net.ssl.SNIHostName;
import javax.net.ssl.SSLParameters;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** Test-only, one-request transfer evidence. Never retries, redirects, binds an underlay or selects a proxy. */
public final class CompleteDownloadClient {
    private CompleteDownloadClient() {}

    /** Resolution is performed by the caller's bounded system-VPN resolver, before opening this socket. */
    public static Map<String, Object> download(
            URI uri, InetAddress resolved, int timeoutMs, int expectedBytes, String expectedSha256,
            SSLSocketFactory tls, Consumer<Map<String, Object>> onConnected) {
        if (!"https".equals(uri.getScheme()) || uri.getHost() == null ||
                uri.getRawUserInfo() != null || uri.getRawQuery() != null || uri.getRawFragment() != null ||
                !uri.toString().equals(uri.toASCIIString()) || uri.toASCIIString().length() > 2048 || resolved == null || tls == null ||
                timeoutMs < 1 || timeoutMs > 30000 || expectedBytes < 1024 * 1024 || expectedBytes > 4 * 1024 * 1024 ||
                expectedSha256 == null || !expectedSha256.matches("[0-9a-f]{64}")) {
            throw new IllegalArgumentException("invalid bounded complete-download fixture");
        }
        int port = uri.getPort() < 0 ? 443 : uri.getPort();
        if (port < 1 || port > 65535) throw new IllegalArgumentException("invalid fixture port");
        String path = uri.getRawPath().isEmpty() ? "/" : uri.getRawPath();
        long began = System.nanoTime();
        Map<String, Object> row = new LinkedHashMap<>();
        row.put("started_unix_ms", System.currentTimeMillis());
        row.put("hostname", uri.getHost());
        row.put("port", port);
        row.put("protocol", "tcp");
        row.put("resolved_address", resolved.getHostAddress());
        row.put("expected_body_bytes", expectedBytes);
        row.put("expected_body_sha256", expectedSha256);
        row.put("http_request_state", "not_started");
        row.put("success", false);
        MessageDigest digest = sha256();
        int received = 0;
        Socket plain = new Socket();
        AtomicBoolean expired = new AtomicBoolean();
        ScheduledExecutorService deadline = Executors.newSingleThreadScheduledExecutor(r -> {
            Thread thread = new Thread(r, "netpilot-test-download-deadline");
            thread.setDaemon(true);
            return thread;
        });
        deadline.schedule(() -> {
            expired.set(true);
            try { plain.close(); } catch (IOException ignored) { }
        }, timeoutMs, TimeUnit.MILLISECONDS);
        String phase = "system_tcp_connect";
        boolean complete = false;
        try {
            plain.setSoTimeout(timeoutMs);
            plain.setTcpNoDelay(true);
            plain.connect(new InetSocketAddress(resolved, port), timeoutMs);
            row.put("application_local_port", plain.getLocalPort());
            row.put("application_tcp_connected", true);
            phase = "tls_identity";
            try (SSLSocket socket = (SSLSocket) tls.createSocket(plain, uri.getHost(), port, true)) {
                socket.setSoTimeout(timeoutMs);
                SSLParameters parameters = socket.getSSLParameters();
                parameters.setEndpointIdentificationAlgorithm("HTTPS");
                parameters.setServerNames(Collections.singletonList(new SNIHostName(uri.getHost())));
                socket.setSSLParameters(parameters);
                socket.startHandshake();
                row.put("tls_identity_verified", true);
                row.put("tls_identity_status", "verified");
                row.put("configured_sni", uri.getHost());
                row.put("endpoint_identification_algorithm", "HTTPS");
                row.put("tls_leaf_sha256", hex(sha256().digest(socket.getSession().getPeerCertificates()[0].getEncoded())));
                row.put("tls_protocol", socket.getSession().getProtocol());
                phase = "native_flow_correlation";
                onConnected.accept(row);
                if (expired.get()) throw new IOException("deadline before request");
                phase = "http_response_headers";
                row.put("http_request_state", "write_started");
                socket.getOutputStream().write(("GET " + path + " HTTP/1.1\r\nHost: " + uri.getRawAuthority() +
                        "\r\nConnection: close\r\nAccept-Encoding: identity\r\nCache-Control: no-cache\r\n\r\n")
                        .getBytes(StandardCharsets.US_ASCII));
                socket.getOutputStream().flush();
                row.put("http_request_state", "sent");
                InputStream input = new BufferedInputStream(socket.getInputStream());
                Headers headers = new Headers(input);
                String status = headers.line();
                if (!status.matches("HTTP/1\\.[01] [0-9]{3}(?: .*)?")) throw new IOException("invalid HTTP status");
                int statusCode = Integer.parseInt(status.substring(9, 12));
                row.put("observed_http_status", statusCode);
                if (statusCode != 200) throw new IOException("complete resource requires HTTP 200");
                Map<String, String> values = new LinkedHashMap<>();
                for (String line = headers.line(); !line.isEmpty(); line = headers.line()) {
                    int colon = line.indexOf(':');
                    if (colon < 1 || !line.substring(0, colon).matches("[A-Za-z0-9-]+")) throw new IOException("invalid HTTP header");
                    String key = line.substring(0, colon).toLowerCase(Locale.ROOT);
                    if (values.put(key, line.substring(colon + 1).trim()) != null) throw new IOException("duplicate HTTP header");
                }
                if (values.containsKey("transfer-encoding") ||
                        values.containsKey("content-encoding") && !"identity".equals(values.get("content-encoding")) ||
                        !Integer.toString(expectedBytes).equals(values.get("content-length"))) {
                    throw new IOException("resource framing differs from fixture");
                }
                row.put("observed_content_length", expectedBytes);
                phase = "complete_http_body";
                byte[] buffer = new byte[32 * 1024];
                while (received < expectedBytes) {
                    int count = input.read(buffer, 0, Math.min(buffer.length, expectedBytes - received));
                    if (count < 0) throw new EOFException("partial HTTP body");
                    if (count == 0) continue;
                    if (received == 0) row.put("first_body_byte_elapsed_ms", elapsed(began));
                    digest.update(buffer, 0, count);
                    received += count;
                    row.put("last_body_progress_elapsed_ms", elapsed(began));
                }
                phase = "response_eof";
                if (input.read() != -1) throw new IOException("extra response bytes");
                row.put("response_eof", true);
                complete = true;
            }
        } catch (Exception failure) {
            List<String> types = failureTypes(failure);
            row.put("failure_type", types.get(0));
            row.put("failure_types", types);
            row.put("failure_phase", phase);
        } finally {
            deadline.shutdownNow();
            try { plain.close(); } catch (IOException ignored) { }
            String actualSha = hex(digest.digest());
            row.put("observed_body_bytes", received);
            row.put("observed_body_sha256", actualSha);
            boolean withinBudget = !expired.get() && elapsed(began) <= timeoutMs;
            row.put("deadline_exceeded", !withinBudget);
            if (complete && !row.containsKey("failure_type") && withinBudget && actualSha.equals(expectedSha256)) {
                row.put("success", true);
                row.put("http_status", 200);
                row.put("complete_response_bytes", received);
                row.put("response_body_sha256", actualSha);
            } else if (!row.containsKey("failure_type")) {
                row.put("failure_type", withinBudget ? "BodyHashMismatch" : "DeadlineExceeded");
                row.put("failure_phase", withinBudget ? "body_identity" : phase);
            }
            row.put("ended_unix_ms", System.currentTimeMillis());
            row.put("elapsed_ms", elapsed(began));
        }
        return Collections.unmodifiableMap(row);
    }

    /** Android JSONObject.put(Object) does not convert a Java List into a JSONArray. */
    public static void appendResult(JSONObject row, Map<String, ?> result) throws JSONException {
        for (Map.Entry<String, ?> entry : result.entrySet()) {
            Object value = entry.getValue();
            if ("failure_types".equals(entry.getKey())) {
                if (!(value instanceof List<?>)) throw new IllegalArgumentException("invalid failure type evidence");
                value = new JSONArray((List<?>) value);
            }
            row.put(entry.getKey(), value);
        }
    }

    // Only fixed type labels: never a class-supplied name, message or stack.
    private static List<String> failureTypes(Throwable failure) {
        List<String> types = new ArrayList<>();
        Set<Throwable> seen = Collections.newSetFromMap(new IdentityHashMap<Throwable, Boolean>());
        Throwable current = failure;
        while (current != null && types.size() < 8 && seen.add(current)) {
            types.add(failureType(current));
            try { current = current.getCause(); }
            catch (Throwable unavailable) { break; }
        }
        return Collections.unmodifiableList(types);
    }

    private static String failureType(Throwable failure) {
        Class<?> type = failure.getClass();
        if (type == javax.net.ssl.SSLHandshakeException.class) return "SSLHandshakeException";
        if (type == javax.net.ssl.SSLProtocolException.class) return "SSLProtocolException";
        if (type == javax.net.ssl.SSLPeerUnverifiedException.class) return "SSLPeerUnverifiedException";
        if (type == javax.net.ssl.SSLKeyException.class) return "SSLKeyException";
        if (type == javax.net.ssl.SSLException.class) return "SSLException";
        if (type == java.security.cert.CertificateExpiredException.class) return "CertificateExpiredException";
        if (type == java.security.cert.CertificateNotYetValidException.class) return "CertificateNotYetValidException";
        if (type == java.security.cert.CertificateParsingException.class) return "CertificateParsingException";
        if (type == java.security.cert.CertificateEncodingException.class) return "CertificateEncodingException";
        if (type == java.security.cert.CertificateRevokedException.class) return "CertificateRevokedException";
        if (type == java.security.cert.CertificateException.class) return "CertificateException";
        if (type == java.security.cert.CertPathValidatorException.class) return "CertPathValidatorException";
        if (type == java.security.cert.CertPathBuilderException.class) return "CertPathBuilderException";
        if (type == java.net.SocketTimeoutException.class) return "SocketTimeoutException";
        if (type == java.net.ConnectException.class) return "ConnectException";
        if (type == java.net.NoRouteToHostException.class) return "NoRouteToHostException";
        if (type == java.net.SocketException.class) return "SocketException";
        if (type == java.io.EOFException.class) return "EOFException";
        if (type == java.io.InterruptedIOException.class) return "InterruptedIOException";
        if (type == java.io.IOException.class) return "IOException";
        if (type == java.lang.SecurityException.class) return "SecurityException";
        if (type == java.lang.IllegalArgumentException.class) return "IllegalArgumentException";
        if (type == java.lang.IllegalStateException.class) return "IllegalStateException";
        if (type == java.lang.UnsupportedOperationException.class) return "UnsupportedOperationException";
        if (type == java.lang.RuntimeException.class) return "RuntimeException";
        if (type == java.lang.Exception.class) return "Exception";
        return "UnknownFailure";
    }

    private static double elapsed(long began) { return (System.nanoTime() - began) / 1000000.0; }
    private static MessageDigest sha256() {
        try { return MessageDigest.getInstance("SHA-256"); }
        catch (Exception impossible) { throw new AssertionError(impossible); }
    }
    private static String hex(byte[] bytes) {
        StringBuilder text = new StringBuilder();
        for (byte value : bytes) text.append(String.format(Locale.ROOT, "%02x", value & 255));
        return text.toString();
    }
    private static final class Headers {
        private final InputStream input;
        private int bytes;
        Headers(InputStream input) { this.input = input; }
        private int read() throws IOException {
            int value = input.read();
            if (value < 0 || ++bytes > 16 * 1024) throw new EOFException("incomplete or oversized HTTP headers");
            return value;
        }
        String line() throws IOException {
            StringBuilder line = new StringBuilder();
            while (true) {
                int value = read();
                if (value == 13) {
                    if (read() != 10) throw new IOException("invalid HTTP header ending");
                    return line.toString();
                }
                if (value < 32 || value > 126) throw new IOException("invalid HTTP header character");
                line.append((char) value);
            }
        }
    }
}
