package main

/*
#include <libproc.h>
#include <sys/resource.h>

static int footprint(int pid, unsigned long long *out) {
	struct rusage_info_v2 info;
	int ret = proc_pid_rusage(pid, RUSAGE_INFO_V2, (rusage_info_t *)&info);
	if (ret == 0) {
		*out = info.ri_phys_footprint;
	}
	return ret;
}
*/
import "C"

// processFootprint returns the memory a process is charged with, which is
// the figure Activity Monitor shows. It counts memory that was compressed or
// swapped out, which the resident size leaves out. It fails for processes of
// other users unless running as root.
func processFootprint(pid int32) (uint64, bool) {
	var bytes C.ulonglong
	if C.footprint(C.int(pid), &bytes) != 0 {
		return 0, false
	}
	return uint64(bytes), true
}
