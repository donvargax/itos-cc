package golang

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// DefaultScenarios is the command that runs scenarios, as a template: {tags}
// the shell-quoted, comma-joined @IDs, {ids} the IDs without @, separated by
// spaces, {report} the file the Cucumber JSON goes to.
const DefaultScenarios = "go test ./features -godog.tags={tags} -godog.format=cucumber:{report}"

// Key is the language's key in itos-cc.yaml's tests.
func (Language) Key() string { return "go" }

// Suite is the package the scenarios run from, which unit jobs leave out.
func (Language) Suite() string { return "./features" }

// ScenarioTemplate is the default command for scenarios.
func (Language) ScenarioTemplate() string { return DefaultScenarios }

// Scenarios is template with its placeholders given: tags are the godog tags
// that select the job's scenarios, ids the @IDs it runs and report the file
// its command writes.
func (Language) Scenarios(template string, tags, ids []string, report string) string {
	bare := make([]string, len(ids))
	for i, id := range ids {
		bare[i] = strings.TrimPrefix(id, "@")
	}
	return strings.NewReplacer(
		"{tags}", quote(strings.Join(tags, ",")),
		"{ids}", strings.Join(bare, " "),
		"{report}", report,
	).Replace(template)
}

// quote is s as one shell word.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Unit is the go test calls that run tests, each run and any failure failing the line, a package's
// named tests in one call, a package with no name whole, and a package with
// no name and tests to leave out whole but for them, with -skip.
func (Language) Unit(tests []domain.UnitTest) string {
	var order []string
	names := map[string][]string{}
	whole := map[string]bool{}
	skips := map[string][]string{}
	for _, t := range tests {
		if !slices.Contains(order, t.Package) {
			order = append(order, t.Package)
		}
		switch {
		case t.Name == "" && len(t.Except) > 0:
			skips[t.Package] = t.Except
		case t.Name == "":
			whole[t.Package] = true
		case !slices.Contains(names[t.Package], t.Name):
			names[t.Package] = append(names[t.Package], t.Name)
		}
	}
	var calls []string
	for _, p := range order {
		if whole[p] {
			calls = append(calls, "go test "+p)
			continue
		}
		if len(names[p]) > 0 {
			calls = append(calls, "go test "+p+" -run '^("+strings.Join(names[p], "|")+")$'")
		}
		if len(skips[p]) > 0 {
			calls = append(calls, "go test "+p+" -skip '^("+strings.Join(skips[p], "|")+")$'")
		}
	}
	if len(calls) < 2 {
		return strings.Join(calls, "")
	}
	// Every call runs and any failure fails the line. No exit, so it works
	// under bash -c and under eval inside a caller's shell.
	line := "itoscc_status=0; "
	for _, c := range calls {
		line += c + " || itoscc_status=1; "
	}
	return line + `[ "$itoscc_status" = 0 ]`
}

var testName = regexp.MustCompile(`^Test\w*$`)

// Test is a Test trailer's value, a package and a test name: Go's form.
func (Language) Test(value string) (domain.TestRef, bool) {
	fields := strings.Fields(value)
	if len(fields) != 2 || !testName.MatchString(fields[1]) {
		return domain.TestRef{}, false
	}
	pkg, ok := packageOf(fields[0])
	return domain.TestRef{Package: pkg, Name: fields[1]}, ok
}

// packageOf is a go test package argument as a ./ path from the module:
// not an import path, and no pattern with ... in it.
func packageOf(arg string) (string, bool) {
	if arg != "." && !strings.HasPrefix(arg, "./") || strings.Contains(arg, "...") {
		return "", false
	}
	if clean := path.Clean(arg); clean != "." {
		return "./" + clean, true
	}
	return ".", true
}
