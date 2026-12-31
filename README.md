<a href="http://getpat.io"><img src="web/src/static/pat_logo.png" width="128" ></a>

[![Build status](https://github.com/la5nta/pat/actions/workflows/go.yaml/badge.svg)](https://github.com/la5nta/pat/actions)
[![Liberapay Patreons](http://img.shields.io/liberapay/patrons/la5nta.svg?logo=liberapay)](https://liberapay.com/la5nta)

## Overview

Pat is a cross platform Winlink client with basic messaging capabilities.

It is built on the [wl2k-go](https://github.com/la5nta/wl2k-go) library, and provides both a command line interface and a responsive (mobile-friendly) web interface.

It is mainly developed for Linux, but is also known to run on macOS, Windows and Android.

#### Features
* Message composer/reader with attachments, reply-all, forwarding and automatic image shrinking.
* VARA HF/FM, ARDOP, PACTOR (serial TNC or PTB), Mercury, Ratchet (experimental), AX.25 (Linux native, AGWPE, serial TNC or KISS) and telnet support.
* Winlink forms and templates with a searchable, browser-based form catalog.
* RMS gateway list with mode/band/target filters, distance and link-quality sorting, offline map view and VOACAP propagation prediction.
* Experimental service codes: Aether HF, Data2G, Ion HF, Mercury, MODEM73 and VardeFM.
* Position reports using local GPS, browser location or manual entry, with offline map view.
* Rig control (using Hamlib), scheduled commands and connect aliases.
* Responsive web interface (with notifications and dark/light theme) and command line interface.
* Concurrent multi-mode P2P listening.
* Experimental gzip message compression (see "Gzip experiment" below).

##### Example
```
martinhpedersen@duo:~$ pat interactive
> listen ardop,telnet-p2p,ax25
2015/02/03 10:33:10 Listening for incoming traffic (ardop,telnet-p2p,ax25)...
> connect ardop:///LA3F
2015/02/03 10:34:28 Connecting to ardop:LA3F...
2015/02/03 10:34:33 Connected to ARDOP:LA3F
RMS Trimode 1.3.3.0 Follo.SE Oslo. Pactor & ARDOP Hybrid Gateway
LA5NTA has 117 minutes remaining with LA3F
[WL2K-2.8.4.8-B2FWIHJM$]
Wien CMS via LA3F >
>FF
FC EM FOYNU8AKXX59 260 221 0
F> 68
1 proposal(s) received
Accepting FOYNU8AKXX59
Receiving [//WL2K test til linux] [offset 0]
>FF
FQ
Waiting for remote node to close the connection...
> _
```

### Gzip experiment

Gzip message compression has been added as an experimental B2F extension. The extension is implemented as a backwards compatible alternative to the ancient LZHUF compression.

This experiment is enabled by default and sessions between two Pat nodes (or other software supporting this B2F extension) will use gzip compression when transferring messages.

For more information, see <https://github.com/la5nta/wl2k-go#gzip-experiment>.

## Copyright/License

Copyright (c) 2020 Martin Hebnes Pedersen LA5NTA

### Contributors (alphabetical)

* AB3E - Justin Overfelt
* DL1THM - Torsten Harenberg
* HB9GPA - Matthias Renner
* K0RET - Ryan Turner
* K0SWE - Chris Keller
* KD8DRX - Will Davidson
* KE8HMG - Andrew Huebner
* KI7RMJ - Rainer Grosskopf
* KM6LBU - Robert Hernandez
* KO6QNJ - Jan Liphardt
* LA3QMA - Kai Günter Brandt
* LA4TTA - Erlend Grimseid
* LA5NTA - Martin Hebnes Pedersen
* Londopy
* N2YGK - Alan Crosswell
* VE7GNU - Doug Collinge
* W6IPA  - JC Martin
* W6MZT - David Kane
* W7AYU - Marc Thomson
* WY2K - Benjamin Seidenberg

## Thanks to

The JNOS developers for the properly maintained lzhuf implementation, as well as the original author Haruyasu Yoshizaki.

The paclink-unix team (Nicholas S. Castellano N2QZ and others) - reference implementation

Amateur Radio Safety Foundation, Inc. - The Winlink 2000 project

F6FBB Jean-Paul ROUBELAT - the FBB forwarding protocol

_Pat/wl2k-go is not affiliated with The Winlink Development Team nor the Winlink 2000 project [http://winlink.org]._
