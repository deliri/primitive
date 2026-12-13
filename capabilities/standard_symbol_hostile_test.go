package capabilities

import (
	"errors"
	"github.com/deliri/primitive/v2026/core"
	"testing"

	"github.com/deliri/primitive/v2026/gomodule"
)

func TestStandardSymbolOwnershipLayerTriad(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		importPath    string
		selector      string
		wantSecondary []Effect
		want          StandardSymbolDisposition
		wantEffect    Effect
		wantOperation Operation
	}{
		{name: "positive os ReadFile belongs to filesystem", wantOperation: OperationReadFile, importPath: "os", selector: "ReadFile", want: StandardSymbolEffect, wantEffect: EffectFilesystem},
		{name: "positive os Getenv belongs to host", importPath: "os", selector: "Getenv", want: StandardSymbolEffect, wantEffect: EffectHost},
		{name: "positive HTTP Get belongs to transport", importPath: "net/http", selector: "Get", want: StandardSymbolEffect, wantEffect: EffectTransport},
		{name: "positive HTTP ServeFile retains transport and filesystem", importPath: "net/http", selector: "ServeFile", want: StandardSymbolEffect, wantEffect: EffectTransport, wantSecondary: []Effect{EffectFilesystem}},
		{name: "positive process exit belongs to process", wantOperation: OperationExitCurrent, importPath: "os", selector: "Exit", want: StandardSymbolEffect, wantEffect: EffectProcess},
		{name: "explicit garbage collection belongs to host resources", importPath: "runtime", selector: "GC", want: StandardSymbolEffect, wantEffect: EffectHost},
		{name: "positive time Now belongs to time", wantOperation: OperationObserveTime, importPath: "time", selector: "Now", want: StandardSymbolEffect, wantEffect: EffectTime},
		{name: "positive syscall Flock belongs to locking", importPath: "syscall", selector: "Flock", want: StandardSymbolEffect, wantEffect: EffectLocking},
		{name: "positive unix Flock belongs to locking", importPath: "golang.org/x/sys/unix", selector: "Flock", want: StandardSymbolEffect, wantEffect: EffectLocking},

		{name: "directory copy belongs to filesystem", importPath: "os", selector: "CopyFS", want: StandardSymbolEffect, wantEffect: EffectFilesystem},
		{name: "file timestamps belong to filesystem", importPath: "os", selector: "Chtimes", want: StandardSymbolEffect, wantEffect: EffectFilesystem},
		{name: "rooted open belongs to filesystem", importPath: "os", selector: "OpenInRoot", want: StandardSymbolEffect, wantEffect: EffectFilesystem},
		{name: "pipe creation belongs to process", importPath: "os", selector: "Pipe", want: StandardSymbolEffect, wantEffect: EffectProcess},
		{name: "temporary directory selection observes host configuration", importPath: "os", selector: "TempDir", want: StandardSymbolEffect, wantEffect: EffectHost},
		{name: "elapsed time observes current time", importPath: "time", selector: "Since", want: StandardSymbolEffect, wantEffect: EffectTime},
		{name: "remaining time observes current time", importPath: "time", selector: "Until", want: StandardSymbolEffect, wantEffect: EffectTime},
		{name: "timezone lookup observes host data", importPath: "time", selector: "LoadLocation", want: StandardSymbolEffect, wantEffect: EffectHost},
		{name: "command construction can search executable paths", importPath: "os/exec", selector: "Command", want: StandardSymbolEffect, wantEffect: EffectProcess},
		{name: "future process function is not assumed effectful", importPath: "os/exec", selector: "FutureCommand", want: StandardSymbolUnresolved},
		{name: "negative parser file requires syntax context", importPath: "go/parser", selector: "ParseFile", want: StandardSymbolContextual},
		{name: "neutral filepath Join is pure", importPath: "path/filepath", selector: "Join", want: StandardSymbolPure},
		{name: "neutral reviewed SHA256 Sum256 is pure", importPath: "crypto/sha256", selector: "Sum256", want: StandardSymbolPure},
		{name: "negative unknown os selector remains unresolved", importPath: "os", selector: "FutureEffect", want: StandardSymbolUnresolved},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path, err := gomodule.ParseImportPath(tc.importPath)
			if err != nil {
				t.Fatalf("gomodule.ParseImportPath() error = %v, want nil", err)
			}
			selector, err := ParseSymbolName(tc.selector)
			if err != nil {
				t.Fatalf("capabilities.ParseSymbolName() error = %v, want nil", err)
			}
			got, gotErr := ResolveStandardSymbol(StandardSymbol{ImportPath: path, Selector: selector})
			if gotErr != nil {
				t.Fatalf("ResolveStandardSymbol() error = %v, want nil", gotErr)
			}
			if err := got.Validate(); err != nil {
				t.Fatalf("ResolveStandardSymbol().Validate() error = %v, want nil", err)
			}
			want := Classification{Disposition: tc.want, Effect: tc.wantEffect, Secondary: tc.wantSecondary, Operation: tc.wantOperation}
			if !got.Classification.Equal(want) || got.Symbol != (StandardSymbol{ImportPath: path, Selector: selector}) {
				t.Fatalf("ResolveStandardSymbol = %+v, want source symbol and complete classification %+v", got, want)
			}
		})
	}
}

