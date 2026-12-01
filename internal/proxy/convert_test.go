package proxy

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/D-Modem/webone-go/internal/config"
	"github.com/D-Modem/webone-go/internal/logx"
)

func TestConverterArgsOneValuePerArgument(t *testing.T) {
	got := converterArgs("%SRC% %ARG1% %DESTEXT%:- %ARG2%",
		map[string][]string{"%ARG1%": {"-resize", "50%"}, "%ARG2%": nil},
		map[string]string{"%SRC%": "/tmp/a b.tmp", "%DEST%": "/tmp/d", "%DESTEXT%": "gif x", "%SRCURL%": ""},
		nil)
	want := []string{"/tmp/a b.tmp", "-resize", "50%", "gif x:-"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestConverterArgsEmptyAndQuoted(t *testing.T) {
	got := converterArgs(`-i "%SRCURL%" -o "x %ARG1%" %ARG2% %DEST%`,
		map[string][]string{"%ARG1%": {"a", "b"}, "%ARG2%": {}},
		map[string]string{"%SRCURL%": "http://h/p q", "%DEST%": ""},
		nil)
	want := []string{"-i", "http://h/p q", "-o", "x a b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestConverterArgsMaskIsOneArgument(t *testing.T) {
	got := converterArgs("%URL% %SRC%", nil, map[string]string{"%SRC%": "s"},
		func(a string) string { return strings.ReplaceAll(a, "%URL%", "http://x/ -write y") })
	want := []string{"http://x/ -write y", "s"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestValidDestType(t *testing.T) {
	for _, s := range []string{"gif", "PNG", "mp4", "x1"} {
		if !validDestType(s) {
			t.Errorf("%q refused", s)
		}
	}
	for _, s := range []string{"", "x/../../etc", `a\b`, "..", "a.b", "a b", "-x", "abcdefghijklmnopq"} {
		if validDestType(s) {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestTempPath(t *testing.T) {
	dir := t.TempDir()
	p, err := tempPath(dir, "convert-1.conv.gif")
	if err != nil || p != filepath.Join(dir, "convert-1.conv.gif") {
		t.Errorf("got %q %v", p, err)
	}
	for _, n := range []string{"x/../../y", "../y", "a/b", ".."} {
		if p, err := tempPath(dir, n); err == nil {
			t.Errorf("%q gave %q", n, p)
		}
	}
}

func TestManualConvertArgs(t *testing.T) {
	cfg := config.New()
	cfg.ManualConvertArgs = []string{"-resize 50%"}
	s := &Server{cfg: cfg}
	if a, err := s.manualConvertArgs(""); err != nil || a != nil {
		t.Errorf("empty: %q %v", a, err)
	}
	if a, err := s.manualConvertArgs("-resize 50%"); err != nil || !reflect.DeepEqual(a, []string{"-resize", "50%"}) {
		t.Errorf("listed: %q %v", a, err)
	}
	for _, v := range []string{"-resize", "-write x", "text:x", "x"} {
		if _, err := s.manualConvertArgs(v); err == nil {
			t.Errorf("%q accepted", v)
		}
	}
}

// testConverterServer is a Server with its temporary directory in a test
// directory.
func testConverterServer(t *testing.T) *Server {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	logx.SetConsole(io.Discard)
	cfg := config.New()
	cfg.TemporaryDirectory = t.TempDir()
	return &Server{cfg: cfg}
}

func TestRunConverterOutput(t *testing.T) {
	s := testConverterServer(t)
	cv, _ := config.ParseConverter(`sh -c "cp $0 $1" %SRC% %DEST%`)
	out, n, err := s.runConverter(cv, logx.New(), io.NopCloser(strings.NewReader("data")), nil, nil, "gif", "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(out)
	out.Close()
	if string(b) != "data" || n != 4 {
		t.Errorf("got %q (%d)", b, n)
	}
}

func TestRunConverterFailureSendsNothing(t *testing.T) {
	s := testConverterServer(t)
	cv, _ := config.ParseConverter(`sh -c "cp $0 $1; exit 3" %SRC% %DEST%`)
	out, _, err := s.runConverter(cv, logx.New(), io.NopCloser(strings.NewReader("data")), nil, nil, "gif", "")
	if err == nil {
		out.Close()
		t.Fatal("no error")
	}
	if left, _ := os.ReadDir(s.cfg.TemporaryDirectory); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}

func TestRunConverterBadDest(t *testing.T) {
	s := testConverterServer(t)
	cv, _ := config.ParseConverter(`sh -c "cp $0 $1" %SRC% %DEST%`)
	for _, d := range []string{"x/../../y", "a.b", `a\b`} {
		if out, _, err := s.runConverter(cv, logx.New(), io.NopCloser(strings.NewReader("data")), nil, nil, d, ""); err == nil {
			out.Close()
			t.Errorf("%q accepted", d)
		}
	}
}

func TestRunConverterArgumentsStayWhole(t *testing.T) {
	s := testConverterServer(t)
	// the program writes the number of its arguments
	cv, _ := config.ParseConverter(`sh -c "echo $# > $0" %DEST% %ARG1% %SRCURL%`)
	out, _, err := s.runConverter(cv, logx.New(), nil, []string{"a", "b"}, nil, "txt", "http://x/ y z")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(out)
	out.Close()
	if strings.TrimSpace(string(b)) != "3" {
		t.Errorf("got %q arguments, want 3", b)
	}
}
