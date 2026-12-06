# Changelog

## [0.4.0](https://github.com/tomasweigenast/pdfgen/compare/v0.3.0...v0.4.0) (2026-12-06)


### Features

* apply SVG feOffset and feBlend filters ([275f79e](https://github.com/tomasweigenast/pdfgen/commit/275f79e26f098618cb5c645cc030307e6fe893d9))
* apply SVG masks as luminosity soft masks ([4e10993](https://github.com/tomasweigenast/pdfgen/commit/4e109939a6ff7f0550261bd389c070714ddefb64))
* compute SVG element bounding boxes ([9e927ca](https://github.com/tomasweigenast/pdfgen/commit/9e927caa996ca345c6d5e3c491bee71e104e2b88))
* draw circle, ellipse, line, polyline and polygon in svg ([7fb78ce](https://github.com/tomasweigenast/pdfgen/commit/7fb78cebb369ba7b23c18bea9b10235ac55ab0d5))
* draw color glyphs of bitmap and SVG fonts ([49763f8](https://github.com/tomasweigenast/pdfgen/commit/49763f8e30f628a6cad4f15381bc38b506d14bb8))
* draw color glyphs of COLR fonts ([6b523d2](https://github.com/tomasweigenast/pdfgen/commit/6b523d2b2c7ffb86a432bdab38589e1bc676298c))
* draw SVG image elements ([3012025](https://github.com/tomasweigenast/pdfgen/commit/3012025f4592f741a3466a7bfa57d6ff7e03bc99))
* draw svg markers ([cc3fc21](https://github.com/tomasweigenast/pdfgen/commit/cc3fc21dde2dbd84e50b7a996a5e35f370f49c95))
* draw svg path data ([6a9011d](https://github.com/tomasweigenast/pdfgen/commit/6a9011d4da956c95f70601da1cd8986dfb9f5d65))
* draw SVG text ([0c32736](https://github.com/tomasweigenast/pdfgen/commit/0c32736a294edd6a25426674a6f79063a35ec2cf))
* draw SVG use elements and symbols ([618365e](https://github.com/tomasweigenast/pdfgen/commit/618365edd8f1da75507ba5f2ea987256e392cc3c))
* embed color fonts without outlines ([530042d](https://github.com/tomasweigenast/pdfgen/commit/530042d290f3590390a3cbe1a5e19125be350232))
* let form XObjects get their bounding box after drawing ([ba0d5ea](https://github.com/tomasweigenast/pdfgen/commit/ba0d5ea09ee0d01cdf174d649500b51f98fb86f2))
* load fonts from SVG style sheets ([5548af3](https://github.com/tomasweigenast/pdfgen/commit/5548af30ec007944a16a04446255516896401365))
* paint COLR glyphs as SVG documents ([c38c598](https://github.com/tomasweigenast/pdfgen/commit/c38c5987644df5d26f3bdfa6c92400ade79f7cef))
* paint SVG linear and radial gradients ([b6c11b0](https://github.com/tomasweigenast/pdfgen/commit/b6c11b0a2845c3668bef5014285de767c0d96c38))
* paint SVG patterns ([530a268](https://github.com/tomasweigenast/pdfgen/commit/530a268356a6631312d392ad9bfdcd3b3f4254bf))
* parse and draw SVG documents as images ([feed1a1](https://github.com/tomasweigenast/pdfgen/commit/feed1a1ea5dc38d14e92f8d66c70f57750021ee1))
* read bitmap and SVG glyphs from color fonts ([66dabb2](https://github.com/tomasweigenast/pdfgen/commit/66dabb2630f1a1465a85358bb96d2f26aef5cd56))
* render inline svg elements ([8c6b49a](https://github.com/tomasweigenast/pdfgen/commit/8c6b49a800c43de8b06abdfcc8db078f83f73888))
* render SVG images and inline svg elements ([0055c4d](https://github.com/tomasweigenast/pdfgen/commit/0055c4dec93e57bc7a02177b4eae528e77f09133))


### Bug Fixes

* count the nodes of nested SVG images in the drawing limit ([55d7d4c](https://github.com/tomasweigenast/pdfgen/commit/55d7d4c8d882b89b5296fb248cf66126fce493b9))
* draw SVG documents nested up to the depth limit ([e3f8cfd](https://github.com/tomasweigenast/pdfgen/commit/e3f8cfddbcfbdb00edd0f25bad9edb675094a7e8))
* drop COLR tables whose paint graph exceeds the sanitizer limits ([c751fb4](https://github.com/tomasweigenast/pdfgen/commit/c751fb4d0331def7d526019c3e6f99d8a7751e22))
* fail SVG images on infinite angles and gradient repeat counts ([1eca143](https://github.com/tomasweigenast/pdfgen/commit/1eca143d1b90fd28d88593f93f71ad5dd935a022))
* fail SVG images on infinite text rotations ([3c1723c](https://github.com/tomasweigenast/pdfgen/commit/3c1723c623cbd4d759ed2afd0cb6134953cd1c20))
* fail SVG images that nest drawn elements too deeply ([0889a3c](https://github.com/tomasweigenast/pdfgen/commit/0889a3cde31dd7c0cec034680ed23d4f39be6251))
* fail SVG images whose arc or gradient squares overflow ([c09109e](https://github.com/tomasweigenast/pdfgen/commit/c09109e448ac6a4a522347f2c2df877e4811f96b))
* fail SVG images whose bounding boxes recurse through use elements ([875988f](https://github.com/tomasweigenast/pdfgen/commit/875988fec6b9ffe95ea9134063e0ea33574b432c))
* ignore NaN second values in SVG minimums and maximums ([d072dce](https://github.com/tomasweigenast/pdfgen/commit/d072dce63714c11c63ef663221e0237ed3405d43))
* keep failing SVG images failing when drawn again ([26600b2](https://github.com/tomasweigenast/pdfgen/commit/26600b2f52f41d5287b5d2ce62fb54fa156f607a))
* keep SVG arc centers finite when multiplications are fused ([608abbd](https://github.com/tomasweigenast/pdfgen/commit/608abbde57604665c974b8a3ac8225d75a805221))
* keep the style elements of inline SVG out of the document's style sheets ([4c50f16](https://github.com/tomasweigenast/pdfgen/commit/4c50f16858977b597cf0c90979e863f502d1f14f))
* read SVG documents with a byte order mark or a declared encoding ([ceebc22](https://github.com/tomasweigenast/pdfgen/commit/ceebc22f6925d2be35f61733c685deabe51f63c8))
* read SVG numbers written with the digits of any script ([499c6c3](https://github.com/tomasweigenast/pdfgen/commit/499c6c378354af5401f5b2c92f1b7557625c27d0))
* read the rotations of nested SVG text before drawing ([e6445a7](https://github.com/tomasweigenast/pdfgen/commit/e6445a7127b58ef6d3647d7812f0c3a82ee151ca))
* refuse SVG documents whose entities expand them too much ([64ea3e2](https://github.com/tomasweigenast/pdfgen/commit/64ea3e23cfa93bd217a1b1c8de0f9d8a3e40f6be))
* reject SVG documents with duplicate attributes ([7867744](https://github.com/tomasweigenast/pdfgen/commit/7867744f3b54393101385be5d450d407b5997b04))
* stop context paint lookups from recursing ([b0ce05f](https://github.com/tomasweigenast/pdfgen/commit/b0ce05f138f4ef76cce6bdd7c447a180c1eb6297))
* stop reading an SVG style sheet at its first invalid selector ([026a122](https://github.com/tomasweigenast/pdfgen/commit/026a122e97a956cb88a510e52cb5786225412978))
* stop SVG drawings that expand beyond resource limits ([c0ab642](https://github.com/tomasweigenast/pdfgen/commit/c0ab642d82608c522cbca07c4411175b22f9a310))
* subset fonts that only have bitmap glyphs ([fd5411c](https://github.com/tomasweigenast/pdfgen/commit/fd5411c39bda530132737b88f19a6491453d1c46))


### Performance Improvements

* allocate the values of computed styles on first use ([428a51f](https://github.com/tomasweigenast/pdfgen/commit/428a51f235e73c07bc6c35b710365c298162618b))
* find SVG ids in linear time in deeply nested documents ([907c1ea](https://github.com/tomasweigenast/pdfgen/commit/907c1eaa1fc369311cacbffae04c894deba25620))
* keep shape plans between shaped runs ([2c0c3df](https://github.com/tomasweigenast/pdfgen/commit/2c0c3df3a5ad7b34dfdaf1acf3ef914fdffae552))
* make the line break style of a computed style once ([15e2fdb](https://github.com/tomasweigenast/pdfgen/commit/15e2fdbfffc467c68716128fcd5ee153e95137c6))
* read the anchor only of styles that declare one ([4589b67](https://github.com/tomasweigenast/pdfgen/commit/4589b67001615a65444e1e70f0537384010647a5))
* share the cascaded declarations of equal rule sequences ([c7e934d](https://github.com/tomasweigenast/pdfgen/commit/c7e934d621ed1c47b6f0efc205861dd448c38eb9))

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
