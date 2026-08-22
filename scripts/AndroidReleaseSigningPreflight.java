import java.io.InputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.KeyStore;
import java.security.MessageDigest;
import java.security.PrivateKey;
import java.security.cert.X509Certificate;
import java.util.HexFormat;

/** Read-only signing check. Secrets come only from the environment and are never printed. */
class AndroidReleaseSigningPreflight {
    public static void main(String[] args) {
        String stage = "keystore_open";
        try {
            var env = System.getenv();
            var store = KeyStore.getInstance(env.getOrDefault("NETPILOT_ANDROID_KEYSTORE_TYPE", "JKS"));
            try (InputStream input = Files.newInputStream(Path.of(env.get("NETPILOT_ANDROID_KEYSTORE")))) {
                store.load(input, env.get("NETPILOT_ANDROID_STORE_PASSWORD").toCharArray());
            }
            stage = "private_key_access";
            String alias = env.get("NETPILOT_ANDROID_KEY_ALIAS");
            if (!store.isKeyEntry(alias) ||
                !(store.getKey(alias, env.get("NETPILOT_ANDROID_KEY_PASSWORD").toCharArray()) instanceof PrivateKey)) {
                throw new IllegalArgumentException();
            }
            stage = "certificate_type";
            if (!(store.getCertificate(alias) instanceof X509Certificate certificate)) {
                throw new IllegalArgumentException();
            }
            stage = "certificate_validity";
            certificate.checkValidity();
            stage = "certificate_pin";
            String actual = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(certificate.getEncoded()));
            String expected = env.get("NETPILOT_ANDROID_CERT_SHA256").replaceAll("[:\\s]", "").toLowerCase(java.util.Locale.ROOT);
            if (!actual.equals(expected)) throw new IllegalArgumentException();
            stage = "production_identity";
            if (certificate.getSubjectX500Principal().getName().toLowerCase(java.util.Locale.ROOT).contains("android debug")) {
                throw new IllegalArgumentException();
            }
            System.out.println("android_release_signing_private_key=verified");
            System.out.println("android_release_signing_certificate_validity=verified");
            System.out.println("android_release_signing_certificate_pin=verified");
        } catch (Exception error) {
            // Provider exceptions can echo an alias/path or other operator supplied values.
            System.err.println("android release signing authority: failed at " + stage);
            System.exit(2);
        }
    }
}
