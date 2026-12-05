package gotool

import "testing"

func TestShellRunsALineThroughTheSystemsShell(t *testing.T) {
	if name, args := Shell("linux")("exit 3"); name != "sh" || len(args) != 2 || args[0] != "-c" || args[1] != "exit 3" {
		t.Errorf("linux: %s %q", name, args)
	}
	if name, args := Shell("windows")("exit 3"); name != "cmd" || args[0] != "/C" {
		t.Errorf("windows: %s %q", name, args)
	}
}

func TestEnvValueIsTheLastOneSet(t *testing.T) {
	env := []string{"A=1", "path=x", "PATH=y", "A=2"}
	if envValue(env, "A") != "2" || envValue(env, "PATH") != "y" || envValue(env, "B") != "" {
		t.Errorf("envValue wrong for %q", env)
	}
}
