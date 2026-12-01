package gojq_test

import (
	"fmt"
	"log"
	"strings"
	"testing"

	"github.com/itchyny/gojq"
)

type moduleLoader struct{}

func (*moduleLoader) LoadModule(name string) (*gojq.Query, error) {
	switch name {
	case "module1":
		return gojq.Parse(`
			module { name: "module1", test: 42 };
			import "module2" as foo;
			def g: foo::f;
		`)
	case "module2":
		return gojq.Parse(`
			def f: .foo;
		`)
	case "module3":
		return gojq.Parse("")
	case "cycle1":
		return gojq.Parse(`
			import "cycle2" as c;
			def one: 1;
		`)
	case "cycle2":
		return gojq.Parse(`
			import "cycle1" as c;
			def two: 2;
		`)
	case "selfcycle":
		return gojq.Parse(`
			import "selfcycle" as s;
			def x: 1;
		`)
	case "selfinc":
		return gojq.Parse(`
			include "selfinc";
			def y: 1;
		`)
	case "dleft":
		return gojq.Parse(`
			import "leaf" as l;
			def left: l::v;
		`)
	case "dright":
		return gojq.Parse(`
			import "leaf" as l;
			def right: l::v + 1;
		`)
	case "leaf":
		return gojq.Parse(`
			def v: 42;
		`)
	}
	return nil, fmt.Errorf("module not found: %q", name)
}

func TestCompile_CircularImport(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
		want  string
	}{
		{"self import", `import "selfcycle" as s; s::x`, `circular import of "selfcycle"`},
		{"two-module cycle", `import "cycle1" as c; c::one`, `circular import of "cycle1"`},
		{"self include", `include "selfinc"; y`, `circular import of "selfinc"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query, err := gojq.Parse(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			_, err = gojq.Compile(query, gojq.WithModuleLoader(&moduleLoader{}))
			if err == nil {
				t.Fatalf("expected a circular import error, got nil")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got: %v", tc.want, err)
			}
		})
	}
}

func TestCompile_DiamondImport(t *testing.T) {
	query, err := gojq.Parse(`import "dleft" as a; import "dright" as b; [a::left, b::right]`)
	if err != nil {
		t.Fatal(err)
	}
	code, err := gojq.Compile(query, gojq.WithModuleLoader(&moduleLoader{}))
	if err != nil {
		t.Fatal(err)
	}
	iter := code.Run(nil)
	v, ok := iter.Next()
	if !ok {
		t.Fatal("expected a value, got none")
	}
	if err, ok := v.(error); ok {
		t.Fatal(err)
	}
	if got, want := fmt.Sprintf("%v", v), "[42 43]"; got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
	if _, ok := iter.Next(); ok {
		t.Fatal("expected a single value")
	}
}

type searchPathModuleLoader struct{}

func (*searchPathModuleLoader) LoadModuleWithMeta(name string, meta map[string]any) (*gojq.Query, error) {
	search, _ := meta["search"].(string)
	switch {
	case name == "foo" && search == "":
		return gojq.Parse(`
			import "foo" as f { search: "./vendor" };
			def a: f::b + 1;
		`)
	case name == "foo" && search == "./vendor":
		return gojq.Parse(`
			def b: 1;
		`)
	case name == "bar" && search == "./vendor":
		return gojq.Parse(`
			import "bar" as b { search: "./vendor" };
			def x: b::x;
		`)
	}
	return nil, fmt.Errorf("module not found: %q", name)
}

func TestCompile_ImportWithSearchPath(t *testing.T) {
	// Importing the same module name with a different search path resolves
	// to a different module, so it must not be reported as a circular import.
	query, err := gojq.Parse(`import "foo" as f; f::a`)
	if err != nil {
		t.Fatal(err)
	}
	code, err := gojq.Compile(query, gojq.WithModuleLoader(&searchPathModuleLoader{}))
	if err != nil {
		t.Fatal(err)
	}
	iter := code.Run(nil)
	v, ok := iter.Next()
	if !ok {
		t.Fatal("expected a value, got none")
	}
	if err, ok := v.(error); ok {
		t.Fatal(err)
	}
	if got, want := fmt.Sprintf("%v", v), "2"; got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
	if _, ok := iter.Next(); ok {
		t.Fatal("expected a single value")
	}
}

func TestCompile_CircularImportWithSearchPath(t *testing.T) {
	// Importing the same module name with the same search path resolves to
	// the same module, so a self-import is still a circular import.
	query, err := gojq.Parse(`import "bar" as b { search: "./vendor" }; b::x`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = gojq.Compile(query, gojq.WithModuleLoader(&searchPathModuleLoader{}))
	if err == nil {
		t.Fatalf("expected a circular import error, got nil")
	}
	if want := `circular import of "bar"`; !strings.Contains(err.Error(), want) {
		t.Fatalf("expected error containing %q, got: %v", want, err)
	}
}

func ExampleWithModuleLoader() {
	query, err := gojq.Parse(`
		import "module1" as m;
		m::g
	`)
	if err != nil {
		log.Fatalln(err)
	}
	code, err := gojq.Compile(
		query,
		gojq.WithModuleLoader(&moduleLoader{}),
	)
	if err != nil {
		log.Fatalln(err)
	}
	input := map[string]any{"foo": 42}
	iter := code.Run(input)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			log.Fatalln(err)
		}
		fmt.Printf("%#v\n", v)
	}

	// Output:
	// 42
}
