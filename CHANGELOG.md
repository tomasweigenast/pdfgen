# Changelog

## [0.3.0](https://github.com/tomasweigenast/pdfgen/compare/v0.2.0...v0.3.0) (2026-12-06)


### Features

* draw table backgrounds and collapsed borders ([ffba44b](https://github.com/tomasweigenast/pdfgen/commit/ffba44b3ca0a375e7b77ea25b17231af31cde2db))
* lay out multi-column boxes ([e526006](https://github.com/tomasweigenast/pdfgen/commit/e526006f7959e1dca679f1333b3122b62414249d))
* lay out multi-column boxes and draw tables ([de10e53](https://github.com/tomasweigenast/pdfgen/commit/de10e53c5aa9d0357c2ad1d8c6539f746b998cbc))


### Bug Fixes

* choose the compatibility mode of a document from its doctype ([68ef57a](https://github.com/tomasweigenast/pdfgen/commit/68ef57a1e240d7c5e58fe5552106474159d4e325))
* compare doctype identifiers ASCII case-insensitively ([f0fff98](https://github.com/tomasweigenast/pdfgen/commit/f0fff985344f2f2ec9c2120ecb388acdf9eda552))
* keep footnotes reported for a line in order after it breaks ([82b2157](https://github.com/tomasweigenast/pdfgen/commit/82b2157849cb0736f667ab94dfa3eca22d359957))
* lay out notes stored after the note area asks for them ([36c5403](https://github.com/tomasweigenast/pdfgen/commit/36c54036664b686aa529354ff6714b3e734e0af6))
* saturate CSS integers beyond the range of int ([744d506](https://github.com/tomasweigenast/pdfgen/commit/744d506b395c1d8c42f1fa4537f9cbc51bd35a8d))
* stop a layout that no longer progresses ([68f9c6c](https://github.com/tomasweigenast/pdfgen/commit/68f9c6cd632f9db14d832399d4da1e5553faefd5))
* stop reporting column footnotes when none are left ([71dc2b2](https://github.com/tomasweigenast/pdfgen/commit/71dc2b240edfbda2181e9f6a8d6979f4ae9b5e96))
* treat the end of a leader as a no-break space when breaking lines ([7343881](https://github.com/tomasweigenast/pdfgen/commit/7343881906b709fce3b95411d28f644dcba2b9bb))

## [0.2.0](https://github.com/tomasweigenast/pdfgen/compare/v0.1.0...v0.2.0) (2026-12-05)


### Features

* lay out flex containers ([a93c4f5](https://github.com/tomasweigenast/pdfgen/commit/a93c4f5cafdbdcfae83155ede6267cd4622b1b20))
* lay out grid containers ([1fabd20](https://github.com/tomasweigenast/pdfgen/commit/1fabd203f91630629a23800506c3e26ed43aa706))
* lay out tables with the automatic table layout ([dc7f0e8](https://github.com/tomasweigenast/pdfgen/commit/dc7f0e800559046e97376cc29e165171d615a8c9))
* lay out tables with the fixed table layout ([65bf305](https://github.com/tomasweigenast/pdfgen/commit/65bf3055a4808d4b81612fc9524d67132973a6de))
* lay out tables, flexbox and grid ([d0933e2](https://github.com/tomasweigenast/pdfgen/commit/d0933e2dec02aed064b744a0c0af16195b111fa8))


### Bug Fixes

* align inline tables on their first row baseline ([e783adb](https://github.com/tomasweigenast/pdfgen/commit/e783adbf114f466479066990282d1bd7837e71c5))
* apply box-sizing to table column widths ([173e9cb](https://github.com/tomasweigenast/pdfgen/commit/173e9cb52ad826887a81f0b804e27b41e3151583))
* fail the layout instead of panicking on a table wrapper without a table ([e137aeb](https://github.com/tomasweigenast/pdfgen/commit/e137aebc771f26d38cf699ded3c72b4f446fee57))
* grow table cells around their floats ([df8d1f8](https://github.com/tomasweigenast/pdfgen/commit/df8d1f8b3273e8919cf1765ebd58d78557b28454))
* keep grid track indexes and advancement order exact ([8e5de03](https://github.com/tomasweigenast/pdfgen/commit/8e5de038a3f4f274da9f001ed8a48828de1fe886))
* lay out grid items with the grid as their parent ([1304648](https://github.com/tomasweigenast/pdfgen/commit/13046487a7f213a18e488f47f207d7084f0c729c))
* measure tables without cells with their own width and margins ([20466d2](https://github.com/tomasweigenast/pdfgen/commit/20466d2800ba30c8d7ddabef4facba2e84a5d773))
* resolve second-axis named lines against names and track sizes ([7cb3356](https://github.com/tomasweigenast/pdfgen/commit/7cb335645819244eeef805d4312ab977f7471a55))
* size table wrappers that are flex items ([253e50b](https://github.com/tomasweigenast/pdfgen/commit/253e50be98b253dd75a5a6bbadb1fdc8ea3c06ec))
* weigh spanning percentages by the column being filled ([34f0fcd](https://github.com/tomasweigenast/pdfgen/commit/34f0fcd374a95d52d36dd2d52320f6d0d4b3ee3e))


### Performance Improvements

* cache table intrinsic widths per layout ([9067ba2](https://github.com/tomasweigenast/pdfgen/commit/9067ba2996698659fbbb7cb0a1d550df7d269089))

## 0.1.0 (2026-10-20)


### Features

* automate GitHub and container releases ([17a4e61](https://github.com/tomasweigenast/pdfgen/commit/17a4e614fc1245b8d66bc2deffcbad1bd7270c00))
* **release:** automate GitHub and container releases ([7591e12](https://github.com/tomasweigenast/pdfgen/commit/7591e1231ad951a4aa948a0c626e6b271fe0413f))

## Changelog

Release notes are maintained by Release Please.
