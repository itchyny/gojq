# gojq

gojq is a pure Go implementation of [jq](https://github.com/jqlang/jq).
It works as a command-line tool and as a library you can embed in Go programs.

## Usage

```sh
 $ echo '[3, 1, 4, 1, 5]' | gojq -c 'map(select(. > 2))'
[3,4,5]
 $ echo '{"a": 1, "b": 2}' | gojq -c '.a += 1 | .b *= 2'
{"a":2,"b":4}
 $ echo '{"name":"gojq","tags":["jq","go"]}' | gojq -r '"\(.name): \(.tags | join(", "))"'
gojq: jq, go
```

gojq calculates integers with arbitrary precision.

```sh
 $ echo '{"v": 4722366482869645213696}' | gojq '.v - 1, .v + 1'
4722366482869645213695
4722366482869645213697
 $ gojq -n 'def fact($n): if $n < 1 then 1 else $n * fact($n - 1) end; fact(50)'
30414093201713378043612608166064768844377641568960512000000000000
```

gojq reads and writes YAML.

```sh
 $ printf 'name: gojq\ntags: [jq, go]\n' | gojq --yaml-input --yaml-output '{(.name): .tags}'
gojq:
  - jq
  - go
```

Use `--argyaml name value` or `--yamlfile name file` to bind one YAML document
to `$name` without changing the input format. With `--yamlargs`, each argument
supplies one YAML value in `$ARGS.positional`. These options accept an explicit
`null` and reject empty input or multiple documents.

```sh
 $ echo 'gojq' | gojq -Rr --argyaml config 'greeting: Hello' '$config.greeting + ", " + .'
Hello, gojq
```

## Installation

### Homebrew

```sh
brew install gojq
```

### mise

```sh
mise use -g gojq@latest
```

### Scoop

```sh
scoop install gojq
```

### Zero Install

```sh
0install add gojq https://apps.0install.net/utils/gojq.xml
```

### Prebuilt binaries

Download the archive for your platform from the [releases page](https://github.com/itchyny/gojq/releases).

### Build from source

```sh
go install github.com/itchyny/gojq/cmd/gojq@latest
```

### Docker

```sh
docker run -i --rm ghcr.io/itchyny/gojq
```

## Differences from jq

### Pure Go

gojq is written purely in Go with no C dependencies, so it is easy to build and cross-compile, and behaves consistently across platforms.
jq relies on the platform's C library for math and date functions, so their availability and behavior differ across platforms
(for example, `gamma` computes the gamma function on macOS but the log-gamma function on Linux; [jq#3770](https://github.com/jqlang/jq/issues/3770),
and `strptime` behaves differently on macOS and Linux; [jq#929](https://github.com/jqlang/jq/issues/929)).

### Object key order

gojq does not keep the order of object keys, because objects are represented as Go maps.
The gojq command always outputs objects with sorted keys.
This might cause problems for some scripts, but scripts should not rely on the order of object keys in general.
Since object keys are always sorted, gojq does not have the `keys_unsorted` function or the `--sort-keys` (`-S`) option.
This may be revisited if the Go standard library gains an ordered map.

### Number precision

gojq supports arbitrary-precision integer calculation, while jq loses the precision of large integers when calculation is involved.
Only negation, addition, subtraction, multiplication, modulo, and division (when divisible) keep integer precision.
Mathematical functions such as `floor`, `round`, and `sqrt` convert integers to floating-point numbers.

To calculate floor division of integers without losing precision, define the following function.

```jq
def idivide($n): (. - (. % $n + $n) % $n) / $n;
```

To round down floating-point numbers to integers, define the following function.
Note that this function does not work with floating-point numbers of `1e21` or larger in magnitude, nor with `nan`, and loses the precision of large integers.

```jq
def ifloor: floor | tostring | tonumber;
```

### Extensions

- gojq reads YAML input (`--yaml-input`) and writes YAML output (`--yaml-output`).
- gojq supports string indexing; `"abcde"[2]` emits `"c"` ([jq#1520](https://github.com/jqlang/jq/issues/1520)).
- gojq keeps fractional seconds in `mktime`; `1425599507.123 | gmtime | mktime` emits `1425599507.123`, while jq truncates it to `1425599507`.

### Fixes of jq issues

- gojq does not join the last line of a raw input file with no newline character at the end to the first line of the next file ([jq#2374](https://github.com/jqlang/jq/issues/2374)).
- gojq allows `@base64d` and `@urid` to decode into binary strings ([jq#1931](https://github.com/jqlang/jq/issues/1931)).
- gojq deals with `%f` in `strftime` and `strptime` ([jq#1409](https://github.com/jqlang/jq/issues/1409)).
- gojq parses timezone offsets with `fromdate` and `fromdateiso8601` ([jq#1053](https://github.com/jqlang/jq/issues/1053)).
- gojq supports timezone names and offsets with `%Z` and `%z` in `strptime` ([jq#929](https://github.com/jqlang/jq/issues/929), [jq#2195](https://github.com/jqlang/jq/issues/2195)).

### Unsupported features

gojq intentionally does not support some functions and variables.

| Function / variable | Reason |
| --- | --- |
| `get_jq_origin`, `get_prog_origin`, `get_search_list` | unstable, not listed in the jq manual |
| `input_line_number` | performance issue |
| `$__loc__` | not commonly used |
| `have_decnum`, `have_literal_numbers` | jq build configuration |

gojq does not support some command-line options.

| Option | Reason |
| --- | --- |
| `--ascii-output` (`-a`) | performance issue |
| `--seq`, `--stream-errors` | not commonly used |
| `--sort-keys` (`-S`) | keys are sorted by default |
| `--unbuffered` | unbuffered by default |
| `--build-configuration` | jq build configuration |

Other limitations:

- gojq does not parse JSON extensions supported by jq: `NaN`, `Infinity`, and numbers with leading zeros like `[000]`.
- gojq does not accept a byte order mark (BOM) in input (`encoding/json` does not support it).
- gojq does not support some regular expression metacharacters, backreferences, look-around assertions, and flags other than `g`, `i`, and `m`, due to differences between the regular expression engines.
- gojq disallows `true`, `false`, and `null` as function names (`def true: .; true` is a confusing query).
- gojq disallows module name prefixes in function declarations (using module prefixes like `def m::f: .;` is undocumented).

### Color configuration

The gojq command automatically disables colored output when the output is not a terminal,
when the [`NO_COLOR` environment variable](https://no-color.org/) has a non-empty value, or when `TERM` is `dumb`.
To force colored output regardless of these conditions, specify the `--color-output` (`-C`) option.
The `--monochrome-output` (`-M`) option disables colored output and takes precedence over `--color-output` (`-C`).

Use the `GOJQ_COLORS` environment variable to configure individual colors.
The variable is a colon-separated list of SGR parameters (such as `1;31`) for `null`, `false`, `true`, numbers, strings, object keys, arrays, and objects.
Note that the order differs from `JQ_COLORS` of jq.
The default configuration is `90:33:33:36:32:34;1`; arrays and objects are not colored by default.

## Usage as a library

You can use the gojq parser and interpreter from your Go programs.

```go
package main

import (
	"fmt"
	"log"

	"github.com/itchyny/gojq"
)

func main() {
	query, err := gojq.Parse(".foo | ..")
	if err != nil {
		log.Fatalln(err)
	}
	input := map[string]any{"foo": []any{1, 2, 3}}
	iter := query.Run(input) // or query.RunWithContext
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			if err, ok := err.(*gojq.HaltError); ok && err.Value() == nil {
				break
			}
			log.Fatalln(err)
		}
		fmt.Printf("%#v\n", v)
	}
}
```

1. Parse the query from a string using [`gojq.Parse`](https://pkg.go.dev/github.com/itchyny/gojq#Parse).
   On a syntax error, use [`gojq.ParseError`](https://pkg.go.dev/github.com/itchyny/gojq#ParseError) to get the error position and token.
2. Get the result iterator using [`query.Run`](https://pkg.go.dev/github.com/itchyny/gojq#Query.Run) or [`query.RunWithContext`](https://pkg.go.dev/github.com/itchyny/gojq#Query.RunWithContext).
   Alternatively, compile the query using [`gojq.Compile`](https://pkg.go.dev/github.com/itchyny/gojq#Compile), and then use [`code.Run`](https://pkg.go.dev/github.com/itchyny/gojq#Code.Run) or [`code.RunWithContext`](https://pkg.go.dev/github.com/itchyny/gojq#Code.RunWithContext).
   You can reuse the `*Code` against multiple inputs, even concurrently, to avoid compiling the same query repeatedly.
3. Iterate through the results using [`iter.Next`](https://pkg.go.dev/github.com/itchyny/gojq#Iter), which returns `true` with a result, and `false` when the iterator terminates.

### Input values

Query input values must consist of `nil`, `bool`, numbers (`int`, `float64`, `*big.Int`, or `json.Number`), `string`, `[]any`, and `map[string]any`,
just like the values decoded into `any` by the [`encoding/json`](https://pkg.go.dev/encoding/json) package.
Other types such as `[]int`, `map[string]string`, `int64`, and structs are not supported, and cause a panic.
To query your custom struct, marshal it to JSON, unmarshal it to `any`, and use it as the query input.

### Error handling

The iterator emits errors as values, so make sure to handle them.
The return type of `iter.Next` is not `(any, error)` because the iterator may emit multiple errors.
The `jq` and `gojq` commands stop the iteration on the first error,
but library users can choose either to stop the iteration on errors, or to continue until it terminates.

In any case, it is recommended to stop the iteration on [`gojq.HaltError`](https://pkg.go.dev/github.com/itchyny/gojq#HaltError),
which is emitted by the `halt` and `halt_error` functions.
The error implements [`gojq.ValueError`](https://pkg.go.dev/github.com/itchyny/gojq#ValueError);
if the error value is `nil` (by `halt` or `null | halt_error`), stop the iteration without printing the error.
Use [`ExitCode`](https://pkg.go.dev/github.com/itchyny/gojq#HaltError.ExitCode) to get the exit code (0 for `halt`, 5 or the specified code for `halt_error`).
The `halt` function in jq not only stops the iteration, but also terminates the command even if there are remaining inputs.
So gojq leaves it up to library users how to handle the halting error.

Note that the iterator may emit an infinite number of values, as in `repeat(0)` and `range(infinite)`,
or may hang without emitting any value, as in `def f: f; f`.
Use `RunWithContext` to limit the execution time.

### Compiler options

[`gojq.Compile`](https://pkg.go.dev/github.com/itchyny/gojq#Compile) accepts the following compiler options.

- [`gojq.WithModuleLoader`](https://pkg.go.dev/github.com/itchyny/gojq#WithModuleLoader) enables loading modules, which is disabled by default.
  To load modules from the file system, use [`gojq.NewModuleLoader`](https://pkg.go.dev/github.com/itchyny/gojq#NewModuleLoader).
- [`gojq.WithEnvironLoader`](https://pkg.go.dev/github.com/itchyny/gojq#WithEnvironLoader) configures the environment variables referenced by `env` and `$ENV`.
  For security reasons, OS environment variables are not accessible by default; use `gojq.WithEnvironLoader(os.Environ)` to expose them.
- [`gojq.WithVariables`](https://pkg.go.dev/github.com/itchyny/gojq#WithVariables) declares the variable names (with `$`, like `[]string{"$x"}`) available in the query.
  Pass their values to [`code.Run`](https://pkg.go.dev/github.com/itchyny/gojq#Code.Run) or [`code.RunWithContext`](https://pkg.go.dev/github.com/itchyny/gojq#Code.RunWithContext) in the same order.
- [`gojq.WithFunction`](https://pkg.go.dev/github.com/itchyny/gojq#WithFunction) adds a custom function implemented in Go, which returns a single value (possibly an error) for each invocation.
  Use [`gojq.ToInt`](https://pkg.go.dev/github.com/itchyny/gojq#ToInt) and [`gojq.ToFloat64`](https://pkg.go.dev/github.com/itchyny/gojq#ToFloat64) to read number arguments,
  and return numbers only as `int`, `float64`, `*big.Int`, or `json.Number`.
  Built-in functions take precedence over custom functions of the same name and arity.
  To define functions in jq, which take filter arguments or call other built-in functions, implement `LoadInitModules` of the [module loader](https://pkg.go.dev/github.com/itchyny/gojq#ModuleLoader).
- [`gojq.WithIterFunction`](https://pkg.go.dev/github.com/itchyny/gojq#WithIterFunction) adds a custom iterator function, which returns an iterator to emit multiple values.
  You cannot define both iterator and non-iterator functions of the same name, even with different arities;
  this, as well as invalid arities, causes a panic.
  Use [`gojq.NewIter`](https://pkg.go.dev/github.com/itchyny/gojq#NewIter) to convert values or an error to a [`gojq.Iter`](https://pkg.go.dev/github.com/itchyny/gojq#Iter).
- [`gojq.WithInputIter`](https://pkg.go.dev/github.com/itchyny/gojq#WithInputIter) enables the `input` and `inputs` functions, which are disabled by default.

## Bug Tracker

Report bugs at [Issues - itchyny/gojq - GitHub](https://github.com/itchyny/gojq/issues).

## Author

itchyny (<https://github.com/itchyny>)

## License

This software is released under the MIT License, see [LICENSE](LICENSE).
