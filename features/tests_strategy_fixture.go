package features

import (
	"fmt"
	"strings"
)

// The Go modules of tests_strategy.feature. godog and rapid are stubs the
// module replaces them with, so it builds with no network.

var strategyStubs = map[string]string{
	"_stubs/godog/go.mod": "module github.com/cucumber/godog\n\ngo 1.22\n",
	"_stubs/godog/godog.go": `package godog

import "testing"

type ScenarioContext struct{}

type Options struct {
	Paths    []string
	TestingT *testing.T
}

type TestSuite struct {
	ScenarioInitializer func(*ScenarioContext)
	Options             *Options
}

// Run passes two scenarios, each a subtest as godog's are.
func (s TestSuite) Run() int {
	for _, name := range []string{"first", "second"} {
		s.Options.TestingT.Run(name, func(*testing.T) {})
	}
	return 0
}
`,
	"_stubs/rapid/go.mod": "module pgregory.net/rapid\n\ngo 1.22\n",
	"_stubs/rapid/rapid.go": `package rapid

import "testing"

type T struct{ *testing.T }

func Check(t *testing.T, property func(*T)) { property(&T{t}) }

func (t *T) Repeat(actions map[string]func(*T)) {
	for _, action := range actions {
		action(t)
	}
}
`,
}

