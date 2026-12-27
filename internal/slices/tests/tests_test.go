// The tests are in the slice's own package. The scenarios of
// features/tests.feature hold the command through its binary and in process;
// these hold what Run does with what the ports give and fail with, through
// porttest's fake, which no scenario can make a file fail to read in.
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

type ports struct {
	files     domain.Files
	languages []domain.Language
	history   domain.History
}

func (p ports) TestsFiles() domain.Files          { return p.files }
func (p ports) TestsLanguages() []domain.Language { return p.languages }
func (p ports) TestsEnv() func(string) string     { return func(string) string { return "" } }
func (p ports) TestsHistory() domain.History      { return p.history }
func (ports) TestsInspector() domain.Inspector    { return nil }
func (ports) TestsCoverage() domain.Coverage      { return nil }

func run(t *testing.T, files domain.Files, c Check) (code int, stdout, stderr string) {
	t.Helper()
	h, err := NewHandler(t.Context(), ports{files: files})
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code = c.Run(t.Context(), &cli.UI{Stdout: &out, Stderr: &errOut}, h)
	return code, out.String(), errOut.String()
}

var cart = "Feature: Cart\n\n  @smoke @ID-CART-01\n  Scenario: a\n\n  @ID-CART-02\n  Scenario: b\n"

func TestRunSaysACompleteSmokeSetIsComplete(t *testing.T) {
	code, stdout, stderr := run(t, porttest.Files{"features/cart.feature": cart}, Check{Features: "features", SmokeTag: "@smoke"})
	if code != 0 || stdout != "smoke set complete: 1 feature file, 1 scenario, 0 unit tests\n" || stderr != "" {
		t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestRunTakesTheSmokeTagWithOrWithoutItsAt(t *testing.T) {
	files := porttest.Files{"features/cart.feature": "Feature: Cart\n\n  @core @ID-CART-01\n  Scenario: a\n"}
	if code, _, _ := run(t, files, Check{Features: "features", SmokeTag: "core"}); code != 0 {
		t.Errorf("code = %d", code)
	}
}

func TestRunWordsEachFindingAsAProblemWithItsFix(t *testing.T) {
	files := porttest.Files{"specs/cart.feature": "Feature: Cart\n\n  @ID-CART-01\n  Scenario: a\n\n  @smoke @wip\n  Scenario: b\n"}
	code, stdout, stderr := run(t, files, Check{Features: "specs", SmokeTag: "@smoke", JSON: true})
	if code != cli.CodeNo {
		t.Errorf("code = %d", code)
	}
	var object struct {
		OK       bool `json:"ok"`
		Problems []struct {
			Rule, Message, Fix, File string
			Line                     int
		}
	}
	if err := json.Unmarshal([]byte(stdout), &object); err != nil {
		t.Fatalf("%v: %q", err, stdout)
	}
	var rules []string
	for _, p := range object.Problems {
		rules = append(rules, p.Rule)
		if p.Fix == "" || p.File != "cart.feature" {
			t.Errorf("%s has fix %q and file %q", p.Rule, p.Fix, p.File)
		}
	}
	if got, want := strings.Join(rules, " "), "smoke.wip smoke.missing"; got != want || object.OK || stderr != "" {
		t.Errorf("rules %q, ok %v, stderr %q", got, object.OK, stderr)
	}
	if object.Problems[0].Line != 7 {
		t.Errorf("the wip problem's line = %d", object.Problems[0].Line)
	}
}

func TestProblemOfWordsAPackageAndAScenarioByItsID(t *testing.T) {
	p := problemOf(domain.Finding{Rule: domain.Missing, Subject: "./a", Package: true}, "@smoke")
	if !strings.Contains(p.Message, "./a has a Test function and no //itoscc:smoke test") || p.Fix == "" || p.Subject("file") != "./a" {
		t.Errorf("%+v", p)
	}
	p = problemOf(domain.Finding{Rule: domain.WIP, Subject: "a.feature", ID: "@ID-A-01"}, "@core")
	if !strings.Contains(p.Message, "@ID-A-01 of a.feature is tagged @core and @wip") {
		t.Errorf("message = %q", p.Message)
	}
}

type broken struct{ domain.Files }

func (broken) List(context.Context, string) ([]string, error) { return nil, errors.New("disk gone") }

func TestRunReportsAFailedPortAsInternal(t *testing.T) {
	code, _, stderr := run(t, broken{porttest.Files{}}, Check{Features: "features"})
	if code != cli.CodeInternal || !strings.Contains(stderr, "disk gone") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

func (p ports) SmokeHeld(context.Context) (bool, error) { return true, nil }
