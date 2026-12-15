package gpumem

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

const (
	memInfoPath    = "/proc/driver/nvidia/mem_info"
	drmClassPath   = "/sys/class/drm"
	driDebugDirDir = "/sys/kernel/debug/dri"
)

// Sample is one GPU-memory reading. UsedMiB and TotalMiB describe the busy
// memory of the device with the highest utilization.
type Sample struct {
	Available bool
	UsedMiB   uint64
	TotalMiB  uint64
	Percent   float64
}

var (
	smiProbeOnce sync.Once
	smiPath      string
)

// busier reports whether candidate has a higher used/total ratio than current.
// If current.TotalMiB is zero, candidate is considered busier.
func busier(candidate, current Sample) bool {
	if current.TotalMiB == 0 {
		return true
	}
	return candidate.UsedMiB*current.TotalMiB > current.UsedMiB*candidate.TotalMiB
}

// Usage returns current GPU memory usage.
// Available is false when no GPU memory source could be read.
func Usage() Sample {
	sample := readNvidia()
	if !sample.Available {
		sample, _ = readDrmVram()
		if sample.Available {
			sample = readAmdDebugfs(sample)
		}
	}
	if !sample.Available {
		return Sample{}
	}

	if sample.UsedMiB > sample.TotalMiB {
		sample.UsedMiB = sample.TotalMiB
	}
	if sample.TotalMiB > 0 {
		sample.Percent = 100 * float64(sample.UsedMiB) / float64(sample.TotalMiB)
	}
	return sample
}

// readNvidia queries NVIDIA video memory via nvidia-smi first and falls back
// to the kernel procfs interface used by proprietary drivers.
func readNvidia() Sample {
	if sample, ok := readNvidiaSmi(); ok {
		return sample
	}
	sample, _ := readNvidiaProcMemInfo()
	return sample
}

func readNvidiaSmi() (Sample, bool) {
	smiProbeOnce.Do(func() {
		path, err := exec.LookPath("nvidia-smi")
		if err == nil {
			smiPath = path
		}
	})
	if smiPath == "" {
		return Sample{}, false
	}

	out, err := runCapture(smiPath, "--query-gpu=memory.used,memory.total", "--format=csv,noheader,nounits")
	if err != nil {
		return Sample{}, false
	}

	var sample Sample
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, ",")
		if len(fields) < 2 {
			continue
		}
		used, err1 := strconv.ParseUint(strings.TrimSpace(fields[0]), 10, 64)
		total, err2 := strconv.ParseUint(strings.TrimSpace(fields[1]), 10, 64)
		if err1 != nil || err2 != nil || total == 0 {
			continue
		}
		candidate := Sample{UsedMiB: used, TotalMiB: total}
		if busier(candidate, sample) {
			sample = Sample{Available: true, UsedMiB: used, TotalMiB: total}
		}
	}
	return sample, sample.TotalMiB > 0
}

func readNvidiaProcMemInfo() (Sample, bool) {
	data, err := os.ReadFile(memInfoPath)
	if err != nil {
		return Sample{}, false
	}

	var sample Sample
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "memory" {
			continue
		}
		used, err1 := parseMiB(fields[1])
		total, err2 := parseMiB(fields[2])
		if err1 != nil || err2 != nil || total == 0 {
			continue
		}
		candidate := Sample{UsedMiB: used, TotalMiB: total}
		if busier(candidate, sample) {
			sample = Sample{Available: true, UsedMiB: used, TotalMiB: total}
		}
	}
	return sample, sample.TotalMiB > 0
}

// readDrmVram returns the busiest DRM card's VRAM usage. Cards without the
// mem_info_vram_* attributes are skipped; a driver without any readable card
// yields Available=false.
func readDrmVram() (Sample, bool) {
	entries, err := os.ReadDir(drmClassPath)
	if err != nil {
		return Sample{}, false
	}

	var sample Sample
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "card") {
			continue
		}
		deviceDir := drmClassPath + "/" + entry.Name() + "/device"
		used, err1 := readDrmUint(deviceDir + "/mem_info_vram_used")
		total, err2 := readDrmUint(deviceDir + "/mem_info_vram_total")
		if err1 != nil || err2 != nil || total == 0 {
			continue
		}
		usedMiB := used / (1 << 20)
		totalMiB := total / (1 << 20)
		candidate := Sample{UsedMiB: usedMiB, TotalMiB: totalMiB}
		if busier(candidate, sample) {
			sample = Sample{Available: true, UsedMiB: usedMiB, TotalMiB: totalMiB}
		}
	}
	return sample, sample.TotalMiB > 0
}

// readAmdDebugfs prefers per-device amdgpu debugfs values when they are
// readable (usually needs root) and otherwise returns the sysfs sample unchanged.
func readAmdDebugfs(sample Sample) Sample {
	entries, err := os.ReadDir(driDebugDirDir)
	if err != nil {
		return sample
	}

	var best Sample
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "card") {
			continue
		}
		dir := driDebugDirDir + "/" + entry.Name()
		vram, err := readDrmUint(dir + "/amdgpu_vram_aperture_used")
		if err != nil {
			continue
		}
		total, err := readDrmUint(dir + "/amdgpu_vram_aperture_total")
		if err != nil || total == 0 {
			continue
		}
		usedMiB := vram / (1 << 20)
		totalMiB := total / (1 << 20)
		candidate := Sample{UsedMiB: usedMiB, TotalMiB: totalMiB}
		if busier(candidate, best) {
			best = Sample{Available: true, UsedMiB: usedMiB, TotalMiB: totalMiB}
		}
	}

	if best.TotalMiB > 0 {
		return best
	}
	return sample
}

func readDrmUint(path string) (uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
}

// parseMiB accepts "1024" or "1024 MiB"-ish values and returns MiB.
func parseMiB(raw string) (uint64, error) {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return 0, strconv.ErrSyntax
	}
	return strconv.ParseUint(fields[0], 10, 64)
}

// runCapture runs a command and returns its trimmed standard output.
func runCapture(path string, args ...string) (string, error) {
	out, err := exec.Command(path, args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