func TestStandardSymbolOwnershipMutationPairsChangeTheResolvedFact(t *testing.T) {
	t.Parallel()

	resolve := func(t *testing.T, importPath, selectorText string) StandardSymbolFact {
		t.Helper()
		path, err := gomodule.ParseImportPath(importPath)
		if err != nil {
			t.Fatalf("gomodule.ParseImportPath(%q) error = %v, want nil", importPath, err)
		}
		selector, err := ParseSymbolName(selectorText)
		if err != nil {
			t.Fatalf("ParseSymbolName(%q) error = %v, want nil", selectorText, err)
		}
		got, gotErr := ResolveStandardSymbol(StandardSymbol{ImportPath: path, Selector: selector})
		if gotErr != nil {
			t.Fatalf("ResolveStandardSymbol(%s.%s) error = %v, want nil", importPath, selectorText, gotErr)
		}
		return got
	}

	t.Run("changing only the os selector changes filesystem ownership to host ownership", func(t *testing.T) {
		t.Parallel()

		baseline := resolve(t, "os", "ReadFile")
		mutated := resolve(t, "os", "Getenv")
		if baseline.Symbol.ImportPath != mutated.Symbol.ImportPath || baseline.Symbol.Selector == mutated.Symbol.Selector {
			t.Fatalf("selector mutation stable facts = (%v, %v), want same import and changed selector", baseline.Symbol, mutated.Symbol)
		}
		if baseline.Disposition != StandardSymbolEffect || mutated.Disposition != StandardSymbolEffect ||
			baseline.Effect != EffectFilesystem || mutated.Effect != EffectHost {
			t.Fatalf("selector mutation facts = (%v/%v, %v/%v), want effect/filesystem and effect/host", baseline.Disposition, baseline.Effect, mutated.Disposition, mutated.Effect)
		}
	})

	t.Run("changing only the net http selector changes transport ownership to pure", func(t *testing.T) {
		t.Parallel()

		baseline := resolve(t, "net/http", "Get")
		mutated := resolve(t, "net/http", "CanonicalHeaderKey")
		if baseline.Symbol.ImportPath != mutated.Symbol.ImportPath || baseline.Symbol.Selector == mutated.Symbol.Selector {
			t.Fatalf("selector mutation stable facts = (%v, %v), want same import and changed selector", baseline.Symbol, mutated.Symbol)
		}
		if baseline.Disposition != StandardSymbolEffect || baseline.Effect != EffectTransport ||
			mutated.Disposition != StandardSymbolPure || mutated.Effect != EffectUnknown {
			t.Fatalf("selector mutation facts = (%v/%v, %v/%v), want effect/transport and pure/unknown", baseline.Disposition, baseline.Effect, mutated.Disposition, mutated.Effect)
		}
	})
}

