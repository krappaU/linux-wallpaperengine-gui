package gpumem

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const engineName = "linux-wallpaperengine"

// clockTicksPerSecond is USER_HZ, which is 100 on every Linux architecture
// this application runs on.
const clockTicksPerSecond = 100

// EngineMemory describes the wallpaper engine processes of the current user.
type EngineMemory struct {
	// Count is the number of engine processes.
	Count int
	// ResidentMiB is engine memory currently in VRAM.
	ResidentMiB uint64
	// EvictedMiB is engine VRAM the driver has moved out to system RAM
	// (amdgpu only).
	EvictedMiB uint64
	// YoungestAge is the age of the most recently started engine.
	YoungestAge time.Duration
}

// Engines reads the GPU memory of the current user's linux-wallpaperengine
// processes from /proc/<pid>/fdinfo. Each DRM client is counted once, even
// when several file descriptors or processes share it.
func Engines() EngineMemory {
	var result EngineMemory
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return result
	}

	uptime := systemUptime()
	seenClients := make(map[string]bool)
	userID := uint32(os.Getuid())

	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		processDir := filepath.Join("/proc", entry.Name())
		if !isEngine(processDir, userID) {
			continue
		}
		result.Count++

		if started, ok := processStart(processDir); ok && uptime > 0 {
			age := uptime - started
			if result.Count == 1 || age < result.YoungestAge {
				result.YoungestAge = age
			}
		}

		resident, evicted := clientMemory(processDir, seenClients)
		result.ResidentMiB += resident
		result.EvictedMiB += evicted
	}

	result.ResidentMiB /= 1024
	result.EvictedMiB /= 1024
	return result
}

// isEngine reports whether the process belongs to userID and runs the engine
// binary (argv[0] is linux-wallpaperengine, with or without a path).
func isEngine(processDir string, userID uint32) bool {
	info, err := os.Stat(processDir)
	if err != nil {
		return false
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != userID {
		return false
	}
	cmdline, err := os.ReadFile(filepath.Join(processDir, "cmdline"))
	if err != nil || len(cmdline) == 0 {
		return false
	}
	argv0, _, _ := strings.Cut(string(cmdline), "\x00")
	return filepath.Base(argv0) == engineName
}

// clientMemory sums drm-memory-vram and amd-evicted-vram (KiB) over the
// process's DRM clients not seen before.
func clientMemory(processDir string, seenClients map[string]bool) (residentKiB, evictedKiB uint64) {
	fdinfoFiles, err := filepath.Glob(filepath.Join(processDir, "fdinfo", "*"))
	if err != nil {
		return 0, 0
	}
	for _, path := range fdinfoFiles {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		var clientID string
		var resident, evicted uint64
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			key, value, found := strings.Cut(scanner.Text(), ":")
			if !found {
				continue
			}
			switch key {
			case "drm-client-id":
				clientID = strings.TrimSpace(value)
			case "drm-memory-vram":
				resident = parseKiB(value)
			case "amd-evicted-vram":
				evicted = parseKiB(value)
			}
		}
		_ = file.Close()
		if clientID == "" || seenClients[clientID] {
			continue
		}
		seenClients[clientID] = true
		residentKiB += resident
		evictedKiB += evicted
	}
	return residentKiB, evictedKiB
}

// parseKiB converts "123 KiB" / "4 MiB" / "1 GiB" to KiB.
func parseKiB(raw string) uint64 {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return 0
	}
	value, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil {
		return 0
	}
	if len(fields) > 1 {
		switch fields[1] {
		case "MiB":
			value *= 1024
		case "GiB":
			value *= 1024 * 1024
		}
	}
	return value
}

// processStart returns how long after boot the process started.
func processStart(processDir string) (time.Duration, bool) {
	data, err := os.ReadFile(filepath.Join(processDir, "stat"))
	if err != nil {
		return 0, false
	}
	// Fields after "(comm)"; comm may contain spaces. starttime is field 22,
	// which is index 19 after the closing parenthesis.
	closing := strings.LastIndexByte(string(data), ')')
	if closing < 0 {
		return 0, false
	}
	fields := strings.Fields(string(data[closing+1:]))
	if len(fields) < 20 {
		return 0, false
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return 0, false
	}
	return time.Duration(ticks) * time.Second / clockTicksPerSecond, true
}

func systemUptime() time.Duration {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	seconds, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}
