package features

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/cucumber/godog"
)

// everyMutationCheck declares each rule of checks.mutation that no flag
// declares, so a scenario asserting that a finding fails says what holds it
// (#133); uncovered is each scenario's own --fail-uncovered.
const everyMutationCheck = "checks: {mutation: {survivors: true, flaky: true, freshness: true, sample: true}}\n"

// checksSteps adds the mutation rules to whatever itos-cc.yaml the
// scenario's fixture wrote, in the working tree or committed, as a counted
// run judges the commit's file.
func checksSteps(sc *godog.ScenarioContext, w *world) {
	declare := func() error {
		text, err := w.readIn(w.dir, "itos-cc.yaml")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		// A fixture may have declared them already; the key is taken once.
		if strings.Contains(string(text), everyMutationCheck) {
			return nil
		}
		return w.write("itos-cc.yaml", string(text)+everyMutationCheck)
	}
	sc.Step(`^itos-cc\.yaml also declares every mutation check$`, declare)
	sc.Step(`^a commit adds every mutation check to itos-cc\.yaml$`, func() error {
		if err := declare(); err != nil {
			return err
		}
		if err := w.git("add", "itos-cc.yaml"); err != nil {
			return err
		}
		return w.git("commit", "-qm", "declare every mutation check")
	})
}