func TestStandardSymbolReceiverOwnershipLayerTriad(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, imported, receiver, selector string
		want                               Classification
	}{
		{name: "test failure stops the running goroutine", imported: "testing", receiver: "common", selector: "Fatalf", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectProcess}},
		{name: "failure message changes the test result", imported: "testing", receiver: "common", selector: "Errorf", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectProcess}},
		{name: "helper registration reads the stack", imported: "testing", receiver: "common", selector: "Helper", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectProcess}},
		{name: "subtest runs on another goroutine", imported: "testing", receiver: "T", selector: "Run", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectProcess}},
		{name: "parallel changes scheduling", imported: "testing", receiver: "T", selector: "Parallel", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectProcess}},
		{name: "test scratch directory creates files", imported: "testing", receiver: "common", selector: "TempDir", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectFilesystem}},
		{name: "test changes working directory", imported: "testing", receiver: "T", selector: "Chdir", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectFilesystem}},
		{name: "test changes environment", imported: "testing", receiver: "T", selector: "Setenv", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectHost}},
		{name: "test name only reads the stored name", imported: "testing", receiver: "common", selector: "Name", want: Classification{Disposition: StandardSymbolPure}},
		{name: "context accessor returns existing context", imported: "testing", receiver: "common", selector: "Context", want: Classification{Disposition: StandardSymbolPure}},
		{name: "benchmark resets its measurement clock", imported: "testing", receiver: "B", selector: "ResetTimer", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectTime}},
		{name: "method on interface remains open", imported: "testing", receiver: "TB", selector: "Fatalf", want: Classification{Disposition: StandardSymbolUnresolved}},
		{name: "no guessing future methods", imported: "testing", receiver: "common", selector: "WriteReport", want: Classification{Disposition: StandardSymbolUnresolved}},
		{name: "foreign common is not a test", imported: "example.org/different", receiver: "common", selector: "Fatalf", want: Classification{Disposition: StandardSymbolUnresolved}},
		{name: "file close is a filesystem effect", imported: "os", receiver: "File", selector: "Close", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectFilesystem}},
		{name: "file name is a pure coordinate", imported: "os", receiver: "File", selector: "Name", want: Classification{Disposition: StandardSymbolPure, Effect: EffectUnknown}},
		{name: "unknown receiver cannot inherit the function classification", imported: "os", receiver: "FutureFile", selector: "ReadFile", want: Classification{Disposition: StandardSymbolUnresolved, Effect: EffectUnknown}},
		{name: "root metadata is a filesystem effect", imported: "os", receiver: "Root", selector: "Stat", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectFilesystem}},
		{name: "process wait owns process observation", imported: "os", receiver: "Process", selector: "Wait", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectProcess}},
		{name: "command run owns execution", imported: "os/exec", receiver: "Cmd", selector: "Run", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectProcess, Operation: OperationRunProcess}},
		{name: "command environment owns host observation", imported: "os/exec", receiver: "Cmd", selector: "Environ", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectHost}},
		{name: "command rendering does not execute", imported: "os/exec", receiver: "Cmd", selector: "String", want: Classification{Disposition: StandardSymbolPure, Effect: EffectUnknown}},
		{name: "HTTP client performs transport", imported: "net/http", receiver: "Client", selector: "Do", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectTransport}},
		{name: "HTTP header formatting is pure", imported: "net/http", receiver: "Header", selector: "Get", want: Classification{Disposition: StandardSymbolPure, Effect: EffectUnknown}},
		{name: "connection write performs transport", imported: "net", receiver: "Conn", selector: "Write", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectTransport}},
		{name: "timer stop changes the clock facility", imported: "time", receiver: "Timer", selector: "Stop", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectTime}},
		{name: "time formatting is pure", imported: "time", receiver: "Time", selector: "String", want: Classification{Disposition: StandardSymbolPure, Effect: EffectUnknown}},
		{name: "descriptor control owns the host boundary", imported: "syscall", receiver: "RawConn", selector: "Control", want: Classification{Disposition: StandardSymbolEffect, Effect: EffectHost}},
		{name: "unknown method stays unknown", imported: "os", receiver: "File", selector: "FutureMethod", want: Classification{Disposition: StandardSymbolUnresolved, Effect: EffectUnknown}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			imported, importErr := gomodule.ParseImportPath(tc.imported)
			receiver, receiverErr := ParseSymbolName(tc.receiver)
			selector, selectorErr := ParseSymbolName(tc.selector)
			if err := errors.Join(importErr, receiverErr, selectorErr); err != nil {
				t.Fatalf("symbol fixture error = %v, want nil", err)
			}
			request := StandardSymbol{ImportPath: imported, Selector: selector, Receiver: &receiver}
			got, err := ResolveStandardSymbol(request)
			if err != nil || !got.Classification.Equal(tc.want) || got.Symbol.ImportPath != request.ImportPath || got.Symbol.Selector != request.Selector || got.Symbol.Receiver == nil || *got.Symbol.Receiver != *request.Receiver {
				t.Fatalf("ResolveStandardSymbol(%+v) = (%+v,%v), want complete classification %+v", request, got, err, tc.want)
			}
			if err := got.Validate(); err != nil {
				t.Fatalf("resolved fact Validate() error = %v, want nil", err)
			}
		})
	}
	t.Run("present zero receiver is refused", func(t *testing.T) {
		t.Parallel()
		imported, err := gomodule.ParseImportPath("os")
		if err != nil {
			t.Fatal(err)
		}
		selector, err := ParseSymbolName("Open")
		if err != nil {
			t.Fatal(err)
		}
		receiver := SymbolName{}
		got, err := ResolveStandardSymbol(StandardSymbol{ImportPath: imported, Selector: selector, Receiver: &receiver})
		if !errors.Is(err, core.ErrCapabilitiesContract) || got.Disposition != StandardSymbolUnknown || got.Effect != EffectUnknown || len(got.Secondary) != 0 {
			t.Fatalf("ResolveStandardSymbol(zero receiver) = (%v, %v), want zero and %v", got, err, core.ErrCapabilitiesContract)
		}
	})
}
