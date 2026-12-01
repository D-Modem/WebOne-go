package proxy

import (
	"errors"
	"io"
	"math/rand/v2"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/D-Modem/webone-go/internal/certs"
	"github.com/D-Modem/webone-go/internal/config"
	"github.com/D-Modem/webone-go/internal/rx"
)

// runConverter runs a [Converters] program on in (nil when the program
// downloads srcURL itself) and gives its output, with the output's length
// when it is known (Converter.Run).
//
// arg1 and arg2 are lists of arguments for %ARG1% and %ARG2%. destType is
// the output type: a short extension of letters and digits only.
func (s *Server) runConverter(cv config.Converter, log logger, in io.ReadCloser, arg1, arg2 []string, destType, srcURL string) (io.ReadCloser, int64, error) {
	fail := func(err error) (io.ReadCloser, int64, error) {
		if in != nil {
			in.Close()
		}
		return nil, -1, err
	}
	if cv.SelfDownload && (in != nil || srcURL == "") {
		if in != nil {
			in.Close()
		}
		return nil, -1, errors.New("The converter " + cv.Executable + " can only download the content self")
	}
	if srcURL == "" {
		srcURL = "http://webone.github.io/index.htm"
	}
	if destType == "" {
		destType = "tmp"
	}
	if !validDestType(destType) {
		return fail(errors.New("The output type is not correct"))
	}
	if strings.HasPrefix(srcURL, "-") {
		return fail(errors.New("The source address is not correct"))
	}
	rnd := strconv.FormatUint(uint64(rand.Uint32()), 10)
	srcTmp, err1 := tempPath(s.cfg.TemporaryDirectory, "convert-"+rnd+".orig.tmp")
	dstTmp, err2 := tempPath(s.cfg.TemporaryDirectory, "convert-"+rnd+".conv."+destType)
	if err := errors.Join(err1, err2); err != nil {
		return fail(err)
	}
	cleanup := func() {
		os.Remove(srcTmp)
		os.Remove(dstTmp)
	}

	if !cv.UseStdin && !cv.SelfDownload {
		f, err := os.Create(srcTmp)
		if err != nil {
			in.Close()
			return nil, -1, err
		}
		_, err = io.Copy(f, in)
		f.Close()
		in.Close()
		in = nil
		if err != nil {
			cleanup()
			return nil, -1, err
		}
	}

	argv := converterArgs(cv.CommandLine,
		map[string][]string{"%ARG1%": arg1, "%ARG2%": arg2},
		map[string]string{"%SRC%": srcTmp, "%DEST%": dstTmp, "%DESTEXT%": destType, "%SRCURL%": srcURL},
		func(a string) string { return s.processURIMasks(a, srcURL, false, nil) })
	cmd := exec.Command(cv.Executable, argv...)
	cmd.Stderr = os.Stderr
	log.Printf(" Converting: %s %s...", cv.Executable, strings.Join(argv, " "))

	var stdin io.WriteCloser
	var err error
	if cv.UseStdin && in != nil {
		if stdin, err = cmd.StdinPipe(); err != nil {
			in.Close()
			return nil, -1, err
		}
	}
	feed := func() {
		if stdin != nil {
			go func() {
				io.Copy(stdin, in)
				stdin.Close()
			}()
		}
	}

	if cv.UseStdout {
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, -1, err
		}
		if err := cmd.Start(); err != nil {
			if in != nil {
				in.Close()
			}
			cleanup()
			return nil, -1, err
		}
		feed()
		return &procReader{r: out, cmd: cmd, in: in, cleanup: cleanup}, -1, nil
	}

	if err := cmd.Start(); err != nil {
		if in != nil {
			in.Close()
		}
		cleanup()
		return nil, -1, err
	}
	feed()
	err = cmd.Wait()
	if in != nil {
		in.Close()
	}
	if err != nil {
		// do not send what a failed converter left
		cleanup()
		return nil, -1, err
	}
	f, err := os.Open(dstTmp)
	if err != nil {
		cleanup()
		return nil, -1, err
	}
	// WebOne leaves the files for a minute, then removes them
	time.AfterFunc(time.Minute, cleanup)
	st, _ := f.Stat()
	return f, st.Size(), nil
}

