package proxy

import (
	"bufio"
	"errors"
	"io"
	"net/url"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/D-Modem/webone-go/internal/config"
	"github.com/D-Modem/webone-go/internal/rx"
)

func setOf(keys ...string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// ytdlpFlags are the yt-dlp options without a value that /!webvideo/
// passes on (WebVideoConverter.cs). A value given with them is ignored.
var ytdlpFlags = setOf(
	"abort-on-error", "abort-on-unavailable-fragments", "add-chapters", "add-metadata",
	"allow-dynamic-mpd", "ap-list-mso", "audio-multistreams", "bidi-workaround",
	"break-on-existing", "break-per-input", "check-all-formats", "check-formats", "clean-info-json",
	"console-title", "continue", "dump-json", "dump-pages", "dump-single-json", "embed-chapters",
	"embed-info-json", "embed-metadata", "embed-subs", "embed-thumbnail", "enable-file-urls",
	"extract-audio", "extractor-descriptions", "flat-playlist", "force-download-archive",
	"force-keyframes-at-cuts", "format-sort-force", "get-comments", "help", "hls-split-discontinuity",
	"hls-use-mpegts", "ignore-config", "ignore-dynamic-mpd", "ignore-errors", "ignore-no-formats-error",
	"keep-fragments", "keep-video", "lazy-playlist", "legacy-server-connect", "list-extractors",
	"list-formats", "list-impersonate-targets", "list-subs", "list-thumbnails", "live-from-start",
	"mark-watched", "mtime", "netrc", "newline", "no-abort-on-error",
	"no-abort-on-unavailable-fragments", "no-add-chapters", "no-add-metadata", "no-allow-dynamic-mpd",
	"no-audio-multistreams", "no-batch-file", "no-break-match-filters", "no-break-on-existing",
	"no-break-per-input", "no-cache-dir", "no-check-certificates", "no-check-formats",
	"no-clean-info-json", "no-config", "no-config-locations", "no-continue", "no-cookies",
	"no-cookies-from-browser", "no-download", "no-download-archive", "no-embed-chapters",
	"no-embed-info-json", "no-embed-metadata", "no-embed-subs", "no-embed-thumbnail", "no-exec",
	"no-flat-playlist", "no-force-keyframes-at-cuts", "no-force-overwrites", "no-format-sort-force",
	"no-get-comments", "no-hls-split-discontinuity", "no-hls-use-mpegts", "no-ignore-dynamic-mpd",
	"no-ignore-errors", "no-ignore-no-formats-error", "no-js-runtimes", "no-keep-fragments",
	"no-keep-video", "no-lazy-playlist", "no-live-from-start", "no-mark-watched", "no-match-filters",
	"no-mtime", "no-overwrites", "no-part", "no-playlist", "no-plugin-dirs", "no-post-overwrites",
	"no-prefer-free-formats", "no-progress", "no-quiet", "no-remote-components",
	"no-remove-chapters", "no-resize-buffer", "no-restrict-filenames", "no-simulate",
	"no-skip-unavailable-fragments", "no-split-chapters", "no-sponsorblock", "no-update",
	"no-video-multistreams", "no-wait-for-video", "no-warnings", "no-windows-filenames",
	"no-write-auto-subs", "no-write-automatic-subs", "no-write-comments", "no-write-description",
	"no-write-info-json", "no-write-playlist-metafiles", "no-write-subs", "no-write-thumbnail",
	"part", "playlist-random", "playlist-reverse", "prefer-free-formats", "prefer-insecure",
	"print-json", "print-traffic", "progress", "quiet", "resize-buffer", "restrict-filenames",
	"rm-cache-dir", "simulate", "skip-download", "skip-unavailable-fragments", "split-chapters",
	"verbose", "version", "video-multistreams", "windows-filenames", "xattrs", "yes-playlist",
)

// ytdlpValued are the yt-dlp options with one value that /!webvideo/ passes
// on. The value is always one argument after the option.
var ytdlpValued = setOf(
	"add-headers", "age-limit", "ap-mso", "ap-password", "ap-username", "audio-format",
	"audio-quality", "batch-file", "break-match-filters", "buffer-size", "cache-dir",
	"client-certificate", "client-certificate-key", "client-certificate-password", "color",
	"compat-options", "concat-playlist", "concurrent-fragments", "config-locations", "convert-subs",
	"convert-thumbnails", "cookies", "cookies-from-browser", "date", "dateafter", "datebefore",
	"default-search", "download-archive", "download-sections", "downloader", "downloader-args",
	"encoding", "exec", "external-downloader", "external-downloader-args", "extractor-args",
	"extractor-retries", "ffmpeg-location", "file-access-retries", "fixup", "format", "format-sort",
	"fragment-retries", "geo-verification-proxy", "http-chunk-size", "ies", "impersonate",
	"js-runtimes", "limit-rate", "load-info-json", "match-filters", "max-downloads", "max-filesize",
	"max-sleep-interval", "merge-output-format", "min-filesize", "min-sleep-interval", "netrc-cmd",
	"netrc-location", "output", "output-na-placeholder", "parse-metadata", "password", "paths",
	"playlist-items", "plugin-dirs", "postprocessor-args", "ppa", "preset-alias", "print",
	"progress-delta", "progress-template", "proxy", "recode-video", "remote-components",
	"remove-chapters", "remux-video", "retries", "retry-sleep", "skip-playlist-after-errors",
	"sleep-interval", "sleep-requests", "sleep-subtitles", "socket-timeout", "source-address",
	"sponsorblock-api", "sponsorblock-chapter-title", "sponsorblock-mark", "sponsorblock-remove",
	"sub-format", "sub-langs", "throttled-rate", "trim-filenames", "twofactor", "use-extractors",
	"use-postprocessor", "username", "video-password", "wait-for-video", "xff",
)

// ytdlpShort are the short yt-dlp option names that /!webvideo/ accepts,
// with the long name that it passes on.
var ytdlpShort = map[string]string{"j": "dump-json", "J": "dump-single-json"}

// ytdlpUnsafe are yt-dlp options that read or write files on the proxy or
// run programs. WebOne passes them from the URL; this port takes them only
// from [WebVideoOptions] in the configuration.
var ytdlpUnsafe = setOf(
	"batch-file", "cache-dir", "client-certificate", "client-certificate-key", "client-certificate-password",
	"config-locations", "cookies", "cookies-from-browser", "download-archive", "downloader", "downloader-args",
	"enable-file-urls", "exec", "external-downloader", "external-downloader-args", "ffmpeg-location",
	"js-runtimes", "load-info-json", "netrc", "netrc-cmd", "netrc-location", "output", "paths", "plugin-dirs",
	"postprocessor-args", "ppa", "remote-components", "rm-cache-dir", "split-chapters", "use-postprocessor",
)

// ffmpegFlags are the ffmpeg options without a value that /!webvideo/
// passes on. A value given with them is ignored.
var ffmpegFlags = setOf("stats", "vn", "an", "sn", "dn", "fix_sub_duration")

// ffmpegValued are the ffmpeg options with one value that /!webvideo/
// passes on. vf and af are used only when the codec is not copy.
var ffmpegValued = setOf(
	"loglevel", "max_alloc", "filter_threads", "filter_complex_threads", "max_error_rate",
	"bits_per_raw_sample", "vol", "codec", "pre", "t", "to", "fs", "ss", "sseof", "seek_timestamp",
	"timestamp", "metadata", "program", "target", "apad", "frames", "filter_script", "reinit_filter",
	"discard", "disposition", "vframes", "r", "s", "aspect", "vcodec", "timecode", "pass", "ab", "b",
	"aframes", "aq", "ar", "ac", "acodec", "scodec", "stag", "canvas_size", "spre", "f", "vf", "af",
)

// ffmpegUnsafe are ffmpeg options that read or write files on the proxy.
// This port takes them only from [WebVideoOptions] in the configuration.
var ffmpegUnsafe = setOf("filter_script", "pre", "spre", "pass")

// videoFilters are the ffmpeg filters that vf and af from the URL can use.
// Filters that read files (movie, drawtext, subtitles ...) are not here.
var videoFilters = setOf(
	"scale", "fps", "framerate", "crop", "pad", "setsar", "setdar", "format", "transpose",
	"hflip", "vflip", "rotate", "yadif", "setpts", "null", "hue", "eq", "unsharp", "boxblur",
	"aresample", "aformat", "volume", "pan", "atempo", "anull", "asetrate", "asetpts",
	"highpass", "lowpass", "loudnorm", "dynaudnorm",
)

var videoFormats = map[string][2]string{
	"avi":        {"video/msvideo", "onlinevideo.avi"},
	"mpeg1video": {"video/mpeg", "onlinevideo.mpg"},
	"mpeg2video": {"video/mpeg", "onlinevideo.mpg"},
	"mpeg4":      {"video/mp4", "onlinevideo.mp4"},
	"mpegts":     {"video/mp2t", "onlinevideo.mts"},
	"asf":        {"video/x-ms-asf", "onlinevideo.asf"},
	"asf_stream": {"video/x-ms-asf", "onlinevideo.asf"},
	"wmv":        {"video/x-ms-asf", "onlinevideo.asf"},
	"mov":        {"video/qucktime", "onlinevideo.mov"},
	"ogg":        {"video/ogg", "onlinevideo.ogg"},
	"webm":       {"video/webm", "onlinevideo.webm"},
	"swf":        {"application/x-shockwave-flash", "onlinevideo.swf"},
	"rm":         {"application/vnd.rn-realmedia", "onlinevideo.rm"},
	"3gp":        {"video/3gpp", "onlinevideo.3gp"},
}

// videoEnabled: [WebVideoOptions] Enable is on.
func (t *transit) videoEnabled() bool {
	v, ok := t.cfg.WebVideoOptions["Enable"]
	return ok && config.ToBool(v)
}

func (t *transit) videoOption(name, def string) string {
	if v, ok := t.cfg.WebVideoOptions[name]; ok && v != "" {
		return v
	}
	return def
}

// queryArgs is the query string as ordered pairs (later duplicates win).
func queryArgs(q string) *config.Vars {
	v := config.NewVars()
	vals, _ := url.ParseQuery(q)
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	// keep the order of the query string
	sort.SliceStable(keys, func(i, j int) bool { return strings.Index(q, keys[i]+"=") < strings.Index(q, keys[j]+"=") })
	for _, k := range keys {
		v.Set(k, vals.Get(k))
	}
	return v
}

// webVideo is /!webvideo/: an online video through yt-dlp (and ffmpeg),
// in a format the old computer can play (WebVideoConverter.cs).
func (t *transit) webVideo(query string) {
	if !t.videoEnabled() {
		t.sendRedirect("/norovp.htm", "Video Converting and ROVP are disabled on this server.")
		return
	}
	args := queryArgs(query)
	if _, ok := args.Get("url"); !ok {
		help := "<p>WebOne can help download videos from popular sites in preferred format.</p>" +
			"<p>To download a video, go to <b><a href=\"/!player/\">Online Video Player</a></b>, enter URL of the video, " +
			"choose container and codecs valid for your system, and then select <b>file</b> or <b>link</b> option.</p>" +
			"<p>If you choose <b>file</b> option, the video file will start download automatically. " +
			"If you choose <b>link</b> option, you will get a link, which can be copied to multimedia player program.</p>" +
			"<p>Manual use parameters:<ul>" +
			"<li><b>url</b> - Address of the video (e.g. https://www.youtube.com/watch?v=fPnO26CwqYU or similar)</li>" +
			"<li><b>f</b> - Target format of the file (e.g. avi)</li>" +
			"<li><b>vcodec</b> - Codec for video (e.g. mpeg4)</li>" +
			"<li><b>acodec</b> - Codec for audio (e.g. mp3)</li>" +
			"<li><b>content-type</b> - override MIME content type for the file (optional).</li>" +
			"<li>Also you can use many <i>" + t.videoOption("YouTubeDlApp", "yt-dlp") +
			"</i> and <i>" + t.videoOption("FFmpegApp", "ffmpeg") +
			"</i> options like <b>aspect</b>, <b>b</b>, <b>no-mark-watched</b> and other.</li>" +
			"<li>Default parameter values are stored in configuration file.</li></ul></p>"
		t.sendInfoPage("Online video converter", "Web video converting", help, 200)
		return
	}
	v, err := t.convertVideo(args)
	if err != nil {
		t.log.Printf("Cannot convert video: %v", err)
		msg := "<p>" + err.Error() + "</p>" +
			"<p>Make sure that parameters are correct, and both <i>yt-dlp</i> and <i>ffmpeg</i> are properly installed on the server.</p>"
		t.sendInfoPage("Online video converter", "Web video converting", msg, 200)
		return
	}
	t.resp.AddHeader("Content-Disposition", `attachment; filename="`+v.fileName+`"`)
	t.sendStream(v.stream, v.contentType, -1, 200)
}

type webVideo struct {
	stream      io.ReadCloser
	contentType string
	fileName    string
}

func (t *transit) convertVideo(args *config.Vars) (*webVideo, error) {
	fromURL := map[string]bool{}
	for _, k := range args.Keys() {
		fromURL[k] = true
	}
	opts := make([]string, 0, len(t.cfg.WebVideoOptions))
	for k := range t.cfg.WebVideoOptions {
		opts = append(opts, k)
	}
	sort.Strings(opts)
	for _, k := range opts {
		args.TryAdd(k, t.cfg.WebVideoOptions[k])
	}
	mime, name := "application/octet-stream", "video.avi"
	if f, ok := args.Get("f"); ok {
		if p, ok := videoFormats[f]; ok {
			mime, name = p[0], p[1]
		} else {
			name = "onlinevideo." + f
		}
	}
	for _, k := range []string{"j", "J", "dump-json", "dump-single-json", "print-json"} {
		if _, ok := args.Get(k); ok {
			mime, name = "application/json", "metadata.json"
		}
	}
	args.TryAdd("content-type", mime)
	args.TryAdd("filename", name)

	ytArgs, ffArgs, useFFmpeg, json, err := t.videoArgs(args, fromURL)
	if err != nil {
		return nil, err
	}
	video := args.Value("url")
	if video == "" || strings.HasPrefix(video, "-") {
		return nil, errors.New("Internet video address is not correct.")
	}
	// "--" ends the options: the address is always one positional argument
	yt := exec.Command(t.videoOption("YouTubeDlApp", "yt-dlp"), append(ytArgs, "-o", "-", "--", video)...)
	ytOut, err := yt.StdoutPipe()
	if err != nil {
		return nil, err
	}
	ytErr, err := yt.StderrPipe()
	if err != nil {
		return nil, err
	}
	var ff *exec.Cmd
	var out io.ReadCloser = ytOut
	if useFFmpeg {
		// ffmpeg has no "--": each option always takes its value as one argument
		ff = exec.Command(t.videoOption("FFmpegApp", "ffmpeg"), append(append([]string{"-i", "pipe:"}, ffArgs...), "pipe:")...)
		ff.Stdin = ytOut
		if out, err = ff.StdoutPipe(); err != nil {
			return nil, err
		}
		t.log.Printf(" Video convert: %s %s | %s %s", yt.Path, strings.Join(yt.Args[1:], " "), ff.Path, strings.Join(ff.Args[1:], " "))
	} else {
		t.log.Printf(" Video convert: %s %s", yt.Path, strings.Join(yt.Args[1:], " "))
	}
	if err := yt.Start(); err != nil {
		return nil, err
	}
	if ff != nil {
		if err := ff.Start(); err != nil {
			yt.Process.Kill()
			yt.Wait()
			return nil, err
		}
	}

	// yt-dlp's messages: an ERROR line means there is no video
	var mu sync.Mutex
	failure := ""
	failed := make(chan struct{}, 1)
	go func() {
		sc := bufio.NewScanner(ytErr)
		for sc.Scan() {
			l := sc.Text()
			switch {
			case strings.HasPrefix(l, "ERROR:"):
				mu.Lock()
				failure = "Online video failed to download: " + strings.TrimSpace(l[6:])
				mu.Unlock()
				t.log.Printf(" yt-dlp: %s", l)
				select {
				case failed <- struct{}{}:
				default:
				}
			case strings.HasPrefix(l, "WARNING:"):
				t.log.Printf(" yt-dlp: %s", l)
			}
		}
	}()
	pr := &videoReader{br: bufio.NewReaderSize(out, 64*1024), procs: []*exec.Cmd{yt, ff}}
	ready := make(chan error, 1)
	go func() { _, err := pr.br.Peek(1); ready <- err }()
	select {
	case err = <-ready:
	case <-failed:
		err = errors.New("failed")
	case <-time.After(10 * time.Minute):
		err = errors.New("Online video download has timed out.")
	}
	if err != nil {
		mu.Lock()
		msg := failure
		mu.Unlock()
		if msg == "" {
			msg = "Online video is not available: " + err.Error()
		}
		pr.Close()
		return nil, errors.New(msg)
	}
	ct := args.Value("content-type")
	if json {
		ct = "application/json"
	}
	return &webVideo{stream: pr, contentType: ct, fileName: args.Value("filename")}, nil
}

// videoArgs makes the yt-dlp and ffmpeg arguments from the /!webvideo/
// options in args. Only known option names pass. An option without a
// value gets no argument for its value; an option with a value gets its
// value as exactly one argument, and the value cannot start with "-"
// (negative numbers are permitted). fromURL marks the options that came
// from the request: these cannot be unsafe options, and vf and af from the
// request can use only the filters in videoFilters.
func (t *transit) videoArgs(args *config.Vars, fromURL map[string]bool) (ytArgs, ffArgs []string, useFFmpeg, json bool, err error) {
	useFFmpeg = true
	vcodec, _ := args.Get("vcodec")
	acodec, _ := args.Get("acodec")
	valued := func(list *[]string, opt, k, v string) error {
		if v == "" {
			t.log.Printf(" Argument without a value: %s", k)
			return nil
		}
		if !safeOptionValue(v) {
			return errors.New("The value of the parameter " + k + " is not correct.")
		}
		*list = append(*list, opt, v)
		return nil
	}
	for _, k := range args.Keys() {
		v := args.Value(k)
		lk := strings.ToLower(k)
		if long, ok := ytdlpShort[k]; ok {
			lk = long
		}
		switch {
		case lk == "enable":
			if !config.ToBool(v) {
				return nil, nil, false, false, errors.New("This feature is disabled by administrator.")
			}
		case lk == "url" || lk == "content-type" || lk == "filename" || lk == "prefer" || lk == "gui" || lk == "youtubedlapp" || lk == "ffmpegapp":
		case lk == "noffmpeg":
			useFFmpeg = !config.ToBool(v)
		case (lk == "vf" && vcodec == "copy") || (lk == "af" && acodec == "copy"):
		case (ytdlpUnsafe[lk] || ffmpegUnsafe[lk]) && fromURL[k]:
			t.log.Printf(" Refused argument from URL: %s", k)
		case lk == "dump-json" || lk == "dump-single-json" || lk == "print-json":
			ytArgs = append(ytArgs, "--"+lk)
			useFFmpeg, json = false, true
		case ytdlpFlags[lk]:
			ytArgs = append(ytArgs, "--"+lk)
		case ytdlpValued[lk]:
			if err := valued(&ytArgs, "--"+lk, k, v); err != nil {
				return nil, nil, false, false, err
			}
		case ffmpegFlags[lk]:
			ffArgs = append(ffArgs, "-"+lk)
		case ffmpegValued[lk]:
			if (lk == "vf" || lk == "af") && fromURL[k] && !safeFilterGraph(v) {
				return nil, nil, false, false, errors.New("The filter in the parameter " + k + " is not permitted.")
			}
			if err := valued(&ffArgs, "-"+lk, k, v); err != nil {
				return nil, nil, false, false, err
			}
		default:
			t.log.Printf(" Unsupported argument: %s", k)
		}
	}
	return ytArgs, ffArgs, useFFmpeg, json, nil
}

// safeOptionValue reports whether v can be the value of an option: it does
// not start with "-", or it is a negative number.
func safeOptionValue(v string) bool {
	if !strings.HasPrefix(v, "-") {
		return true
	}
	_, err := strconv.ParseFloat(v, 64)
	return err == nil && len(v) > 1 && v[1] >= '0' && v[1] <= '9'
}

// safeFilterGraph reports whether the ffmpeg filter graph g uses only the
// filters in videoFilters. It is strict: text that it cannot read as a
// list of permitted filters is refused.
func safeFilterGraph(g string) bool {
	if strings.TrimSpace(g) == "" {
		return false
	}
	for _, f := range strings.FieldsFunc(g, func(r rune) bool { return r == ',' || r == ';' }) {
		f = strings.TrimSpace(f)
		// remove link labels such as [in] and [out]
		for strings.HasPrefix(f, "[") {
			i := strings.IndexByte(f, ']')
			if i < 0 {
				return false
			}
			f = strings.TrimSpace(f[i+1:])
		}
		name := f
		if i := strings.IndexAny(f, "=@["); i >= 0 {
			name = f[:i]
		}
		if !videoFilters[strings.TrimSpace(name)] {
			return false
		}
	}
	return true
}

// videoReader is the converted video; closing it stops the programs.
type videoReader struct {
	br    *bufio.Reader
	procs []*exec.Cmd
	once  sync.Once
}

func (v *videoReader) Read(p []byte) (int, error) { return v.br.Read(p) }

func (v *videoReader) Close() error {
	v.once.Do(func() {
		for _, c := range v.procs {
			if c != nil && c.Process != nil {
				c.Process.Kill()
			}
		}
		for _, c := range v.procs {
			if c != nil && c.Process != nil {
				c.Wait()
			}
		}
	})
	return nil
}

// videoPlayerPage is the Retro Online Video Player, /!player/
// (WebVideoPlayer.cs).
func (t *transit) videoPlayerPage(query string) *infoPage {
	p := newInfoPage("Retro online video player", "", "", 200)
	p.ShowFooter = false
	p.HTMLHeaders = "<style type='text/css'>html, body { border-style: none; } </style>"
	args := queryArgs(query)
	pass := func(base string) string {
		for _, k := range args.Keys() {
			if k != "type" {
				base += k + "=" + url.QueryEscape(args.Value(k)) + "&"
			}
		}
		return base
	}
	videoURL := pass("/!webvideo/?")
	typ := args.Value("type")
	profile := args.Value("profile")
	if strings.TrimSpace(typ) == "" && strings.TrimSpace(profile) != "" {
		if prof, ok := t.cfg.WebVideoProfiles[profile]; ok && len(prof) > 1 {
			p.Content = "Loading the profile..."
			p.Status = 302
			p.Headers.Add("Location", pass("/!player/?")+prof[1])
			return p
		}
	}
	if !t.videoEnabled() {
		p.Content = "It's disabled."
		p.Status = 302
		p.Headers.Add("Location", "/norovp.htm")
		return p
	}
	if strings.TrimSpace(typ) == "" {
		typ = "splash"
	}
	switch typ {
	case "link":
		p.Content = "<center><big><a href='" + videoURL + "'>Download the video</a></big></center>"
		if _, ok := args.Get("f"); !ok {
			p.Content += "<center><p>Or select format, codecs and convert the video online.</p></center>"
		}
		p.Title = "Video player - link only"
	case "file":
		p.Content = "<center>Please wait up to 30 sec.<br>If nothing appear, <a href='" + videoURL + "'>click here</a> to download manually.</center>"
		p.Headers.Add("Refresh", "0; url="+videoURL)
		p.Title = "Video player - FILE REDIRECT"
	default:
		p.Status = 302
		loc := "/rovp-" + typ + ".htm"
		if videoURL != "/!webvideo/?" {
			loc += "?VideoUrl=" + url.QueryEscape(videoURL)
		}
		if typ == "html5" {
			loc += "&JsonUrl=" + url.QueryEscape("/!webvideo/?&dump-json=&url="+args.Value("url")+"&no-warnings=&quiet=")
		}
		p.Headers.Add("Location", loc)
	}
	return p
}

// redirectorPage is /!redirect/?RegExMask=...&RegExGroup=n&OriginalString=...
// (RedirectorInfoPage.cs).
func (t *transit) redirectorPage(query string) *infoPage {
	p := newInfoPage("WebOne: Redirection", "Redirection", "", 200)
	p.Content = ""
	args, _ := url.ParseQuery(query)
	mask := args.Get("RegExMask")
	orig := args.Get("OriginalString")
	group := 0
	if g := args.Get("RegExGroup"); g != "" {
		for _, r := range g {
			if r < '0' || r > '9' {
				group = 0
				break
			}
			group = group*10 + int(r-'0')
		}
	}
	fail := func(msg string) *infoPage {
		p.Content += "<p><b>Error: " + msg + "</b></p>"
		return p
	}
	if strings.TrimSpace(mask) == "" {
		return fail("RegExMask is empty.")
	}
	if strings.TrimSpace(orig) == "" {
		return fail("OriginalString is empty.")
	}
	m, ok := rx.FindGroupsOK(mask, orig)
	if m == nil {
		return p
	}
	if group >= len(m) {
		return fail("RegExGroup is more than " + strconv.Itoa(len(m)) + ".")
	}
	u := ""
	if ok[group] {
		u = m[group]
	}
	p.Content = "<p>It will be better to open <a href='" + u + "'>" + u + "</a> instead of this stub.</p>"
	p.Status = 302
	p.Headers.Add("Location", u)
	return p
}
