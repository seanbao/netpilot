// The only executable in the package that may receive a file capability.
#define _GNU_SOURCE
#include <fcntl.h>
#include <linux/capability.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <sys/stat.h>
#include <sys/syscall.h>
#include <sys/xattr.h>
#include <errno.h>
#include <unistd.h>

static void set_caps(unsigned mask) {
    struct __user_cap_header_struct header = {_LINUX_CAPABILITY_VERSION_3, 0};
    struct __user_cap_data_struct caps[2] = {{0}};
    caps[0].effective = caps[0].permitted = caps[0].inheritable = mask;
    if (syscall(SYS_capset, &header, caps) < 0) _exit(126);
}

static void deny(void) {
    set_caps(0);
    _exit(126);
}

// The parent is already pinned and trusted. Validate the opened inode itself.
static int checked_open(int parent, const char *name, mode_t type) {
    int flags = O_RDONLY | O_NOFOLLOW | O_CLOEXEC;
    int fd = openat(parent, name, flags | (type == S_IFDIR ? O_DIRECTORY : O_NONBLOCK));
    struct stat st;
    if (fd < 0 || fstat(fd, &st) < 0 || (st.st_mode & S_IFMT) != type ||
        st.st_uid != 0 || (st.st_mode & 0022) || (type == S_IFREG && st.st_nlink != 1))
        deny();
    return fd;
}

static int descend(int parent, const char *name) {
    int dir = checked_open(parent, name, S_IFDIR);
    close(parent);
    return dir;
}

static void validate_args(int argc, char **argv) {
    for (int i = 1; i < argc; i++) {
        const char *arg = argv[i];
        if (!strcmp(arg, "--print-ready-json") || !strcmp(arg, "--exit-on-stdin-close") ||
            !strcmp(arg, "--adopt-routing-policy") || !strcmp(arg, "--resume-session") ||
            !strcmp(arg, "--system-proxy") || !strcmp(arg, "--tun"))
            continue;
        if (++i == argc) deny();
        if (!strcmp(arg, "--gui-executable") && !strcmp(argv[i], "/opt/netpilot/netpilot")) continue;
        if (!strcmp(arg, "--listen") && !strcmp(argv[i], "127.0.0.1:0")) continue;
        if ((!strcmp(arg, "--data-dir") || !strcmp(arg, "--runtime-dir")) && argv[i][0] == '/') continue;
        deny();
    }
}

int main(int argc, char **argv) {
    uid_t uid = getuid();
    if (!uid || uid != geteuid() || getgid() != getegid()) deny();

    int root = checked_open(AT_FDCWD, "/", S_IFDIR);
    int state = checked_open(root, "var", S_IFDIR);
    state = descend(state, "lib");
    state = descend(state, "netpilot");
    state = descend(state, "tun-authorized-uids");
    char user[32];
    snprintf(user, sizeof(user), "%lu", (unsigned long)uid);
    close(checked_open(state, user, S_IFREG));
    close(state);

    int bundle = descend(root, "opt");
    bundle = descend(bundle, "netpilot");
    int daemon = checked_open(bundle, "netpilot-desktopd", S_IFREG);
    close(bundle);
    char magic[4];
    struct stat st;
    if (fstat(daemon, &st) < 0 || st.st_gid != 0 || (st.st_mode & 07777) != 0755 ||
        pread(daemon, magic, sizeof(magic), 0) != sizeof(magic) || memcmp(magic, "\177ELF", 4))
        deny();
    if (fgetxattr(daemon, "security.capability", NULL, 0) >= 0 ||
        (errno != ENODATA && errno != ENOTSUP))
        deny();

    validate_args(argc, argv);
    const char *const names[] = {"HOME", "USER", "LOGNAME", "XDG_CONFIG_HOME", "XDG_DATA_HOME",
        "XDG_CACHE_HOME", "XDG_RUNTIME_DIR", "XDG_CURRENT_DESKTOP", "DESKTOP_SESSION", "DISPLAY",
        "WAYLAND_DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "LANG", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "TZ"};
    char *env[sizeof(names) / sizeof(*names) + 2] = {
        "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"};
    size_t count = 1;
    for (size_t i = 0; i < sizeof(names) / sizeof(*names); i++) {
        const char *value = getenv(names[i]);
        if (value && asprintf(&env[count++], "%s=%s", names[i], value) < 0) deny();
    }

    struct __user_cap_header_struct header = {_LINUX_CAPABILITY_VERSION_3, 0};
    struct __user_cap_data_struct caps[2];
    if (syscall(SYS_capget, &header, caps) < 0 ||
        prctl(PR_CAP_AMBIENT, PR_CAP_AMBIENT_CLEAR_ALL, 0L, 0L, 0L) < 0) deny();
    unsigned mask = caps[0].permitted & (1U << CAP_NET_ADMIN);
    set_caps(mask);
    if (mask && prctl(PR_CAP_AMBIENT, PR_CAP_AMBIENT_RAISE, CAP_NET_ADMIN, 0L, 0L) < 0) deny();

    argv[0] = "/opt/netpilot/netpilot-desktopd";
    fexecve(daemon, argv, env);
    deny();
}