// validDestType reports whether ext can be a converter's output type: 1 to
// 16 ASCII letters and digits, so that it cannot name a directory.
func validDestType(ext string) bool {
	if ext == "" || len(ext) > 16 {
		return false
	}
	for _, r := range ext {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// tempPath joins dir and name, and gives an error when the result is not a
// file directly in dir.
func tempPath(dir, name string) (string, error) {
	p := filepath.Join(dir, name)
	if filepath.Dir(p) != filepath.Clean(dir) || filepath.Base(p) != name {
		return "", errors.New("Temporary file name is not correct")
	}
	return p, nil
}

// converterArgs makes a converter's arguments from its command line
// template. It splits the template into arguments first, then puts values
// into each argument, so that one value never becomes more than one
// argument. mask (when not nil) expands URL masks in each template
// argument. A template argument that is only a key of lists becomes the
// items of that list (no argument for an empty list); in a longer argument
// the items are joined with spaces. Keys of values are replaced inside the
// argument where they are.
func converterArgs(template string, lists map[string][]string, values map[string]string, mask func(string) string) []string {
	pairs := make([]string, 0, 2*(len(lists)+len(values)))
	for k, v := range values {
		pairs = append(pairs, k, v)
	}
	for k, v := range lists {
		pairs = append(pairs, k, strings.Join(v, " "))
	}
	rep := strings.NewReplacer(pairs...)
	var out []string
	for _, a := range certs.SplitArgs(template) {
		if mask != nil {
			a = mask(a)
		}
		if l, ok := lists[a]; ok {
			out = append(out, l...)
			continue
		}
		if v, ok := values[a]; ok && v == "" {
			continue
		}
		out = append(out, rep.Replace(a))
	}
	return out
}

// manualConvertArgs checks the arg or arg2 value of /!convert/. An empty
// value gives no arguments. Other values must be in [ManualConvertArgs] of
// the configuration; the configuration line then gives the arguments.
func (s *Server) manualConvertArgs(v string) ([]string, error) {
	if v == "" {
		return nil, nil
	}
	for _, a := range s.cfg.ManualConvertArgs {
		if a == v {
			return certs.SplitArgs(a), nil
		}
	}
	return nil, errors.New("The converter argument is not permitted: " + v)
}

// procReader is a converter's standard output; closing it stops the
// converter and removes its temporary files.
type procReader struct {
	r       io.ReadCloser
	cmd     *exec.Cmd
	in      io.Closer
	cleanup func()
	once    sync.Once
}

func (p *procReader) Read(b []byte) (int, error) { return p.r.Read(b) }

func (p *procReader) Close() error {
	p.once.Do(func() {
		if p.in != nil {
			p.in.Close()
		}
		p.cmd.Process.Kill()
		p.cmd.Wait()
		p.cleanup()
	})
	return nil
}

func (s *Server) converter(name string) (config.Converter, bool) {
	for _, c := range s.cfg.Converters {
		if c.Executable == name {
			return c, true
		}
	}
	return config.Converter{}, false
}

// convertResponse converts the server's response on the fly with an
// AddConverting rule.
func (t *transit) convertResponse(name, dest, arg1, arg2, contentType, srcContentType string) {
	cv, ok := t.s.converter(name)
	if !ok {
		t.op.RespBody.Close()
		t.sendError(503, "<big>Converter &quot;<b>"+name+"</b>&quot; is unknown</big>.<br>"+
			"<p>This converter is not well listed in configuration file.</p>"+
			`<p>See <a href="http://github.com/atauenis/webone/wiki">WebOne wiki</a> for help on this.</p>`)
		return
	}
	var in io.ReadCloser = t.op.RespBody
	if cv.SelfDownload {
		in.Close()
		in = nil
	}
	out, n, err := t.s.runConverter(cv, t.log, in, certs.SplitArgs(arg1), certs.SplitArgs(arg2), dest, t.urlString())
	if err != nil {
		t.log.Printf(" On-fly converter error: %v", err)
		t.sendError(502, "<p><big><b>Converter error</b>: "+err.Error()+"</big></p>"+
			"Source URL: "+t.urlString()+"<br>Utility: "+name+"<br>"+
			"Mode: seamless from '"+srcContentType+"' to '"+contentType+"'")
		return
	}
	t.sendStream(out, contentType, n, 200)
}

// localFile finds a file of the proxy (logo.webp ...): as given, or next
// to the program.
func localFile(name string) (string, error) {
	if _, err := os.Stat(name); err == nil {
		return name, nil
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("No such file: " + name)
}

// imageMagickTest converts WebOne's logo to GIF (/!imagemagicktest.gif).
func (t *transit) imageMagickTest() {
	for _, cv := range t.cfg.Converters {
		if cv.Executable == "convert" && !cv.SelfDownload {
			p, err := localFile("logo.webp")
			if err == nil {
				var f *os.File
				if f, err = os.Open(p); err == nil {
					var out io.ReadCloser
					var n int64
					out, n, err = t.s.runConverter(cv, t.log, f, nil, nil, "gif", "https://github.com/atauenis/webone/")
					if err == nil {
						t.sendStream(out, "image/gif", n, 200)
						return
					}
				}
			}
			t.sendError(502, "<p><big><b>Converter error</b>: "+err.Error()+"</big></p>")
			return
		}
	}
	t.sendInfoPage("WebOne: ImageMagick error", "Error",
		"<p>ImageMagick's <b>convert</b> utility is not properly registered in <b>[Converters]</b> section of proxy configuration.</p>"+
			"<p>Make sure that the line is present in <code>[Converters]</code> section of configuration: <code>convert %SRC% %ARG1% %DESTEXT%:- %ARG2%</code></p>", 500)
}

// manualConvert is /!convert/?url=...&dest=gif&type=image/gif (or src= a
// local file).
func (t *transit) manualConvert(query string) {
	if !t.cfg.EnableManualConverting {
		t.sendInfoPage("WebOne: Feature disabled", "Feature disabled",
			"Manual file converting is disabled for security purposes.<br>Proxy administrator can enable it via <code>[Server]</code> section, <code>EnableManualConverting</code> option.", 500)
		return
	}
	q := "?" + query
	get := func(name, def string) (string, bool) {
		g := rx.FindGroups(`(`+name+`)=([^&]+)`, q)
		if g == nil {
			return def, false
		}
		v, err := url.PathUnescape(g[2])
		if err != nil {
			v = g[2]
		}
		return v, true
	}
	src, hasSrc := get("src", "")
	srcURL, hasURL := get("url", "")
	dest, _ := get("dest", "xbm")
	destMime, _ := get("type", "image/x-xbitmap")
	name, _ := get("util", "convert")
	arg1Raw, _ := get("arg", "")
	arg2Raw, _ := get("arg2", "")
	if !validDestType(dest) {
		t.sendError(400, "<big>The output type (dest) is not correct</big>.<br>"+
			"<p>Use only letters and digits, for example: dest=gif</p>")
		return
	}
	arg1, err1 := t.s.manualConvertArgs(arg1Raw)
	arg2, err2 := t.s.manualConvertArgs(arg2Raw)
	if err := errors.Join(err1, err2); err != nil {
		t.log.Printf(" Converter argument refused: %v", err)
		t.sendError(403, "<big>Converter argument is not permitted</big>.<br>"+
			"<p>The proxy administrator can permit arguments in the <code>[ManualConvertArgs]</code> section of the configuration file.</p>")
		return
	}

	if !hasURL && !hasSrc {
		t.sendError(200, "<big>Here you can summon ImageMagick to convert a picture file</big>.<br>"+
			"<p>Usage: /!convert/?url=https://example.com/filename.ext&dest=gif&type=image/gif<br>"+
			"or: /!convert/?src=filename.ext&dest=gif&type=image/gif</p>"+
			`<p>See <a href="http://github.com/atauenis/webone/wiki">WebOne wiki</a> for help on this.</p>`)
		return
	}
	cv, ok := t.s.converter(name)
	if !ok {
		t.sendError(503, "<big>Converter &quot;<b>"+name+"</b>&quot; is unknown</big>.<br>"+
			"<p>This converter is not listed in configuration file.</p>"+
			`<p>See <a href="http://github.com/atauenis/webone/wiki">WebOne wiki</a> for help on this.</p>`)
		return
	}
	var in io.ReadCloser
	if hasURL {
		if !cv.SelfDownload {
			t.log.Printf(">Downloading source stream...")
			resp, err := t.s.fetch(srcURL)
			if err != nil {
				t.log.Printf(" Converter cannot download source: %v", err)
				t.sendError(503, "<p><big><b>Converter cannot download the source</b>: "+err.Error()+"</big></p>Source URL: "+srcURL)
				return
			}
			in = resp.Body
		}
	} else {
		srcURL = "http://0.0.0.0/localfile"
		if !cv.SelfDownload {
			// only files of the proxy's own folder: no paths
			p, err := localFile(src)
			if err == nil && (src == "CON:" || strings.ContainsAny(src, `/\`) || strings.Contains(src, "..")) {
				err = errors.New("Bad source file name")
			}
			var f *os.File
			if err == nil {
				f, err = os.Open(p)
			}
			if err != nil {
				t.log.Printf(" Converter cannot open source: %v", err)
				t.sendError(503, "<p><big><b>Converter cannot open the source</b>: "+err.Error()+"</big></p>Source URL: "+srcURL)
				return
			}
			in = f
		}
	}
	out, n, err := t.s.runConverter(cv, t.log, in, arg1, arg2, dest, srcURL)
	if err != nil {
		t.log.Printf(" Converter error: %v", err)
		t.sendError(502, "<p><big><b>Converter error</b>: "+err.Error()+"</big></p>Source URL: "+srcURL+"<br>Utility: "+cv.Executable)
		return
	}
	t.sendStream(out, destMime, n, 200)
}
