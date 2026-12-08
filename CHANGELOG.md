# Changelog

## [0.7.1](https://github.com/tomasweigenast/pdfgen/compare/v0.7.0...v0.7.1) (2026-12-08)


### Bug Fixes

* correct layout, svg and drawing edge cases ([a638407](https://github.com/tomasweigenast/pdfgen/commit/a63840702592eb2e8ac455f610bced0d6bc7e656))
* **draw:** correct gradient hints and draw crop marks on top ([ede610b](https://github.com/tomasweigenast/pdfgen/commit/ede610bae55adf092ed11d453e29a68d16217a2c))
* **layout:** correct flex gaps, split column spans and floated images ([45bdaf0](https://github.com/tomasweigenast/pdfgen/commit/45bdaf0f03682bd83fa2ed7f8da5acff6096a0cb))
* **layout:** fix grid fragmentation and track sizing ([d206005](https://github.com/tomasweigenast/pdfgen/commit/d206005fa56c02edc21a125ac5a23658b45d9dc8))
* **layout:** report footnotes with orphans and limit first-line styles ([bf3b6b2](https://github.com/tomasweigenast/pdfgen/commit/bf3b6b23eb0d7f90d9dd1b8a59c2f95e406bf07c))
* link empty flex and grid items ([d290a7a](https://github.com/tomasweigenast/pdfgen/commit/d290a7a1cd7b800ac2889093d139f039249f8bcb))
* **svg:** support text-anchor on text chunks and fix marker angles ([fde6a44](https://github.com/tomasweigenast/pdfgen/commit/fde6a4453ac06eec370dfe11e0ad8412d5c30d88))
* **text:** map rtl ligatures and keep unicode-range faces apart ([e5f4c7b](https://github.com/tomasweigenast/pdfgen/commit/e5f4c7be078eb646ccd74341e7eb57aa48920295))

## [0.7.0](https://github.com/tomasweigenast/pdfgen/compare/v0.6.0...v0.7.0) (2026-12-08)


### Features

* break Southeast Asian text by dictionary, per-rendering loggers and closer font fallback ([a0c5958](https://github.com/tomasweigenast/pdfgen/commit/a0c5958c396acacff56b5767274ec63694f19739))
* break Thai, Lao, Khmer and Burmese text between dictionary words ([40d94ab](https://github.com/tomasweigenast/pdfgen/commit/40d94ab92331a5a59d86d4b8c77fd9c95fcde0fc))
* let each rendering send its warnings to its own logger ([8b93797](https://github.com/tomasweigenast/pdfgen/commit/8b93797c1badf01261d15a0f7d453d23021edcd0))


### Bug Fixes

* apply font style and exact optical size to variable font axes ([b0025e9](https://github.com/tomasweigenast/pdfgen/commit/b0025e9be1c2e1f444a14326f54aa9d9b9b5628e))
* avoid three PDF/A validation failures ([9eb3f37](https://github.com/tomasweigenast/pdfgen/commit/9eb3f375cba8d400b41fc42839332b6295437a31))
* choose fallback fonts by language and script before coverage ([9b71680](https://github.com/tomasweigenast/pdfgen/commit/9b7168045cd34b482012aa91493dae2544899a44))


### Performance Improvements

* remember the closest installed face of each family and aspect ([00e89dc](https://github.com/tomasweigenast/pdfgen/commit/00e89dc03ddd0ed9f87c0ed094efd12b467edd1b))
* reuse line breaking buffers within a paragraph ([a9e1026](https://github.com/tomasweigenast/pdfgen/commit/a9e102678920a0c0d630048c5ace9dcec8152ecc))

## [0.6.0](https://github.com/tomasweigenast/pdfgen/compare/v0.5.0...v0.6.0) (2026-12-07)


### Features

* write tagged, accessible and archival PDF files with forms and attachments ([c8ea899](https://github.com/tomasweigenast/pdfgen/commit/c8ea8998dced674ebb39bc551899cdf6c7d34c46))


### Bug Fixes

* find the columns of table cells below cells spanning rows ([ca327a6](https://github.com/tomasweigenast/pdfgen/commit/ca327a602d913a87ffabcd6dc8a5d3f0f5a2ed9e))
* write the structure namespace only in PDF 2.0 files ([896b86d](https://github.com/tomasweigenast/pdfgen/commit/896b86d9789aa49aaa4064cd7e833294653bbfa7))

## [0.5.0](https://github.com/tomasweigenast/pdfgen/compare/v0.4.0...v0.5.0) (2026-12-07)


### Features

* accept every JPEG quality ([2152346](https://github.com/tomasweigenast/pdfgen/commit/21523460db0eae107e92cddcc2e324de523f05a6))
* add a disk cache for images ([c2e0a0d](https://github.com/tomasweigenast/pdfgen/commit/c2e0a0dddd966a03e265ae052859e866d5b15dad))
* add a finisher option to post-process the PDF file ([3ea4e88](https://github.com/tomasweigenast/pdfgen/commit/3ea4e88329bcf8042ff3c775669fa3e38e641c7d))
* add attachments and the remaining rendering options ([e3a34de](https://github.com/tomasweigenast/pdfgen/commit/e3a34de44a65193cfdc9c61d2a55cc32609a0f00))
* add memory and disk stores for image data ([1ab778b](https://github.com/tomasweigenast/pdfgen/commit/1ab778b3fdfcca58cca19e748176b3f4880bab2d))
* add the pdfwriter package ([aa5481f](https://github.com/tomasweigenast/pdfgen/commit/aa5481fc2de187f614d4b9d5568921887c15eac3))
* complete the public API and CLI ([cf234c5](https://github.com/tomasweigenast/pdfgen/commit/cf234c53f6dbca15b9539682b47e15ffb568c933))
* describe the system and the build for --info ([848ddcc](https://github.com/tomasweigenast/pdfgen/commit/848ddcc2d661c72dba29495c01fb14a3f724355e))
* drop font hinting unless asked to keep it ([42a3f79](https://github.com/tomasweigenast/pdfgen/commit/42a3f796277053bb9f8bb62adaef6d4a55f8c18b))
* embed whole fonts and keep font hinting on request ([a813780](https://github.com/tomasweigenast/pdfgen/commit/a813780101dcefbf00e288b632e59b321d15cb04))
* expose pages, links and bookmarks of documents ([5bd97ec](https://github.com/tomasweigenast/pdfgen/commit/5bd97ecc849dcdf19478542cd4e91569a9aa79ec))
* keep image bytes in a store and key cached images by their options ([a7c57b0](https://github.com/tomasweigenast/pdfgen/commit/a7c57b0b260d9387b98de4168c597675d510d6e2))
* let applications receive the warnings of the renderings ([41a1f63](https://github.com/tomasweigenast/pdfgen/commit/41a1f630a5bf4832de23f2d71e40f0ab524e30cd))
* let custom fetchers stop the rendering and resolve their own schemes ([de2ae06](https://github.com/tomasweigenast/pdfgen/commit/de2ae061c1590cf467783f85f1a07178b7da517c))
* share image caches and counter styles between renderings ([eb8abda](https://github.com/tomasweigenast/pdfgen/commit/eb8abda69b6fa926cf1a47ffb2a6d21141ef9b10))
* show the source of each message under --debug ([ae3854d](https://github.com/tomasweigenast/pdfgen/commit/ae3854df14eeb1b20cfee562558f09d5c0a99eef))
* support every rendering option on the command line ([5621c78](https://github.com/tomasweigenast/pdfgen/commit/5621c78edf7975d0ea936fcaaf25beedc7396dca))
* tell attachment links apart when gathering page anchors ([0ede8e8](https://github.com/tomasweigenast/pdfgen/commit/0ede8e83ded0d8745c95af4b1d7fdd33509e0bd9))
* write a document from several goroutines at once ([6d2faf8](https://github.com/tomasweigenast/pdfgen/commit/6d2faf8a462502a18742b39e27bc29f76427b430))


### Bug Fixes

* bound flattened CFF subsets and read stacked subroutine indices ([24b7e42](https://github.com/tomasweigenast/pdfgen/commit/24b7e42184c4ee1f767f3d34470603074823d6e6))
* copy no pages from an empty page list ([bce63a6](https://github.com/tomasweigenast/pdfgen/commit/bce63a64b541a05d85bbfd394f775428cabe4755))
* decode only gzip content coding ([49c1351](https://github.com/tomasweigenast/pdfgen/commit/49c1351890d753bae9235733449b07fd959f9142))
* do not log fatal errors while loading stylesheets ([0dbdca3](https://github.com/tomasweigenast/pdfgen/commit/0dbdca379155b5f3d6fdc095838aa86d65ba6a98))
* keep ellipsized text unchanged between PDF writes ([84f36e1](https://github.com/tomasweigenast/pdfgen/commit/84f36e18fc8f6d454d24f4164b1a2d25c2f3f9ca))
* keep embedding fonts whose glyph programs cannot be optimized ([4116855](https://github.com/tomasweigenast/pdfgen/commit/411685515722ba1cfad86952563056934a93be87))
* keep huge timeouts from overflowing and put the zoom range in the option table ([57fc285](https://github.com/tomasweigenast/pdfgen/commit/57fc285608a541a9c7859e862fb8be4e5a5a510d))
* keep shaped runs with different invalid characters apart ([a7908d4](https://github.com/tomasweigenast/pdfgen/commit/a7908d44590cd171e0957743d4ada6e96b3bb602))
* keep the drive colon in Windows file URLs ([0cf28a9](https://github.com/tomasweigenast/pdfgen/commit/0cf28a95efba44663262eacab90d191e4384a482))
* name the PDF writing once in write errors ([ee06675](https://github.com/tomasweigenast/pdfgen/commit/ee0667520742a02976f5ad2e3cde376b2ef89ad8))
* prepare at most four images of a document at a time ([a73b53c](https://github.com/tomasweigenast/pdfgen/commit/a73b53c767b642752a9496d885ba3dc0c3b10734))
* reject a zoom that is not a finite number ([28110c2](https://github.com/tomasweigenast/pdfgen/commit/28110c2b89bce325295d1623c459cb8d2c87f402))
* reject a zoom that is not finite or too large, and fail HTTP requests when no time is left ([e1663f4](https://github.com/tomasweigenast/pdfgen/commit/e1663f4c718752f97c481503e90f98521f8f7dc3))
* resolve against the current directory when --base-url is empty for a file ([0a0ab27](https://github.com/tomasweigenast/pdfgen/commit/0a0ab2792958d50f6cfb39055574fbaa9344b029))
* resolve references of opened files against their name ([624f615](https://github.com/tomasweigenast/pdfgen/commit/624f6154e36b43648077164af74253dcaffc7530))
* reuse stored image streams and serialize disk cache file access ([41e5a9a](https://github.com/tomasweigenast/pdfgen/commit/41e5a9abf4b4120949c28a4956c8bc89de8b70da))
* share cached SVG images only between renderings with the same fonts ([5af9035](https://github.com/tomasweigenast/pdfgen/commit/5af903531bbe85cdf4454adec85685f9015040ce))
* stop rendering when image data cannot be stored ([a75ad70](https://github.com/tomasweigenast/pdfgen/commit/a75ad70c670f1a91174ff3684e8f46692417d0a3))
* write a nil stream added by a finisher as null instead of crashing ([7e124ed](https://github.com/tomasweigenast/pdfgen/commit/7e124edafbc38bb4c25d34084f2786e3ddccdaa0))


### Performance Improvements

* compress the images of a document in parallel ([5634995](https://github.com/tomasweigenast/pdfgen/commit/5634995b823fbea9c0a6786b5876edad8ae9242b))
* compress the streams of a PDF file in parallel ([b0c48d9](https://github.com/tomasweigenast/pdfgen/commit/b0c48d9255ce6f9c68bed9fd63a530ef965e029e))
* convert decoded images to NRGBA without per-pixel interface calls ([e420df6](https://github.com/tomasweigenast/pdfgen/commit/e420df6a5093e71b92e8a32cdc42b78733833c5f))
* filter image rows without trying each filter byte by byte ([e672cea](https://github.com/tomasweigenast/pdfgen/commit/e672ceaefa35fe6d5e02891b8160fa05c0347679))
* keep the glyphs of the text runs shaped in a document ([a74a9a7](https://github.com/tomasweigenast/pdfgen/commit/a74a9a70472b6b65d080301e71aedc3149c7e6dc))
* look up the break classes of common characters in a table ([bba4f69](https://github.com/tomasweigenast/pdfgen/commit/bba4f69e863fe75319f211d80325130f02a0a46a))
* read each installed font file once per font configuration ([60d04f7](https://github.com/tomasweigenast/pdfgen/commit/60d04f72fde07e493b6311a68fc9558ce89cf071))
* recompress oriented JPEG images without their RGB samples ([e915045](https://github.com/tomasweigenast/pdfgen/commit/e91504598ff3ebfd4ae6ddff5e3f757cd9eb2bee))
* remember the face found for each character of a font description ([04325d9](https://github.com/tomasweigenast/pdfgen/commit/04325d934e7eef1372d9cfc49cd1c275eab410c8))
* reuse zlib writers between compressed streams ([6f1f5b9](https://github.com/tomasweigenast/pdfgen/commit/6f1f5b9e0e1a470f98f0d1cd81ec97971be2d74f))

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
