# Data, network and utilities

## JSON, CSV and URL values

```sh
uniz csv -Hj -f name,city people.csv | uniz json -rp city
uniz json -c -p items.0 response.json
uniz csv -d ';' -o ',' -f 3,1 data.txt
uniz urlencode 'a b/c'
uniz urldecode -p 'a+b%2Fc'
```

- `json` reads successive JSON values, retaining number spellings. It
  indents by default. `-c` compacts each value. `-p` selects dotted object
  keys and zero-based array indexes. Missing keys and invalid indexes
  fail. `-r` writes strings without JSON quotes.
- `csv` reads quoted records with a consistent column count. `-f` selects
  one-based column numbers in the given order. With `-H` the first row
  supplies unique column names which can also be used in `-f`. Use `-j`
  for one JSON array per record or one object per record with `-H`.
  Values remain strings. `-d` and `-o` set the input and output delimiters.
- `urlencode` and `urldecode` process each argument as a query value, where
  a plus sign represents a space. With `-p` they process a path segment
  and keep plus signs literal. With no arguments they take one value from
  stdin, removing one final newline.

The Go functions are `JSON`, `CSV`, `URLEncode` and `URLDecode`.

## DNS and HTTP

```sh
uniz host example.org
uniz dig +short example.org AAAA
uniz http -I https://example.org/
uniz wget -O page.html https://example.org/
```

`host`, `dig` and `LookupDNS` use the system resolver. Supported types are
A, AAAA, IP, MX, NS, PTR, CNAME and TXT. Use `-t TYPE` or a trailing type.
`dig` defaults to A. `host` defaults to IP, or PTR for an address. Use
`+short` to print only values. Custom servers, TTLs and packet traces
are outside this subset.

`http` and `wget` use the Go HTTP client and follow redirects. Repeat
`-H 'Name: value'` for headers. Use `-T SECONDS` to change the default
30-second timeout. Non-2xx responses fail. `http -i` includes response
headers, and `-I` requests headers only. The Go function `Fetch` writes
the response to a caller-supplied writer.

`wget` downloads one resource and replaces the destination on success.
It uses the URL basename or `index.html` by default. Choose a destination
with `-O FILE`, or stream to stdout with `-O -`. File output is staged
and refuses existing symlinks and special files. Downloads are quiet by
default. Neither command is available with `Config.FS` or `Config.Root`.

## Lookup, repetition and small utilities

```sh
uniz which -a go
uniz whereis go
uniz watch -n 1 -c 3 du -sh .
uniz uuidgen -un 3
uniz cal -m 2 2028
uniz factor 12 60 97
```

- `which` prints the first executable match on PATH, or all with `-a`.
  `whereis` includes common binary, manual and source directories.
  Neither runs a program. The typed `Which` and `Whereis` return all matches.
- `watch` runs a built-in immediately, then waits two seconds by default
  after each run. `-n` selects the delay and `-c` bounds the number of runs.
  Output is appended. It stops on error or cancellation and blocks external
  program launches. The typed `Watch` repeats a callback.
- `uuidgen` and `UUID` generate random version 4 UUIDs. Use `-u` for
  uppercase and `-n COUNT` for several.
- `cal` shows the current month, a year, or a month and year. `-m` starts
  weeks on Monday. `Calendar` formats one Gregorian month.
- `factor` reads unsigned decimal integers from arguments or stdin.
  `Factors` returns the factors in order. Trial division is intended for
  small numbers and can be slow on large inputs.
