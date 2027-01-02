package cli

import (
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"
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

func TestCliInputReadError(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  []string
		input string
		want  string
	}{
		{"json", []string{"-Mc", "."}, "1 2\n", "1\n2\n{\"foo\":10}\n"},
		{"stream", []string{"-Mc", "--stream", "."}, "1 2\n", "[[],1]\n[[],2]\n[[\"foo\"],10]\n[[\"foo\"]]\n"},
		{"yaml", []string{"-Mc", "--yaml-input", "."}, "1\n---\n[2, 3, 4,\n", "1\n{\"foo\":10}\n"},
		{"raw", []string{"-McRr", "."}, "1\n2\n", "1\n2\n{\"foo\":10}\n"},
		{"raw-final-line", []string{"-McRr", "."}, "1\n2", "1\n2\n{\"foo\":10}\n"},
		{"slurp", []string{"-Mcs", "."}, "1 2\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Return the last bytes and a one-time read error together.
			r := iotest.DataErrReader(iotest.TimeoutReader(strings.NewReader(tc.input)))
			var stdout, stderr strings.Builder
			cli := cli{inStream: r, outStream: &stdout, errStream: &stderr}
			if code := cli.run(append(tc.args, "-", "testdata/1.json")); code != exitCodeDefaultErr {
				t.Errorf("exit code: got %d, want %d", code, exitCodeDefaultErr)
			}
			if got := stdout.String(); got != tc.want {
				t.Errorf("stdout: got %q, want %q", got, tc.want)
			}
			if got, want := stderr.String(), name+": "+iotest.ErrTimeout.Error()+"\n"; got != want {
				t.Errorf("stderr: got %q, want %q", got, want)
			}
		})
	}
}

func TestCliSyntaxErrorBeforeReadError(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"json", []string{"-M", "."}},
		{"stream", []string{"-M", "--stream", "."}},
		{"yaml", []string{"-M", "--yaml-input", "."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := func(r io.Reader) string {
				var stderr strings.Builder
				cli := cli{inStream: r, outStream: io.Discard, errStream: &stderr}
				if code := cli.run(tc.args); code != exitCodeDefaultErr {
					t.Fatalf("exit code: got %d, want %d", code, exitCodeDefaultErr)
				}
				return stderr.String()
			}
			// The invalid first byte is visible before the reader times out.
			const input = "@\n1\n2\n3\n"
			want := run(iotest.TimeoutReader(strings.NewReader(input)))
			got := run(iotest.DataErrReader(iotest.TimeoutReader(strings.NewReader(input))))
			if got != want {
				t.Errorf("stderr: got %q, want %q", got, want)
			}
		})
	}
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
