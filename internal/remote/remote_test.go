package remote

import (
	"slices"
	"strings"
	"testing"
)

func logs() Command {
	return Command{Run: []string{"journalctl", "-u", "{unit}", "-n", "200"}, Params: map[string]string{"unit": "[a-z0-9@._-]+"}}
}

func TestValidate(t *testing.T) {
	cases := map[string]struct {
		cmd       Command
		shellSafe bool
		want      string
	}{
		"ok":            {logs(), true, ""},
		"empty":         {Command{}, false, "runs nothing"},
		"undeclared":    {Command{Run: []string{"cat", "{file}"}}, false, "no regex"},
		"unused":        {Command{Run: []string{"df"}, Params: map[string]string{"x": "a"}}, false, "never used"},
		"bad regex":     {Command{Run: []string{"{x}"}, Params: map[string]string{"x": "("}}, false, "parameter x"},
		"bad approve":   {Command{Run: []string{"df"}, Approve: "always"}, false, "approve"},
		"shell unsafe":  {Command{Run: []string{"echo", "a;b"}}, true, "remote shell"},
		"gate any word": {Command{Run: []string{"echo", "1 hour ago"}}, false, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := tc.cmd.Validate("cmd", tc.shellSafe)
			if tc.want == "" && err != nil {
				t.Fatal(err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	if err := (Command{Run: []string{"df"}}).Validate("Bad Name", false); err == nil {
		t.Fatal("bad command name accepted")
	}
}

func TestArgv(t *testing.T) {
	argv, err := logs().Argv(map[string]string{"unit": "nginx.service"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(argv, []string{"journalctl", "-u", "nginx.service", "-n", "200"}) {
		t.Fatalf("got %v", argv)
	}
	refused := map[string]map[string]string{
		"missing":       {},
		"unknown":       {"unit": "a", "extra": "b"},
		"no match":      {"unit": "NGINX"},
		"shell":         {"unit": "a;reboot"},
		"space":         {"unit": "a b"},
		"option":        {"unit": "-f"},
		"substitution":  {"unit": "$(id)"},
		"partial match": {"unit": "a\nb"},
		"too long":      {"unit": strings.Repeat("a", MAX_VALUE_LEN+1)},
	}
	for name, values := range refused {
		if _, err := logs().Argv(values); err == nil {
			t.Fatalf("%s: accepted %v", name, values)
		}
	}
}

func TestWireRoundTrip(t *testing.T) {
	call := Call{Name: "logs", Values: map[string]string{"unit": "nginx", "lines": "50"}}
	line := Wire(call)
	if line != "logs lines=50 unit=nginx" {
		t.Fatalf("got %q", line)
	}
	parsed, err := ParseWire(line)
	if err != nil || parsed.Name != "logs" || parsed.Values["unit"] != "nginx" || parsed.Values["lines"] != "50" {
		t.Fatalf("got %+v, %v", parsed, err)
	}
	for _, bad := range []string{"", "   ", "logs unit", "logs =x", "logs a=1 a=2"} {
		if _, err := ParseWire(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestDirectWrapsWithLimits(t *testing.T) {
	words := Direct([]string{"df", "-h"}, Limits{}.WithDefaults())
	line := strings.Join(words, " ")
	want := "timeout -k 5 20 nice -n 19 ionice -c 3 prlimit --nproc=32 --as=536870912 df -h"
	if line != want {
		t.Fatalf("got  %q\nwant %q", line, want)
	}
	for _, word := range words {
		if !SafeWord(word) {
			t.Fatalf("%q would be changed by a shell", word)
		}
	}
}