var strategyShopFiles = map[string]string{
	"go.mod": `module example.com/shop

go 1.22

require (
	github.com/cucumber/godog v0.0.0
	pgregory.net/rapid v0.0.0
)

replace github.com/cucumber/godog => ./_stubs/godog

replace pgregory.net/rapid => ./_stubs/rapid
`,
	".golangci.yml": `version: "2"
linters:
  settings:
    depguard:
      rules:
        domain:
          files: ["**/internal/billing/**"]
          deny:
            - pkg: example.com/shop/internal/store
`,
	"itos.yaml": `tests:
  scenario:
    root: features
    run:
      whole: go test ./features ./cmd/shop -run '^Test(Features|Scenarios)$'
`,
	"cmd/shop/main.go": `package main

import (
	"fmt"

	"example.com/shop/internal/price/domain"
)

func main() {
	fmt.Println(domain.Total(2))
}
`,
	"cmd/shop/scenarios_test.go": `package main

import (
	"testing"

	"github.com/cucumber/godog"

	"example.com/shop/features"
)

func TestScenarios(t *testing.T) {
	_ = features.Deferred
	suite := godog.TestSuite{Options: &godog.Options{Paths: []string{"../../features"}, TestingT: t}}
	suite.Run()
}
`,
	"features/deferred.go": `package features

// Deferred are the scenarios the in-process driver leaves out.
var Deferred = map[string]string{"@ID-SHOP-04": "it waits"}
`,
	"features/features_test.go": `package features

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cucumber/godog"
)

func TestFeatures(t *testing.T) {
	if os.Getenv("SHOP_FEATURES_BINARY_DRIVER") != "1" {
		t.Skip("the binary driver is opted into")
	}
	bin := filepath.Join(t.TempDir(), "shop.exe")
	args := []string{"build"}
	if os.Getenv("GOCOVERDIR") != "" {
		args = append(args, "-cover")
	}
	build := exec.Command("go", append(args, "-o", bin, "../cmd/shop")...)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	if out, err := exec.Command(bin).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	suite := godog.TestSuite{Options: &godog.Options{Paths: []string{"."}, TestingT: t}}
	suite.Run()
}
`,
	"features/shop.feature": `@shop
Feature: A shop

  @ID-SHOP-01
  Scenario: A total
    When I run "shop"

  @ID-SHOP-02
  Scenario Outline: A total of <n>
    When I run "shop <n>"

    @binary-only
    Examples:
      | n |
      | 1 |
      | 2 |

    Examples:
      | n |
      | 3 |

  @ID-SHOP-03 @in-process-only
  Scenario: A total in memory
    When I run "shop"

  @ID-SHOP-04
  Scenario: A total that waits
    When I run "shop"

  @ID-SHOP-05 @wip
  Scenario: A total not built
    When I run "shop"
`,
	"internal/price/domain/price.go": `package domain

// Total doubles n.
func Total(n int) int { return n * 2 }

// Half halves n.
func Half(n int) int { return n / 2 }

// Never is run by nothing.
func Never() int { return 0 }
`,
	"internal/price/domain/price_test.go": `package domain

import (
	"testing"

	"pgregory.net/rapid"
)

func TestTotalIsEven(t *testing.T) {
	rapid.Check(t, func(*rapid.T) {
		if Total(3)%2 != 0 || Half(Total(3)) != 3 {
			t.Fatal("not even")
		}
	})
}

// Ten is the price the README names.
func TestHalfOfTen(t *testing.T) {
	if Half(10) != 5 {
		t.Fatal("Half(10) is not 5")
	}
}
`,
	"internal/stock/domain/stock.go": `package domain

// Count is how many.
func Count() int { return 1 }

// Name is what it is called.
func Name() string { return "stock" }
`,
	"internal/stock/domain/stock_test.go": `package domain

import "testing"

func TestCount(t *testing.T) {
	if Count() != 1 {
		t.Fatal("Count is not 1")
	}
}

// The name is a label no scenario prints.
func TestName(t *testing.T) {
	if Name() != "stock" {
		t.Fatal("Name is not stock")
	}
}
`,
	"internal/billing/billing.go": `package billing

// Kind is a kind of bill.
type Kind int
`,
	"internal/cart/domain/cart.go": `package domain

// Store holds items.
type Store interface{ Add(item int) int }

// Clock tells the time.
type Clock interface{ Now() int }

// Mailer sends a receipt.
type Mailer interface{ Send(text string) }

// Failure is a sealed set, no port.
type Failure interface{ failure() }
`,
	"internal/cart/domain/cart_test.go": `package domain_test

import (
	"testing"

	"pgregory.net/rapid"
)

func TestCartKeepsItsItems(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		r.Repeat(map[string]func(*rapid.T){"add": func(*rapid.T) {}})
	})
}

func TestEmptyCartRegression(t *testing.T) {}
`,
	"internal/cart/domain/porttest/porttest.go": `package porttest

import (
	"testing"

	"example.com/shop/internal/cart/domain"
)

// MemoryStore is the fake Store.
type MemoryStore struct{ n int }

// Add counts.
func (m *MemoryStore) Add(int) int { m.n++; return m.n }

// StoreContract holds a Store to its contract.
func StoreContract(t *testing.T, open func() domain.Store) {
	if open().Add(1) != 1 {
		t.Fatal("the first item is not 1")
	}
}

// ClockContract holds a Clock to its contract.
func ClockContract(t *testing.T, open func() domain.Clock) {}
`,
	"internal/cart/domain/porttest/porttest_test.go": `package porttest

import (
	"testing"

	"example.com/shop/internal/cart/domain"
)

func TestMemoryStoreContract(t *testing.T) {
	StoreContract(t, func() domain.Store { return &MemoryStore{} })
}

func TestMemoryClockContract(t *testing.T) {
	ClockContract(t, nil)
}
`,
	"internal/store/store.go": `package store

// Disk is the Store on the disk.
type Disk struct{ n int }

// Add counts.
func (d *Disk) Add(int) int { d.n++; return d.n }
`,
	"internal/store/store_test.go": `package store

import (
	"testing"

	"example.com/shop/internal/cart/domain"
	"example.com/shop/internal/cart/domain/porttest"
)

func TestDiskStoreContract(t *testing.T) {
	porttest.StoreContract(t, func() domain.Store { return &Disk{} })
}
`,
}

