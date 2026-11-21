// Link only into the test launcher. Map its root to a temporary directory
// and model credentials without changing the test runner's privileges.
#define _GNU_SOURCE
#include <fcntl.h>
#include <linux/capability.h>
#include <stdarg.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <sys/stat.h>
#include <sys/syscall.h>
#include <unistd.h>

int __real_openat(int, const char *, int, ...);
int __real_fstat(int, struct stat *);
int __real_fexecve(int, char *const [], char *const []);
uid_t __wrap_getuid(void) { return 1234; }
uid_t __wrap_geteuid(void) { return 1234; }

int __wrap_openat(int dir, const char *name, int flags, ...) {
    if (dir == AT_FDCWD && !strcmp(name, "/")) name = getenv("TEST_LAUNCH_ROOT");
    return __real_openat(dir, name, flags);
}

int __wrap___openat_2(int dir, const char *name, int flags) {
    return __wrap_openat(dir, name, flags);
}

int __wrap_fstat(int fd, struct stat *st) {
    int result = __real_fstat(fd, st);
    if (!result) st->st_uid = st->st_gid = 0;
    return result;
}

static unsigned mask;
static int cleared, raised, caps_set;
long __wrap_syscall(long number, ...) {
    va_list args;
    va_start(args, number);
    struct __user_cap_header_struct *header = va_arg(args, struct __user_cap_header_struct *);
    struct __user_cap_data_struct *data = va_arg(args, struct __user_cap_data_struct *);
    va_end(args);
    if (header->version != _LINUX_CAPABILITY_VERSION_3 || header->pid) abort();
    if (number == SYS_capget) {
        memset(data, 0, 2 * sizeof(*data));
        mask = getenv("TEST_LAUNCH_CAP") ? (1U << CAP_NET_ADMIN) : 0;
        data[0].permitted = mask;
    } else if (number == SYS_capset) {
        if (data[0].effective != mask || data[0].permitted != mask ||
            data[0].inheritable != mask || data[1].effective ||
            data[1].permitted || data[1].inheritable) abort();
        caps_set = 1;
    } else abort();
    return 0;
}

int __wrap_prctl(int option, ...) {
    va_list args;
    va_start(args, option);
    int command = va_arg(args, int);
    if (option != PR_CAP_AMBIENT) abort();
    if (command == PR_CAP_AMBIENT_CLEAR_ALL) cleared = 1;
    else if (command == PR_CAP_AMBIENT_RAISE && va_arg(args, int) == CAP_NET_ADMIN &&
             cleared && caps_set && mask) raised = 1;
    else abort();
    va_end(args);
    return 0;
}

int __wrap_fexecve(int fd, char *const argv[], char *const env[]) {
    if (!cleared || !caps_set || (raised != (mask != 0))) abort();
    return __real_fexecve(fd, argv, env);
}
