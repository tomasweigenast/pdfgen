# Security policy

## Supported versions

Fixes go into the latest release. Older releases are not patched. Once 1.0 is
out, the latest minor release of the current major version is supported.

## Reporting a vulnerability

Please report vulnerabilities privately, through
[Report a vulnerability](https://github.com/tomasweigenast/pdfgen/security/advisories/new)
in the Security tab of the repository, and not in a public issue.

Include the input that shows the problem, the version (`pdfgen --version`) and
the options used. You can expect a first answer within a week.

## Threat model

pdfgen treats every input document as untrusted: HTML, style sheets, SVG,
fonts, images and the URLs they refer to. The caller, the options and the
fetcher it configures are trusted. Fonts installed on the machine are trusted
too.

pdfgen is a library and holds no secrets, but it runs where yours are. The
things it must not let a document do are:

- read a local file or reach a host that the fetcher refuses
  (`AllowedProtocols`, private networks unless `AllowPrivateNetworks` is set,
  and their command line options);
- load `file:` URLs from a document that is not itself a local file, unless
  the fetcher names `file` in `AllowedProtocols`;
- write outside the output file or the cache directory;
- put content in the PDF file that the document did not ask for, such as
  injected objects or metadata;
- take the process down, or use memory or time without a bound that grows
  with the size of the input.

### Limits

The default fetcher refuses private, loopback and link-local addresses and
does not use proxy variables while it does. Headers are not sent to another
origin after a redirect, and https does not redirect to http. A cached local
JPEG is embedded only if its file is unchanged.

A rendering stops loading or drawing past these limits, with a warning:

| Limit | Value |
|---|---|
| body of a fetch by the default fetcher (including `file:`) | 256 MiB |
| fetches per rendering (`data:` and redirects not counted) | 10000 |
| bytes fetched per rendering | 4 GiB |
| font data from `@font-face` per rendering | 256 MiB |
| `@font-face` rules per rendering | 4096 |
| instances of a variable font per rendering | 256 |
| drawn nodes per document, filters and masks included | 2^20 |
| re-layouts of flex and grid items in continuation fragments | 262144 |

System fonts are memory-mapped only when no one but root can write them.

### What is not a vulnerability

- A document reaching private hosts or loading `file:` URLs after the caller
  allowed it (`AllowPrivateNetworks`, `file` in `AllowedProtocols`, or a
  document that is a local file). See
  [Untrusted documents](README.md#untrusted-documents) to restrict them.
- Load that the caller left unbounded: the limits above do not fix memory or
  time, and pdfgen does not bound the total time of a render. Give renderings
  of untrusted input a memory limit and a deadline of your own (see
  [Running pdfgen in a server](docs/server.md)).

A small untrusted input that makes pdfgen crash, or use gigabytes of memory or
minutes of CPU, is a denial of service within the threat model. Report it
privately as above if it is exploitable against a server; a bug that only
affects your own documents can go in a regular
[issue](https://github.com/tomasweigenast/pdfgen/issues) with the input.
