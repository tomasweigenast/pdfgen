# Security policy

## Supported versions

Fixes go into the latest release. Older releases are not patched.

## Reporting a vulnerability

Please report vulnerabilities privately, through
[Report a vulnerability](https://github.com/tomasweigenast/pdfgen/security/advisories/new)
in the Security tab of the repository, and not in a public issue.

A report is a vulnerability when a document, style sheet, font or image can
make pdfgen do something its caller did not allow, for example:

- read a local file or reach a host that the fetcher was told to refuse
  (`AllowedProtocols`, the refusal of private networks unless
  `AllowPrivateNetworks` is set, and their command line options);
- write outside the output file or the cache directory;
- put content in the PDF file that the document did not ask for, such as
  injected objects or metadata.

Include the input that shows the problem, the version (`pdfgen --version`) and
the options used. You can expect a first answer within a week.

## What is not a vulnerability

- A document loading `file:` URLs or reaching private hosts with the default
  fetcher. That is the documented default; see
  [Untrusted documents](README.md#untrusted-documents) for how to restrict it.
- A crash, or a document that uses an unreasonable amount of memory or time.
  These are bugs and get fixed, but they can be reported as regular
  [issues](https://github.com/tomasweigenast/pdfgen/issues) with the input.
