package covrun

import "testing"

func TestExecFlagQuotesTheExecutable(t *testing.T) {
	saved := Executable
	defer func() { Executable = saved }()
	for exe, want := range map[string]string{
		"":                      "",
		`C:\Program Files\itos`: `"C:\Program Files\itos" ` + ExecArg,
		`/opt/it"s/itos-cc`:     `'/opt/it"s/itos-cc' ` + ExecArg,
		`/opt/"it's"/itos-cc`:   "",
	} {
		Executable = exe
		if got := execFlag(); got != want {
			t.Errorf("execFlag() with %q = %q, want %q", exe, got, want)
		}
	}
}

func TestBridgeEnvSetsGOCOVERDIRAndTheExecBridgeForGoTest(t *testing.T) {
	saved := Executable
	defer func() { Executable = saved }()
	Executable = "/opt/itos-cc"
	got := BridgeEnv("/cov", "-tags=x")
	want := []string{"GOCOVERDIR=/cov", coverDirEnv + "=/cov", `GOFLAGS=-tags=x '-exec="/opt/itos-cc" ` + ExecArg + `'`}
	if len(got) != len(want) {
		t.Fatalf("BridgeEnv = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("BridgeEnv[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	// A path that holds both quotes, or no executable, has no bridge.
	for _, exe := range []string{"", `/opt/"it's"/itos-cc`, `/opt/it's/itos-cc`, `/opt/it"s/itos-cc`} {
		Executable = exe
		if got := BridgeEnv("/cov", ""); len(got) != 1 || got[0] != "GOCOVERDIR=/cov" {
			t.Errorf("BridgeEnv with %q = %q, want GOCOVERDIR alone", exe, got)
		}
	}
}
