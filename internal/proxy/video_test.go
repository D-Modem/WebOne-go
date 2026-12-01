package proxy

import (
	"io"
	"reflect"
	"testing"

	"github.com/D-Modem/webone-go/internal/config"
	"github.com/D-Modem/webone-go/internal/logx"
)

// videoArgsFor runs videoArgs on query, with all options from the URL.
func videoArgsFor(t *testing.T, query string) ([]string, []string, error) {
	t.Helper()
	logx.SetConsole(io.Discard)
	tr := &transit{cfg: config.New(), log: logx.New()}
	args := queryArgs(query)
	fromURL := map[string]bool{}
	for _, k := range args.Keys() {
		fromURL[k] = true
	}
	yt, ff, _, _, err := tr.videoArgs(args, fromURL)
	return yt, ff, err
}

func TestVideoArgsNormal(t *testing.T) {
	yt, ff, err := videoArgsFor(t, "url=http://v/x&format=best&no-warnings=&f=avi&vcodec=mpeg4&vf=scale%3D%22480%3A-1%22&acodec=mp3&ac=2&an=")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"--format", "best", "--no-warnings"}; !reflect.DeepEqual(yt, want) {
		t.Errorf("yt-dlp: got %q, want %q", yt, want)
	}
	want := []string{"-f", "avi", "-vcodec", "mpeg4", "-vf", `scale="480:-1"`, "-acodec", "mp3", "-ac", "2", "-an"}
	if !reflect.DeepEqual(ff, want) {
		t.Errorf("ffmpeg: got %q, want %q", ff, want)
	}
}

func TestVideoArgsFlagValueIgnored(t *testing.T) {
	yt, ff, err := videoArgsFor(t, "quiet=--exec%3Dx&vn=out.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"--quiet"}; !reflect.DeepEqual(yt, want) {
		t.Errorf("yt-dlp: got %q", yt)
	}
	if want := []string{"-vn"}; !reflect.DeepEqual(ff, want) {
		t.Errorf("ffmpeg: got %q", ff)
	}
}

func TestVideoArgsDashValueRefused(t *testing.T) {
	for _, q := range []string{"format=--exec", "ss=-i", "metadata=-y"} {
		if _, _, err := videoArgsFor(t, q); err == nil {
			t.Errorf("%s accepted", q)
		}
	}
	if _, ff, err := videoArgsFor(t, "ss=-5"); err != nil || !reflect.DeepEqual(ff, []string{"-ss", "-5"}) {
		t.Errorf("negative number: %q %v", ff, err)
	}
}

func TestVideoArgsUnknownAndUnsafeDropped(t *testing.T) {
	yt, ff, err := videoArgsFor(t, "exec=x&output=y&js-runtimes=z&filter_complex=a&filter_script=b&vfx=c&afoo=d&alias=e&o=f")
	if err != nil {
		t.Fatal(err)
	}
	if len(yt) != 0 || len(ff) != 0 {
		t.Errorf("got yt-dlp %q, ffmpeg %q", yt, ff)
	}
}

func TestVideoArgsEmptyValueDropped(t *testing.T) {
	yt, ff, err := videoArgsFor(t, "format=&b=")
	if err != nil || len(yt) != 0 || len(ff) != 0 {
		t.Errorf("got %q %q %v", yt, ff, err)
	}
}

func TestVideoArgsFilters(t *testing.T) {
	if _, _, err := videoArgsFor(t, "vcodec=mpeg4&vf=movie%3D%2Fetc%2Fpasswd"); err == nil {
		t.Error("movie filter accepted")
	}
	if _, _, err := videoArgsFor(t, "acodec=mp3&af=volume%3D2,amovie%3Dx"); err == nil {
		t.Error("amovie filter accepted")
	}
	if _, ff, _ := videoArgsFor(t, "vcodec=copy&vf=scale%3D1:1"); len(ff) != 2 {
		t.Errorf("vf with copy codec: %q", ff)
	}
}

func TestVideoArgsShortJSON(t *testing.T) {
	yt, _, err := videoArgsFor(t, "J=")
	if err != nil || !reflect.DeepEqual(yt, []string{"--dump-single-json"}) {
		t.Errorf("got %q %v", yt, err)
	}
}

func TestSafeFilterGraph(t *testing.T) {
	for _, g := range []string{`scale="480:-1"`, "scale=320:240,fps=15", "[in]scale=1:1[out]", "aresample=22050;volume=0.5"} {
		if !safeFilterGraph(g) {
			t.Errorf("%q refused", g)
		}
	}
	for _, g := range []string{"", "drawtext=textfile=/x", "scale=1:1,subtitles=x", "[in", "sendcmd=f=x"} {
		if safeFilterGraph(g) {
			t.Errorf("%q accepted", g)
		}
	}
}
