package coveragetools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"

	"github.com/donvargax/itos-cc/internal/coverage/port"
)

// BloodReach is the coverage domain's StaticReach over Blood's own command
// line, asked in the package's folder. Blood keeps one index for a package,
// and two commands on it cancel each other, so its callers ask one at a time.
type BloodReach struct {
	// Execute runs one command in a process group it owns; nil runs it as it
	// is.
	Execute func(context.Context, *exec.Cmd) error
}

var _ port.StaticReach = BloodReach{}

// ask runs blood with args in dir and decodes the JSON object or array it
// prints, whatever it exits with: a refusal exits 2 and says why.
func (b BloodReach) ask(ctx context.Context, dir string, args []string, into any) (string, error) {
	command := "blood " + strings.Join(args, " ")
	cmd := exec.CommandContext(ctx, "blood", args...)
	cmd.Dir = dir
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	execute := b.Execute
	if execute == nil {
		execute = func(_ context.Context, cmd *exec.Cmd) error { return cmd.Run() }
	}
	err := execute(ctx, cmd)
	if cause := context.Cause(ctx); cause != nil {
		return command, cause
	}
	var exited *exec.ExitError
	if err != nil && !errors.As(err, &exited) {
		failed := port.ReachFailed{Command: command, Reason: err.Error(), Missing: errors.Is(err, exec.ErrNotFound)}
		var cleanup port.CleanupFailed
		if errors.As(err, &cleanup) {
			failed.Cleanup = &cleanup
		}
		return command, failed
	}
	text := bytes.TrimSpace(out.Bytes())
	var refused struct {
		Error, Message string
	}
	if bytes.HasPrefix(text, []byte("{")) && json.Unmarshal(text, &refused) == nil && refused.Error != "" {
		return command, port.ReachFailed{Command: command, Reason: refused.Message}
	}
	if failed := json.Unmarshal(text, into); failed != nil {
		reason := strings.TrimSpace(said.String())
		if reason == "" {
			reason = "it printed no JSON: " + failed.Error()
		}
		return command, port.ReachFailed{Command: command, Reason: reason}
	}
	return command, nil
}

// Definitions are what blood map --outline names in file.
func (b BloodReach) Definitions(ctx context.Context, dir, file string) ([]port.Definition, error) {
	var found []struct{ Name, Kind, Sig string }
	if _, err := b.ask(ctx, dir, []string{"map", "--outline", "--all", "--json", "--file", file}, &found); err != nil {
		return nil, err
	}
	out := make([]port.Definition, len(found))
	for i, d := range found {
		out[i] = port.Definition{Name: d.Name, Kind: d.Kind, Signature: d.Sig}
	}
	return out, nil
}

// Reaching are the names of the tests blood test --list --all-reaching
// picks for target.
func (b BloodReach) Reaching(ctx context.Context, dir, target string) ([]string, error) {
	var listed struct {
		Choices []struct{ Name string }
		bloodRefusals
	}
	command, err := b.ask(ctx, dir, []string{"test", "--json", "--list", "--all-reaching", target}, &listed)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(listed.Choices))
	for i, c := range listed.Choices {
		names[i] = c.Name
	}
	return reached(command, names, listed.bloodRefusals)
}

type bloodRefusals struct {
	Refusals []struct{ Why string }
}

// reached is what a listing of names that refused r says: names when it
// refused nothing, none when its sole refusal is that no test matches, and
// otherwise a failure, a package that does not check refusing beside the
// tests it could still pick.
func reached(command string, names []string, r bloodRefusals) ([]string, error) {
	switch {
	case len(r.Refusals) == 0:
		return names, nil
	case len(r.Refusals) == 1 && r.Refusals[0].Why == "no matching tests" && len(names) == 0:
		return nil, nil
	}
	why := make([]string, len(r.Refusals))
	for i, one := range r.Refusals {
		why[i] = one.Why
	}
	return nil, port.ReachFailed{Command: command, Reason: strings.Join(why, "; ")}
}
