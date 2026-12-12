package domain_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func planCart() domain.Feature {
	return domain.ParseFeature("cart.feature", []byte("Feature: Cart\n\n  @ID-CART-01 @smoke\n  Scenario: a\n\n  @ID-CART-02\n  Scenario: b\n\n  @ID-CART-03 @wip\n  Scenario: c\n"))
}

func planInput() domain.PlanInput {
	pay := domain.ParseFeature("pay.feature", []byte("Feature: Pay\n\n  @ID-PAY-01\n  Scenario: a\n\n  @ID-PAY-02 @wip @smoke\n  Scenario: b\n"))
	return domain.PlanInput{
		Language: language{},
		Suite:    "./suite",
		Features: []domain.Feature{planCart(), pay},
		SmokeTag: "@smoke",
		Packages: []domain.Package{{Name: "./cart", Tests: []string{"TestAdd", "TestOther"}, Smoke: []string{"TestAdd"}}, {Name: "./suite", Tests: []string{"TestSuite"}}, {Name: "./empty"}},
		Shards:   1,
	}
}

func scenarioIDs(job domain.Job) []string {
	var out []string
	for _, s := range job.Scenarios {
		out = append(out, s.ID)
	}
	return out
}

func TestMakePlanOfARangeIsTheSmokeSetAndWhatTheRangeNames(t *testing.T) {
	in := planInput()
	in.Commits = []domain.Commit{{SHA: "0123456789abcdef", Trailers: []domain.Trailer{
		{Key: "scenarios", Value: "ID-PAY-01, @ID-CART-02"}, {Key: "Test", Value: "./pay TestPay"}, {Key: "Other", Value: "ignored"}}}}
	plan := domain.MakePlan(in)
	if plan.Full || len(plan.Reasons) != 0 || len(plan.Jobs) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if got, want := scenarioIDs(plan.Jobs[0]), []string{"@ID-CART-01", "@ID-CART-02", "@ID-PAY-01"}; !slices.Equal(got, want) {
		t.Errorf("scenarios = %q, want %q", got, want)
	}
	two := plan.Jobs[0].Scenarios[1]
	if two.File != "cart.feature" || !slices.Equal(two.Sources, []string{"trailer 01234567"}) {
		t.Errorf("@ID-CART-02 = %+v", two)
	}
	if plan.Jobs[0].Command != "scenarios {tags} {report} @smoke+@ID-CART-02+@ID-PAY-01 @ID-CART-01+@ID-CART-02+@ID-PAY-01 fake-scenarios-1.cucumber.json" {
		t.Errorf("command = %q", plan.Jobs[0].Command)
	}
	unit := plan.Jobs[1]
	if unit.Name != "fake-unit-1" || len(unit.Tests) != 2 || unit.Tests[0].Package != "./cart" || !reflect.DeepEqual(unit.Tests[1], domain.TestItem{Package: "./pay", Name: "TestPay", Sources: []string{"trailer 01234567"}, Weight: 1}) {
		t.Errorf("unit job = %+v", unit)
	}
}

func TestMakePlanFallsBackToTheFullSuiteWithAReasonForEachCause(t *testing.T) {
	in := planInput()
	in.Commits = []domain.Commit{{SHA: "ab", Trailers: []domain.Trailer{{Key: "Scenarios", Value: "ID-PAY-02 nope ID-X-9"}, {Key: "Test", Value: "single"}}}}
	plan := domain.MakePlan(in)
	want := []string{
		"commit ab: @ID-PAY-02 is no live scenario",
		`commit ab: Scenarios names "nope", which is no scenario ID`,
		"commit ab: @ID-X-9 is no live scenario",
		`commit ab: Test trailer "single" is not a package and a test name`,
	}
	if !plan.Full || !slices.Equal(plan.Reasons[:4], want) || len(plan.Reasons) != 4 {
		t.Fatalf("plan = %+v", plan)
	}
	if got := scenarioIDs(plan.Jobs[0]); !slices.Equal(got, []string{"@ID-CART-01", "@ID-CART-02", "@ID-PAY-01"}) {
		t.Errorf("full scenarios = %q", got)
	}
	if len(plan.Jobs[0].Scenarios[0].Sources) != 0 || !reflect.DeepEqual(plan.Jobs[1].Tests[0], domain.TestItem{Package: "./cart", Sources: []string{}, Weight: 1}) || len(plan.Jobs[1].Tests) != 1 {
		t.Errorf("full jobs = %+v", plan.Jobs)
	}
}