// strategyBlock is one statement a module's tools would measure: its file,
// its line and whether the scenarios' binary, the example tests or the other
// tests run it.
type strategyBlock struct {
	file                     string
	line                     int
	scenario, example, other bool
}

// strategyShopBlocks are what the tools measure of the shop: the binary runs
// main and Total, the property Total and Half, one example Half, the stock
// examples Count and Name.
var strategyShopBlocks = []strategyBlock{
	{"cmd/shop/main.go", 9, true, false, false},
	{"internal/price/domain/price.go", 4, true, false, true},
	{"internal/price/domain/price.go", 7, false, true, true},
	{"internal/price/domain/price.go", 10, false, false, false},
	{"internal/stock/domain/stock.go", 4, false, true, false},
	{"internal/stock/domain/stock.go", 7, false, true, false},
}

// strategyDeclare declares what the tools measure of blocks in module, the
// scenarios' only when scenarios says they ran.
func strategyDeclare(w *world, module string, blocks []strategyBlock, scenarios bool, exit int) error {
	c := Coverage{
		Language:      "go",
		Report:        strategyProfile(module, blocks, func(b strategyBlock) bool { return b.other }),
		ExampleReport: strategyProfile(module, blocks, func(b strategyBlock) bool { return b.example }),
		CommandExit:   exit,
	}
	if scenarios {
		c.IntegrationReport = strategyProfile(module, blocks, func(b strategyBlock) bool { return b.scenario })
	}
	return w.d.Coverage(w.dir, c)
}

// strategyProfile is a Go cover profile of blocks, each run when ran says.
func strategyProfile(module string, blocks []strategyBlock, ran func(strategyBlock) bool) string {
	var out strings.Builder
	out.WriteString("mode: set\n")
	for _, b := range blocks {
		count := 0
		if ran(b) {
			count = 1
		}
		fmt.Fprintf(&out, "%s/%s:%d.1,%d.40 1 %d\n", module, b.file, b.line, b.line, count)
	}
	return out.String()
}

func strategyWrite(w *world, files ...map[string]string) error {
	for _, set := range files {
		for name, text := range set {
			if err := w.write(name, text); err != nil {
				return err
			}
		}
	}
	return nil
}

func strategyShop(w *world) error {
	if err := strategyWrite(w, strategyStubs, strategyShopFiles); err != nil {
		return err
	}
	return strategyDeclare(w, "example.com/shop", strategyShopBlocks, true, 0)
}

// strategyBroken makes the shop's binary driver fail before it builds.
func strategyBroken(w *world) error {
	broken := strings.Replace(strategyShopFiles["features/features_test.go"], "\tbin :=", "\tt.Fatal(\"broken\")\n\tbin :=", 1)
	if err := w.write("features/features_test.go", broken); err != nil {
		return err
	}
	return strategyDeclare(w, "example.com/shop", strategyShopBlocks, false, 1)
}

func strategyBare(w *world) error {
	if err := strategyWrite(w, map[string]string{
		"go.mod":       "module example.com/bare\n\ngo 1.22\n",
		"bare.go":      "package bare\n\n// One is 1.\nfunc One() int { return 1 }\n",
		"bare_test.go": "package bare\n\nimport \"testing\"\n\n// No scenario can: there is no program.\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"not one\")\n\t}\n}\n",
	}); err != nil {
		return err
	}
	return strategyDeclare(w, "example.com/bare", []strategyBlock{{"bare.go", 4, false, true, false}}, false, 0)
}

// strategyUnbuildable is a module go cannot compile, so nothing is declared
// measured in it.
func strategyUnbuildable(w *world) error {
	if err := strategyWrite(w, map[string]string{
		"go.mod":  "module example.com/broken\n\ngo 1.22\n",
		"main.go": "package broken\n\nfunc One() int { return \"one\" }\n",
	}); err != nil {
		return err
	}
	return w.d.Coverage(w.dir, Coverage{Language: "go"})
}
