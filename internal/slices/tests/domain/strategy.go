// How a project follows the test strategy (tests strategy): the facts an
// Inspector reads of it, what a Coverage measures of it, and what the two
// say of the strategy. Only the judgement is here; how Go declares each
// fact is the adapter's (adapters/gostrategy). Scenario tags and drivers
// decide which rows run where, and a figure is counted from statement
// profiles, each statement once (tally.go).
package domain

import (
	"context"
	"io"
	"slices"
	"strings"
)

// Row is one live example row of a scenario: its ID, the file from the
// project's top, the line of its scenario, and every tag it inherits.
type Row struct {
	ID   string
	File string
	Name string
	Line int
	Tags []string
}

// The kinds of driver.
const (
	Binary    = "binary"
	InProcess = "in-process"
)

// Driver is a test function that runs the scenarios: its package folder, its
// kind, whether it names the harness's deferrals, and the variables, as
// NAME=value, that opt it in.
type Driver struct {
	Name    string
	Package string
	Kind    string
	Defers  bool
	Env     []string
}

// The kinds of test.
const (
	PropertyTest     = "property"
	StatefulTest     = "stateful"
	RegressionTest   = "regression"
	ContractTest     = "contract"
	ArchitectureTest = "architecture"
	DriverTest       = "driver"
	ExampleTest      = "example"
)

// Test is a test function and the kind its code makes it, Documented when a
// doc comment says why it is there.
type Test struct {
	Package    string
	File       string
	Line       int
	Name       string
	Kind       string
	Documented bool
}

// Port is an interface of the domain or of a port package.
type Port struct {
	Package string
	Name    string
}

// String is a port as the report names it.
func (p Port) String() string { return p.Package + "." + p.Name }

// ContractRun is a test running a contract that reaches a port, against the
// fake or the real adapter.
type ContractRun struct {
	Port Port
	Test string
	Fake bool
}

// Facts is what a project declares and holds.
type Facts struct {
	// Module is the Go module's path, "" where there is no go.mod.
	Module  string
	Rows    []Row
	Drivers []Driver
	// Deferred are the tags the harness leaves to the binary driver.
	Deferred map[string]string
	// Domain are the domain packages' folders.
	Domain []string
	Tests  []Test
	Ports  []Port
	Runs   []ContractRun
	// ScenarioCommand and Binaries are itos-cc.yaml's coverage keys.
	ScenarioCommand string
	Binaries        []string
	// Limits say what could not be read.
	Limits []string
}

// Inspector reads a project's facts.
type Inspector interface {
	Inspect(ctx context.Context, files Files) (Facts, error)
}

// Where a row runs.
const (
	Both          = "both"
	BinaryRuns    = "binary"
	InProcessRuns = "in-process"
	Neither       = "neither"
)

// OneWay is a row that not both drivers run.
type OneWay struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	File string `json:"file"`
	Line int    `json:"line"`
	Runs string `json:"runs"`
}

// Observed is what a driver's run was seen to do.
type Observed struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

// DriverReport is a driver: how many rows its harness supports, and what was
// seen of it, nil when this command did not run it.
type DriverReport struct {
	Name      string    `json:"name"`
	Package   string    `json:"package"`
	Kind      string    `json:"kind"`
	Supported int       `json:"supported"`
	Observed  *Observed `json:"observed"`
}

// Scenarios is the rows, by the drivers that run them.
type Scenarios struct {
	Both          int            `json:"both"`
	BinaryOnly    int            `json:"binary_only"`
	InProcessOnly int            `json:"in_process_only"`
	Neither       int            `json:"neither"`
	Drivers       []DriverReport `json:"drivers"`
	OneWay        []OneWay       `json:"one_way"`
}

// The properties a domain package has.
const (
	Stateful     = "stateful"
	Plain        = "plain"
	NoProperties = "none"
)

// DomainPackage is a domain package and its properties.
type DomainPackage struct {
	Package    string `json:"package"`
	Properties string `json:"properties"`
}

// How a port's contract runs.
const (
	ContractBoth = "both"
	ContractFake = "fake"
	ContractReal = "real"
	ContractNone = "none"
)

// PortReport is a port and how its contract runs.
type PortReport struct {
	Port     string `json:"port"`
	Contract string `json:"contract"`
}