func TestMakePlanOfAnUnreadableFromIsTheFullSuiteWithItsReason(t *testing.T) {
	in := planInput()
	in.FromReason = "0000 is no commit git can read"
	plan := domain.MakePlan(in)
	if !plan.Full || !slices.Equal(plan.Reasons, []string{in.FromReason}) {
		t.Errorf("plan = %+v", plan)
	}
	in.Full = true
	if plan := domain.MakePlan(in); !plan.Full || len(plan.Reasons) != 0 {
		t.Errorf("--full with a reason = %+v", plan)
	}
	in.FromReason = ""
	if plan := domain.MakePlan(in); !plan.Full || len(plan.Reasons) != 0 {
		t.Errorf("--full = %+v", plan)
	}
}

func TestMakePlanShardsEachKindByTheirTimingsLongestFirstAndUnknownAtTheMedian(t *testing.T) {
	in := planInput()
	in.Full = true
	in.Shards = 2
	in.Timings, _ = domain.ParseTimings([]byte(`{"schema":1,"go":{"scenarios":{"@ID-CART-01":4,"@ID-CART-02":6},"packages":{"./cart":2}}}`))
	plan := domain.MakePlan(in)
	if len(plan.Jobs) != 3 || plan.Jobs[2].Name != "fake-unit-1" {
		t.Fatalf("jobs = %+v", plan.Jobs)
	}
	for i, want := range [][]string{{"@ID-CART-02"}, {"@ID-CART-01", "@ID-PAY-01"}} {
		if got := scenarioIDs(plan.Jobs[i]); !slices.Equal(got, want) || plan.Jobs[i].Shard != (domain.Shard{Index: i + 1, Of: 2}) {
			t.Errorf("shard %d = %q", i+1, got)
		}
	}
	if plan.Jobs[2].Shard != (domain.Shard{Index: 1, Of: 2}) {
		t.Errorf("unit job = %+v", plan.Jobs[2])
	}
}

func TestMakePlanWeighsSpecificTestsByTheirTimes(t *testing.T) {
	in := planInput()
	in.Shards = 2
	in.Packages = []domain.Package{{Name: "./a", Tests: []string{"TestOne", "TestTwo"}, Smoke: []string{"TestOne", "TestTwo"}}, {Name: "./b", Tests: []string{"TestThree"}, Smoke: []string{"TestThree"}}, {Name: "./c", Tests: []string{"TestFour"}, Smoke: []string{"TestFour"}}}
	in.Timings, _ = domain.ParseTimings([]byte(`{"schema":1,"go":{"unit":{"./a TestOne":1,"./a TestTwo":4,"./b TestThree":3}}}`))
	plan := domain.MakePlan(in)
	var packages [][]string
	for _, job := range plan.Jobs {
		if job.Kind == "unit" {
			var names []string
			for _, test := range job.Tests {
				names = append(names, test.Package)
			}
			packages = append(packages, names)
		}
	}
	if len(packages) != 2 || !slices.Equal(packages[0], []string{"./a", "./a"}) || !slices.Equal(packages[1], []string{"./b", "./c"}) {
		t.Errorf("unit shards = %q", packages)
	}
}

func TestMakePlanLeavesEmptyShardsOut(t *testing.T) {
	in := planInput()
	in.Full = true
	in.Shards = 9
	plan := domain.MakePlan(in)
	if len(plan.Jobs) != 4 || plan.Jobs[3].Shard.Index != 1 {
		t.Errorf("jobs = %+v", plan.Jobs)
	}
}

