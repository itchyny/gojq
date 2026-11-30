package cli

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/itchyny/go-yaml"
)

func init() {
	addDefaultModulePaths = false
}

func setLocation(loc *time.Location) func() {
	orig := time.Local
	time.Local = loc
	return func() { time.Local = orig }
}

// This reader does not implement io.Seeker to emulate standard input.
type stringReader string

func newStringReader(s string) io.Reader {
	r := stringReader(s)
	return &r
}

func (r *stringReader) Read(b []byte) (n int, err error) {
	n = copy(b, *r)
	*r = (*r)[n:]
	if len(*r) == 0 {
		err = io.EOF
	}
	return
}

func TestCliRun(t *testing.T) {
	if err := os.Setenv("NO_COLOR", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.Setenv("GOJQ_COLORS", ""); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("test.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	defer setLocation(time.FixedZone("UTC-7", -7*60*60))()
	errorReplacer := strings.NewReplacer(
		name+": ", "",
		"testdata\\", "testdata/",
		"flag `/", "flag `--",
	)

	var testCases []struct {
		Name     string
		Args     []string
		Input    string
		Env      []string
		Expected string
		Error    string
		ExitCode int `yaml:"exit_code"`
	}
	if err = yaml.NewDecoder(f).Decode(&testCases); err != nil {
		t.Fatal(err)
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			defer func() {
				if err := recover(); err != nil {
					t.Fatal(err)
				}
			}()
			var outStream, errStream strings.Builder
			cli := cli{
				inStream:  newStringReader(tc.Input),
				outStream: &outStream,
				errStream: &errStream,
			}
			for _, env := range tc.Env {
				xs := strings.SplitN(env, "=", 2)
				k, v := xs[0], xs[1]
				defer func(v string) {
					if err := os.Setenv(k, v); err != nil {
						t.Fatal(err)
					}
				}(os.Getenv(k))
				if k == "GOJQ_COLORS" {
					defer func(colors [][]byte) {
						nullColor, falseColor, trueColor, numberColor,
							stringColor, objectKeyColor, arrayColor, objectColor =
							colors[0], colors[1], colors[2], colors[3],
							colors[4], colors[5], colors[6], colors[7]
					}([][]byte{
						nullColor, falseColor, trueColor, numberColor,
						stringColor, objectKeyColor, arrayColor, objectColor,
					})
				}
				if err := os.Setenv(k, v); err != nil {
					t.Fatal(err)
				}
			}
			code := cli.run(tc.Args)
			if tc.Error == "" {
				if code != tc.ExitCode {
					t.Errorf("exit code: got: %v, expected: %v", code, tc.ExitCode)
				}
				if diff := cmp.Diff(tc.Expected, outStream.String()); diff != "" {
					t.Error("standard output:\n" + diff)
				}
				if diff := cmp.Diff("", errStream.String()); diff != "" {
					t.Error("standard error output:\n" + diff)
				}
			} else {
				errStr := errStream.String()
				if strings.Contains(errStr, "DEBUG:") {
					if code != exitCodeOK {
						t.Errorf("exit code: got: %v, expected: %v", code, exitCodeOK)
					}
				} else if tc.ExitCode != 0 {
					if code != tc.ExitCode {
						t.Errorf("exit code: got: %v, expected: %v", code, tc.ExitCode)
					}
				} else {
					if code != exitCodeDefaultErr {
						t.Errorf("exit code: got: %v, expected: %v", code, exitCodeDefaultErr)
					}
				}
				if diff := cmp.Diff(tc.Expected, outStream.String()); diff != "" {
					t.Error("standard output:\n" + diff)
				}
				if got := errorReplacer.Replace(errStr); !strings.HasPrefix(got, tc.Error) && !strings.HasSuffix(got, tc.Error) {
					t.Error("standard error output:\n" + cmp.Diff(tc.Error, got))
				}
				if !strings.HasSuffix(errStr, "\n") && !strings.Contains(tc.Name, "stderr") && !strings.Contains(tc.Name, "halt_error") {
					t.Error(`standard error output should end with "\n"`)
				}
				if strings.HasSuffix(errStr, "\n\n") {
					t.Error(`standard error output should not end with "\n\n"`)
				}
			}
		})
	}
}

type separatorErrorWriter struct {
	separator string
	err       error
}

func (w separatorErrorWriter) Write(p []byte) (int, error) {
	if string(p) == w.separator {
		return 0, w.err
	}
	return len(p), nil
}

func TestCliRunOutputSeparatorError(t *testing.T) {
	writeErr := errors.New("output separator write failed")
	for _, tc := range []struct {
		name      string
		args      []string
		separator string
	}{
		{"newline", []string{"-ner", `""`}, "\n"},
		{"NUL", []string{"-ne", "--raw-output0", `""`}, "\x00"},
		{"YAML", []string{"-ne", "--yaml-output", "1, 2"}, "---\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errStream strings.Builder
			cli := cli{
				inStream:  newStringReader(""),
				outStream: separatorErrorWriter{tc.separator, writeErr},
				errStream: &errStream,
			}
			if got := cli.run(tc.args); got != exitCodeDefaultErr {
				t.Errorf("exit code: got: %v, expected: %v", got, exitCodeDefaultErr)
			}
			if got, want := errStream.String(), name+": "+writeErr.Error()+"\n"; got != want {
				t.Errorf("stderr: got: %q, expected: %q", got, want)
			}
		})
	}
}
