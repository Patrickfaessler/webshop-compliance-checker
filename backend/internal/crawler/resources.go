package crawler

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// minFreeForParallel is the free memory below which the crawl uses one tab only (C-7b, as C-5e): each tab costs
// roughly 100–300 MB.
const minFreeForParallel = 2 << 30

// ParallelTabs returns the number of tabs to use for a requested value ("" = default from DefaultOptions):
// clamped to 1…MaxParallel, and 1 when the host has less than 2 GB available memory.
func ParallelTabs(requested string) int {
	n := DefaultOptions().Parallel
	if v, err := strconv.Atoi(strings.TrimSpace(requested)); err == nil {
		n = v
	}
	if n < 1 {
		n = 1
	}
	if n > MaxParallel {
		n = MaxParallel
	}
	if free, ok := availableMemory(); ok && free < minFreeForParallel {
		return 1
	}
	return n
}

// availableMemory reads MemAvailable from /proc/meminfo (Linux); ok is false elsewhere.
func availableMemory() (uint64, bool) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "MemAvailable:"); ok {
			kb, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
			return kb << 10, err == nil
		}
	}
	return 0, false
}