func TestParseTrailersReadsTheLastParagraph(t *testing.T) {
	got := domain.ParseTrailers("feat: x\n\nbody: not a trailer\n\nScenarios: ID-A-1,\n  ID-A-2\nTest: ./p TestP\n")
	want := []domain.Trailer{{Key: "Scenarios", Value: "ID-A-1, ID-A-2"}, {Key: "Test", Value: "./p TestP"}}
	if !slices.Equal(got, want) {
		t.Errorf("trailers = %+v, want %+v", got, want)
	}
	for _, message := range []string{"only a subject", "subject\n\nplain words\nKey: value", "subject\n\nno colon here"} {
		if got := domain.ParseTrailers(message); got != nil {
			t.Errorf("%q gave %+v", message, got)
		}
	}
}

func TestIDsInNamesEachIDOnceWithItsAt(t *testing.T) {
	got := domain.IDsIn("ID-A-1, @ID-B-22 and ID-A-1 again, not ID-x or ID-A-")
	if want := []string{"@ID-A-1", "@ID-B-22"}; !slices.Equal(got, want) {
		t.Errorf("IDsIn = %q, want %q", got, want)
	}
}

func TestParseConfigReadsTheScenarioTemplateOfEachLanguage(t *testing.T) {
	c, err := domain.ParseConfig([]byte("version: 1\nmutation: {}\ntests:\n  go:\n    scenarios: run {tags} {ids} {report}\n  other: {}\n"))
	if err != nil || c.Scenarios["go"] != "run {tags} {ids} {report}" || len(c.Scenarios) != 1 {
		t.Errorf("config = %+v, %v", c, err)
	}
	if c, err := domain.ParseConfig(nil); err != nil || len(c.Scenarios) != 0 {
		t.Errorf("no file = %+v, %v", c, err)
	}
	for _, text := range []string{"tests: [", "tests:\n  go:\n    scenarios: run {nope}\n"} {
		if _, err := domain.ParseConfig([]byte(text)); !errors.Is(err, domain.ErrConfig) {
			t.Errorf("%q = %v", text, err)
		}
	}
}

func TestMakePlanRunsTheSmokeScenariosInTheFirstJobByTheirTag(t *testing.T) {
	in := planInput()
	in.Shards = 2
	in.Commits = []domain.Commit{{SHA: "ab", Trailers: []domain.Trailer{{Key: "Scenarios", Value: "ID-CART-02, ID-PAY-01, ID-CART-01"}}}}
	plan := domain.MakePlan(in)
	first, second := plan.Jobs[0], plan.Jobs[1]
	if got := scenarioIDs(first); !slices.Equal(got, []string{"@ID-CART-01", "@ID-PAY-01"}) || !strings.Contains(first.Command, "@smoke+@ID-PAY-01 ") {
		t.Errorf("first job = %+v", first)
	}
	if got := scenarioIDs(second); !slices.Equal(got, []string{"@ID-CART-02"}) || strings.Contains(second.Command, "@smoke") {
		t.Errorf("second job = %+v", second)
	}
	if !slices.Equal(first.Scenarios[0].Sources, []string{"smoke", "trailer ab"}) {
		t.Errorf("sources = %q", first.Scenarios[0].Sources)
	}
	in.Commits = nil
	in.SmokeTag = "smoke-set"
	if plan := domain.MakePlan(in); len(plan.Jobs) != 1 || plan.Jobs[0].Kind != "unit" {
		t.Errorf("a tag no scenario carries = %+v", plan.Jobs)
	}
}

