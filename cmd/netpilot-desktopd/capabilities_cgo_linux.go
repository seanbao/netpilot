//go:build linux && !android && cgo

package main

/*
// AllThreadsSyscall cannot reach C-created threads. Clear inheritance in the
// ELF constructor, while the executable still has its initial thread.
#include <linux/capability.h>
#include <sys/prctl.h>
#include <sys/syscall.h>
#include <unistd.h>

__attribute__((constructor(101))) static void clear_child_capabilities(void) {
	struct __user_cap_header_struct header = {_LINUX_CAPABILITY_VERSION_3, 0};
	struct __user_cap_data_struct data[2];
	if (syscall(SYS_capget, &header, data) < 0) _exit(126);
	if (!(data[0].inheritable | data[1].inheritable)) return;
	data[0].inheritable = data[1].inheritable = 0;
	if (prctl(PR_CAP_AMBIENT, PR_CAP_AMBIENT_CLEAR_ALL, 0L, 0L, 0L) < 0 ||
	    syscall(SYS_capset, &header, data) < 0) _exit(126);
}
*/
import "C"
