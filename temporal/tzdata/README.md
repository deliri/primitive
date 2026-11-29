This directory contains the IANA 2026f TZif archive used through Go's
`archive/zip` and `time.LoadLocationFromTZData`. The adjacent LICENSE is
Go's BSD license. The IANA distribution publishes its own license with its
code and data.

The archive was generated with Go 1.27.4's `lib/time/update.bash` recipe
and `lib/time/mkzip.go`, using official
[tzcode2026f.tar.gz](https://data.iana.org/time-zones/releases/tzcode2026f.tar.gz)
and [tzdata2026f.tar.gz](https://data.iana.org/time-zones/releases/tzdata2026f.tar.gz).
After extracting both into a scratch directory, make `zoneinfo` and run
`make CFLAGS=-DSTD_INSPIRED AWK=awk TZDIR=zoneinfo PACKRATDATA=backzone PACKRATLIST=zone.tab posix_only`.
Run Go's compiled `mkzip` from inside that directory to generate the ZIP.

- tzcode SHA-256 `5a18da01393679ef2559214dc687563f7f3d05691f6f58b7fbc0166f3e796cd6`
- tzdata SHA-256 `01b4a91cec5167ed48c11e8ab78f2048cead78ce94b0cafcad0ae8c5a3044d3d`
- zoneinfo.zip SHA-256 `e134486e2884878a957e658bce719f58fd8e169b0cfaa00c10707ae4ed52c7ac`

Exact archive member names define the admitted zone names. Embedded TZif data
keeps admission and calendar execution independent of the host filesystem,
`ZONEINFO`, and the host's timezone database. Replacing the archive is a source
change. Callers reuse one `temporal.Location` for their zone.

Sources: https://go.dev/src/time/zoneinfo_read.go and
https://go.dev/src/time/tzdata/tzdata.go.