// Example is an example test with no written reason.
type Example struct {
	Test string `json:"test"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// Strategy is what a project's facts say of the strategy.
type Strategy struct {
	Scenarios Scenarios       `json:"scenarios"`
	Domain    []DomainPackage `json:"domain"`
	Ports     []PortReport    `json:"ports"`
	Examples  []Example       `json:"examples"`
	// Tests counts the tests of each kind.
	Tests  map[string]int `json:"tests"`
	Limits []string       `json:"limits"`
}

// Judge reads f against the strategy.
func Judge(f Facts) Strategy {
	s := Strategy{
		Scenarios: judgeRows(f), Domain: []DomainPackage{}, Ports: []PortReport{}, Examples: []Example{},
		Tests: map[string]int{}, Limits: append([]string{}, f.Limits...),
	}
	for _, kind := range []string{PropertyTest, StatefulTest, RegressionTest, ContractTest, ArchitectureTest, DriverTest, ExampleTest} {
		s.Tests[kind] = 0
	}
	properties := map[string]string{}
	for _, t := range f.Tests {
		s.Tests[t.Kind]++
		switch {
		case t.Kind == StatefulTest:
			properties[t.Package] = Stateful
		case t.Kind == PropertyTest && properties[t.Package] == "":
			properties[t.Package] = Plain
		case t.Kind == ExampleTest && !t.Documented:
			s.Examples = append(s.Examples, Example{Test: t.Name, File: t.File, Line: t.Line})
		}
	}
	for _, dir := range slices.Sorted(slices.Values(f.Domain)) {
		has := properties[dir]
		if has == "" {
			has = NoProperties
		}
		s.Domain = append(s.Domain, DomainPackage{Package: dir, Properties: has})
	}
	fake, real := map[Port]bool{}, map[Port]bool{}
	for _, run := range f.Runs {
		if run.Fake {
			fake[run.Port] = true
		} else {
			real[run.Port] = true
		}
	}
	for _, p := range f.Ports {
		how := ContractNone
		switch {
		case fake[p] && real[p]:
			how = ContractBoth
		case fake[p]:
			how = ContractFake
		case real[p]:
			how = ContractReal
		}
		s.Ports = append(s.Ports, PortReport{Port: p.String(), Contract: how})
	}
	slices.SortFunc(s.Ports, func(a, b PortReport) int { return strings.Compare(a.Port, b.Port) })
	return s
}

// runs is whether the driver d runs row, the harness deferring deferred.
func (d Driver) runs(row Row, deferred map[string]string) bool {
	other := "@in-process-only"
	if d.Kind == InProcess {
		other = "@binary-only"
	}
	for _, tag := range row.Tags {
		if tag == other {
			return false
		}
		if _, ok := deferred[tag]; ok && d.Defers {
			return false
		}
	}
	return true
}

// judgeRows places each row by the kinds of driver that run it.
func judgeRows(f Facts) Scenarios {
	s := Scenarios{Drivers: []DriverReport{}, OneWay: []OneWay{}}
	for _, d := range f.Drivers {
		report := DriverReport{Name: d.Name, Package: d.Package, Kind: d.Kind}
		for _, row := range f.Rows {
			if d.runs(row, f.Deferred) {
				report.Supported++
			}
		}
		s.Drivers = append(s.Drivers, report)
	}
	for _, row := range f.Rows {
		var binary, inProcess bool
		for _, d := range f.Drivers {
			if d.runs(row, f.Deferred) {
				binary, inProcess = binary || d.Kind == Binary, inProcess || d.Kind == InProcess
			}
		}
		runs := Neither
		switch {
		case binary && inProcess:
			s.Both++
			continue
		case binary:
			runs = BinaryRuns
			s.BinaryOnly++
		case inProcess:
			runs = InProcessRuns
			s.InProcessOnly++
		default:
			s.Neither++
		}
		s.OneWay = append(s.OneWay, OneWay{ID: row.ID, Name: row.Name, File: row.File, Line: row.Line, Runs: runs})
	}
	return s
}

// Measurement statuses.
const (
	MeasureOK      = "ok"
	MeasureFailed  = "failed"
	MeasurePartial = "partial"
	MeasureMissing = "missing"
)

// CoveragePlan is what to measure: the scenario command, a shell line, else
// the binary driver to run with go test, its scenarios narrowed to Scenarios;
// the InProcess drivers; and Tests, the examples apart from the rest, the
// drivers among them left out, narrowed to UnitRun.
type CoveragePlan struct {
	Command   string
	Driver    *Driver
	InProcess []Driver
	Scenarios string
	UnitRun   string
	Tests     []Test
	Binaries  []string
	Module    string
}

// Key names a driver among a measurement's observations.
func (d Driver) Key() string { return d.Package + "." + d.Name }

// Sample is whether the plan measures some tests, not all.
func (p CoveragePlan) Sample() bool { return p.Scenarios != "" || p.UnitRun != "" }

// Measurement is what a Coverage measured.
type Measurement struct {
	// Command is what ran the scenarios, "" for none.
	Command        string
	ScenarioStatus string
	CombinedStatus string
	Tally          Tally
	// ExampleOnly is the lines only example tests cover.
	ExampleOnly Comparison
	// Observed is what each driver run was seen to do, by its Key.
	Observed map[string]Observed
	Notes    []string
}

// Coverage measures a project's two coverage figures. Output that says why a
// run failed goes to log; a failed run is a status, never an error.
type Coverage interface {
	Measure(ctx context.Context, plan CoveragePlan, log io.Writer) (Measurement, error)
}
