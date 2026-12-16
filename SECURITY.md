# Security policy

## Supported versions

Fixes go into the latest minor release of the current major version.

## Reporting a vulnerability

Report privately through
[Report a vulnerability](https://github.com/tomasweigenast/pdfgen/security/advisories/new)
in the Security tab, not in a public issue. Include the input, the version
(`pdfgen --version`) and the options. You get a first answer within a week.

## Threat model

Input documents are untrusted: HTML, CSS, SVG, fonts, images and the URLs they
reference. The caller, the options, the fetcher and the fonts installed on the
machine are trusted. A document must not be able to:

- read a local file or reach a host the fetcher refuses;
- load `file:` URLs unless it is itself a local file (or the fetcher allows
  `file`);
- write outside the output file or cache directory;
- add content to the PDF that it did not ask for;
- crash the process, or use memory or time without a bound that grows with
  the size of the input.

The parsers (HTML, CSS, SVG, fonts, images, URLs) are fuzz-tested, and so is
the whole pipeline. A broken resource logs a warning and the render goes on.

## Defaults and limits

- Loopback, private and link-local addresses are refused
  (`--allow-private-networks` / `AllowPrivateNetworks` to allow them); proxy
  variables are not used while they are.
- Headers are not sent to another origin after a redirect, and https never
  redirects to http.
- Only a document whose base URL is a local `file:` URL can load `file:` URLs.
  Do not give untrusted HTML a local base URL (`WithBaseURL`, `-u`).
- Restrict protocols further with `--allowed-protocols https,data` or
  `DefaultFetcher.AllowedProtocols`.

A render stops loading or drawing past these limits, with a warning:

| Limit | Value |
|---|---|
| body of a fetch by the default fetcher | 256 MiB |
| fetches per render (`data:` and redirects not counted) | 10000 |
| bytes fetched per render | 4 GiB |
| `@font-face` data / rules per render | 256 MiB / 4096 |
| instances of a variable font | 256 |
| drawn nodes per document, filters and masks included | 2^20 |
| re-layouts of flex and grid items in continuation fragments | 262144 |

Nesting depth, `@import` chains, `var()` substitution, table spans, grid
tracks, SVG `<use>` expansion, decoded image size and the number of pages are
bounded too.

## Not a vulnerability

- A document reaching private hosts or `file:` URLs after the caller allowed it.
- Unbounded load the caller did not limit. pdfgen does not bound the total
  time or memory of a render: set a memory limit and a deadline yourself (see
  [Running pdfgen in a server](docs/server.md)).

A small input that crashes pdfgen or uses gigabytes of memory or minutes of
CPU is a denial of service. If it is exploitable against a server, report it
privately; otherwise open a regular
[issue](https://github.com/tomasweigenast/pdfgen/issues) with the input.
