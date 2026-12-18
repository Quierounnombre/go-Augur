package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const CHILD_ENV = "AUGUR_SANDBOX_TEST_CHILD"

// Restrict cannot be undone, so it runs in a copy of the test binary.
func TestMain(m *testing.M) {
	dirs := os.Getenv(CHILD_ENV)
	if dirs != "" {
		os.Exit(child(strings.Split(dirs, ":")))
	}
	os.Exit(m.Run())
}

func child(dirs []string) int {
	readable, writable, hidden := dirs[0], dirs[1], dirs[2]
	err := Restrict(Rules{
		ReadExec:  []string{"/usr", "/bin", "/lib", "/lib64", "/etc", "/proc", "/nix/store"},
		Read:      []string{readable},
		ReadWrite: []string{writable},
		Devices:   []string{"/dev"},
	})
	if err != nil {
		fmt.Println("restrict:", err)
		return 1
	}
	check := func(name string, err error, wantOK bool) {
		if (err == nil) == wantOK {
			fmt.Println("ok", name)
			return
		}
		fmt.Println("FAIL", name, err)
	}
	_, err = os.ReadFile(filepath.Join(readable, "file"))
	check("read allowed", err, true)
	_, err = os.ReadFile(filepath.Join(hidden, "secret"))
	check("read hidden", err, false)
	err = os.WriteFile(filepath.Join(readable, "new"), []byte("x"), 0o600)
	check("write read-only", err, false)
	err = os.WriteFile(filepath.Join(writable, "new"), []byte("x"), 0o600)
	check("write writable", err, true)
	err = exec.Command("cat", filepath.Join(hidden, "secret")).Run()
	check("child read hidden", err, false)
	err = exec.Command("cat", filepath.Join(readable, "file")).Run()
	check("child read allowed", err, true)
	err = exec.Command("sh", "-c", "echo x > "+filepath.Join(writable, "from-child")).Run()
	check("child write writable", err, true)
	err = exec.Command("sh", "-c", "echo x > /dev/null").Run()
	check("child write /dev/null", err, true)
	status, err := os.ReadFile("/proc/self/status")
	if err != nil || !strings.Contains(string(status), "NoNewPrivs:\t1") {
		fmt.Println("FAIL no_new_privs", err)
	} else {
		fmt.Println("ok no_new_privs")
	}
	return 0
}

func TestRestrict(t *testing.T) {
	if _, err := ABI(); err != nil {
		t.Skip(err)
	}
	readable, writable, hidden := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(readable, "file"), []byte("visible"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "secret"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), CHILD_ENV+"="+strings.Join([]string{readable, writable, hidden}, ":"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "FAIL") || strings.Count(string(out), "ok ") != 9 {
		t.Fatalf("\n%s", out)
	}
}

func TestHandledAccessGrowsWithABI(t *testing.T) {
	if handledAccess(1)&ACCESS_REFER != 0 || handledAccess(2)&ACCESS_REFER == 0 {
		t.Fatal("REFER")
	}
	if handledAccess(2)&ACCESS_TRUNCATE != 0 || handledAccess(3)&ACCESS_TRUNCATE == 0 {
		t.Fatal("TRUNCATE")
	}
	if handledAccess(4)&ACCESS_IOCTL_DEV != 0 || handledAccess(5)&ACCESS_IOCTL_DEV == 0 {
		t.Fatal("IOCTL_DEV")
	}
}
