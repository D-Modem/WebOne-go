# Differences from WebOne

## Not available in Go

* `UseMsHttpApi` (the HTTP.sys server of Windows) is not available. The
  proxy ignores it and writes a warning. The proxy always uses its own
  server, as WebOne does by default.
* The proxy accepts `MultipleHttp2Connections`, but Go itself controls
  this behaviour.

## Fixed on purpose

The port does not copy these bugs and small problems of WebOne 0.19.0:

* The proxy tests the `OnContentType` masks of edit sets against the
  content type of the response in the correct sequence.
* `%UrlNoDomain%`, `%UrlNoQuery%`, `%UrlNoPort%`, `%UrlHttp%` and
  `%UrlHttps%` do not make `//` or `??`.
* If there are many `Set-Cookie` headers, they go to the client as
  separate lines. The proxy does not join them with commas.
* The proxy sends `Connection: Keep-Alive` only to clients that keep
  connections. These are clients that ask for it, and HTTP/1.1 clients
  that do not send `close`. Other clients get `Connection: Close`. WebOne
  promises keep-alive to all clients and then closes the connection.
* Replies to `HEAD`, and `204`/`304` replies, have no body and no chunk
  terminator.
* The proxy accepts chunked request bodies (in WebOne, this function is
  only a stub).
* The proxy replaces `$Variable` names in the sequence of their length,
  longest first. Thus `$UA` does not cut `$UA-Firefox` short.
* `OpenForLocalIPs` finds which clients are "local" from the address
  (loopback, private, link-local). It does not ping the client with a TTL
  of 1.
* Error pages escape the values that they send to `html/Err-*.htm`. Thus
  a URL with `&` in it shows completely.
* The web FTP client reads multi-line FTP replies correctly, not with a
  timer. It accepts `125` and `150`. If a server behind NAT gives a
  private address for passive mode, the client uses the host of the
  control connection.
* Code pages round-trip: if a code page does not define some bytes, those
  bytes come back as the same bytes, as in .NET.
* `/!webvideo/` with `dump-json` returns the output of yt-dlp. WebOne
  returned its error stream.

## Tightened

* `/!convert/?src=` opens only files in the directory of the proxy (no
  paths). WebOne opens all paths that it gets.
* `/!webvideo/` does not accept yt-dlp options from the URL that read or
  write files or run programs (`exec`, `output`, `batch-file`,
  `config-locations`, `cookies`, `netrc-cmd` and similar options). These
  options still operate from `[WebVideoOptions]` in the configuration.
* `/!convert/` accepts an `arg` or `arg2` value only when the value is a
  line in `[ManualConvertArgs]` in the configuration. WebOne accepts all
  values. `dest` must contain only letters and digits.
* The proxy splits a `[Converters]` command line into arguments before it
  puts in the values. Thus one value from a request is always one argument.
* If a converter stops with an error, `/!convert/` and the on-the-fly
  converters do not send the output file.
* `/!webvideo/` passes only known yt-dlp and ffmpeg options. Each value is
  one argument. A value cannot start with `-`, but a negative number is
  permitted. The proxy ignores a value for an option that has no value.
* `/!webvideo/` gives the video address to yt-dlp after `--`.
* `/!webvideo/` accepts only `vf` and `af` as ffmpeg filter options. From
  the URL, these options can use only some filters (for example `scale`,
  `fps`, `crop`, `aresample` and `volume`). Filters that read files are not
  permitted. The URL cannot set `filter_script`, `pre`, `spre` or `pass`.
 the proxy stops it when the client disconnects.
  WebOne measures CPU use with Windows performance counters.

## Safe defaults

These defaults are different from WebOne. Each item gives the setting that
restores the WebOne behavior.

* The proxy listens on `127.0.0.1` when `IP` is not set. WebOne listens on
  all interfaces. To serve old computers on a LAN, set `IP` to the LAN
  address of the proxy (or `IP=0.0.0.0` for all interfaces). Then add
  `Authenticate` or an `[IpWhiteList]` with the LAN range. If the proxy
  listens on a non-loopback address without `Authenticate` and without
  `[IpWhiteList]`, it writes a warning in the log.
* `[IpWhiteList]` and `[IpBanList]` contain IP addresses and CIDR ranges
  (`192.168.1.0/24`). An address matches only the same address. An entry
  that ends with a dot (`192.168.1.`) is a range, as in older files.
  WebOne compares the text of `ip:port`, thus `10.0.0.1` also matches
  `110.0.0.15`.
* `[UrlBlackList]` and `[UrlWhiteList]` contain host names, with an
  optional port and path (`example.com`, `example.com:8080`,
  `http://example.com/dir/`). A host name matches the same host and its
  sub-domains: `example.com` matches `www.example.com`, but not
  `example.com.example.net`. A path matches the start of the path. WebOne
  finds the text anywhere in the URL.
* The proxy does not connect to loopback, private, link-local, shared
  (`100.64.0.0/10`) or multicast addresses for its clients. It does the
  check on the address that it connects to, after DNS. Set
  `AllowLocalDestinations=yes` to permit all of them, or put the ranges
  in `[LocalDestinationWhiteList]` (for example, the LAN of the BBS). The
  upper proxy and the servers in `[NonHttpSslDecrypt]` and
  `[NonHttpConnectRedirect]` are always permitted.
* `CONNECT` goes only to port 443 and to the ports in `ConnectPorts`.
  `ConnectPorts=*` permits all ports, as WebOne does.
  `AllowNonHttpsCONNECT` must also be on for ports other than 443.
* The proxy keeps a maximum of `MaxBodySize` bytes (default `32M`) of a
  body in memory. It sends a larger text page without changes, and does
  not apply edits to it. `MaxBodySize=0` removes the limit. A request line
  or a header line can have a maximum of 64 KiB, and the full request
  header a maximum of 1 MiB.
* The proxy removes CR and LF from the header values that it sends.
* Internal pages, edit rules and URL masks do not expand environment
  variables or `~/`. Only the configuration file expands them, when the
  proxy reads it.

## Added (Go port only)

| Option | Section | What it does |
|---|---|---|
| `SslCaDirectory` | `[SecureProxy]` | sign with the CA of the D-Modem BBS ([bbs-ca.md](bbs-ca.md)) |
| `SslTrustOwnCA` | `[SecureProxy]` | also trust the CA of the proxy for the sites that the proxy gets |
| `DnsServer` | `[Server]` | find the addresses of sites through this DNS server (`host` or `host:port`) |
| `AllowLocalDestinations` | `[Server]` | permit connections to loopback, private and link-local addresses (default `no`) |
| `[LocalDestinationWhiteList]` | section | local addresses and CIDR ranges that the proxy can connect to |
| `MaxBodySize` | `[Server]` | the largest body that the proxy keeps in memory (`K`, `M`, `G`; default `32M`; `0` is no limit) |
| `ConnectPorts` | `[SecureProxy]` | ports, other than 443, that `CONNECT` can go to (`*` for all) |

`RemoteHttpVersion` also accepts `3.0` (refer to [HTTP/3 and gRPC](http3-grpc.md)).

`SslProtocols` and `SslCipherSuites` operate as in WebOne. retrossl
serves SSL 2.0 and 3.0 (refer to [Old SSL clients](old-ssl.md)).

The proxy gives its version as `0.19.0-go`.