func TestMakePlanRunsEveryTestOfASplitPackageInExactlyOneShard(t *testing.T) {
	all := []string{"TestA", "TestB", "TestC", "TestD", "TestE"}
	in := planInput()
	in.Full = true
	in.Shards = 3
	in.Packages = []domain.Package{{Name: "./slow", Tests: all}, {Name: "./plain", Tests: []string{"TestP"}}}
	in.Timings, _ = domain.ParseTimings([]byte(`{"schema":1,"go":{"unit":{"./slow TestA":900,"./slow TestB":900,"./slow TestD":5},"packages":{"./plain":2}}}`))
	plan := domain.MakePlan(in)

	ran := map[string]int{}
	var plain, catchAlls int
	for _, job := range plan.Jobs {
		if job.Kind != "unit" {
			continue
		}
		for _, item := range job.Tests {
			switch {
			case item.Package == "./plain":
				plain++
			case item.Name != "":
				ran[item.Name]++
			default:
				catchAlls++
				for _, name := range all {
					if !slices.Contains(item.Except, name) {
						ran[name]++
					}
				}
			}
		}
	}
	for _, name := range all {
		if ran[name] != 1 {
			t.Errorf("%s runs %d times in %+v", name, ran[name], plan.Jobs)
		}
	}
	if catchAlls != 1 || plain != 1 {
		t.Errorf("catch-alls = %d, whole packages = %d", catchAlls, plain)
	}
	var total float64
	for _, job := range plan.Jobs {
		if job.Kind != "unit" {
			continue
		}
		var sum float64
		for _, item := range job.Tests {
			sum += item.Weight
		}
		if sum != job.Weight {
			t.Errorf("job %s weighs %v, its tests %v", job.Name, job.Weight, sum)
		}
		total += job.Weight
	}
	// The catch-all weighs the median of the known times 900, 900, 5 and 2.
	if want := 900.0 + 900 + 5 + 2 + 452.5; total != want {
		t.Errorf("total weight = %v, want %v", total, want)
	}
}

func TestMakePlanGivesAFullyTimedPackageItsCatchAllToo(t *testing.T) {
	in := planInput()
	in.Full = true
	in.Packages = []domain.Package{{Name: "./slow", Tests: []string{"TestA", "TestB"}}}
	in.Timings, _ = domain.ParseTimings([]byte(`{"schema":1,"go":{"unit":{"./slow TestA":9,"./slow TestB":1}}}`))
	var catchAll *domain.TestItem
	for _, job := range domain.MakePlan(in).Jobs {
		for i, item := range job.Tests {
			if job.Kind == "unit" && item.Name == "" {
				catchAll = &job.Tests[i]
			}
		}
	}
	if catchAll == nil || !slices.Equal(catchAll.Except, []string{"TestA", "TestB"}) {
		t.Errorf("catch-all = %+v", catchAll)
	}
}

func TestMakePlanLeavesOutPriorChecksBeforeTheJobsAreBalanced(t *testing.T) {
	in := planInput()
	in.Full = true
	in.Shards = 2
	in.Prior = domain.CheckSet{Schema: 1, Checks: []domain.TestCheck{
		{Kind: "scenario", ID: "@ID-CART-01"}, {Kind: "unit", Package: "./cart", Name: "TestAdd"}, {Kind: "unit", Package: "./nowhere", Name: "TestAdd"}}}
	plan := domain.MakePlan(in)
	var scenarios, units []string
	for _, job := range plan.Jobs {
		scenarios = append(scenarios, scenarioIDs(job)...)
		for _, test := range job.Tests {
			units = append(units, test.Package+" "+test.Name+" "+strings.Join(test.Except, ","))
		}
	}
	slices.Sort(scenarios)
	if want := []string{"@ID-CART-02", "@ID-PAY-01"}; !slices.Equal(scenarios, want) {
		t.Errorf("scenarios = %q, want %q", scenarios, want)
	}
	if want := []string{"./cart  TestAdd"}; !slices.Equal(units, want) {
		t.Errorf("units = %q, want %q", units, want)
	}
	in.Prior.Checks = append(in.Prior.Checks, domain.TestCheck{Kind: "unit", Package: "./cart", Name: "TestOther"})
	for _, job := range domain.MakePlan(in).Jobs {
		for _, test := range job.Tests {
			if test.Package == "./cart" {
				t.Errorf("./cart, every test of it passed, is still planned: %+v", test)
			}
		}
	}
}

func TestMakePlanWithEverythingPassedHasNoJobsAndNotNull(t *testing.T) {
	in := planInput()
	in.Prior = domain.CheckSet{Schema: 1, Checks: []domain.TestCheck{{Kind: "scenario", ID: "@ID-CART-01"}, {Kind: "unit", Package: "./cart", Name: "TestAdd"}}}
	if plan := domain.MakePlan(in); plan.Jobs == nil || len(plan.Jobs) != 0 {
		t.Errorf("jobs = %#v, want an empty list", plan.Jobs)
	}
}
