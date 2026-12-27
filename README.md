# WebOne-go

[![works with D-Modem](https://raw.githubusercontent.com/D-Modem/brand/main/badges/works-with-d-modem.svg)](https://github.com/D-Modem/D-Modem)

WebOne-go is a Go port of [WebOne](https://github.com/atauenis/webone), an
HTTP 1.x proxy for old web browsers, media players and messengers. An old
browser asks the proxy for an `http://` page. The proxy gets the page
through modern HTTPS. It changes the parts that the browser cannot process,
and converts the text to a code page that the browser can read. Then it
sends the page back as HTTP/1.0 or 1.1.

D-Modem uses the proxy so that callers who dial into the BBS can use the
web from old machines. The proxy can sign its HTTPS certificates with the
CA of the BBS. Thus callers must install only one certificate.

- All the request modes, sets of edits, code pages and internal pages of WebOne 0.19.0
- An HTTPS proxy for clients from SSL 2.0 to TLS 1.3, through [retrossl](https://github.com/D-Modem/retrossl)
- Requests to sites through HTTP/2 and HTTP/3, and gRPC through `CONNECT`
- Signing with the CA of the D-Modem BBS

## Quick start

You must have Go 1.26 or later:

```sh
make                    # builds ./webone
./webone                # port 8080, with webone.conf from here, ~/.config/webone or /etc
sudo make install       # /usr/local/lib/webone, /etc/webone.conf and the systemd unit
```

Then set the HTTP proxy of the old browser to `host:8080`. To see the
status page of the proxy, open `http://host:8080/`.

The proxy listens on `127.0.0.1` by default. To serve old computers on
your LAN, set `IP` in `[Server]` to the LAN address of the proxy, and
put your LAN range in `[IpWhiteList]` (refer to the comments in
`webone.conf`). [docs/differences.md](docs/differences.md) gives the
other safe defaults of this port.

## Documentation

The [WebOne wiki](https://github.com/atauenis/webone/wiki) documents the
configuration. That documentation also applies to this port.
[docs/](docs/README.md) gives the parts that are different in the Go port.

## The D-Modem suite

| Repository | What it is |
| --- | --- |
| [D-Modem](https://github.com/D-Modem/D-Modem) | The open V.92 softmodem: dmodemd, libdmodem and the Asterisk, FreeSWITCH and ARI modules |
| [app](https://github.com/D-Modem/app) | The D-Modem app for Android and iOS: a dial-up modem on a SIP call |
| [gui](https://github.com/D-Modem/gui) | The D-Modem desktop app for Windows, macOS, Linux and Haiku, with the modem built in |
| [hardware](https://github.com/D-Modem/hardware) | pico-serial: RP2040 serial adapters and phone-line USB sticks |
| [login](https://github.com/D-Modem/login) | dmodem-login: the login, menu and LDAP provider for dial-up callers |
| [bbs](https://github.com/D-Modem/bbs) | A bulletin board for telnet, SSH, TN3270, TN5250 and modem callers |
| [pbx](https://github.com/D-Modem/pbx) | D-PBX: a telephone system for modems, fax, dial-up providers and bulletin boards |
| [brand](https://github.com/D-Modem/brand) | Logos, colours, type, the naming guide and the shared website theme |

## Licence

This port is under the same terms as WebOne: see [LICENSE.txt](LICENSE.txt).
Copyright (C) 2019+, WebOne Development Team. The Go port is copyright the
D-Modem project contributors. The last clause of the licence applies to
this port too: **all users of a service based on this software must be
told that their traffic is changed, and about the security problems that
brings.**
