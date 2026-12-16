# Changelog

## [1.0.1](https://github.com/tomasweigenast/pdfgen/compare/v1.0.0...v1.0.1) (2026-12-16)


### Bug Fixes

* retry alias verification after promotion ([63ad863](https://github.com/tomasweigenast/pdfgen/commit/63ad863cc85166217c9efa05d06dbcd6e1b17467))
* retry alias verification after promotion ([73292d6](https://github.com/tomasweigenast/pdfgen/commit/73292d6b1eea1be854ac07a037ad962e23d0d3b4))

## [1.0.0](https://github.com/tomasweigenast/pdfgen/compare/v0.10.1...v1.0.0) (2026-12-16)


### ⚠ BREAKING CHANGES

* calls compile unchanged, but assigning NewCache or NewDiskCache to a variable of type func() *Cache or func(string) (*Cache, error) needs a wrapper function.
* Link.Rect, FormControl.Rect and Page.Anchors hold pdfgen.Rect instead of [4]float64: read r.X1, r.Y1, r.X2 and r.Y2 instead of r[0] to r[3]. Document.BookmarkTree(scale, transformPages) is deprecated in favor of Outline(OutlineOptions{Scale: scale,
* **cli:** abbreviated long options such as --no-http or --uncompressed are rejected as unrecognized arguments (exit status 2). Spell the options in full, such as --no-http-redirects.
* assigning a string variable to these fields needs a conversion, such as pdfgen.PDFVariant(name); string literals and the new constants compile unchanged. Comparisons of Link.Kind and Bookmark.State with string variables need a conversion too.
* a document read from a string or a reader without a base URL, or fetched from a URL, no longer loads file: URLs. Give such documents a file base URL with WithBaseURL, or list file explicitly in the fetcher's AllowedProtocols to let every document load local files.
* FontOption values can only be made with WithoutSystemFonts and WithFontCacheDir. Code that called a FontOption itself or wrote its own must use these constructors.
* the default fetcher refuses HTTP connections to loopback, private, link-local and other non-public addresses, and ignores HTTP_PROXY/HTTPS_PROXY. To fetch from such addresses, for example a development server on localhost, set BlockPrivateNetworks to false on a fetcher from NewDefaultFetcher and pass it with WithFetcher.
* Response no longer has RedirectedTo; use URL, which holds the final URL after redirects. DefaultFetcher.BlockPrivateNetworks is removed: private networks are refused by default, set AllowPrivateNetworks to reach them (pdfgen --allow-private-networks). --block-private-networks is accepted and does nothing. DefaultFetcher reads its fields at the first Fetch; later changes are ignored. Custom fetchers return *pdfgen.Response instead of the internal type, which compiles unchanged for code that used the pdfgen names.

### Features

* add a Rect type and Document.Outline with options ([1ea9737](https://github.com/tomasweigenast/pdfgen/commit/1ea97376f20f671b2cea589746ab82a8ab5d5491))
* add context variants of rendering, writing and fetching sources ([1da3b72](https://github.com/tomasweigenast/pdfgen/commit/1da3b72e6313598651310c1859351e35d4b2cc30))
* add HTMLFromBytes and CSSFromBytes ([0261e41](https://github.com/tomasweigenast/pdfgen/commit/0261e41e1a1e0506a265414e05aab62b7dae3612))
* add Metadata.XMPFragments and deprecate Metadata.XMPMetadata ([692c7bc](https://github.com/tomasweigenast/pdfgen/commit/692c7bcb23778e2c6009b9b657f5e2437e89b1bc))
* **cli:** refuse abbreviated long options and document the stable interface ([0487044](https://github.com/tomasweigenast/pdfgen/commit/04870441b211147fc61b5feba4ccf0e03392ce99))
* define the fetcher types in the root package and block private networks by default ([f38f564](https://github.com/tomasweigenast/pdfgen/commit/f38f56423559c9c6377b80827b54918d5397f95e))
* export the PDF string and write option types of pdfwriter ([08f7ffe](https://github.com/tomasweigenast/pdfgen/commit/08f7ffe017a5a7ab2be021745c55461fd17589c6))
* let users choose the PDF compression level ([8869341](https://github.com/tomasweigenast/pdfgen/commit/88693416571d4a327b9f982a91038b8bfe8eb8b4))
* make FontOption opaque ([ddae774](https://github.com/tomasweigenast/pdfgen/commit/ddae7744e956f0d94fb6c9544300528494264e8c))
* **shape:** report where glyphs are unsafe to break ([750fe4e](https://github.com/tomasweigenast/pdfgen/commit/750fe4ec7b82acee1fc43a3cef443b07dccaecfc))
* take CacheOption values in NewCache and NewDiskCache ([4ab580c](https://github.com/tomasweigenast/pdfgen/commit/4ab580cc460698b768677f780c90bbf46f62ae5a))
* type the string options and fields with named constants ([6974b36](https://github.com/tomasweigenast/pdfgen/commit/6974b36863fe4e808693d870c61c2beac699d811))


### Bug Fixes

* block private networks in the default fetcher ([cc77d21](https://github.com/tomasweigenast/pdfgen/commit/cc77d21ce17f3236f040d27d8b017b3c17ec4672))
* bound local files read through file: URLs like HTTP bodies ([29908b7](https://github.com/tomasweigenast/pdfgen/commit/29908b7bc3b6dc09afcef69c0341dc17515170a3))
* bound the content widths a pass of the layout remembers ([d267656](https://github.com/tomasweigenast/pdfgen/commit/d2676565611a747412883f709d2da77ec01c127d))
* bound the fetches of a rendering ([b35b21c](https://github.com/tomasweigenast/pdfgen/commit/b35b21ca404c3cf063a51927dff614d09253294d))
* bound the instances of a variable font in a rendering ([2f7f981](https://github.com/tomasweigenast/pdfgen/commit/2f7f9816e1e88b21c289e18c6410c1900d5f3ccd))
* bound the language tags passed to HarfBuzz ([0e5047f](https://github.com/tomasweigenast/pdfgen/commit/0e5047f1e9b9076c7f3de7484423f55fb6f4f645))
* bound the layout of flex and grid containers split across many pages ([1692241](https://github.com/tomasweigenast/pdfgen/commit/16922413d452379b8d7af14ffcad6ed321bd36c3))
* bound the total time of an HTTP fetch ([c632a1f](https://github.com/tomasweigenast/pdfgen/commit/c632a1f540fce64042266751dd54c1d27930e61d))
* charge the groups of filters and masks to the budget of drawn nodes ([adff063](https://github.com/tomasweigenast/pdfgen/commit/adff063e1ef3e3c076e8499945b73eb865ee991b))
* compute a negative font-size from math to zero ([7cdf898](https://github.com/tomasweigenast/pdfgen/commit/7cdf8985ef659c6e0e70677ef140b8d347a696bb))
* draw one unbound SVG image from several goroutines one at a time ([ca90411](https://github.com/tomasweigenast/pdfgen/commit/ca90411fbd474b3d0ec92e9a5e396b34a0f0c996))
* draw shared SVG images safely from concurrent renders ([59a37b5](https://github.com/tomasweigenast/pdfgen/commit/59a37b5d23b7aa31ce5fe9a288f6dc3ba4f8c908))
* embed a cached local JPEG only if its file is unchanged ([4ce9b30](https://github.com/tomasweigenast/pdfgen/commit/4ce9b3059576bb44d0d9eb01d483125b1df8b64f))
* follow the decoder's JPEG state across segments and keep table sizes 32-bit safe ([5370e05](https://github.com/tomasweigenast/pdfgen/commit/5370e055599be4d03d97cd93bc1223799d91ca93))
* **fonts:** read table data in chunks instead of sizing from the directory ([4f37310](https://github.com/tomasweigenast/pdfgen/commit/4f3731092c2fcdd63a62602cba1b203d8a157405))
* **fonts:** size a table buffer from the data read, not the directory ([96be7a9](https://github.com/tomasweigenast/pdfgen/commit/96be7a955cbab77bfb4eb389b07a59d267360514))
* grow table buffers without a temporary chunk ([3550e41](https://github.com/tomasweigenast/pdfgen/commit/3550e4198b6f987d7a118844963039f3f2853c77))
* keep a separator between an at-keyword and its prelude when serializing ([74bd76d](https://github.com/tomasweigenast/pdfgen/commit/74bd76d8abf3855a0c5ce478bfbb4f04151046ea))
* keep custom request headers on their origin and refuse HTTPS downgrades ([58475bd](https://github.com/tomasweigenast/pdfgen/commit/58475bd8af0e127c0c2df13334e111bffdee1123))
* keep min-content segments inside the text with word-spacing ([91e4860](https://github.com/tomasweigenast/pdfgen/commit/91e4860db830faf31c8224ee4962863b2044a4ee))
* keep the language system subtags once the HarfBuzz language budget is spent ([9861285](https://github.com/tomasweigenast/pdfgen/commit/9861285f7e638e8219feb226d2197b4cfb5c9935))
* key the shared image cache by fetcher ([368bcfe](https://github.com/tomasweigenast/pdfgen/commit/368bcfe255c52f6873ae8b2ac5a8e07969e12ed7))
* **layout:** count the spacing of every column in the intrinsic table width ([b9e3ba8](https://github.com/tomasweigenast/pdfgen/commit/b9e3ba87486b54c187572f7a40389feb7f6600fb))
* let only local documents load local files ([14662c0](https://github.com/tomasweigenast/pdfgen/commit/14662c078c42a10bb0d2870cbf5b10ea9bec9269))
* load each [@font-face](https://github.com/font-face) source once per rendering and bound the fonts of a document ([6b04aa3](https://github.com/tomasweigenast/pdfgen/commit/6b04aa36f322d88ab414d86ae5fe17aa44f94fb1))
* lower the budget of drawn nodes of a document ([33a403a](https://github.com/tomasweigenast/pdfgen/commit/33a403a244e9161e5883b96c7c95386f1637ca5f))
* make a nil DefaultFetcher fetch like the zero value ([c818c9e](https://github.com/tomasweigenast/pdfgen/commit/c818c9ecc79755a57b36c7cbee57319c8737f619))
* map only font files that nobody but root can write ([c031e0e](https://github.com/tomasweigenast/pdfgen/commit/c031e0eeaceb459488a486cb87f7371542b75186))
* match structural selectors in time linear in the number of siblings ([5ec04b3](https://github.com/tomasweigenast/pdfgen/commit/5ec04b3ced137a9533fbd047e12b243e6789a3f3))
* read the image of a PNG color glyph once per document ([90c8c72](https://github.com/tomasweigenast/pdfgen/commit/90c8c728b0e27b7636b0523c10d7d7c421caccb9))
* recover from panics while decoding WOFF fonts ([93f8aa3](https://github.com/tomasweigenast/pdfgen/commit/93f8aa35157c57c3aff5d9bcf797f833c0b6e5c5))
* reduce a cmap in time linear in its groups and the subset ([4acc13c](https://github.com/tomasweigenast/pdfgen/commit/4acc13c490376c02481ae7b437ba9b10ec14b8ac))
* report every invalid option as an InputError ([7399272](https://github.com/tomasweigenast/pdfgen/commit/7399272a3c752e8b975c05c7d69ddc2402dbe92b))
* size the decode cost of RGB JPEGs as RGB ([6382c4b](https://github.com/tomasweigenast/pdfgen/commit/6382c4bb5f276879afb42519c7329b7c9d2286ef))
* take back what a failed SVG drew and charge the groups of masks ([7f1aba4](https://github.com/tomasweigenast/pdfgen/commit/7f1aba49868187867239eb3912388bccad0959cd))


### Performance Improvements

* bound the line feed search to the paragraph window ([358b640](https://github.com/tomasweigenast/pdfgen/commit/358b6404439148e367e012afa9aec4729107add8))
* break paragraphs into lines from one shaping pass ([ab52ebb](https://github.com/tomasweigenast/pdfgen/commit/ab52ebb64c34aa4a1051a82aac600e5904454f5a))
* cache resolved faces and features during a rendering ([2db038a](https://github.com/tomasweigenast/pdfgen/commit/2db038a6d6dbca4204a0c091b3e17f5958c58057))
* classify ASCII characters without Unicode table lookups ([c58376d](https://github.com/tomasweigenast/pdfgen/commit/c58376d54103a17bfe92f82ca9f08d9dc61e98d4))
* draw the lines laid out without shaping them again ([5980e27](https://github.com/tomasweigenast/pdfgen/commit/5980e27490887ba5fb73a873db7d08f02511e498))
* measure min-content widths in one pass ([d4f684e](https://github.com/tomasweigenast/pdfgen/commit/d4f684e06059adab304207296134a4807c898c9b))
* probe flex and grid items without copying boxes and styles ([a193e4c](https://github.com/tomasweigenast/pdfgen/commit/a193e4c4ff5562b0e2ff9a9f3b9c510fe099fb6d))
* reuse layout results of flex and grid probes ([676ae93](https://github.com/tomasweigenast/pdfgen/commit/676ae931d63dcf1f7ad160fb290d863e3c4558b3))
* share computed style chunks until they are written ([3947298](https://github.com/tomasweigenast/pdfgen/commit/3947298b4505516745d5a46c4176f73fb45ea497))
* validate the font index by directory and preparse the user agent stylesheets ([ae3ffa2](https://github.com/tomasweigenast/pdfgen/commit/ae3ffa2e53f3947f08effc104f37b3bb334669e7))


### Maintenance

* release 1.0.0 ([71ba75f](https://github.com/tomasweigenast/pdfgen/commit/71ba75fa1b3c7205e65c3de567e2645262373418))

## [0.10.1](https://github.com/tomasweigenast/pdfgen/compare/v0.10.0...v0.10.1) (2026-12-15)


### Bug Fixes

* address failures found by fuzzing ([684058d](https://github.com/tomasweigenast/pdfgen/commit/684058d4605308e360098237baf616a39ad5e085))
* bound font table allocation by the data the file holds ([98bd96b](https://github.com/tomasweigenast/pdfgen/commit/98bd96b87cc45a9e101ae15c20a9d483dfab58fc))
* clamp negative font sizes from math functions to zero ([c50db5a](https://github.com/tomasweigenast/pdfgen/commit/c50db5ad592882e9d3703c16f60878f036f13437))
* keep at-rule preludes from merging with the keyword on serialization ([fcf7eb2](https://github.com/tomasweigenast/pdfgen/commit/fcf7eb26c5b55beee44e00e07c286e5c110fde76))
* read RGB JPEG frames as the decoder does when checking decode cost ([d9a64f2](https://github.com/tomasweigenast/pdfgen/commit/d9a64f22da4c4c59fc6af46eb453b947645f6bd8))

## [0.10.0](https://github.com/tomasweigenast/pdfgen/compare/v0.9.0...v0.10.0) (2026-12-15)


### Features

* choose the text shaper and use HarfBuzz by default when available ([2e17b60](https://github.com/tomasweigenast/pdfgen/commit/2e17b606789f8c6d677118929b1a4c86e06ffa7e))
* **css:** filter functions ([875e7d3](https://github.com/tomasweigenast/pdfgen/commit/875e7d390a3ea4a5df5fe2cc7b00c5f074481d92))
* **css:** multi-layer masks, mask-composite and mask-border ([9708443](https://github.com/tomasweigenast/pdfgen/commit/9708443c4180b0231b8b7dcb0f99c3c852417dab))
* **draw:** real blur for text-shadow ([5e53d77](https://github.com/tomasweigenast/pdfgen/commit/5e53d77e298cebe060a1fb1ba034837163c162d0))
* **fonts:** map font files instead of reading them into memory ([3aecd08](https://github.com/tomasweigenast/pdfgen/commit/3aecd084127d37fcbcf2f79e65fe820ceaea5ce3))
* **fonts:** subset embedded fonts with hb-subset ([4fb5189](https://github.com/tomasweigenast/pdfgen/commit/4fb5189bf0c5e1ef7b455e4e342245ae9f83631f))
* grid auto-fit, text-shadow blur, filter functions and mask layers ([69f6a11](https://github.com/tomasweigenast/pdfgen/commit/69f6a11a9109f04afdfb12f5fd74e80790a3c0d4))
* **layout:** grid auto-fit, named-line occurrences and inline-grid ([307e469](https://github.com/tomasweigenast/pdfgen/commit/307e46949829c1793ded425a23472728ff19ff8a))
* shape and subset with HarfBuzz through cgo ([f643e42](https://github.com/tomasweigenast/pdfgen/commit/f643e4290cc6385fdf3aff0d9b7dd7e9dd602e0f))
* **text:** shape text with HarfBuzz ([2d30cff](https://github.com/tomasweigenast/pdfgen/commit/2d30cff43fe79918cf53b756a5fda50a40682924))
* **text:** vendor HarfBuzz behind a small cgo API ([8501828](https://github.com/tomasweigenast/pdfgen/commit/8501828d3151c2ace259bf3423c3c12de97402de))


### Bug Fixes

* clear the hinting limits of unhinted TrueType subsets ([9d73e88](https://github.com/tomasweigenast/pdfgen/commit/9d73e88122f08720e926af89239eca2e079a2508))
* **fonts:** identify replaced font files by inode ([f040afd](https://github.com/tomasweigenast/pdfgen/commit/f040afd2e5e28e377ef99a8473861721dc3e307d))
* **fonts:** identify replaced font files on Windows ([cb7d547](https://github.com/tomasweigenast/pdfgen/commit/cb7d54740d8cc7e22640cbe9100c11c136870ab8))
* **fonts:** subset fonts with tables the subsetter cannot read ([9c9fe15](https://github.com/tomasweigenast/pdfgen/commit/9c9fe157e9467baef48888bb91b255da9114415d))
* leave masks out in PDF/A-1 and measure inline-grid row repeats ([11c5220](https://github.com/tomasweigenast/pdfgen/commit/11c52206654a738146af903c7f41c5323cefdcb9))
* reject fonts without long metrics and validate them when indexing ([e6165c0](https://github.com/tomasweigenast/pdfgen/commit/e6165c02337951764ad4a07aa0006db3ce3fe9b4))
* report shaping failures once and isolate failing runs ([44c7ac0](https://github.com/tomasweigenast/pdfgen/commit/44c7ac013a26b6a14fd1ff2f03356ed2790d7009))
* shaping crashes, whole-font fallback and feature variations ([5004a88](https://github.com/tomasweigenast/pdfgen/commit/5004a88e67c753e81b74b1f9a7dbc7ee1036a1a2))
* **text:** apply feature variations of variable fonts ([a9419aa](https://github.com/tomasweigenast/pdfgen/commit/a9419aa12988a93200d1eb6dac5b7d467afe2410))
* **text:** recover from shaper panics and draw the run as missing glyphs ([bd30ec5](https://github.com/tomasweigenast/pdfgen/commit/bd30ec51a366a3a131413644c3a1937d91915089))
* **text:** stop the glyph deletion pass from crashing on Khmer ([b852dbe](https://github.com/tomasweigenast/pdfgen/commit/b852dbea0569923482cd605f0ffa4ba931bc452e))
* validate font files and map them consistently ([d83e200](https://github.com/tomasweigenast/pdfgen/commit/d83e2006e39ae837867667881de1d7ae66a69735))


### Performance Improvements

* cut render time and memory outside text layout ([1b934e1](https://github.com/tomasweigenast/pdfgen/commit/1b934e14aaecf9befdce578e48d3208f582cfa30))
* **fonts:** load system fonts from mapped files ([1758473](https://github.com/tomasweigenast/pdfgen/commit/1758473ccbf421f412e3d22b18a9678c1054458b))
* **fonts:** map font files and parse heavy tables on demand ([573254d](https://github.com/tomasweigenast/pdfgen/commit/573254de9b72ec50dd8137751115aa3f2ef62e72))
* **fonts:** parse heavy font tables on demand ([ab26d1d](https://github.com/tomasweigenast/pdfgen/commit/ab26d1d48c6822f55adf1b86b79a59010ad247d7))
* reduce font memory and harden font loading ([9ef6667](https://github.com/tomasweigenast/pdfgen/commit/9ef6667d8fae4b8e229532cc6b7a6e7c9fe0abac))
* reduce peak memory of font loading and embedding ([3b1cced](https://github.com/tomasweigenast/pdfgen/commit/3b1cced60b28aa40cc3236146360f89ab418391a))
* **text:** shape fewer, larger runs and cut layout allocations ([c3aa68f](https://github.com/tomasweigenast/pdfgen/commit/c3aa68fb80e44cbfe482ed0a051e3c9183762ab9))

## [0.9.0](https://github.com/tomasweigenast/pdfgen/compare/v0.8.0...v0.9.0) (2026-12-13)


### Features

* **css:** accept min-content, max-content and fit-content as sizes ([63d3d61](https://github.com/tomasweigenast/pdfgen/commit/63d3d610da5c0e3e418fbc0043904f53d8d88332))
* **css:** draw text-emphasis marks ([11d8f52](https://github.com/tomasweigenast/pdfgen/commit/11d8f52155de6f8544b969cf39ebec0e23d99d73))
* **css:** draw text-shadow without blur ([c4b2def](https://github.com/tomasweigenast/pdfgen/commit/c4b2def8471abd48441811a7f8417fb1e7b62e5d))
* **css:** support filter: opacity() and single-layer mask-image ([d289805](https://github.com/tomasweigenast/pdfgen/commit/d289805a0fc381ff3b5dd005f3e4ec692cb90641))
* **css:** support overflow-x, overflow-y, unset and color-mix() ([6327460](https://github.com/tomasweigenast/pdfgen/commit/6327460ff592c4c67808bc9e6741e09f30831ab8))
* **css:** support repeat(auto-fill) in grid templates ([460d5be](https://github.com/tomasweigenast/pdfgen/commit/460d5bebb3b2905b8ebc1c965b3e21490da2135a))
* **css:** support text-wrap ([e6d1574](https://github.com/tomasweigenast/pdfgen/commit/e6d1574b3ea787941aa9d89e17b8abdb561a6673))
* **layout:** lay out vertical writing modes ([11a2f43](https://github.com/tomasweigenast/pdfgen/commit/11a2f43a9ed90f6a8136c5b5909a3683c94686a4))
* support auto-fill, color-mix, text-shadow, text-wrap, filter and more CSS ([e615f58](https://github.com/tomasweigenast/pdfgen/commit/e615f582c5d6ba036d539e08121ba6ab66884a3a))
* support vertical writing modes ([7fe6048](https://github.com/tomasweigenast/pdfgen/commit/7fe6048ccfab6d5aedd4174ae48ab5f78f7d9338))
* **text:** shape and write vertical text ([fe41e04](https://github.com/tomasweigenast/pdfgen/commit/fe41e044d0108f106613270359035df889d6df84))


### Bug Fixes

* **deps:** require Go 1.27.5 toolchain for standard library fixes ([f614690](https://github.com/tomasweigenast/pdfgen/commit/f6146906ae05794c71849b0deb69a6aef21e3255))
* **fonts:** retry reading the font index on Windows sharing violations ([023479d](https://github.com/tomasweigenast/pdfgen/commit/023479dda07d4e3846681c3abdce8abf97aca2fc))
* **pdf:** embed OpenType CJK fonts whose cmap failed to subset ([6e57af0](https://github.com/tomasweigenast/pdfgen/commit/6e57af02d6e8e8f36395d855ec2df9489b363a37))
* **pdf:** write rounded reals without a trailing decimal point ([7dd3df6](https://github.com/tomasweigenast/pdfgen/commit/7dd3df6901a9d17bb76d857349d377c0e7d62a58))
* **text:** round shaping metrics and normalize variation coordinates ([a860ab8](https://github.com/tomasweigenast/pdfgen/commit/a860ab8fe73610358b8a77880deb256d1967b179))


### Performance Improvements

* cut allocations in the cascade, layout, images, SVG and text ([dfb26ae](https://github.com/tomasweigenast/pdfgen/commit/dfb26ae0a98d046d5981ceea6568c4f850e04d12))
* **fonts:** load fonts faster and with less memory ([d402b8d](https://github.com/tomasweigenast/pdfgen/commit/d402b8d8d4fa592ecb332394b4cadc8e75773cf5))
* **fonts:** read only the glyphs a PDF uses from static TrueType and color fonts ([06e1115](https://github.com/tomasweigenast/pdfgen/commit/06e1115fb7587cd03b2f15e1f91f4c92814e6c7b))
* load fonts lazily and cut memory use ([4cde0b9](https://github.com/tomasweigenast/pdfgen/commit/4cde0b92fde479774d103fd03ccd72cf784e31fe))
* **text:** reuse the bidi paragraph per line-break context ([52ea5fb](https://github.com/tomasweigenast/pdfgen/commit/52ea5fb75a0ef7b2358a4556869a3fc9a4ba8c75))

## [0.8.0](https://github.com/tomasweigenast/pdfgen/compare/v0.7.1...v0.8.0) (2026-12-10)


### Features

* **cli:** add --block-private-networks ([c3b59df](https://github.com/tomasweigenast/pdfgen/commit/c3b59df53e3b1fbfc2e707afa85ed21e96031083))
* **urls:** add opt-in private network blocking and check redirects against allowed protocols ([5324e40](https://github.com/tomasweigenast/pdfgen/commit/5324e408bbc00295dd4cf214e757c907962e5aba))


### Bug Fixes

* **anchors:** sort named destinations by the bytes of their written keys ([b41f02a](https://github.com/tomasweigenast/pdfgen/commit/b41f02acb5cdbee63cba5dfa1ed5a6b5128174a7))
* **anchors:** write attachment names without directories or control characters ([f308bd3](https://github.com/tomasweigenast/pdfgen/commit/f308bd351400f8078b856b92ba881fac31f887db))
* **boxes:** bound the collapsed border grid of a table by its boxes ([469b9fe](https://github.com/tomasweigenast/pdfgen/commit/469b9fe9f262260bf2cd5c43a0cbe6446f3bad98))
* **boxes:** charge the collapsed grid of a table once per element ([c6e9557](https://github.com/tomasweigenast/pdfgen/commit/c6e9557eaab861cfd6a9226698f9058a5f34989e))
* **boxes:** charge the columns repeated in running element copies ([c49c7be](https://github.com/tomasweigenast/pdfgen/commit/c49c7be3157166f0b2ce53579d08e550e6d9594a))
* **boxes:** clamp table span attributes and bound the columns they make ([02bccb7](https://github.com/tomasweigenast/pdfgen/commit/02bccb7616000cdb75e4ed19b51fb897c1426e46))
* **boxes:** cut generated content past 4 MiB per document ([b9218d6](https://github.com/tomasweigenast/pdfgen/commit/b9218d65625cb90cf90f9d046d8c13a5870462c4))
* **boxes:** do not share children between columns repeated by span ([d387887](https://github.com/tomasweigenast/pdfgen/commit/d3878879090e989984551ee0fc2ea8ebcbb25411))
* **boxes:** do not show running elements inside the copy of a running element ([d7c5b79](https://github.com/tomasweigenast/pdfgen/commit/d7c5b7955fe7072bc2a8d9d8e3da13c6e633afca))
* **boxes:** ignore float: footnote on the root element ([ff83c3d](https://github.com/tomasweigenast/pdfgen/commit/ff83c3d61fe967372e37eebfcd6ea5ab87e23a9e))
* **boxes:** keep collapsed borders on ordinary tables with wide cells ([aae4f7e](https://github.com/tomasweigenast/pdfgen/commit/aae4f7e368c722b269e7c976764289c27ee29ea0))
* **boxes:** keep the blocks of inline running elements inside them ([e11fed5](https://github.com/tomasweigenast/pdfgen/commit/e11fed505dda23a2a484ba0f4502db7800c561fe))
* **boxes:** share table limits between the pages of a document ([6f6182b](https://github.com/tomasweigenast/pdfgen/commit/6f6182b55172cd4b5388e8a871cb4427f9e4cd19))
* **boxes:** tell tables apart by their box when charging collapsed grids ([e227307](https://github.com/tomasweigenast/pdfgen/commit/e2273072f9aa8fbcf624466b7701c1ae0cc574ff))
* **boxes:** track row-spanning cells per column ([d426aae](https://github.com/tomasweigenast/pdfgen/commit/d426aae2295b2cd42981f4d419609fe9afbb3249))
* **cache:** give each disk cache its own folder so caches sharing a directory do not read or remove each other's files ([2c6caba](https://github.com/tomasweigenast/pdfgen/commit/2c6caba8469d59b4c48118f76ccf3261706b703b))
* **cascade:** bound color profiles and the size of downloaded stylesheets and fonts ([e5f874c](https://github.com/tomasweigenast/pdfgen/commit/e5f874c4f96c160f16ca79cdb493ff61903e41f6))
* **cascade:** look up cascade layers in a map ([5278251](https://github.com/tomasweigenast/pdfgen/commit/5278251accf7e9db2568f0add1473cacda0f0f54))
* **cascade:** stop [@import](https://github.com/import) cycles and bound imports and cascade layers ([576b541](https://github.com/tomasweigenast/pdfgen/commit/576b5417b1277ea6c421953b4addbeb1fd452ab7))
* close idle HTTP connections when a rendering ends ([3023a4d](https://github.com/tomasweigenast/pdfgen/commit/3023a4ddcc07ea2324df8dfdbe6bf2ef8b9d2c9c))
* **cmd:** build for 32-bit targets ([0507a06](https://github.com/tomasweigenast/pdfgen/commit/0507a068695cd3ccb6bf22e3b43832f762d3e9d3))
* **cmd:** hide URL passwords in the messages ([0d312c6](https://github.com/tomasweigenast/pdfgen/commit/0d312c674bd00fecb9b717ce9a28b3b1579520d2))
* **cmd:** keep the previous output file when the conversion fails ([3ab32da](https://github.com/tomasweigenast/pdfgen/commit/3ab32da0db65cb381f23407339bd6b1fa3402a5a))
* **cmd:** reject misplaced underscores in float options ([70f4985](https://github.com/tomasweigenast/pdfgen/commit/70f4985beffa2548726a15bf6b2818ccb19796c3))
* **cmd:** remove the cache files when a signal ends the conversion ([9bab37b](https://github.com/tomasweigenast/pdfgen/commit/9bab37b6dcf501d1605b6c84e03227a83f0590c0))
* **computed:** bound tab-size and treat a negative one as no distance ([b0884a1](https://github.com/tomasweigenast/pdfgen/commit/b0884a1fabf55212921c6a8676d21ca3e6b90b31))
* **computed:** bound the tokens custom properties keep per document ([7a085e8](https://github.com/tomasweigenast/pdfgen/commit/7a085e8505d689810d654fcb6e63a48e0e98d881))
* **computed:** cap the size of var() substitution ([f83e98d](https://github.com/tomasweigenast/pdfgen/commit/f83e98db642bb16bf92657f691c9f8dde52d41df))
* **computed:** count nested nodes against the var() substitution limits ([304a877](https://github.com/tomasweigenast/pdfgen/commit/304a877df00b818112cbd5f3882df51b46a105c5))
* **computed:** keep computed lengths finite ([bc4c121](https://github.com/tomasweigenast/pdfgen/commit/bc4c121621ef0254704ef2725acf8237613ba2c4))
* **computed:** resolve nested var() references in linear time ([60d3821](https://github.com/tomasweigenast/pdfgen/commit/60d38217dac4edc63dfef225ec730688945a7b08))
* **counters:** bound counter representations and avoid overflow panics ([c90e9cd](https://github.com/tomasweigenast/pdfgen/commit/c90e9cd8f9df9424cc429686adc0b4ca11769e52))
* **css:** align tab-size cap with validation bound ([453cfeb](https://github.com/tomasweigenast/pdfgen/commit/453cfeb8c37f31ec1056d2dd2bad5843fd5cdcdb))
* **css:** bound [@counter-style](https://github.com/counter-style) padding by bytes, not only by width ([749f016](https://github.com/tomasweigenast/pdfgen/commit/749f016a248497b9085ad7574cf8336761ed75f2))
* **css:** bound block nesting depth when tokenizing ([57d883f](https://github.com/tomasweigenast/pdfgen/commit/57d883f4fb90d6ed090c23cb4845a1189c0ccae7))
* **css:** bound the size and depth of nested style rules ([45c9eee](https://github.com/tomasweigenast/pdfgen/commit/45c9eee33c24ef246021617c3056f506e1b9392c))
* **css:** build the selector and math tests on 32-bit platforms ([67be730](https://github.com/tomasweigenast/pdfgen/commit/67be730dae5f29daad10e54b80326cf36e62a133))
* **css:** clamp grid lines to 1000 instead of 10000 ([e295868](https://github.com/tomasweigenast/pdfgen/commit/e2958682ec94dbc3bb08196d72a2c4ab1f07d0c0))
* **css:** clamp grid repeat counts and line numbers to 10000 lines ([b7907bb](https://github.com/tomasweigenast/pdfgen/commit/b7907bbcab30e64bf66346fe563c724995fc92d5))
* **css:** clamp the [@counter-style](https://github.com/counter-style) pad width to 1000 ([c5597d7](https://github.com/tomasweigenast/pdfgen/commit/c5597d7f1a0cc2ff6ed2a700a00573b3e0a81ce8))
* **css:** count the tokens inside functions when sizing nested selectors ([68369fa](https://github.com/tomasweigenast/pdfgen/commit/68369fabfc96d7d898d0aef760ea132006a25324))
* **css:** handle out-of-range An+B values in :nth-*() ([237fbe5](https://github.com/tomasweigenast/pdfgen/commit/237fbe590840387fb09414813f1c07ddc455de1d))
* **css:** keep huge integral math results intact ([1f0bada](https://github.com/tomasweigenast/pdfgen/commit/1f0bada34f7cc6df2a400090dbc32c271a9f9fc2))
* **css:** keep tab-size spaces between 0 and 1000 ([952a4ec](https://github.com/tomasweigenast/pdfgen/commit/952a4ec042ddd9c0caa88de24feb505b20fe3821))
* **css:** match nested combinators and :has() in polynomial time ([2454ff4](https://github.com/tomasweigenast/pdfgen/commit/2454ff4b97ee3bcef3d149b3bc7905e5ba94f62e))
* **css:** refuse empty values before running property validators ([167c409](https://github.com/tomasweigenast/pdfgen/commit/167c409beaf16bb95b8d99e84d2e1c929a0f69b3))
* **css:** resolve math inside nested functions in polynomial time ([ffce8c1](https://github.com/tomasweigenast/pdfgen/commit/ffce8c1e2bb01f3076da2751c236bff9f63f0455))
* **deps:** require Go 1.27.4 toolchain for standard library fixes ([b57c9b5](https://github.com/tomasweigenast/pdfgen/commit/b57c9b58df427f16cc2941db52c1eb935e2264e8))
* **deps:** update x/net and brotli for reported vulnerabilities ([e0227e0](https://github.com/tomasweigenast/pdfgen/commit/e0227e0e52f0ccbf651d6b4e3e743b43c189804f))
* **document:** do not panic when copying from a nil document, and escape non-UTF-8 bytes in CLI log lines ([671e6c6](https://github.com/tomasweigenast/pdfgen/commit/671e6c6b2f28528b61e1e576d69e6714a3bd4fdb))
* **document:** keep the rendering logger in copies and return errors instead of panicking for zero values ([b67c2d7](https://github.com/tomasweigenast/pdfgen/commit/b67c2d7353becf8f85b96686e88019d7a93f23b8))
* draw cached SVG images with the rendering that draws them ([afa8fb4](https://github.com/tomasweigenast/pdfgen/commit/afa8fb4cf0a6ef1a7472f4f134e76e68d27c693c))
* **draw:** bound the curves of a wavy text decoration ([7eac4b9](https://github.com/tomasweigenast/pdfgen/commit/7eac4b959f4c8346c239892fc9d008c00fe31899))
* **draw:** bound the tiles of a repeated border image ([30dd919](https://github.com/tomasweigenast/pdfgen/commit/30dd919da5c9fb2a2924f074b14bad75dec22aa2))
* **draw:** charge box shadows and dotted sides to the document budget ([084c924](https://github.com/tomasweigenast/pdfgen/commit/084c924a0337c78996287d59fbacf14b69b0e603))
* **draw:** count the arcs of rounded corners in the dots and dashes of a side ([252dc31](https://github.com/tomasweigenast/pdfgen/commit/252dc313fb47e6fb5021f6c4f95539fbe62aaad7))
* **draw:** do not write dash arrays or line widths that are invalid ([00533bf](https://github.com/tomasweigenast/pdfgen/commit/00533bfa44593aaf9881f76aa40ded934f79f88b))
* **draw:** draw dots and dashes finer than a device pixel solid ([0e704f5](https://github.com/tomasweigenast/pdfgen/commit/0e704f59f11e4a5c9a2f6e3a8af4d8eea3d8678d))
* **draw:** draw sides with too many dots or dashes solid ([65183a4](https://github.com/tomasweigenast/pdfgen/commit/65183a4043ca6c3b5ab7ee94bf0a1e3ef0b5fcc8))
* **draw:** end a wavy decoration far from the origin and bound dashed lines ([1f26195](https://github.com/tomasweigenast/pdfgen/commit/1f2619519c8a5518a10f9e7d7fdbeb4dd128578b))
* **draw:** keep non-finite numbers out of the content stream ([b141b7f](https://github.com/tomasweigenast/pdfgen/commit/b141b7f4fd733e9c09a36d8ec08e95ed075fe576))
* **draw:** measure the period of dots and dashes on the page ([38864fb](https://github.com/tomasweigenast/pdfgen/commit/38864fb66486540fefd65f7c56a76757101a21d8))
* **fonts:** bound what a shared font configuration keeps ([0143f3a](https://github.com/tomasweigenast/pdfgen/commit/0143f3a7bd4d521560984bbc2a9f4b1c15b3b833))
* **fonts:** clamp feature values to int range on 32-bit platforms ([d51deff](https://github.com/tomasweigenast/pdfgen/commit/d51deffa55fd5623fd74e68197c5c8cefd7d086b))
* **fonts:** cut table records to the end of the font data ([de5410e](https://github.com/tomasweigenast/pdfgen/commit/de5410ea2165537f9518a879d93f57955a89d411))
* **fonts:** keep system fonts when the font cache directory cannot be written ([d6605f0](https://github.com/tomasweigenast/pdfgen/commit/d6605f0adec30dfc94651243aeed8620f99d0803))
* **fonts:** parse only the requested face of a font collection ([d2bb105](https://github.com/tomasweigenast/pdfgen/commit/d2bb105f4a2bc06e7d70fa615f6cee5f5a20d213))
* **fonts:** refuse font faces whose composite glyphs expand without bound ([c6a97d8](https://github.com/tomasweigenast/pdfgen/commit/c6a97d82870a8fbc4cd7be2c582e28f9c2526e32))
* **fonts:** reject WOFF and WOFF2 streams that inflate past their declared size ([3027dcc](https://github.com/tomasweigenast/pdfgen/commit/3027dcc4e4c9c766db402efd4003ce5a02828d52))
* **fonts:** saturate font-feature-settings values at the 32-bit limit ([14fb787](https://github.com/tomasweigenast/pdfgen/commit/14fb787a1d543295e29da8e34864eb48b50a9014))
* **fonts:** size the CIDSet of code 0xFFFF without overflow ([55c0de3](https://github.com/tomasweigenast/pdfgen/commit/55c0de3123b6f43f9f3a5fd9d54a56f9a6473142))
* harden rendering against malformed and hostile input ([c4454bb](https://github.com/tomasweigenast/pdfgen/commit/c4454bbc9eca1fde7acbc781810f83fa374510cf))
* **html:** check inline SVG names with the rules of the XML parser ([bc56f91](https://github.com/tomasweigenast/pdfgen/commit/bc56f91958f2d85d32cca4333828327212226624))
* **html:** clamp span and colspan to 1000 ([bec3a4f](https://github.com/tomasweigenast/pdfgen/commit/bec3a4f79bcebffe8775794616dc670839213615))
* **html:** fall back to windows-1252 when a hidden replacement label remains ([01c8e91](https://github.com/tomasweigenast/pdfgen/commit/01c8e9176095db4f03548c76cbd25b2482465a00))
* **html:** fill element classes and language while parsing ([7730afc](https://github.com/tomasweigenast/pdfgen/commit/7730afc7d76304ea2f33659ee3d674e9e3e672b2))
* **html:** leave out inline SVG elements whose name is not an XML name ([460b1df](https://github.com/tomasweigenast/pdfgen/commit/460b1dfe8100d20b1bfa08291a383722ba1a3b5c))
* **html:** let a later meta decide after a replacement charset label ([71a2b4f](https://github.com/tomasweigenast/pdfgen/commit/71a2b4fc1ff9db0c2958b377ef5a46241b865711))
* **html:** skip charset labels of the replacement encoding ([b491341](https://github.com/tomasweigenast/pdfgen/commit/b491341ebfb8087461dcd61da0ee26c070de4684))
* **html:** write only namespace-valid names in inline SVG markup ([cb7df88](https://github.com/tomasweigenast/pdfgen/commit/cb7df889bfeb2d185e55dc14a0297f8ebb4f5e74))
* **hyphen:** bound the cache of hyphenation points ([8acd4e6](https://github.com/tomasweigenast/pdfgen/commit/8acd4e6d4073c842526d62cfdefe0ea922cd34cd))
* **hyphen:** keep split points inside words that lowercase longer ([bffc039](https://github.com/tomasweigenast/pdfgen/commit/bffc039c015d4e1797e8f7f3fd4ab833bc780f32))
* **hyphen:** make aliased language codes resolvable ([e30ad7d](https://github.com/tomasweigenast/pdfgen/commit/e30ad7da99e66305242dcc1918ad03b30b029e13))
* **images:** bound the memory of images prepared at the same time ([c4bff5f](https://github.com/tomasweigenast/pdfgen/commit/c4bff5fdaabaf8ebc56a1ebe59df35a3dad0b577))
* **images:** bound the memory that decoding an image can take ([10666d6](https://github.com/tomasweigenast/pdfgen/commit/10666d69658b21b4b1ff92a4ebe5b40192abeddc))
* **images:** bound the stops of repeating gradients once unrolled ([fd173bc](https://github.com/tomasweigenast/pdfgen/commit/fd173bcf36955bdd0f9bd931b4bc3d6d67f9996e))
* **images:** cap the exponent of gradient color hints ([3da2e28](https://github.com/tomasweigenast/pdfgen/commit/3da2e28e8e173b1699878fd8d78b075e7d325d88))
* **images:** count the coefficients of progressive JPEG in the decode limit ([ca6c1ab](https://github.com/tomasweigenast/pdfgen/commit/ca6c1abf38f432f745c0ac112080effdeae309b8))
* **images:** count the periods of repeating linear gradients far from the box ([bbe5bd2](https://github.com/tomasweigenast/pdfgen/commit/bbe5bd29326b2990540bc4635ca86b28371dad5a))
* **images:** keep gradient coordinates finite ([6af25dc](https://github.com/tomasweigenast/pdfgen/commit/6af25dc6c363c3a011aa8e44c974a9b5ea26b0b7))
* **images:** keep hint exponents positive between huge stop positions ([75f7eea](https://github.com/tomasweigenast/pdfgen/commit/75f7eea3a089ad3283d01da762f94ac39bce51eb))
* **images:** keep one SVG image per URL in a shared cache ([edab769](https://github.com/tomasweigenast/pdfgen/commit/edab769ffe5346fe43917b6c7759661f72aa944c))
* **images:** keep the pixels of loaded images compressed until written ([3ae883d](https://github.com/tomasweigenast/pdfgen/commit/3ae883dd7abd88aa5720729d3214374d41b57316))
* **images:** paint linear gradients with an infinite angle to bottom ([875d06a](https://github.com/tomasweigenast/pdfgen/commit/875d06a9d31129cabf14eb64a9edfec26fac8f6a))
* **images:** paint nothing for a corner gradient in an empty box ([537bfee](https://github.com/tomasweigenast/pdfgen/commit/537bfee7feb3032688bdfa14e0a7082162645fd7))
* **images:** read the JPEG frame that the decoder decodes ([f2d69e4](https://github.com/tomasweigenast/pdfgen/commit/f2d69e4189fcadff2512e9f88745b6e782bca0a0))
* **images:** show the first frame of a GIF on its whole screen ([0d080bf](https://github.com/tomasweigenast/pdfgen/commit/0d080bf71d821776776be46c4c3a550b62e86177))
* **images:** write documents whose color glyphs cannot be decoded ([3742d2b](https://github.com/tomasweigenast/pdfgen/commit/3742d2b6d93aa19178858208df4bec26123f7cf6))
* **layout:** allow rounding errors at a page bottom above the page top ([5734d44](https://github.com/tomasweigenast/pdfgen/commit/5734d44055272ad48ed7efdaac792e2c1f721ea9))
* **layout:** bound grid placement work, implicit tracks and repeat() expansion ([ede7ff0](https://github.com/tomasweigenast/pdfgen/commit/ede7ff0fc84329b6e3f9b52acfa2b3ac460e5459))
* **layout:** bound the balancing passes of columns nested in other columns ([8f66733](https://github.com/tomasweigenast/pdfgen/commit/8f66733fa7c30a901e27b6d8a586156f4a839364))
* **layout:** bound the layouts of the footnote area of a page ([cb6833c](https://github.com/tomasweigenast/pdfgen/commit/cb6833cf51607a08948db7de73b9a46595294061))
* **layout:** bound the number of columns of a table grid ([a7e06b9](https://github.com/tomasweigenast/pdfgen/commit/a7e06b9819e51cf4e25bb30649cdeaf11e68db18))
* **layout:** bound the passes that balance columns ([be389f3](https://github.com/tomasweigenast/pdfgen/commit/be389f3ff7fa89828f612b8b03ec5ebb64724627))
* **layout:** bound the repetitions of leader() ([5a68b83](https://github.com/tomasweigenast/pdfgen/commit/5a68b836dd2ef3484c83d6581321f6c63caec9c8))
* **layout:** bound the work of nested flex and grid containers ([49d2e10](https://github.com/tomasweigenast/pdfgen/commit/49d2e1044f5c3ddc42486dda0f34d45708caaaae))
* **layout:** break an avoided break between row groups when nothing else fits ([7084df4](https://github.com/tomasweigenast/pdfgen/commit/7084df44f8dcf7ea6c47be770a8a9fb1f006b044))
* **layout:** clamp paddings that resolve to negative values to zero ([36bfa19](https://github.com/tomasweigenast/pdfgen/commit/36bfa19fc01681c52c5ebd8c9de09f4b51e4074f))
* **layout:** count columns of zero width the same on every platform ([4269a4c](https://github.com/tomasweigenast/pdfgen/commit/4269a4cf89fbdf33fa455a84d6804950881bdec7))
* **layout:** count repeated text and halve the repeated boxes limit ([15ae3ce](https://github.com/tomasweigenast/pdfgen/commit/15ae3ce3a5a277a2de4dee197f30909531174f87))
* **layout:** count the items of nested flex and grid containers in their work limit ([cf917ed](https://github.com/tomasweigenast/pdfgen/commit/cf917ed805240b4585af23eb8fb022127def5d21))
* **layout:** do not exclude content with a broken float that leaves nothing on the page ([64c9cc5](https://github.com/tomasweigenast/pdfgen/commit/64c9cc5ea7a37707bb16d3b96267255f9f557aca))
* **layout:** do not lay the footnote area out again for a footnote that was never placed ([5b2a220](https://github.com/tomasweigenast/pdfgen/commit/5b2a2201186e59e34965d143f3d0e3e48f887316))
* **layout:** fail when pages repeat too many boxes ([31e6f36](https://github.com/tomasweigenast/pdfgen/commit/31e6f362e39f971ff9aa12df1ca73c5db1e0bfd4))
* **layout:** find where to cut a wide inline child in few layouts ([648d4d5](https://github.com/tomasweigenast/pdfgen/commit/648d4d5d7eb2065805394fd9f47c4091117b1fa2))
* **layout:** free the lines of layouts made only to measure ([abb4109](https://github.com/tomasweigenast/pdfgen/commit/abb4109335f44b30e4996d7013418fb202205007))
* **layout:** hold only the cells of a table grid, not a slot per row and column ([3334c0d](https://github.com/tomasweigenast/pdfgen/commit/3334c0d527e5f19e4e47895c459699120cd43e01))
* **layout:** keep an empty table on the blank pages of a table root ([9a0e193](https://github.com/tomasweigenast/pdfgen/commit/9a0e193ed2781bf4c96fc78bb5187a1c13149cd0))
* **layout:** keep at most 32 footnotes on a page ([7e2671a](https://github.com/tomasweigenast/pdfgen/commit/7e2671aaa39d0235f011b600c3c98138ad7c1307))
* **layout:** keep reported footnotes and broken floats when pages are kept ([32ed759](https://github.com/tomasweigenast/pdfgen/commit/32ed75907a49630ca91c78a12b39e47d0c10b736))
* **layout:** lay out multi-column containers nested more than 2 deep as blocks ([ab1d33a](https://github.com/tomasweigenast/pdfgen/commit/ab1d33ad855efcbb08f450e12bb4abf64f1c3715))
* **layout:** lay out nested inline-blocks once per line ([e365bc4](https://github.com/tomasweigenast/pdfgen/commit/e365bc4eedbff02ad65af9cc3a32c43df62ae45e))
* **layout:** lay out the deepest nested flex and grid containers as blocks ([49b92e1](https://github.com/tomasweigenast/pdfgen/commit/49b92e142dd1c21af30fb251bea9a5ff85d6a4c5))
* **layout:** leave out footnotes nested more than 16 levels deep ([a2e4c5c](https://github.com/tomasweigenast/pdfgen/commit/a2e4c5c11ce4a21b0520a2897469686c817772ba))
* **layout:** let tables of contents of thousands of entries keep their leaders ([dff9ae4](https://github.com/tomasweigenast/pdfgen/commit/dff9ae4e4b55a999c6b34a4f3f422105e2192300))
* **layout:** measure a grid item spanning several rows once ([5401b44](https://github.com/tomasweigenast/pdfgen/commit/5401b44ca00b5cd251a264257d8bb841b7b2778f))
* **layout:** place thousands of grid items without dropping the last ones ([1d375d6](https://github.com/tomasweigenast/pdfgen/commit/1d375d6bed6efed8907f643b1579554e2a27adc3))
* **layout:** resume a block from the continuation of a grid laid out as a block ([4c30dc0](https://github.com/tomasweigenast/pdfgen/commit/4c30dc0dbeccd06ef66d8f04963d51f29c62bc6d))
* **layout:** resume a block past its children as a block with nothing left ([297163d](https://github.com/tomasweigenast/pdfgen/commit/297163d6bedc8d1c03d6a97d6aae7d675fa424e3))
* **layout:** resume an inline flex or grid container split by a forced break ([d3f49eb](https://github.com/tomasweigenast/pdfgen/commit/d3f49eb7e4e2a56ef1ea3a0ebfb840868feee2d7))
* **layout:** resume reversed flex containers where the page ended ([e2c5600](https://github.com/tomasweigenast/pdfgen/commit/e2c5600f071efda202093558e7d86865ad955a9e))
* **layout:** scale the nested flex and grid layout limit with the containers ([11721f2](https://github.com/tomasweigenast/pdfgen/commit/11721f220d9cc3551e0a841ecb72d0b6019375b9))
* **layout:** search an overflowing line for a cut once per child ([fba5069](https://github.com/tomasweigenast/pdfgen/commit/fba50694a86153b9c747e66c1493064d92c037c0))
* **layout:** see a stuck layout that goes through several page ends in turn ([3da35d0](https://github.com/tomasweigenast/pdfgen/commit/3da35d0d4a3a478448be419a74db164794d70ed4))
* **layout:** see a stuck layout when the same float is broken again on every page ([19e4c97](https://github.com/tomasweigenast/pdfgen/commit/19e4c9771d2ec014abdb3fbce4dd9f183aa6adb5))
* **layout:** share the footnote area layouts of a page with the stalled pages that follow it ([44ba9f9](https://github.com/tomasweigenast/pdfgen/commit/44ba9f9c1468a5848c97476694b297797a4147dd))
* **layout:** size a flex item with a percentage basis of an indefinite main size by its content ([15602ee](https://github.com/tomasweigenast/pdfgen/commit/15602ee69efdc2f72a6f1c5987bec1cbe659271e))
* **layout:** stop creating columns that do not progress ([7078d7d](https://github.com/tomasweigenast/pdfgen/commit/7078d7db8d164f130ab4c049e0b1cb8e5fe0aa28))
* **layout:** stop documents at 16384 pages ([2efdf56](https://github.com/tomasweigenast/pdfgen/commit/2efdf566b39b2c428cc071ada00550b28eb660cd))
* **layout:** stop laying out lines that do not progress ([8e264b0](https://github.com/tomasweigenast/pdfgen/commit/8e264b0d0663c886e59c5efaf822d546d6369cea))
* **layout:** stop measuring columns that do not progress ([ab722ea](https://github.com/tomasweigenast/pdfgen/commit/ab722ea4425d3dc3cdfd2a7f20bc04df4656aa3c))
* **layout:** stop pages whose broken fixed boxes never progress ([49a53ce](https://github.com/tomasweigenast/pdfgen/commit/49a53ce36e41137cb6e89450bd5f4f1f5e5bc33d))
* **layout:** stop placing footnotes that never fit after the end of the content ([ddf0592](https://github.com/tomasweigenast/pdfgen/commit/ddf0592343c0d1ef914489cf3c0183d1fee0d6ab))
* **layout:** stop repeating page content past its limit instead of failing ([ea56ec7](https://github.com/tomasweigenast/pdfgen/commit/ea56ec78acb54537d198d0cd59b21a573e8cc6df))
* **layout:** work out span percentages in time linear in the spanning cells ([556f161](https://github.com/tomasweigenast/pdfgen/commit/556f1613f5909646609f7365c4ea77439b96c5e8))
* leave closing the readers of the FromReader functions to the caller ([8a1dbee](https://github.com/tomasweigenast/pdfgen/commit/8a1dbeeff3e246630f7d1213be8435f7e1202d5c))
* let renderings share a font configuration ([d6feace](https://github.com/tomasweigenast/pdfgen/commit/d6feace990f58ab1aec1f8a98dd9545ef276fa72))
* **linebreak:** bound tab stops and measure wide lines without overflow ([3f3c0d3](https://github.com/tomasweigenast/pdfgen/commit/3f3c0d373ad54b78e25bb9fdb7e58274751babc1))
* **linebreak:** bound the search for hyphenation points ([cb9dcbc](https://github.com/tomasweigenast/pdfgen/commit/cb9dcbc6c613212381f3d2d90b5623dcc9dd5122))
* **linebreak:** clamp letter-spacing and word-spacing to finite values ([00d3657](https://github.com/tomasweigenast/pdfgen/commit/00d365767dd0d9b4a2cac449e2edfb96b15c8793))
* **linebreak:** do not count the padding of a lone space in its length ([5c7aeee](https://github.com/tomasweigenast/pdfgen/commit/5c7aeee1bb6c219d784b490057d8592ea01c9b82))
* **linebreak:** give line offsets in the bytes of text that is not UTF-8 ([25b16f1](https://github.com/tomasweigenast/pdfgen/commit/25b16f1c0531f89a7c7ccd4ebee4e24ea0bc9f66))
* **linebreak:** lay out the whole text again when a narrow draft fits ([77dca94](https://github.com/tomasweigenast/pdfgen/commit/77dca947ae6fdf13516c10aa453115d53ddcb4dd))
* **linebreak:** measure tab runs that have no font face ([c39c431](https://github.com/tomasweigenast/pdfgen/commit/c39c4316f8bdbd0b031410944957d87adc90c42f))
* **logging:** escape line breaks and control characters in written entries ([7f5c1fa](https://github.com/tomasweigenast/pdfgen/commit/7f5c1fa1d6eb1ca6d23605b99f383b13436aac85))
* **matrix:** report no inverse for matrices that overflow ([5e026de](https://github.com/tomasweigenast/pdfgen/commit/5e026de3c1a9d9b12e69f1e686d80287c2b10b78))
* **metadata:** keep the XMP packet well-formed for control characters and carriage returns ([c9dde60](https://github.com/tomasweigenast/pdfgen/commit/c9dde607f6d50aecca4f552ee8063597a31f9043))
* **metadata:** reject XMP metadata files larger than 64 MiB ([5a96749](https://github.com/tomasweigenast/pdfgen/commit/5a96749fbdf42bf981d2ecdcb273512a8eaf48ab))
* **pdf:** do not draw the face of a tab run that has none ([17ba0a4](https://github.com/tomasweigenast/pdfgen/commit/17ba0a447e477a83a31440486e1f854a725688a5))
* **pdf:** open page attachment links with the fetcher of the rendering ([4dd2888](https://github.com/tomasweigenast/pdfgen/commit/4dd28885acb82d0c6eec889b5de1aefc2e03ec2c))
* **pdf:** release the font configurations when writing a document panics ([02aa9f7](https://github.com/tomasweigenast/pdfgen/commit/02aa9f7159c593f55027f971194439e84873e5dc))
* **stream:** escape marked-content tags and ignore unmatched state restores ([72661ba](https://github.com/tomasweigenast/pdfgen/commit/72661ba0ca5afb4bc8fde15adc15b5585edb1e30))
* **stream:** keep panics of parallel image preparation on the caller ([2a3cc5f](https://github.com/tomasweigenast/pdfgen/commit/2a3cc5fb868d3ec1793d0f0eb93d4f87303e0b03))
* **subset:** bound the expansion of TrueType composite glyphs ([070a620](https://github.com/tomasweigenast/pdfgen/commit/070a620924d95fc9d29b3d8447811e3beeb98eda))
* **subset:** interpolate each HVAR delta set once ([0e23403](https://github.com/tomasweigenast/pdfgen/commit/0e234036a905a114c129f0088de6fd0399122780))
* **subset:** read glyphs whose offsets fall outside the glyf table as missing ([9e26b99](https://github.com/tomasweigenast/pdfgen/commit/9e26b994055df00ab80aded554d29d4fc6818bdc))
* **subset:** reject CFF DICTs with an unterminated real number ([feab3a9](https://github.com/tomasweigenast/pdfgen/commit/feab3a9d5fb4f22d4db9fb6ca01eaddd7d5e3fcf))
* **subset:** reject CFF tables whose Top DICT cannot be rewritten ([91ce656](https://github.com/tomasweigenast/pdfgen/commit/91ce656319f8d726a383ef5d649a7c0f2629a5ec))
* **svg:** bound the nesting of SVG images drawn by SVG images ([2ef73de](https://github.com/tomasweigenast/pdfgen/commit/2ef73dedb6979da1d8088d0a43652dbaa20d988b))
* **svg:** bound the vector images and color glyphs drawn per document ([71e1f13](https://github.com/tomasweigenast/pdfgen/commit/71e1f131efaaeebc33dab6dce9435b432ea7970e))
* **svg:** cap the length of a dash array ([d897081](https://github.com/tomasweigenast/pdfgen/commit/d8970816dbceb55b353b05a46899088feacdba3b))
* **svg:** compute path bounding boxes in linear time ([af8d7bb](https://github.com/tomasweigenast/pdfgen/commit/af8d7bb3b03a889dc26d1931349cdb7f0cb6c893))
* **svg:** count filter primitives in the drawing budget ([208c1aa](https://github.com/tomasweigenast/pdfgen/commit/208c1aa1afe2f52975f4af2d8a1e9243b1b6770e))
* **svg:** count gradient stops in the drawing budget ([1db00ff](https://github.com/tomasweigenast/pdfgen/commit/1db00ff9d485f20d1877a87f5b7c7e68ae91b824))
* **svg:** count the work of a node in the drawing budget ([82a86ab](https://github.com/tomasweigenast/pdfgen/commit/82a86abfbbbbe42d54ec3211a6501b7b42e5f534))
* **svg:** draw a cached image the same way every time ([d70202b](https://github.com/tomasweigenast/pdfgen/commit/d70202bfc960660e26f3d539bd616608d65951f6))
* **svg:** draw symbols only where use elements reference them ([13ee54f](https://github.com/tomasweigenast/pdfgen/commit/13ee54f71df7a73e70ef69ac0f3c73d6eb287731))
* **svg:** drop the copies drawn by use elements once drawn ([2082239](https://github.com/tomasweigenast/pdfgen/commit/2082239dc2ac905366487f5fdce8fd4338c8c762))
* **svg:** fail a repeated radial gradient whose inner circle exceeds its outer one ([7963997](https://github.com/tomasweigenast/pdfgen/commit/79639971b7dd22c57a2fafe83ad667b59e64a3c7))
* **svg:** find the elements of an id in memory linear in the document ([331bd14](https://github.com/tomasweigenast/pdfgen/commit/331bd1489442642cd3190c8690a12233ef0ee6bb))
* **svg:** give the drawing state back once an SVG image is drawn ([af46b15](https://github.com/tomasweigenast/pdfgen/commit/af46b15d40a29303f193f89394eecb1c354b116d))
* **svg:** leave the content balanced when a text stops being drawn midway ([e0e51a5](https://github.com/tomasweigenast/pdfgen/commit/e0e51a561b49b760819a777424f9a01f4cf3eab8))
* **svg:** refuse misplaced markup declarations ([e27d4c6](https://github.com/tomasweigenast/pdfgen/commit/e27d4c6de727e562012812c34b2c954556274c19))
* **svg:** restore the graphics state when an SVG image fails to draw ([a995b87](https://github.com/tomasweigenast/pdfgen/commit/a995b876e14a2b5f354156ab52ef81c1b01b0041))
* **svg:** stop the rendering for a fatal fetch error of a nested image ([8759720](https://github.com/tomasweigenast/pdfgen/commit/8759720b46296dc0b0099a041a1808a526105623))
* **text:** hyphenate a line without reading the rest of the paragraph ([455f0a2](https://github.com/tomasweigenast/pdfgen/commit/455f0a24009745d162c6fa71e47323073c89d1ce))
* **text:** lay out a draft of the line for text without spaces too ([bee6e5c](https://github.com/tomasweigenast/pdfgen/commit/bee6e5cf68bf0997194e793a80b6d69726914635))
* **text:** lengthen line drafts instead of laying out long paragraphs whole ([e55c074](https://github.com/tomasweigenast/pdfgen/commit/e55c074c8ce04bdea2b09427ceb3c946a5f21fc3))
* **text:** read text only up to the character after a line break ([ca50da7](https://github.com/tomasweigenast/pdfgen/commit/ca50da791d9d1f0a6d6cb0230f220c38dae6fc6a))
* **text:** report fonts that crash the table parser as malformed ([832b6fe](https://github.com/tomasweigenast/pdfgen/commit/832b6fe62cd2610cab8109e7f3f7fea60e3d90c9))
* **urls:** bound file URLs that name devices or pipes ([c5f3ef0](https://github.com/tomasweigenast/pdfgen/commit/c5f3ef09d97133aa8ad2305a8614fe23ae50bad1))
* **urls:** bound HTTP response bodies without a content coding ([0d31bc3](https://github.com/tomasweigenast/pdfgen/commit/0d31bc32647fb4e99347faf1ecf3c66db85dcf57))
* **urls:** count only time inside Read toward the body timeout and block IPv4 embedded in IPv6 ([5198f05](https://github.com/tomasweigenast/pdfgen/commit/5198f05396c2c237682c1dd8cc05dcbf6cdafb4d))
* **urls:** time out stalled response bodies and cap gzip expansion ([8c89395](https://github.com/tomasweigenast/pdfgen/commit/8c893953776792a6e0a24c4b6e655bb51f96adfd))
* **wordbreak:** never break before a mark that follows a suffix ([ef546a8](https://github.com/tomasweigenast/pdfgen/commit/ef546a813388d4f5c5d3396c2a81480ee0899e26))
* **writer:** escape carriage returns in literal strings ([2f0174e](https://github.com/tomasweigenast/pdfgen/commit/2f0174e57dac1b1a4eca5efd9b8650f937ac2e7a))
* **writer:** reject malformed versions and offsets a classic xref cannot hold ([898a15d](https://github.com/tomasweigenast/pdfgen/commit/898a15d76303bb926576895e779db569cfc2994a))
* **writer:** write NaN and infinity as numbers ([643b3ba](https://github.com/tomasweigenast/pdfgen/commit/643b3ba43297512908d4d0c323a04d5fd58a328a))


### Performance Improvements

* **boxes:** merge consecutive text nodes in linear time ([dfc83ec](https://github.com/tomasweigenast/pdfgen/commit/dfc83ecb826543be8dd425c226cc66be6c3b509c))
* **css:** share the styles of the pages that match the same [@page](https://github.com/page) rules ([5d63a8c](https://github.com/tomasweigenast/pdfgen/commit/5d63a8c345b667c74f8fab54a54fc542262801ec))
* **html:** check ASCII inline SVG names without an XML decoder ([2d5551a](https://github.com/tomasweigenast/pdfgen/commit/2d5551a277eec73ff2ccf0d1c6b047417961f091))
* **html:** deduplicate meta keywords in linear time ([8ca6acb](https://github.com/tomasweigenast/pdfgen/commit/8ca6acbeea3581a9569394522be4a57cfe850c92))
* **images:** compress image samples without a filtered copy ([2d30596](https://github.com/tomasweigenast/pdfgen/commit/2d30596db33c1e3a607a8302e8a5d6812d48f429))
* **layout:** add the implicit tracks before a grid in one step ([6b17462](https://github.com/tomasweigenast/pdfgen/commit/6b17462f8133011a13721229a3b733175c1605fd))
* **layout:** measure the content of nested floats once per layout pass ([aa83ab6](https://github.com/tomasweigenast/pdfgen/commit/aa83ab6e3e70c10c241abf92be38b4e4de9a73b9))
* **layout:** measure the content of nested inline-blocks once per pass ([c2d5c0b](https://github.com/tomasweigenast/pdfgen/commit/c2d5c0ba926b7ccfab946449c4eaa99ef07c5b53))
* **linebreak:** lay out only the start of long words broken anywhere ([0bd7156](https://github.com/tomasweigenast/pdfgen/commit/0bd715605a8e04dac8f4928fdc252c0ebbca6bc8))
* **svg:** join text split by comments and CDATA sections in linear time ([9eef830](https://github.com/tomasweigenast/pdfgen/commit/9eef830f848e659f7620be324e77246123b84239))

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
