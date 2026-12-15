package gpumem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseKiB(t *testing.T) {
	cases := map[string]uint64{"\t2048 KiB": 2048, " 3 MiB": 3072, "1 GiB": 1048576, "": 0, "x KiB": 0}
	for input, want := range cases {
		if got := parseKiB(input); got != want {
			t.Errorf("parseKiB(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestClientMemoryCountsEachClientOnce(t *testing.T) {
	processDir := t.TempDir()
	fdinfoDir := filepath.Join(processDir, "fdinfo")
	if err := os.Mkdir(fdinfoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	client := "drm-driver:\tamdgpu\ndrm-client-id:\t42\ndrm-memory-vram:\t1024 KiB\namd-evicted-vram:\t512 KiB\n"
	for _, name := range []string{"5", "6"} { // two fds sharing one client
		if err := os.WriteFile(filepath.Join(fdinfoDir, name), []byte(client), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(fdinfoDir, "7"), []byte("pos:\t0\nflags:\t02\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	resident, evicted := clientMemory(processDir, map[string]bool{})
	if resident != 1024 || evicted != 512 {
		t.Fatalf("clientMemory = %d, %d KiB; want 1024, 512", resident, evicted)
	}
}
