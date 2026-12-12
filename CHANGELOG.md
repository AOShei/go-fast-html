# Changelog

## Unreleased

- **Markdown: a reference link inside raw HTML whose content is read as text has its destination and title in that text** (README, Markdown): inside a `<textarea>`, `<script>`, `<style>`, `<title>` or the like left open before it, the HTML a Markdown text becomes held the one-byte mark that stands for a reference's destination or title (`md.HTML.Values`), and that text read `-` where the HTML written in full has them. The parser writes each value into such text as it reads it (`lexer.Given`), escaped as an attribute value is written, or decoded in RCDATA, and takes its bytes from the text budget: the HTML stays linear in the Markdown, and where the budget runs out the page ends there with `limit.exceeded`. Decided by Andrew, 2026-12-12. Tests: `TestMarkdownReferenceInRawText` (the Markdown reads as its HTML written in full, nine kinds of raw text), `TestMarkdownReferenceInRawTextBudget` (each failing before); `TestMarkdownReferencesLinear` (HTML bytes per Markdown byte) is unchanged.

- **HTML: past `Extractor.MaxDepth`, the text of table cells, captions and `select` options is kept** (README, Warnings). An element at the depth limit keeps nothing inside, and what it holds is placed after it; in a table, that text and those elements stood beside a cell, a caption or a row, where the table's reader looked only for rows and cells, and in a `select`, beside an option, where only options were read: the text was left out, though `limit.exceeded` said that it was all there. It is now the text of the cell, caption or option before it (or, with none, read after the table), and a cell beside a row at the limit is a cell of that row. Test: `TestDepthLimitKeepsText` (eight levels of 49 kinds of nesting at every depth limit from 3 to 35, each word once; failing before for table cells, captions and options), `TestDepthLimitTableParts` (a caption's and a cell's text stays theirs; failing before).
- **HTML: an element inside others that already give its text its style opens no span of its own** (README, How HTML maps): `<b>a<b>b</b>c</b>` is one bold span, where it was two, and a page that nests the same styles deep gives one span, not one an element, for each piece of text. **A span takes `CellCost` from the text budget**, as a table cell does, so that a page's spans are bounded with its text (README, Limits). Tests: `TestNestedStyleOneSpan`, `TestSpansCostText` (failing before).
- Against the branch before (the three entries above), JSON with spans and Markdown, by hash: 43 of the 10,313 development files (CDA documents, feeds, MHTML pages, legal XML, XLIFF), 17 of the 3,414 held out, 162 of the 9,835 crawled pages, 0 missing; in every one only spans changed, none of the text, locations or blocks, and no Markdown. Development: 29,925 spans became 17,492, each style, link and anchor over the same text. Crawl: 53,663 became 50,222, over the same text but for the white space between two spans of one style in 5 pages, which spans next to each other now take in or leave out. The other two changes alter no corpus file's output: no file meets the depth limit, and the Markdown files with reference links read the same.
- **Markdown: the HTML a Markdown text becomes grows with the text: a link or an image by reference takes its destination and title from its definition, which the HTML holds once** (README, Markdown). They were written in full at every use, so a definition of a few kilobytes used a few thousand times made HTML a hundred times the size of the Markdown and more, up to the decode limit, which then cut the document off. The renderer writes one byte where the value goes and gives the value apart; the walker reads it there. Inside an element whose content HTML reads as text, the values are written into the text (the entry above). Tests: `TestMarkdownReferencesLinear` (HTML bytes for each byte of Markdown, measured in-process, at most 16; 100 to 250 before), `TestMarkdownReferenceValues` (a reference reads as the same link written inline), `TestRender` (with the values written in), `FuzzMarkdown` (each value at its mark) and `TestAmplification`, whose Markdown reference cases (an address of 1 MiB used 1601 times) met the decode limit and now read every use under a link span to the address with no limit met, or, under the text limit, are cut where the spans' addresses, one a paragraph, reach it.

- **Markdown: images, link and image titles and inline raw HTML record their own location** (README, Markdown). The HTML a paragraph, a heading or a table row was rendered to mapped, all of it, to the start of its Markdown block, so that a block made from inside one had that start and no length: an image (`![alt](src)`, `![alt][ref]`) and a title's note had no `Loc`, and an element of inline raw HTML (`<span title="...">`, `<img>`) none or its paragraph's. Now the inline content of paragraphs, headings and table cells maps to the source as it is written, through block quotes, lazy lines, tabs, task-list markers and the link reference definitions taken from a paragraph: an image is its exact bytes, a title the text between its quotes (in the reference definition, for a reference's), inline raw HTML its bytes line by line; the blocks themselves keep their locations. The HTML is unchanged. Tests: `TestMarkdownInlineLocations` (each case failing before), `FuzzMarkdown` (now also checks that the map is in order and in the source).
- **HTML: the label of a submit, button or reset input and the alt text of an image input record their element's location**: a paragraph made of nothing else had none. Test: `TestInputValueLocations` (failing before).
- **MHTML: quoted-printable is decoded with its line breaks as the file writes them**, as a decoder of the standard gives it (Go's `mime/quotedprintable`), so that `Loc` offsets into the page find the cited bytes there (README, MHTML). go-fast-core's `rfc822.QuotedPrintable` makes each CRLF a line feed, so every offset after the first line break of a page was short by one byte a line. Tests: `TestMHTMLQuotedPrintableLocations` (failing before), `TestQuotedPrintableLineBreaks` (the same output as `mime/quotedprintable`).
- **HTML: carriage return and form feed are white space wherever text is tested for being only white space**, as HTML has them (with space, tab and line feed): text of nothing but CR LF line ends and indentation was taken for text, so that a block's `Loc.PageLabel` was that of the line end before its first text, not of the text, and a stored script of nothing but such white space was kept. Pages with CRLF line ends, and so MHTML pages now that their line breaks are kept, read as with LF. Test: `TestCRLFBlankText` (failing before).
- **HTML: a label (`aria-label`, `title`, ...) that repeats its element's text gives no note however the page lays that text out**: the element's text was compared only while its bytes, white space as written, stayed under a few times the label's length, so that the indentation and line ends of an SVG logo with its `<title>`, or a CR before each LF, made the same text a note of its own. White space now counts once a run (the work stays bounded). The same reading decides whether a link to a `javascript:` address has text: one holding only white space and images has its code stored, as the README says, where long indentation had made it a link with text. Against the branch before, by hash: 1 development file (the MHTML page above), 0 held out, 282 of the 9,835 crawled pages (2,506 notes that repeated their element's text left out, 281 such addresses stored as code). Test: `TestAttrNoteRepeatsLaidOutText` (failing before).
- Against the branch before (the five entries above), JSON with spans and Markdown, by hash, 0 missing: 31 of the 10,313 development files, 13 of the 3,414 held out, 346 of the 9,835 crawled pages. Development, locations only: 7 Markdown files (33 blocks: images, titles, raw HTML, table cells) and 24 MHTML pages (their offsets, one more byte a line). Crawl: 64 pages whose input labels have their element's location, and 282 the white-space reading changes, as above.

- **EPUB: the package document, the NCX, the navigation document, `container.xml` and `encryption.xml` are decoded in the encoding their byte order mark or XML declaration names, and a byte not valid in it no longer ends their reading** (README, EPUB, Container). They were read as UTF-8 whatever they declared, and `encoding/xml` stopped at the first byte sequence not valid in UTF-8 or character XML does not allow, without a warning: a UTF-16 package document gave no chapters, an ISO-8859-1 one lost its accented letters or its manifest, and a stray windows-1252 byte in a description or an NCX title left out the rest of the manifest, the spine or the table of contents. Now each is decoded (byte order mark, UTF-16 by its first character, the declaration's encoding, else UTF-8), what is not valid in the encoding or in XML is read as U+FFFD, and the document carries `input.repaired` (warning) naming the member and the counts. A member that still cannot be read to its end is used up to the damage, with `input.stream_damaged` (warning). Tests: `TestEPUBPackageEncodings`, `TestEPUBNCXEncodings`, `internal/xmldecl` (each failing before), and `TestEncryptionUnread`, whose case of `encryption.xml` that is not XML now breaks its XML structure, since a control character in it is read as U+FFFD and the members it lists are read (checked).
- **XHTML: the encoding an XML declaration names is used** (README, Encoding): the `xhtml` format, an EPUB's chapters and an MHTML file's XHTML parts read `<?xml version="1.0" encoding="windows-1251"?>` after a byte order mark and `Extractor.Charset` and before `<meta>` and the bytes, as XML has it. The declaration was not looked at: such a file without a `<meta>` was refused as of no certain encoding (`ErrEncodingUnknown`), or read in an encoding recognised from its bytes with a `text.encoding_detected` that said it declares none. A label not decoded here is read as windows-1252 with `html.charset_unsupported`, as a `<meta>` declaration's is. HTML is not XML, and its XML declaration is still not looked at. Test: `TestXHTMLDeclaredEncoding` (failing before).
- **EPUB: a chapter's `Part.Name` is its first entry in the table of contents, else its `<title>`**, as the README says; the `<title>` came first. The warning that a `<title>` over 64 KiB was cut as the chapter's name is given only when it is the name. Test: `TestEPUB` (the chapter's name is now its entry, `One`, not its title, `Ch 1`).
- Against main (the three entries above), JSON with spans and Markdown, by hash, 0 missing: 7 of the 10,313 development files, all EPUBs, whose 12 chapter names are now their table-of-contents entries; 5 of the 3,414 held out; none of the 9,835 crawled pages; no Markdown. No development file declares an encoding these members or pages did not read before.

- **The tree builder follows the standard in seven more places the html5lib tests found, which changes the text of some pages and documents: the browser's text in each case, as a reference HTML5 parser gives it** (README, Tree). Each fix moves its html5lib tests out of `internal/dom/testdata/html5lib-known.txt`: 445 trees differ in more than the checked codes, where 530 did.
  - The end tag of a block (`div`, `ul`, `ol`, `blockquote`, `address`, `center`, `section`, `button` and the others of the standard's list, and `applet`, `marquee`, `object`) closes everything open inside it, as the standard's implied end tags do; it closed only the formatting elements, so `<div><p>a</div>b` kept `b` in the paragraph, and `</ul>` left an open `li` or `p` around what followed, which nested the next list a level deeper.
  - `</p>` with no paragraph open is an empty paragraph, a break between what comes before and after it, as browsers show it; it was ignored, which ran two paragraphs' text together. Before the body begins it is still ignored.
  - The form element pointer: a `form` inside a form is ignored, a `form` in a table is an empty element there, and `</form>` closes only the form.
  - In a `select`, a `select`, `input` or `textarea` closes it, an `option` or `optgroup` closes the one before it as the standard's implied end tags do, and `hr` closes an open `option` or `optgroup`; a table tag closes a `select` in a table. A column group holds only columns: other content closes it, and a `col` outside one is in one the table implies.
  - White space before the head and the body begin (where only the DOCTYPE, comments and an `html` tag came before) is not text of the document: the first block of a document that begins with white space before its first element (an XML document read as HTML, after `<?xml ...?>`) is located from its text, not from that white space.
  - Formatting elements are equal, for the Noah's Ark clause (at most three equal ones are reopened), when they have the same name and attributes, in any order; their attributes were compared with where they stand in the source, so none were equal and up to 64 were reopened: an element repeated after every block (`<code .../>` in a CDA document) gave the same span many times over, and could raise `limit.exceeded`.
  - A comment still open at the end of the input leaves out the dashes (and `!`) that began its end (`<!--x--` is the comment `x`), in the lexer.
  - Tests: `TestTreeStandard` (cases from the html5lib tests, each failing without its fix but one that checks that `</p>` before the body is still ignored), `TestTokens` (the comment, failing without it).
  - Against the branch before (the spec tests above), JSON with spans, by hash; every file of the shared corpus (10,313 development, 3,414 held out, 0 missing) and the benchmark's 9,835 crawled pages. Each fix measured alone:

    | Fix | Development | Held out | Crawl |
    |---|---|---|---|
    | Block end tags | 69 (33 text, 36 locations only) | 18 (8 text, 10 locations only) | 507 (256 text) |
    | `</p>` with no paragraph | 95 (35 text, 57 locations only, 3 spans) | 29 (9 text, 18 locations only, 2 spans) | 87 (7 text) |
    | Form element pointer | 1 (text) | 0 | 17 (2 text) |
    | `select`, column groups | 0 | 0 | 2 (1 text) |
    | White space before the head | 2,884 (locations only) | 952 (locations only) | 1 (locations only) |
    | Noah's Ark | 13 (spans; 2 also no longer `limit.exceeded`) | 6 (spans) | 0 |
    | Comment at the end | 0 | 0 | 1 (a stored comment) |
    | All together | 3,010 | 986 | 602 |

    Of the 3,010 development files that change, 3,005 are XML documents that are read as HTML (DILA, XLIFF, NewsML, invoices, BOAMP, PubMed and others; flat ODF), 1 is an email, and 4 are HTML pages: tika-big-preamble.html (text), tika-boilerplate-whitespace.html, un-about-ar.html and un-about-en.html (locations only).
  - Each file whose text changed was also parsed by a reference HTML5 parser (golang.org/x/net/html, outside this module), its tree written back with every element explicit and read by this library, and the text compared, line by line, with the text before and after the fix:

    | Fix | Files whose text changed | After closer to the reference | Equal to it | Before closer | As close |
    |---|---|---|---|---|---|
    | Block end tags, crawl | 256 | 256 | 222 | 0 | 0 |
    | Block end tags, development | 33 | 32 | 32 | 0 | 1 |
    | Block end tags, held out | 8 | 8 | 8 | 0 | 0 |
    | `</p>`, crawl | 7 | 7 | 7 | 0 | 0 |
    | `</p>`, development | 35 | 35 | 33 | 0 | 0 |
    | `</p>`, held out | 9 | 9 | 9 | 0 | 0 |
    | Form element pointer, crawl and development | 3 | 3 | 3 | 0 | 0 |
    | `select`, column groups, crawl | 1 | 0 | 0 | 0 | 1 |

- **The Markdown reader is tested on the GFM spec's own examples, and the tree builder on the html5lib tree-construction tests** (README, Markdown and Tree). The spec data is not in the repository: `testdata/spec-data.tsv` lists each file with its address at a fixed commit, its SHA-256 and its licence (the CommonMark spec 0.31.2 and cmark-gfm's GFM spec, CC-BY-SA 4.0; the html5lib tree-construction tests as the web-platform-tests repository now keeps them, BSD 3-Clause), and `testdata/fetch-spec-data.sh` fetches them and checks each hash; the tests are skipped without the data, and a new CI job, `spec`, fetches it and runs them (`ci-ok` waits for it). `TestCommonMarkSpec` also reads the spec from there now (`$GOFASTHTML_COMMONMARK_SPEC` still overrides it).
  - `TestGFMSpec`: 685 of the 702 examples pass, each run with the extensions it names. Each of the 17 others is listed with the reason, checked where the test can: 9 emphasis examples CommonMark changed after 0.29 (the test checks each against CommonMark 0.31.2's HTML), table alignment (2), the footnotes' markup (3, compared after rewriting cmark-gfm's markup in this library's), the disallowed-raw-HTML filter (2, compared after applying it), and cmark-gfm's `mailto:` and `xmpp:` autolinks, which the spec does not describe.
  - `TestHTML5Lib`: of the 1,973 tests, 121 trees are equal as they stand. Those that differ only where the builder makes no `html`, `head`, `body` or `tbody` the source has no tag for, keeps no DOCTYPE and keeps line ends as written are compared without these, and must then be equal. The others are listed by test in `internal/dom/testdata/html5lib-known.txt`, with a code that says why; the test fails when a listed tree no longer differs or one not listed does. On the main branch before this, 590 trees differed in more than these; now 530.
- **What the spec tests found, fixed where the output of the shared corpus does not change:**
  - Markdown: a GFM table can begin inside a paragraph, with no blank line before it (`text` then `| a |` and `| - |` made one paragraph; now a paragraph and a table, each traced to its own lines); bare `ftp://` addresses and bare email addresses (`user@example.com`, linked as `mailto:`) are extended autolinks, as GFM has them (the README listed email autolinks as not read); `![^1]` is `!` and a reference to footnote 1, not an image (the footnote was not referred to there).
  - Tree: in a `ruby`, an `rb`, `rt`, `rtc` or `rp` closes the base or annotation before it; text moved in front of a table goes inside the formatting elements a block closed, reopened there; an `input` stays in a table only when its `type` is `hidden` exactly, with no space around it; SVG and MathML in a table are moved in front of it; an integration point inside a table does not hide the table from a `td` or `tr` after it; `mglyph` and `malignmark` in a MathML text element stay MathML; `</br>` in SVG or MathML ends it and is a line break; `basefont` and `bgsound` reopen no formatting element.
  - Tests: `TestTreeStandard` (each case an html5lib test or one after it, each failing without its fix), and in `internal/md` `TestSourceMapTableAfterParagraph` and new cases of `TestGFM`, each failing without its fix but one that checks that an address in code, a link's text and an angle-bracket autolink is not linked again.
  - Over every file of the shared corpus (10,313 development, 3,414 held out, 0 missing) and the benchmark's 9,835 crawled pages, JSON with spans against the main branch: every file byte for byte the same (the held-out files by hash).
- **Pins go-fast-core v0.7.1 (from v0.7.0); the output is unchanged.** v0.7.1 changes only the XML scanner (`xmlscan`, a new option `DeepNames`), which this library does not use.
  - Over every file of the shared corpus, those this library does not read too (10,313 dev files, 3,414 held-out), the command's JSON against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash).
- **Pins go-fast-core v0.7.0 (from v0.6.6): reading allocates a little less, and the output is unchanged.** v0.7.0 makes `Location.Chars` and `CharsLength` `uint32`, not `int64`, so that a `Block` is 248 bytes again, not 256: an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class, so from 256 bytes every array of a `[]Block` grown by append from 3 blocks up took the next size class (go-fast-core: 10 to 20 percent more bytes for such arrays). This library does not name the two fields; the JSON and schema 0.4 are unchanged. Measured with one worker, the collector held off, each file's least of 15 readings (5 rounds of 3; a round of 3 alone varied by up to a few percent from one run to the next), in MB of 10^6 bytes: over the shared corpus's 419 development files this library reads (HTML, MHTML, EPUB, Markdown, JSON, YAML, subtitles), 179.84 MB allocated where it was 180.65 (0.4% less; 268 files less, 14 more), and one allocation more. Over those files of the shared corpus (419 development, 143 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **Pins go-fast-core v0.6.6 (from v0.6.5): reading allocates a little less, and the output is unchanged.** v0.6.6 declares the fields of `Block`, `Span` and `Part` in the order that leaves the least padding: a `Block` takes 256 bytes where it took 264, a `Span` 56 where it took 64, and a `Part` 112 where it took 120; go-fast-core measured 0.30 percent fewer bytes allocated over the shared corpus's HTML, Markdown, JSON, YAML and EPUB development files (279). core's `AppendJSON` and `JSONWriter`, which the command writes with, write the keys in the order of the schema as before; `encoding/json` on a document now gives the same keys and values in another order. `TestCorpusIdentity` now hashes the JSON that `AppendJSON` writes, with HTML characters escaped and a newline at the end, the bytes `json.Encoder` gave before, so a list written before still compares. v0.6.6 also adds the stored kind `master`, which this library does not give. Over the shared corpus's files this library reads (419 development, 143 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **HTML and JavaScript in the `data:` address of a frame, embed or object are read.** An `iframe` or `frame` (`src`), `embed` (`src`) or `object` (`data`) whose `data:` address holds a document of media type `text/html` or `application/xhtml+xml` was counted in `input.unread_content` (`1 frame in a data: address`) and not read. The document is now decoded and read as an `iframe srcdoc` document is: its blocks come where the element stands (after any srcdoc document, before the element's fallback content), located at the attribute's value in the page with the element's `id` as `Loc.Anchor`; what the element declares (`hidden`, inline `display:none`) is added to all of it; its `title`, `meta` and `lang` are not the page's; its scripts go to the stored part; `application/xhtml+xml` is parsed as XHTML. It nests: a `data:` or srcdoc document inside one is read the same way, located at the page's outermost such element, its elements counted from the element's depth against `Extractor.MaxDepth`; one at the limit is not read, with `limit.exceeded` (`1 HTML document in a data: address of a frame, embed or object is nested at the depth limit and was not read`). JavaScript (a JavaScript media type) in such an address is stored as a script in a `data:` address is, `Attrs["name"]` the attribute's name, `Loc` its value, and counted as a script in `input.active_content`. Any other media type (an image, Flash, plain text), or an address with no comma, is counted in `input.unread_content` as before.
- **The text of a `data:` address is decoded in its encoding, bounded, and its faults are flagged.** This applies to a frame's HTML or JavaScript and to a script's `data:` address alike. The data is base64 (white space skipped, the padding at its end optional, as the URL standard's forgiving base64 reads it) or percent-encoded. It is read in the encoding a byte order mark, else the `charset` parameter, names; else, for HTML, as a page is (a `<meta>` declaration, then the bytes), and for code as text is (UTF-8, or the encoding recognised from the bytes). Each of these raises a warning on the part, as for a page: a `charset` parameter naming an encoding not decoded (ignored) or a `<meta>` declaration naming one (read as windows-1252), `html.charset_unsupported`; an encoding recognised from the bytes, `text.encoding_detected`; bytes not valid in the encoding, `text.unmapped_glyphs`. Before, a script's text was read with no such warning. **Malformed encoding is read past and flagged with `input.repaired` (warning)**, never silently: base64 with a character outside its alphabet, padding out of place or a length base64 cannot have is read leaving out what is not base64 (before, the script was not read and was counted in `input.unread_content`); a `%` not followed by two hexadecimal digits is kept as written (before, the script was not read). **The text counts against the decode budget** (`Limits.MaxDecodedBytes`) as decoded text, and is cut there with `limit.exceeded` (`3 data: addresses read as text (HTML documents, code) were cut there; the rest of each was not read`); only as much data is decoded as the budget left can hold (four bytes for each byte left, and 64). Before, a script's `data:` address over the budget was not read and was counted in `input.unread_content` only.
- **A relative address in a `data:` document is not resolved in the EPUB or MHTML file the page is in.** A `data:` address is opaque and gives the document in it no base address (unlike a srcdoc document, which takes its parent's), so a relative address there names nothing, though the archive may hold a member or part of that name that the document never referred to. Such an address (an image's, a link's, any other resource's, also in a srcdoc document inside the `data:` document) is kept as written: an image has it as its ID and no data, a link is written as in the file, not with a member's path; and it is counted in `input.external_reference`, as in a page alone. An absolute address, a fragment alone (`#id`, the document itself, read in the page), and an address the `data:` document's own absolute `<base href>` resolves are resolved as on the page. `TestDataFrameNoBase` (an MHTML page with a `data:` iframe whose `img src="x.png"` while the file holds `x.png`, and an EPUB chapter with one that links to and shows members), failing without this.
- **Code in an attribute of an `iframe srcdoc` document is located at the iframe.** An event handler (`<p onclick=go()>` in a srcdoc), a `javascript:` address or a script's `data:` address inside a srcdoc document was given `Loc` the attribute's offsets in the srcdoc document, read as offsets in the page (`offset 11, length 4` for a srcdoc iframe at byte 22), and so were attribute notes; they are now located at the iframe, as the srcdoc document's text is.
- `TestDataFrames` (each element kind, base64 and percent encoded, JavaScript, an image left unread), `TestDataFrameCharset`, `TestDataFrameMalformed`, `TestDataFrameNested` (in each other, in and around srcdoc documents, the depth limit), `TestDataFrameBudget` (decode and text budgets), `TestSrcdocAttributeLoc`, each failing on v0.16.0, and `TestDataBytes` in `internal/blocks` (decoding and its bound); `FuzzExtract` has a seed with nested `data:` frames. `TestScriptCounting` now also checks that `!!!` in a script's base64 address is flagged as `input.repaired`, and a script `data:` address with no comma takes its place as the one counted as unread; `TestActiveContentCode` no longer counts its `data:text/html` iframe as unread. Over the 562 files of the shared corpus this library reads (419 development, 143 held out), output is byte for byte the same as v0.16.0's (JSON by default and with `-spans -images data`, Markdown with `-stored`), so none of them has an HTML or JavaScript `data:` address in a frame, embed or object, nor an attribute holding code in a srcdoc document.
- **A pair of a YAML flow sequence written `?` alone is located after the `?`.** In `[a, ? , b]` the `?` item is a one-pair mapping with an empty key and value; the YAML reader placed that key, value and the pair's end at the end of the item before (`a`), before the pair begins. When such items made rows of a table (a run of records), a row's location ended before it began: a negative `Length` in `Table.RowLocs`, which `Validate` rejects. The empty key and value, and the pair's end, are now right after the `?` (as in a block mapping), and the row is the `?`. Found by the nightly fuzzing (`FuzzData`); in the YAML reader since it was written (v0.6.0). `TestDataYAMLFlowPairRows`, `TestOffsetPositions`; the YAML reader's fuzz target now checks that every node lies inside the collection it is in.
- **A TOML front matter string is read with TOML's escapes, not Go's.** `\xHH` was read as a byte, so `title = "\xbb"` gave a metadata value that is not UTF-8 (which `Validate` rejects); it is now the character U+00HH (`»`), as TOML 1.1 has it, and `\e` is read too. Go's escapes that TOML does not have (`\a`, `\v`, octal `\273`) were read as Go reads them; a string with one of them, or any escape TOML does not have, or a quote not escaped, is now in the metadata as written between its quotes, as one with an unknown escape already was, and one `input.repaired` (info) on the document gives the number of such strings. Found by the nightly fuzzing (`FuzzExtract`); since TOML front matter was first read (v0.6.0). `TestFrontMatterTOMLEscapes`.
- **A large page no longer keeps its tree alive after it.** A page's nodes and attributes went back to their pools whatever their size, and a pool keeps what it is given until the second garbage collection after: measured after one collection, a page of 100 MiB of markup (a `div` with a heading, a paragraph with a link, bold and italic, and a list, repeated) left 1,785 MiB live, one of 100 MiB of paragraphs of text with a link and bold in each 216 MiB. A tree whose nodes and attributes take more than 8 MiB together now gives none of them back and is left to the garbage collector, as an input buffer larger than 8 MiB already was. Live after one collection, before and after: markup pages of 1, 10 and 100 MiB 21.0, 183.7 and 1,785.2 MiB, now 2.0 (the input buffer of 2 MiB, pooled as before), under 0.1 and under 0.1 MiB; text pages 4.2, 21.7 and 215.8 MiB, now 4.2 (that tree is under the bound), under 0.1 and under 0.1 MiB. The peak while a page is read is the same: the bound acts only once the page is done. Of the 9,835 pages of the benchmark's web crawl, 4 have a tree larger than 8 MiB (the largest 16.4 MiB), none of the 419 development files of the corpus. On the crawl, one thread, least of 5 runs: instructions 0.02% fewer with the garbage collector off, 0.15% more at the default `GOGC` (runs of either version vary by up to 0.2%); 1.0% more bytes allocated. `TestRetainedAfterLargePage` (a page of 9 MiB: 165.5 MiB live before, under 0.1 MiB now, in 50 runs each). Output unchanged: the crawl's 9,835 pages with and without spans, and the corpus's 562 files (419 development, 143 held out) in one batch each with JSON at the default limits and with `-spans -images data`, Markdown, text, text with `-stored -furniture -part-markers -loc-markers`, Markdown with `-children=separate`, `-max-text-bytes` 4,096 and 65,536 and `-max-decoded-bytes` 65,536.
- **Page labels: each block carries the label of the printed page it is on, in `Loc.PageLabel`** (README, EPUB, "Navigation", and the table of elements). A book is cited by its printed page ("p. xii"), which an EPUB states with its page list and its page-break markers; neither was read, and a marker's `title` (`<span epub:type="pagebreak" title="xii"/>`, as most EPUB 3 books write it) leaked into the text as a stray attribute note. Now:
  - An element that declares itself a page-break marker (`epub:type` `pagebreak`, `role` `doc-pagebreak`), in an EPUB chapter or an HTML page, begins a page, labelled by its `title`, else its `aria-label`, else its text, else (in an EPUB) the page list's entry for it. The attribute or text the label is taken from is no longer read as a note or as text; one that differs from the label stays, as the page shows it.
  - The EPUB 3 navigation document's `page-list`, else the EPUB 2 NCX's `pageList`, gives the label of each page and the element (by the fragment of its address), or the chapter's start, where it begins. The NCX is now read for its page list when the navigation document has none.
  - A block carries the label of the last page begun before its first text (a paragraph a marker splits is on the page it begins on), none before the first page begun in its chapter; pages are not carried from one chapter to the next, and no page the book does not label is numbered. A label longer than 256 bytes (`blocks.MaxPageLabel`) is not used, and a page list past 100,000 entries is not read further, each with `limit.exceeded` and the count.
  - Landmarks are still not read.
  - Tests: `TestEPUBPageList` (an EPUB 3 page list and its markers, Roman numerals, a marker that is a `div` with `role` too), `TestEPUBNCXPageList` (an EPUB 2 `pageList` targeting elements that are no markers, and a chapter's start), `TestEPUBPageBreakMarkers` (no page list: `title`, `aria-label`, text, and a marker with no label; no attribute note left), `TestEPUBPageBreakInParagraph` (a marker inside a paragraph, and one before a paragraph's first text), `TestEPUBPageBreakOtherText` (a marker's text and `aria-label` that are not its label stay), `TestEPUBPageLabelTooLong`, `TestHTMLPageBreak`; each fails on v0.16.0.
  - Shared corpus, JSON output against the main branch before it: of 405 development files 2 differ, both EPUBs whose page lists now label their blocks (28 of 28 blocks, and 8 of 9), nothing else changed; of 142 held-out files 1 differs, an EPUB.
- Pins go-fast-core v0.6.5 (from v0.6.4), for `Location.PageLabel` (core #125). The other change of v0.6.5, a pooled `inflate` buffer too small for a member no longer given back to the pool (core #126), reaches the reading of an EPUB's members through `ziprecover`: it changes which buffers are kept, not what is read.
- **Characters YAML does not allow are read as written, at the right place, and flagged.** The YAML reader advanced over a byte by the length its first bits claim, so a byte not valid UTF-8 (`\xff` claims four) took the line break or text after it into a plain scalar, whose location then ran past its end. A byte that is not part of a valid UTF-8 sequence is now one character. Text the library reads is decoded first and is valid UTF-8, so this was seen in the YAML reader's own fuzzing (`FuzzParser` now runs the full offsets check: spans, nesting and where each node starts). Characters YAML does not allow (control characters but tab, line feed and carriage return, such as NUL; DEL; C1 control characters but NEL; U+FFFE and U+FFFF) were read silently: a YAML file holding them now has one `input.repaired` (info) on the part giving their number, and YAML front matter one on the document, joined with the other front matter repairs in one warning. They are read as the text around them, as before. `TestNotPrintableSpans`, `TestNotPrintable`, `TestDataYAMLNotAllowed`, `TestFrontMatterNotPrintable`.
- **A YAML collection is taken for a block collection by its style, not by its last character.** The comment lines after a block collection that is a member of the top level, indented as far as its last member, are its own; whether a collection was one was judged by its not ending in `]` or `}`. A one-pair mapping in a flow sequence (`[x, ? k, ? , ?]`), which ends in no bracket, was taken for one: the comments after it, and the members between, went into its block, which then ran over the blocks after it (a table's location could end before it began, which `Validate` rejects). A block collection whose last member ends in a bracket (`a:\n  - [x]\n  # c`) did not keep its comment. The style the YAML reader reports is used now. Found by fuzzing (`FuzzData`); since v0.9.0 (#61). `TestDataYAMLFlowPairComments`.

## v0.16.0 (2026-12-10)

- Pins go-fast-core v0.6.4 (from v0.5.0). Of what core changed between them, this library uses only the rendering of Markdown and text and the writing of JSON, which v0.6.0 rebuilt on its `PartWriter` with the same bytes; the rest (`PartWriter` itself, `headercode`, the new kinds of `fieldcode`, the XML scanner `xmlscan`, the package reader `opc`, `charset.Reader`) it does not use, and no API it uses was removed or changed. Over the 562 files of the corpus it reads (419 development, 143 held out: HTML, MHTML, EPUB, Markdown, Markdown with front matter, JSON, JSONL, YAML, SRT and WebVTT), output is byte for byte the same as with v0.5.0: JSON at the default limits and with `-spans -images data`, Markdown and text by default and with `-stored -furniture -part-markers -loc-markers`, Markdown with `-children=separate`, and with `-max-text-bytes` 4,096 and 65,536 and `-max-decoded-bytes` 65,536.
- **An SVG image without an XML declaration is read as markup.** `Detect` took an input for markup only if it began with a document type declaration, an XML declaration, a comment or an html, head or body tag, or held the tag of a listed HTML element: an SVG with no declaration and no such tag (`<svg xmlns="http://www.w3.org/2000/svg"><text>hi there</text></svg>`, named `a.svg` or unnamed) was read as plain text, its markup in the text. An input whose first element is `svg`, after any byte order mark, white space, comments, processing instructions or document type declaration, with or without the SVG namespace or a namespace prefix, is now HTML, and is read as an SVG with a declaration is ("hi there"). Plain text that only mentions an `<svg>` tag after other text stays text. The command walks directories as before (it does not pick `.svg` files out of one); an SVG named on its command line, or given to the library, is read. `TestDetectSVG`.
- **Breaking: the deprecated constants `WarnNestingFlattened` and `WarnMetadataTruncated` are removed.** Neither code has been raised since v0.9.0 (`html.nesting_flattened`, now `limit.exceeded`) and v0.1.2 (`html.metadata_truncated`, now `limit.exceeded`); a program that names either constant no longer compiles, and can drop the check, since no document carries those codes.
- **The code of an event handler attribute and of a script address is read as text into the stored part.** `input.active_content` is `info` because a script's code is read as text into the stored part; the code of an `on...` event handler attribute, and of a `javascript:` or `vbscript:` address in a `src`, `action`, `formaction` or `data` attribute, was counted there and not given. Each is now a `code` block in the stored part, as a script is: `Attrs["stored"]` `macro`, `Attrs["name"]` the attribute's name (`onclick`, `action`), the attribute's value as written as its text (`javascript:send()`), language `javascript` (`vbscript` for a `vbscript:` address), `Loc` the attribute's value. So is the address of a link or image map area with no text, which nothing gave (`Attrs["name"]` `href`); a link with text gives its address over that text with `Options.Spans`, as before. The message says which is which: `3 event handler attributes (read as text into the stored part), 2 javascript: or vbscript: addresses (read as text into the stored part), 1 link that runs a script (javascript:, vbscript:)` (a link's was worded `address that runs a script`).
- **A script is counted in `input.active_content` only when code of it is read as text, and when it is of a type a browser runs.** A script only loaded from an outside address was counted as `script (read as text into the stored part)`, though nothing of it is stored: it is now counted as the outside reference it is (`input.external_reference`), as it was already; a script with inline code and an address has both. The types counted are no type, the JavaScript types, `module`, and VBScript (`text/vbscript`, stored with the language `vbscript`, as a `language="VBScript"` script with no type is); a script of another type (a template, an import map, `text/babel`) is stored as before and not counted, being data for a program on the page.
- **A script in a `data:` address is read**: its code, base64 or percent encoded, is decoded in the character set its `charset` parameter names (UTF-8 when none is named) and stored as inline code is, `Attrs["name"]` `src`, `Loc` the attribute's value; one that cannot be decoded is counted in `input.unread_content` (`1 script in a data: address`). **What else the page gives in a `data:` address and does not read is counted in `input.unread_content`** (warning, on its part): an `object`, an `embed`, an `iframe` or `frame`, a stylesheet or other `link` that loads something, a media file, a form target, an `input type=image`'s picture (an `img` or SVG `image` in a `data:` address is read, as before): `1 object in a data: address`. A `link` in a `data:` address was counted in `input.external_reference`, though it is in the page; it is no longer.
- `TestActiveContentCode`, `TestScriptCounting`. Public corpus (v0.15.0 against these changes, JSON output): of 67 dev HTML and MHTML files 18 differ, and 7 of 22 held-out, and 1 of 15 dev EPUBs (none of 10 held-out); only in the stored part (code added) and the warnings (mostly scripts loaded from elsewhere no longer counted as read); the body is unchanged. Markdown, JSON, YAML, SubRip and WebVTT files give the same output.
- **An `applet` counts toward `input.external_reference`** as a plug-in: its code is a class file or archive it names (`archive`, `code` or `object`), which was not counted.
- The README's status line names v0.16.0 on go-fast-core v0.6.4.

## v0.15.0 (2026-12-08)

- **The module moved to `github.com/go-fast-docs/go-fast-html`**, with the repository, which is now in the go-fast-docs organisation. Import it by its new path. Earlier versions stay available under the old path, `github.com/AOShei/go-fast-html`, from the Go module proxy.
- Pins go-fast-core v0.5.0, the same move for core: its types now come from `github.com/go-fast-docs/go-fast-core`, which is why the minor version goes up. The documents the library returns are unchanged.
- The command's note for an embedded file it does not read, which points to the command gofast and appears in the document's warnings, names `github.com/go-fast-docs/go-fast`.

## v0.14.6 (2026-12-07)

Memory held in proportion to the limits, not to what a small file stands for (`TestAmplification`, on go-fast-core's `limittest`: each case read under a limit of 4 and of 16 MiB, its heap held to 16 times the limit and 32 MiB). Its cases about the text limit set `Limits.MaxDecodedBytes` to the same limit: the decode limit is the documented bound on what is held decoded (an EPUB member, an embedded document, a srcdoc document, the HTML a Markdown document becomes). Peak heap below at 4 and 16 MiB.

- **The HTML a Markdown document becomes is cut within a paragraph at the decode limit.** The renderer asked whether it had reached its limit before each block only, so a paragraph was written whole whatever the limit: a link reference whose address is 1 MiB, used by 256 links to a paragraph, wrote 256 MiB a paragraph (881 and 1,109 MiB under the decode limit; 3,207 and 3,210 MiB under the text limit alone, with the decode limit at its default). The size the HTML took from the decode budget was not checked either, so a last paragraph that passed the limit was kept whole with no warning. It now stops before the next piece of inline content once the limit is reached, closing what is open, as between blocks, with `limit.exceeded`; HTML that passes the budget by its last piece is `limit.exceeded` too. 23 and 55 MiB, and the same with all 1,601 links in one paragraph (a case the test left out: it passed `limittest.Abort`). `TestRenderCutInParagraph`, `TestAmplification` (Markdown reference used 1601 times).
- **A link the page repeats is copied once.** Each `a` element's address was cleaned and copied twice (for the block and for the link span), and an `a` the parser reopens in each paragraph, or the links a Markdown reference stands for, made those copies at every one: a 1 MiB address left open over 1,601 paragraphs allocated 3,230 MiB in 1.4 s without spans, held nothing, and was cut by nothing. The walker now makes one copy and reuses it for the same address. 4.4 and 2.4 MiB allocated, 2 ms (with spans: 3.9 and 3.2 MiB held, from 10.5 and 32.5). Whether an address is `javascript:` or `vbscript:` is read from its start only, no longer by a scan of the whole address. `TestAmplification` (link reopened in 1601 paragraphs).
- **An iframe srcdoc document is parsed where it is, not copied.** Each level of srcdoc documents nested in each other was held twice, in its attribute and in a copy for the parser. With the text limit at 4 MiB and the decode limit at its default (1 GiB), 200 levels held 1,844 MiB, from 3,322; with a decode limit of 256 MiB, 548 MiB, from 795.
- **A notebook's attached image is decoded once however many times its cell shows it.** Its base64 was cleaned of white space and decoded at each image that shows it, before the decode budget was asked: an attachment of 1 MiB shown 1,601 times took 2.8 and 3.3 s under the decode limit. Each showing still takes the image's size from the decode budget, as before; the data is decoded at the first and shared after. 12 and 13 ms. `TestAmplification` (notebook attachment shown 1601 times).
- Output unchanged: the benchmark's 9,835 pages, with and without spans, and the dev corpus's HTML, Markdown, EPUB, MHTML, JSON, JSONL, YAML and subtitle files (419) under no limit, text limits of 4 KiB, 64 KiB and 1 MiB and decode limits of 64 KiB and 1 MiB, with and without spans and image data, give the same JSON and text. Instructions, one thread: the 9,835 pages 1.7% fewer (1.6% with spans) and 7.5% fewer allocations (7.0%); the dev Markdown file 1.4% fewer (3.4% with spans), HTML page 1.4% (1.8%), EPUB the same.
- Pins go-fast-core v0.4.9, for `limittest` (tests only).

## v0.14.5 (2026-12-05)

- **No control character from an EPUB member's name reaches the document.** v0.14.4 kept them out of `Part.Path`, `Source.Origin` and an embedded file's `Source.Name`, but a member whose name holds a C1 control (U+0085 here) or is not UTF-8 still gave it to the `Image.ID` of an image a chapter shows, the `Image.ID` and `Attrs["name"]` of a stored image, and the `Href` of a link to it; a link's fragment, percent-decoded (`#a%C2%85b`), gave U+0085; and the manifest's media type was given as written (`Image.MIME`, an embedded document's `Source.MIME`). Each broke go-fast-core's `Validate`. A name that can be a path (go-fast-core's `PathOK`) is given as before; any other is cleaned as every library cleans a name (`clean.Label`: U+0085 becomes a space), and so is a media type. A fragment loses its control characters, as an element's `id` does as `Loc.Anchor` (`#a%C2%85b` is `#ab`, the anchor of `id="a\u0085b"`); one that does not decode to UTF-8 is kept as written. MHTML was checked the same way and has no such leak: its Content-Locations and Content-IDs were already cleaned, and a media type that is not one is read as `application/octet-stream`. `TestEPUBControlInMembers`; its input is a FuzzEPUB seed.
- Documentation brought in line with the code: the command's usage text and package comment name every format it reads; the README's render flags add `-loc-markers` and `-children=separate`; an EPUB's or MHTML file's embedded documents are read by the command only when HTML, XHTML, Markdown, plain text or EPUB; the `child.*` warnings come from MHTML files too; `srcset` is read to find an image an EPUB or MHTML file holds; `bench/README.md` no longer counts HTML comments in `Text()` (they are stored data); and several code comments (the warning list, `Extract`, `MaxLang`, `ImageData`, `-max-archive-members`).

## v0.14.4 (2026-12-04)

- An EPUB member whose name holds a C1 control character (U+0080 to U+009F), or is not UTF-8, gives its embedded document no place (`Source.Origin`), as a name with any other control character did: the place broke go-fast-core's `Validate` (the same fault FuzzExtract found in go-fast-msbin). `TestPathControl`.
- A chapter whose member's name holds a control character (U+0000 among them), or is not UTF-8, is read and given no `Part.Path`: the path broke go-fast-core's `Validate` (found by FuzzEPUB; its input is a seed now).
- An embedded file of an EPUB is named without the control characters its member's name holds (`Source.Name`, cleaned as every library cleans a name): a C1 control in it broke go-fast-core's `Validate`. `TestEPUBControlInNames` (chapters and embedded files with U+0080 and U+0000 in their names: read, valid, with no path).
- Pins go-fast-core v0.4.6: paths are checked with its `PathOK`, the one every library uses, in place of the library's own.

## v0.14.3 (2026-12-04)

- Pins go-fast-core v0.4.5: non-ASCII text is cleaned in whole stretches (French text about a fifth faster to clean, CJK text twice as fast); output unchanged (Markdown and text the same as v0.14.2 over the 82 dev files).

## v0.14.2 (2026-12-04)

- **Two scans less for each element**: `isFootnote` reads `epub:type` and `role` in one pass over the attributes, and the white space before an address is skipped by a loop, where `strings.TrimLeft` with a set of characters built the set on every call. 0.7% less time over the benchmark's 9,835 pages (one processor core, in turns, best of five: 6.078 to 6.038 s); their text byte for byte the same.
- **Where the rest of the time since v0.8.0 goes** (5%, `bench/README.md`): profiled over five runs of each, it is spread thin, with no one place to win it back: core's `blocktext` building each block's text (its own largest function, `appendModes`, 4% of the run, as `Append` was), the attributes read for each element (notes, microdata, anchors, footnotes), and the larger blocks since core v0.4 (each 40 bytes more for its places), which the collector and the caches pay for wherever they land. The lexer has not changed since v0.8.0.

## v0.14.1 (2026-12-04)

- **Places in the Markdown and text output** (`-loc-markers`, go-fast-core v0.4.2; the source-traceability audit's fix 4): a line before each block that has a place, its part and its location as the JSON gives it (`<!-- loc body 1 offset=1234 length=310 -->` in Markdown, `[loc ...]` in text), so that a chunk of the rendered text keeps its citation. Off by default. Pins go-fast-core v0.4.2; output otherwise unchanged.

## v0.14.0 (2026-12-04)

- **Each row of an HTML or Markdown table says where it is** (`Table.RowLocs`; the source-traceability audit's fix 8), as CSV, JSON and YAML rows already did. An HTML row: its `tr` element's bytes and its `id` (`Anchor`); a row the parser implies (cells with no `<tr>`): its cells. A Markdown row: its line, past any block-quote marker; the delimiter row is not a row. `TestHTMLTableRows`, `TestMarkdownTableRows`.
- **A Markdown table begins at its first line**, where the paragraph it is made from began with link reference definitions (before, its place took them in). An image in a Markdown table cell is placed at its row's line rather than the table's start.
- The Markdown-to-HTML step writes a line break after each table row, outside the row's span in the offset map (CommonMark and GFM spec output unchanged, normalized as the reference runner does; the extractor reads no text between rows).
- Over the shared corpus's HTML, EPUB, MHTML and Markdown files (dev and held-out, held-out run and counted only): every table row has a place (611 dev, 838 held-out rows); output otherwise the same but for one dev README's image in a table, now at its row.

## v0.13.0 (2026-12-03)

- **Every embedded document says where it stands** (`Source.Origin`, go-fast-core v0.4; the source-traceability audit's fix 9): an EPUB's member its name in the archive (`Loc.Path`, `OEBPS/extra.xhtml`); an MHTML file's part the bytes of its body in the file, still in its transfer encoding (`Loc.Offset`/`Length`; none for a part repaired into a copy). Pins go-fast-core v0.4.1.
- **The command writes embedded documents as documents of their own with `-children=separate`**, each after its file with its `source.origin`; in text and Markdown its first line names it and its parent.
- Over the shared corpus's HTML-read files (dev and held-out, held-out run and counted only): output the same but for the origins; all 17 EPUB and 28 MHTML embedded documents have one. `TestMHTMLChrome` (the origin is exactly the part's body), the EPUB test, command `TestCommandEPUB`.

## v0.12.0 (2026-12-03)

Source traceability for e-books, on go-fast-core v0.3.3 (`Part.Path`, `Span.Anchor`).

- **An EPUB chapter has its member path, `Part.Path`, and a link inside the publication names the member it points to** (`OEBPS/text/notes.xhtml#note-1`: the path resolved against the chapter, the fragment percent-decoded), in spans, images and table cells: so that it can be followed to the part with that `Path`, and to the block (`Loc.Anchor`) or span (`Span.Anchor`) with that id. A link outside the archive is written as it is. **Changes output**: such links were written as in the file, relative to their chapter.
- **Endnotes in a chapter of their own take their mark.** A note a declared reference in another chapter points to (as Standard Ebooks gathers them in `endnotes.xhtml`) takes the text of the first such reference in reading order as its `Marker` (`[^1]:` in Markdown), and stays in its chapter, whose file its `Loc` is in. A reference to the page's own member with a fragment is placed as `#id` is. Before, only references within a page were followed: over the shared corpus, every reference to a note but one points to another chapter (dev: 4 in 2 books; held-out, counted only: 162 in 3 books, against 1 within a page).
- **With `Options.Spans`, an `id` on an HTML element inside a block whose anchor is another is a span's `Anchor`**, over the element's text: an endnote's link back to its reference lands there. An anchor is placed once, in the first block that has some of its element's text (an element left open across blocks gives its style to each block, its anchor to the first); an element with no text (`<a id=x></a>`) gives its anchor to the text that follows it. At most 64 are open or waiting for text at once (`limit.exceeded` counts the rest; no file of the shared corpus reaches it). Ids in SVG name parts of a picture and give no span. `TestEPUBEndnotes` follows every link of a book with endnotes, both ways, to a block or span; `TestAnchorSpanOnce`, `TestAnchorSpansBounded`.
- **A formatting element the parser reopens after a block gives no anchor** (block or span): it is a copy, and its id stands once in the source, where the original is. Before, each block it was reopened in could take the id as `Loc.Anchor`; no block anchor changes over the shared corpus.
- Over the shared corpus's HTML family (dev and held-out, held-out run and counted only): by default HTML and MHTML output is the same, and EPUBs change (`path` on every chapter, links naming their member; markers in 2 dev and 3 held-out books, whose Markdown shows them; +0.2% bytes). With spans: 20 anchor spans in 4 dev HTML pages (+0.1% bytes), 1,868 in 7 dev MHTML files (Wikipedia's reference marks, `cite_ref-N`, and its editor's ids; +8.3%), 71,847 in the 10 held-out EPUBs (+8.3%); every other span the same. Cost on the dev HTML, MHTML and EPUB files, against main on the same core: +0.45% instructions (+0.75% with spans), +0.2% bytes allocated (+0.4%).

## v0.11.1 (2026-12-03)

- **Pins go-fast-core v0.3.1; embedded files read into a buffer of their own are handed over with `OwnedBytes`.** An EPUB's member (read out of the archive) and an MHTML part decoded from base64 or quoted-printable are given to `Options.Child` as `gofastcore.OwnedBytes(data)` instead of `bytes.NewReader(data)`, so that go-fast-pdf reads an embedded PDF in place, without a second copy. An MHTML part taken as it is (7bit, 8bit, binary, or a transfer encoding not decoded) is a slice of the input buffer, which goes back to its pool, and is still handed over with `bytes.NewReader`. The output is unchanged.

## v0.11.0 (2026-12-03)

- **A code block's language is `Block.Language` (go-fast-core v0.3.0, schema 0.4)**, `"language"` on the block in JSON, where it was `Attrs["language"]`: Markdown and HTML code, notebook cells, front matter, JSON and YAML, subtitle style sheets and stored scripts and styles. A block with no other attribute has no `attrs`. Extracting and writing as JSON, on synthetic files: a JSON file of 20,000 members 17.6% faster and 50.8% fewer bytes allocated, one of 100,000 small members 43.4% faster, a YAML document 9.8% faster; two allocations of every three per block are gone. Files cut into tables (records) are unchanged.

## v0.10.0 (2026-12-02)

- **Requires Go 1.26** (was 1.25), the oldest Go release still supported, as every module of the series now does (go-fast-core's README, Series conventions: the minimum follows Go's supported releases). CI tests Go 1.26 and the latest stable release.
- **YAML makes a string of a scalar only when it is used; a block's
  path and text are one allocation.** The main reading of a YAML file
  made a string of every scalar, though only keys and the cells of
  records use one. `internal/yaml` now marks a scalar whose value is
  its text as written (`Event.Verbatim`: a plain scalar on one line, a
  quoted one with no escape and no line break) and, with
  `Parser.VerbatimValues`, makes no string of it (`Event.ValueAt` says
  where it is); a plain scalar with white space inside its line is now
  read without the buffer it was copied into. Such a key is compared,
  looked up and written into paths as its bytes; such a cell is made
  when a row is. A code block's path (`Loc.Anchor`) and its text are
  now made one string, of which both are slices (a path that is a
  string already, a top-level key, is used as it is). Blocks are
  neither merged nor split: one per member, as before. The output is
  the same, byte for byte (JSON with spans, Markdown and text, without
  spans and at 9 text budgets, over the shared corpus's JSON, JSON
  Lines, YAML and Markdown with front matter, the fixtures and the perf
  round's synthetic and edge sets). Measured with the in-process
  instruction counter (one worker, the library only), best of 7 rounds
  against the code before, instructions / bytes allocated /
  allocations:
  - YAML: the corpus's 60 files -3.5% / -10.3% / -73.0%; 15,000
    commented entries of nested mappings and sequences -3.9% / -6.5% /
    -72.7%; a sequence of 30,000 records -2.2% / -0.9% / -83.3%; 60,000
    scalars -4.1% / -2.5% / -40.0%.
  - JSON: the corpus's 91 files -1.1% / (varies) / -2.4%; a top-level
    object of 20,000 nested members -0.5% / -0.5% / -25.0%; 100,000
    scalar members +0.3% / 0.0% / -25.0%; an array of 30,000 objects
    0.0% / -0.4% / -25.0%; 50,000 records as an array +0.4% / 0.0% /
    0.0%.
  - JSON Lines: the corpus's 22 files -0.5% / -4.9% / -5.9%; 50,000
    lines of varying keys +0.6% / -0.3% / -3.0%; 50,000 records +0.9% /
    0.0% / 0.0% (a table: neither change applies to it).
  - CSV and TSV, Markdown with front matter: within the noise.
  Instructions vary by up to 1% between identical runs on this shared
  machine, bytes allocated by several % (pools). The JSON figures
  include the end of an alignment no-op the previous change made the
  compiler place in the scan of a code block (one instruction a byte).
  A document's `Loc.Anchor` and `Text` now share memory: a caller that
  keeps only the anchors of a document keeps its texts too.

- **A JSON or YAML code block cut by the text budget is located where
  its text is.** Making a code block's text wrote it over the input when
  the input had carriage returns or control characters: `"a\r\nb\r\nc"`
  became `"a\nb\nc\nc"`. A block cut by `Limits.MaxTextBytes` then found
  its cut in those rewritten bytes, so in a file with `\r\n` or `\r`
  line ends, or with control characters, its `Loc` ended before the end
  of its text (by about one byte per line kept), and the warning's count
  of lines not read was counted in the rewritten bytes (it could exceed
  the lines the file has). The text is now made in memory of its own and
  the input is never written; the cut is found in the text and its place
  in the input from it. The block's text is unchanged; its `Loc` and the
  count are now right. In the tests, on Linux, every input is read from
  memory that faults on a write. Compared with the code before over the
  shared corpus (562 files of the formats read here), the fixtures, the
  perf round's data and 9,835 Common Crawl pages, at 9 text budgets:
  only 3 JSON files with `\r\n` line ends changed, at 16 budgets, and
  in each the cut block's `Loc` now gives its text and the count is the
  lines after it. The fuzz targets found no other write. Measured with
  the in-process instruction counter (one worker, the library only,
  best of 7 rounds against the code before), allocations are the same
  on every set; instructions +1.2% on the corpus's 91 JSON files, +0.7%
  on its 22 JSON Lines files, +0.4% on its 60 YAML files, within the
  noise (under 0.3%, or the 1.5% the front matter set varies by) on the
  Markdown with front matter, the perf round's synthetic and edge sets
  and 3,000 Common Crawl pages. The JSON, JSON Lines and YAML figures
  are an alignment no-op the compiler now places inside the unchanged
  scan for carriage returns and control characters, one instruction per
  byte of a block; the time is within the noise.

- **Structured data allocates less for each block, row and cell.** One
  block per member stays the rule (go-fast is not a splitter: blocks
  follow the data's structure, never a size); what each block, table
  row and cell costs is cut. A code block's text with no carriage
  return and no control character is made a string once, without the
  line-by-line copy. Paths (`Loc.Anchor`, `path_end`) are made in one
  buffer and copied once, and a JSON key without escapes is used as its
  bytes, not decoded into a string first. In a run of records (a
  table), each row's cells are slices of one string, the rows' values
  come from a slab, the header and rows are slices of one array of
  cells, and the rows' paths (`RowLocs`) slices of one string. CSV and
  TSV rows take their cells from arrays made for up to 4,096 rows at a
  time, and printable ASCII passes the cleaning of a field without its
  per-byte checks. YAML's first reading, which only counts members,
  makes no string of any scalar (`internal/yaml`'s `Parser.SkipValues`).
  The output is the same, byte for byte (below). Measured with the
  in-process instruction counter (`Extract` on the calling thread, one
  worker, the library only), best of 6 rounds against the code before,
  instructions / bytes allocated / allocations:
  - JSON: the shared corpus's 91 JSON files -20.1% / -5.9% / -64.8%; a
    top-level object of 20,000 nested members -9.0% / 0.0% / 0.0%;
    100,000 scalar members -12.6% / -3.2% / -14.3%; an array of 30,000
    objects holding an array -9.6% / -1.3% / -19.9%.
  - Records and JSON Lines: the corpus's 22 JSON Lines files -14.1% /
    -10.6% / -74.5%; 50,000 records as a JSON array -9.9% / -4.9% /
    -90.9%, as JSON Lines -11.3% / -11.3% / -89.9%; 50,000 lines of
    varying keys, one in seven nested, -10.9% / -14.5% / -61.1%.
  - YAML: the corpus's 60 YAML files -7.5% / -7.1% / -39.1%; 15,000
    commented entries of nested mappings and sequences -5.5% / -7.4% /
    -42.1%; 60,000 scalars -5.7% / -3.9% / -28.6%; a sequence of
    30,000 records -4.4% / -4.0% / -64.7%.
  - CSV and TSV, 50,000 rows of 8 columns: -12.3% and -12.1% / 0.0% /
    -50.0%.
  On HTML pages and Markdown, within 0.4%.
- **Scripts and style sheets are checked eight bytes at a time.** Before
  a script or style sheet is kept as stored code in one copy, its text
  is checked for characters to drop or change; that check now reads a
  word at a time and looks at single bytes only in a word that holds a
  byte below 0x20 other than tab and line feed, 0x7F or 0xC2
  (`TestVerbatimAsIs` holds it to the byte-at-a-time reading). Same
  measure, best of 4 rounds: the 9,835 Common Crawl pages of
  `bench/README.md` 4.7% fewer instructions, the corpus's 48 HTML files
  2.3%, its 81 Markdown files 0.9%; bytes and allocations unchanged.
- Both changes leave the output the same, byte for byte: as JSON with
  spans and without, under two text budgets, as Markdown and as text,
  over the shared corpus's HTML, Markdown, JSON, JSON Lines, YAML, EPUB,
  MHTML and subtitle files (562, the held-out ones run and counted
  only), the fixtures, the 9,835 Common Crawl pages, and synthetic and
  edge-case JSON, JSON Lines, YAML, CSV and TSV files (carriage
  returns, control characters, escaped and long keys, paths at the
  1,024-byte bound).
- **Pins go-fast-core v0.2.4; the command writes JSON with
  `Document.AppendJSON`** (core's README, JSON) in place of a
  `json.Encoder`, with the same options (no HTML escaping; indented by
  two spaces for one input, one line per document for several) and the
  same newline after each document. The JSON is appended to one buffer,
  reused from one document to the next and let go after a document that
  leaves it larger than 64 MiB: between documents the command keeps at
  most that much, as much as the largest JSON written so far below that
  (the largest JSON of the files below is 84 MiB, indented). The output
  is the same byte for byte: over the shared corpus's HTML, MHTML,
  Markdown, EPUB, JSON, JSON Lines, YAML, SRT and WebVTT files, the
  bench pages and the fixtures (10,397 files, held-out files run and
  counted only), as JSON with one input and with several, each with
  spans and without, and as Markdown with one input and with several,
  standard output, standard error and the exit status are those of the
  command before. Measured with the processor's instruction counter
  over the whole process (every thread), the command over the 10,397
  files as JSON with `GOMAXPROCS=1`, the code before, the code before
  with only core v0.2.4, and this change in turns, best of 5: 174.71 to
  117.31 billion instructions (-32.9%): core v0.2.4 alone -0.7%, and
  `AppendJSON` a further -32.4%. Peak resident memory, least of 5 runs:
  545.4 to 532.9 MiB, where the runs of one build differ by up to 63 MiB.

## v0.9.1 (2026-12-02)

- **Pins go-fast-core v0.2.3.** The command uses core's
  `Document.Remarks` (the line on standard error naming a document's
  warnings of severity error) and `PointToGofast` (the message of an
  embedded file it does not read names `gofast`) in place of its own
  copies; what it writes is the same.
- **The command's message for an embedded file it does not read names
  `gofast`**: such a file is listed with `child.unsupported`, and the
  message now ends "the command gofast of github.com/AOShei/go-fast reads
  embedded files of every go-fast format", as in every go-fast command.
- **The command reads an embedded `application/xhtml+xml` document as
  XHTML** (a frame of a saved page, a document an EPUB holds besides its
  chapters), as go-fast-email's and go-fast-xml's commands do.
- **`Detect` calls XHTML by its content**: input with no name that says
  its format, which begins with an XML declaration (`<?xml`) and whose
  first element (after comments, processing instructions and a document
  type declaration) is `html`, with or without a prefix, is `xhtml`, not
  `html`. The declaration makes it XML, and read as HTML such a page with
  a self-closing `<title/>` or `<script/>` lost its body. A name still
  decides first (`.html` stays `html`), and markup without a declaration
  stays `html`, since HTML pages often carry the XHTML namespace.
  Programs that route by `Detect`, such as go-fast's `gofast`, read these
  inputs as XHTML.
- **The command says where embedded files of other formats are read.**
  They are still listed only; the command's documentation and the README
  now name the umbrella command `gofast` of go-fast, which reads documents
  with files of other formats in them. Library commands hand embedded
  files only to the extractors they already import, one way
  (go-fast-core's README, Dependencies). Documentation only.

## v0.9.0

- **Pins go-fast-core v0.2.2** (was v0.2.0; v0.2.1 came between). Its
  changes are to packages this library does not use (`oleobject`,
  `xmlscan`, `numbering`, `cfb`) and the stored kind `element_data`.
  Over the shared corpus's HTML, EPUB, Markdown, JSON, YAML, MHTML and
  subtitle files and the fixtures (562 files, the held-out ones run and
  counted only), as JSON with spans, the output is byte for byte the
  same.
- **JSON Lines: lines that are not JSON are counted** (audit H8): they
  were code blocks as written with nothing said; they are now counted
  in one `input.repaired` (info: they are kept, as written) with their
  paths, the first eight (`2 lines are not JSON and are kept as written,
  a code block each ([1], [3])`), as CSV and notebooks report their
  damage. No JSON Lines file of the corpus has such a line.
- **Notebook cells are located** (audit H7): every block of a cell has
  `Loc.Offset` and `Loc.Length`, the cell's JSON in the input, in every
  version, where a notebook before version 4.5 (no cell ids) gave its
  blocks no location at all. A cell's id stays its anchor. The public
  corpus has no notebook.
- **MathML** (audit H6). A formula with a TeX annotation (as Wikipedia
  and many converters write it) gives its TeX: a `formula` block
  (notation `latex`) when displayed as a block, the TeX in the line
  otherwise; its MathML text, and the annotation read again after it,
  are no longer run together ("x2+y x^2"). A formula without one is read
  as plain text where it stands, as before, and is now counted in
  `input.unread_content` (warning) with go-fast-xml's wording, "2 MathML
  formulas (their text kept as plain text)": the structure is lost, and
  that was said nowhere. Over the corpus, 8 dev and 3 held-out files
  gain the warning (all XML read as HTML: patents, legislation); no page
  of the corpus has a TeX annotation.
- **Declared footnotes are `footnote` blocks** (audit H5; as the Office
  libraries give them). An element whose `epub:type` is `footnote`,
  `endnote` or `rearnote` (EPUB 3), or whose `role` is `doc-footnote` or
  `doc-endnote` (DPUB-ARIA), is one `footnote` block, its paragraphs a
  line each, where it was paragraphs or list items. A declared note
  reference to it (`epub:type="noteref"`, `role="doc-noteref"`, a link
  to `#id`) gives it `Marker`, the reference's text, and it follows the
  block the reference stands in (core's rule 9); one no reference in the
  page points to stays where it is. Markdown reads GFM footnotes
  (`[^label]`, `[^label]: text` with its indented lines), not read
  before: rendered as DPUB-ARIA endnotes, they are footnote blocks
  numbered as GitHub numbers them, each after the paragraph that first
  refers to it, located at its definition; a definition nothing refers to
  is kept, at the end. Over the corpus: 6 footnotes in 3 dev files (two
  Standard Ebooks, whose endnotes are a chapter of their own, and the
  Python tutorial), 163 in 4 held-out files.
- **Every `<meta name>` and `<meta property>` is kept** (audit H4). Only
  author, description, keywords and generator were read; the others
  (Open Graph, `article:published_time`, Dublin Core, `date`, `robots`)
  were dropped without a warning. They are now in
  `Metadata.Extra["meta.<name>"]` (`ExtraMetaPrefix`), the name as
  written, the values of one name a line each, up to 256 names
  (`limit.exceeded` past it). The canonical link (`<link rel=canonical>`)
  is `Extra["url"]`, the key MHTML gives where a page was saved from.
  Over the corpus, 213 dev files gain 656 keys and 77 held-out files 306
  (HTML 17 dev and 9 held-out pages, MHTML 12 and 4; the rest XML
  read as HTML).
- **`cid:` and `mid:` addresses are not outside references** (audit
  H3; RFC 2392: they name parts of the message the page is in). An HTML
  mail body's pictures (`<img src="cid:logo1">`) were counted in
  `input.external_reference` as linked pictures; an MHTML file already
  resolved them inside it. Over the corpus, 7 dev and 1 held-out MHTML
  files saved by Chrome count fewer (their stylesheets and pictures
  named by `cid:`); the mail bodies go-fast-email hands on gain the most.
- **MHTML: an unknown transfer encoding is `input.repaired` at
  warning**, as go-fast-email gives it: the part is read undecoded and
  may be read wrong. It was info. The message names the encodings (up
  to 8). The damage an MHTML file has is one `input.repaired` for the
  document, each kind in the order met (the order varied from run to run
  before: the kinds were kept in a map). No corpus file changes.
- **Structured data is `structured_data`, not `macro`** (audit H13; core
  v0.2.0's `StoredStructuredData`). A script element holding JSON
  (JSON-LD, `application/ld+json`, or another JSON data island) is
  stored as `structured_data`: it is data for programs, and filtering out
  macros no longer drops it. Microdata and RDFa values a page gives
  programs and does not show (`<meta itemprop content>`, `<link itemprop
  href>`, RDFa `content` on an element with `property`, outside the
  head's `<meta>`) were dropped; they are now stored `paragraph` blocks,
  `structured_data`, named by their property. Over the corpus: JSON
  scripts change kind in 4 dev files (10 blocks) and 5 held-out files;
  no file has a microdata or RDFa value that is not shown.
- **The nesting bound raises `limit.exceeded`** (audit H2; core's
  Bounded input: a fixed bound that cuts is `limit.exceeded`, severity
  error, never a library's own code). Elements nested deeper than
  `Extractor.MaxDepth` (default 512), or more than 4,096 open at once,
  have their content read side by side below the bound; that gave
  `html.nesting_flattened` (warning) with no number. It now gives
  `limit.exceeded` naming the bound and counting the elements at it.
  `html.nesting_flattened` is no longer raised: the new warning says all
  it said and more, so it adds nothing; the constant `WarnNestingFlattened`
  is deprecated. Over the corpus, 2 dev files (XML read as HTML) change
  code and message; no held-out file reaches the bound.
- **Core v0.2.0's rules for warnings.** `part.no_text` is info (nothing
  is missing from the output: the part has none), where it was a
  warning. A shared code is raised once on a part or on the document: a
  part that could have two (bytes not valid in the encoding and
  character references to no character, both `text.unmapped_glyphs`; a
  WebVTT file without its signature and with a block that is not a cue,
  both `input.repaired`) now has one, its messages joined with "; " at
  the higher severity; `limit.exceeded` stays one for each bound. Over
  the corpus: `part.no_text` becomes info in 5 dev files (and 1
  held-out); 8 dev WebVTT files (2 held-out) have their two
  `input.repaired` joined in one; nothing else changes.
- **One wording for the budgets and active content** (core v0.2.0's
  helpers). Every `limit.exceeded` of the text budget and of the decode
  budget is worded by `TextLimitMessage` and `DecodeLimitMessage`: "the
  limit on text (Limits.MaxTextBytes) was reached; the body is cut off
  there", where it said "the limit on the amount of text was reached;
  ...", and the same for decoded bytes. `input.active_content` is worded
  by `ActiveContentMessage`, each kind with its number: "2 scripts (read
  as text into the stored part), 1 event handler attribute; none of it is
  run", where it gave one number for all ("3 scripts, event handler
  attributes or javascript: addresses; script text is read as data into
  the stored part, and nothing is run"). An EPUB's or MHTML file's script
  files are a kind of their own. Counts do not change.
- **Pins go-fast-core v0.2.0 (schema 0.3).** Documents now say
  `schema_version` 0.3. The pin alone changes nothing else: over the
  public corpus (10,313 dev and 3,414 held-out files) every document is
  the same but for that number. The rules and helpers of v0.2.0 are
  taken up in the commits that follow.
- **Structured data costs less** (the regressions the 2026-12-01
  benchmark found after JSON and YAML stopped being cut by size). Output
  is byte for byte the same over the whole public corpus (13,727 files),
  under three text budgets over its JSON, JSON Lines and YAML files, and
  over synthetic sets. Seven changes: a run of records keeps only where
  each row is (start, end, index) rather than its whole member; a
  container cut into blocks keeps its array of members for the next
  container; CSV rows and their locations are sized from the first
  pass's count, within the text budget; the blocks of JSON and YAML are
  sized from a count of the top-level members (less the records in runs)
  taken in the first reading; a record's cells are not copied one record
  at a time (used where they are, or kept in a slab reused once their
  container closes); JSON keys without escapes are compared and looked up
  by their bytes, and `fits` hands `addRow` the columns it found; and
  `commentIn` picks its loop once, not per byte (`bytes.IndexByte` was
  tried and was slower on the short gaps between tokens). In user-space
  instructions of the extracting thread against the previous main:
  records.json -9.4%, lines.jsonl -8.6%, irregular.jsonl -9.2%, the dev
  corpus's JSON and JSON Lines -8.0%, members.json -2.3%, many small
  members -1.8%, YAML -0.1% to -0.3%, CSV and TSV -0.7%. Bytes allocated:
  -28% to -71% on JSON, JSON Lines and CSV/TSV, -40% on doc.yaml, -5.5%
  on the dev YAML. Against v0.8.6, before the change of rule (measured
  again on 2026-12-02: the library only, `Extract` on the calling thread,
  user-space instructions, best of rounds, the JSON writing not counted;
  v0.8.6 on its own core, v0.1.31, and on v0.2.2 alike; the collector on
  or off alike), it depends on what the arrays hold. Where they hold
  records (objects of scalars only), which runs make into tables, it
  takes fewer instructions: 50,000 records as a JSON array -13.0%, as
  JSON Lines -12.4%, with keys that vary and one line in seven holding
  a nested value -10.8%, two-key records -9.5%,
  twenty-key records -17.7%, records with long text -19.6%. Where the
  objects hold a nested value (an array, an object), they are not
  records: each is a block of its own, as the rule asks, and it takes
  more: objects with one array among their values +17.7% (JSON array)
  and +23.1% (JSON Lines), records and non-records alternating +36.2%.
  (Figures for the code of this entry; today's main gives the same
  within 0.3%.)
  A file of many small top-level members takes about 60% more (+61.3%),
  the cost of a block (and of its `Attrs` map) for each member. The
  second benchmark of 2026-12-01 found records and JSON Lines +11 to
  +14% (library only); its sets are not these, and the shapes above show
  how the sign follows what the objects hold. (This entry said "11 to
  13% fewer" without saying it held for objects of scalars only.)
- **Dead code and a run's output removed** (audit H12): `Caps.Any` in
  `internal/dom`, never called; `bench/run.log`, the log of one benchmark
  run, which the bench README and `comparison.md` now say is kept with
  the run's data, not in the repository.
- **README and package documentation brought up to date** (audit H10):
  the status line gives the core main is on; a table "is not split by
  rows unlike a CSV file's" and nesting "read as lines" no longer said;
  `part.no_text` and `input.repaired` list MHTML and subtitles, with the
  severity each has; the package comment names every format read.
- **XHTML is read as XHTML** (audit H1): a format `xhtml` (`.xhtml`,
  MIME `application/xhtml+xml`; `Extractor.Format`, the command's `-as
  xhtml`) is read as HTML is but for its self-closing tags, which close
  their element, as an EPUB's chapters and an MHTML file's XHTML parts
  already were. Read as HTML, a `<script src="a.js"/>` or `<title/>` in
  the head took the whole body into a stored script or the title, with
  no warning. A `.xhtml` file now has `Source.Format` `xhtml`. The
  public corpus has no `.xhtml` file; the NewsML children that lost
  their text (10 dev, 4 held-out) are read once go-fast-xml passes
  `Format: "xhtml"` for `application/xhtml+xml`.
- **Pins go-fast-core v0.1.34** (after v0.1.33). It decodes the DOS code
  pages 437 and 850 (labels `ibm437`, `cp437`, `437`, `csPC8CodePage437`,
  `ibm850`, `cp850`, `850`, `csPC850Multilingual`, honoured in a
  `<meta>` and in `Extractor.Charset`; they were not decoded and read as
  windows-1252 with `html.charset_unsupported`), corrects 20 two-byte
  pairs of GB18030 to the Encoding Standard, and adds
  `UnreadContentMessage` (this library raises no
  `input.unread_content`). Over the public corpus (10,313 dev and 3,414
  held-out files) with spans on, no document changes: no file declares
  those code pages or uses those pairs.
- **`Image.Href` is given whatever `Options.Spans` says** (Andrew's
  decision D5, as go-fast-ooxml, go-fast-msbin and go-fast-rtf give it):
  it is the image's own field, not a span. It still counts against the
  text budget. With spans on nothing changes; with spans off, over the
  corpus, the same 757 pictures in 57 files gain their address as with
  spans on (dev 630 in 42 files, held-out 127 in 15), and nothing else
  changes.
- **Text that is not JSON or YAML is one code block.** A file with a
  syntax error, nested deeper than 512, or cut by the decode budget was
  read as lines in pieces of 1,000 lines or 256 KiB, the later ones
  `Continued`, and a YAML file of several documents in a block (or
  pieces) a document. It is now one `code` block, verbatim but for
  control characters and line ends, from its first line with text to its
  last, with its bytes in `Loc`; the syntax error stays in
  `Metadata.Extra`. Where the text budget ends, the block ends at a line
  end (inside a line only when not one line fits), with `limit.exceeded`
  giving the lines not read. The `limit.exceeded` of nesting past the
  bound now says the file "was read as text, one block". Over the corpus
  no file read so was longer than one piece: the block counts do not
  change, and the one file nested past the bound changes only that
  message.
- **JSON and YAML: a block for each member of the top-level value; no
  block size.** go-fast is not a text splitter or chunker (core's README,
  Series conventions). JSON and YAML were packed into blocks of about
  1 KiB (`Extractor.DataBlockBytes`, `DefaultDataBlockBytes`, the
  command's `-data-block-bytes`), a longer member split in turn; all of
  that is removed. Now each member of a document's top-level value (each
  key of a top-level object or mapping, each item of a top-level array or
  sequence, each value of JSON Lines; per document in YAML) is one `code`
  block however long, as written, its path in `Loc.Anchor` and its bytes
  in `Loc`; a top-level scalar or empty container is one block. Comments
  go with the member they belong to, as before: a comment after a YAML
  block collection, indented as far as its last member, is in its block.
  **Runs of records are tables wherever they are**, not only in a
  container cut for its size, decided without regard to size: a member
  that holds a run is cut around it along its structure, its text before
  the run one `code` block (its first member's path, `path_end` the
  array's), the table, then its text after the run. The members that are
  not in a run are not each held while a member is read, so what is held
  stays about the size of the output. Over the corpus's JSON, JSON Lines
  and YAML files (135 dev, 38 held-out): 107 dev and 31 held-out files
  change; dev blocks 7,832 to 7,018 (code 7,414 to 5,224, tables 418 to
  1,794), held-out 9,534 to 3,606 (code 9,493 to 3,598, tables 41 to 8:
  one JSON Lines file whose records were more than 1 KiB each, and so
  were split into code blocks, is now one table of all its lines). Every
  word of every input is in exactly one block's location, before and
  after (1,742,609 words; none in no block, none in two).
- **JSON and YAML: a run of records is one table**, however many records
  it has, where a run was cut into tables of 1,000 rows (or 2^20 cells),
  the later ones `Continued` with the header row repeated. Each row's
  bytes and path stay in `Table.RowLocs`. Where the text budget ends, the
  table ends there, with `limit.exceeded`; the values of a run are held
  as cells as it is read, and a run that would take more than the budget
  has left is made at once, so what is held stays about the size of the
  output. Over the corpus's JSON, JSON Lines and YAML files, one dev file
  changes (`corpora-data_humans_2016_us_presidential_candidates.json`: 2
  tables become 1); no held-out file has a run of more than 1,000
  records.
- **CSV and TSV: one table per file, every row citable.** go-fast is not
  a text splitter or chunker (core's README, Series conventions): a
  sheet's rows are one `table` block however many there are, where a
  table was cut into pieces of 1,000 rows (or 2^20 cells), the later ones
  `Continued`. `Loc.Range` covers all of it, and `Table.RowLocs` gives
  each row's bytes in the input (the record without its line end, after a
  `sep=` line), so a row is cited where it is. The bounds stay
  (`MaxCSVColumns`, `MaxCSVField`, the text budget) and truncate with
  `limit.exceeded`. The public corpus has no CSV or TSV file: nothing
  there changes.
- **Image map areas keep their address.** The notes of an `area` with an
  `href` (its `alt`, and its `title` or `aria-label`) carry the address,
  as written, as a link span over their whole text, with
  `Options.Spans`; the address was not given. go-fast-odf gives the notes
  of an image map's area the same link. An area with an address and no
  text has no note, and its address is still not given. A `javascript:`
  address on an area is now counted in `input.active_content`, as on a
  link and as go-fast-odf counts an area's macro link. No file of the
  corpus has an area with text: nothing there changes.
- **`Image.Href`** (core v0.1.33): a picture inside a link (`<a href>`
  around an `img`, a `picture`'s `img`, an SVG `image`; in Markdown
  `[![alt](src)](href)`) has the link's address, as written, as a link
  span over text has it, with `Options.Spans` as links are. It counts
  against the text budget. `Markdown()` writes the link around the
  picture. go-fast-odf gives a picture inside a drawing's link the same
  way. Over the corpus with spans on, 757 pictures in 57 files gain an
  address: dev 630 in 42 files (HTML 268 in 13, MHTML 193 in 10, Markdown
  17 in 3, EPUB 1; and the HTML of 11 feeds and 4 mails read as pages,
  151), held-out 127 in 15; nothing else changes. With spans off nothing
  changes.
- **`input.external_reference` is worded by core's
  `ExternalReferenceMessage`**, as in every library, and names the kinds
  of reference found, in the words go-fast-odf uses for the same things:
  `3 references to files or addresses outside the document (linked
  pictures, a script); nothing was fetched`, where it said `3 resources
  loaded from elsewhere, not counting hyperlinks; nothing was fetched`.
  A `<meta http-equiv=refresh>` with an address is `an address to reload
  from`, as go-fast-odf words a document's instruction to reload from an
  address. Counts do not change. Over the corpus, the message of the 97
  files that have one changes (68 dev, 29 held-out); nothing else does.
- **Pins go-fast-core v0.1.33** (after v0.1.31). The pin alone changes
  no output: over the public corpus (10,313 dev and 3,414 held-out
  files) and the repository's test data, with spans on and off, every
  document is the same as on v0.1.31.
- **Subtitle cues with no text** are counted under codes of their own,
  `srt.empty_cue` and `vtt.empty_cue` (info), instead of
  `input.repaired`: nothing is damaged or repaired, and core keeps a
  shared code for the event it describes. Over the dev set, 3 SubRip
  files change code; no WebVTT file has an empty cue.

## v0.8.6

Pins go-fast-core v0.1.31 (after v0.1.29).

- **The pin alone.** v0.1.30 and v0.1.31 add `Lines.AddTable`, rewrite
  `clean.Plain` with the same result, and keep `Append`'s text off the
  heap; this library's output does not change.
- Over the corpus with spans on, against v0.8.5: no dev file (of 10,313)
  and no held-out file (of 3,414) changes. User-space instructions over
  the 67 HTML and MHTML dev files, one command run per file: 1.764 to
  1.773 billion against 1.764 to 1.769 billion, the same within the
  spread of runs.
- The README's status line gives the release.

## v0.8.5

Pins go-fast-core v0.1.29 (after v0.1.28).

- **v0.1.28 took time in the square of a run's length** when cleaning
  removed a character from it (a control character such as the U+0080
  of `&#128;`): one at the end of a long paragraph could take seconds.
  v0.1.29 reads such a run in one pass. The output is the same as
  v0.8.4's for every corpus file (10,313 dev, 3,414 held-out, spans on).
  Release on this, not on v0.8.4.

## v0.8.4

Pins go-fast-core v0.1.28 (after v0.1.27).

- **A `<br>` inside a hidden element is hidden, and keeps the white
  space shown before it.** The break was written with no span, as shown,
  since only text opened a span with the page's reasons; it is now in a
  span with them, and core v0.1.28 keeps the space before it: in `four
  <span hidden><br></span>five.` the text is "four \nfive." with the line
  feed hidden, which shows "four five." as a browser does, where it was
  "four\nfive." with no span. No corpus file has one.
- **Text beyond ASCII is cleaned a run of words at once** (core
  `Append`): no output changes.
- Over the corpus with spans on, against v0.8.3: no dev file (of 10,313)
  and no held-out file (of 3,414) changes. Instructions per input byte,
  hardware counter, over the 67 HTML and MHTML dev files: the same
  (20.98 to 21.02 against 21.01 to 21.03).

## v0.8.3

Pins go-fast-core v0.1.27 (after v0.1.24).

- **A hidden passage's span gives the text the page shows** (core
  v0.1.26). The span covers the white space the page loses with the
  passage: in `<p>Visible one. <span hidden>Hidden.</span> Visible
  two.</p>` it is "Hidden. ", as a browser shows "Visible one. Visible
  two." with one space; a passage at the end of a block covers the line
  break before it, which the block drops once the passage is gone.
  Taking the spans out of the text now gives the text shown, where
  core's `DisplayedText` used to keep one space where two were left.
- **Styles and links cover no white space at their ends, no-break spaces
  included** (core v0.1.26): an italic, a superscript or a link no longer
  ends with a no-break space.
- **A hidden line end that ends a code block** no longer makes the whole
  block hidden: the line end is taken off code, and the span over it,
  which the new rule keeps, went with it while its reason stayed on the
  block. No corpus file had one.
- **Core v0.1.25** (`Builder.Pos`) changes nothing here, nor does
  **v0.1.27**, which only makes v0.1.26's builder faster: with it the
  output is the same, file for file.
- Over the corpus with spans on, against v0.8.2: 18 of 10,313 dev files
  change (and 4 of 3,414 held-out files), in spans only. Four are web
  pages (bundesregierung.de as HTML and as MHTML, go.dev, GOV.UK) whose
  hidden passages at the end of a block (cookie notices, dropdown help)
  now cover the line break before them; the text without hidden content
  is the same. Fourteen are XML files read as HTML (feeds, DILA, PubMed,
  NewsML), where an italic, superscript or link ended with a no-break
  space.
- Speed, in instructions per input byte through the hardware counter,
  one thread, spans on, against v0.8.2, over the 67 HTML and MHTML dev
  files: 0.6 % more (21.02 against 20.90); 0.5 % on the 53 with no
  hidden content, the cost of core's rule for white space at the ends of
  styles and links; 0.7 % on the 14 with hidden content, where core also
  builds the text shown. A page that reopens 64 formatting elements in
  every paragraph (`TestWorstCase`): 10.5 % more (3,809 against 3,448).

## v0.8.2

Pins go-fast-core v0.1.24 (after v0.1.23).

- **Subtitle spans cover no white space at their ends.** SubRip and
  WebVTT text has its own reader, which trimmed spaces and line feeds at
  a span's start only: a bold "This is a " kept its space, and an italic
  that ended after a line end kept the line feed (4 of 10,313 dev files,
  all WebVTT).
- **Subtitle text is built by core's `blocktext`,** as HTML's is: white
  space kept as written (`Keep`), spans opened and closed
  around their text, ligatures written as letters, control characters
  removed and counted. What changes, the builder's rules: spans of the
  same style with only white space between them are one (3 of the 4 dev
  files above: a bold "This is a" and "test subtitle" split by a
  timestamp tag are one span), and the line and paragraph separators
  (U+2028, U+2029) are line feeds (2 dev files).
- **Core v0.1.24:** a span opened before a tab kept as written (CSS `pre`,
  subtitles) no longer covers the tab. No dev file had one. The rest of
  v0.1.24 (`Cut`, `AppendClean`, `hidden.Settle` taking spans in any
  order) changes nothing here: built on core with the tab fix alone and
  on v0.1.24, this release gives the same output for every corpus file.
- Over the corpus with spans on, against v0.8.1: 6 of 10,313 dev files
  change, all WebVTT, and no held-out file; nothing else changes (no
  block, warning or count). Speed over the 140 subtitle dev files, one
  thread: 10.2 % fewer instructions, 2.9 % more cycles (more branch and
  instruction-cache misses). Other formats do not change.

## v0.8.1

Pins go-fast-core v0.1.23 (after v0.1.21).

- **Spans that say the same, a space apart, are one span,** core's
  `blocktext` rule from v0.1.23: a span with the same style, link and
  display reasons as the last, with only white space between them,
  extends it over that white space. Over the corpus with spans on,
  against v0.8.0, the spans of 75 of 10,313 dev files change (and 34 of
  3,414 held-out files), and nothing else: in each block that changes,
  the same text is covered in fewer spans. Two hidden runs with a shown
  space between them are one span again, as in v0.7.5.

## v0.8.0

Pins go-fast-core v0.1.21 (after v0.1.18).

- **The text of a block is built by core's `blocktext`,** in place of this
  library's own buffer. It collapses white space as CSS asks (`Collapse`,
  `Keep` for `pre`, `KeepLineEnds` for `pre-line`), keeps the spans of
  inline elements true through line breaks (the bug v0.7.5 fixed here and
  go-fast-xml fixed in its own builder cannot come back), cleans the text
  and places display reasons. Code is read through it too, verbatim, as
  before.
- **What changes in the output,** the builder's rules, the same in every
  library that uses it. Over the corpus with spans on, 35 of 10,313 dev
  files change (and 11 of 3,414 held-out files):
  - **A span covers no white space at its ends** (26 files): a link that
    ended in a line break covered `"3 Supporting apps\n"`, now
    `"3 Supporting apps"`.
  - **Spans come in the order their elements close,** display spans among
    style and link spans; before, display spans came first.
  - **Two hidden runs with a shown space between them stay two spans,**
    where this library merged them over the space.
  - **Line tabulation, next line (U+0085) and the line and paragraph
    separators (U+2028, U+2029) are line ends,** as core's `clean` reads
    them: collapsed with other white space, or kept as line feeds. Before,
    vertical tab and next line were removed (and counted) and the
    separators kept as written. In text read as HTML only; plain text,
    CSV, JSON and YAML are read as before.
  - **No space is added after white space kept as written** (the end of a
    `pre` in a table cell kept eight spaces and gained a ninth).
- **Speed,** in instructions against v0.7.5, one thread: -0.7 % over the
  129 HTML, MHTML and Markdown dev files, -0.3 % over the 404 dev files
  with JSON, YAML and subtitles.

## v0.7.5

- **Spans after a line break that takes white space.** Under CSS
  `white-space: pre` or `pre-wrap`, white space is in the text when an
  inline element opens after it. A `<br>` then takes that white space
  off, and the element's span kept the start it had recorded, past the
  text that was left. The span started late, inside a character (which
  `Validate` refuses) or a character or more into the element's text
  (which nothing caught). The start is now where the break left the
  text. Found by a survey of the libraries' span arithmetic, after
  go-fast-xml found the same bug in its own builder. Only output with
  spans on (`-spans`) can change; over the corpus, with spans on, no file
  changes.

## v0.7.4

Pins go-fast-core v0.1.18 (after v0.1.13).

- **The warning for bytes not valid in the encoding writes "UTF-8"**
  for UTF-8, where it wrote the label "utf-8", as go-fast-ooxml,
  go-fast-xml and go-fast-pdf write it. Other encodings keep their label
  ("not valid big5"), as go-fast-xml's do. Over the corpus, three dev
  JSON files and two held-out files change, in that message only.
- **Front matter values are cut with core's `charset.CutUTF8`,** in place
  of a copy of it; the output is the same.

## v0.7.3

- **The warning for bytes not valid in the encoding says "read as
  U+FFFD"** too, where it said "appear as": some of those bytes are in
  no text given (a script's, a style sheet's). It also says "1 byte
  sequence is", where it said "1 byte sequences are". Over the corpus,
  three dev JSON files and two held-out files change, in that message
  only.

## v0.7.2

- **The warning for a character reference that names no character says
  "is read as U+FFFD"** ("N character references name no character …
  and are read as U+FFFD"), where v0.7.1 said "appear as". The count
  takes in every reference read, also in an attribute whose value does
  not reach the output, so "appear" was not always true. The series
  uses these words alike (go-fast-ooxml v0.7.1 already does).

## v0.7.1

- **A character reference that names no character is warned of.**
  `&#0;`, a reference to a surrogate or to a number past U+10FFFF was
  already read as U+FFFD, as the HTML standard says, but nothing said
  so. It is now counted in a `text.unmapped_glyphs` warning of its own
  ("N character references name no character … and appear as U+FFFD"),
  beside the one for bytes not valid in the encoding. In HTML, XHTML,
  EPUB chapters, MHTML, iframe `srcdoc` documents, Markdown (text, link
  addresses and titles, definitions, a code fence's info string),
  notebooks and WebVTT. A reference to U+FFFD itself is not counted.
  go-fast-core v0.1.14 counts the same in XML
  (`xmlscan.Stats.CharRefsReplaced`), for go-fast-xml and the Office
  readers to report alike. No file of the corpus has such a reference:
  every output is the same as v0.7.0's.
- **README:** the paragraph on the legacy encodings described this
  library's tables before v0.7.0 (ISO-2022-JP not decoded, user-defined
  areas U+FFFD). It now describes go-fast-core's `charset`, which v0.7.0
  reads with.

## v0.7.0 (2026-11-27)

- **go-fast-core's shared packages** (core v0.1.13, was v0.1.6 in the
  last release): text is decoded with its `charset`, character references
  resolved with its `entity` and MHTML read with its `rfc822`, in place of
  this library's `internal/charset`, `internal/entity` and
  `internal/mimepart`, which moved there. The same code, with what the
  other libraries' copies added:
  - **ISO-2022-JP is decoded** (it was refused with
    `html.charset_unsupported`). Three dev MHTML files in the corpus have
    their subject, an encoded word in ISO-2022-JP, decoded; three held-out
    files changed too.
  - **GBK byte 0x80 is the euro sign** (it was U+FFFD: the table, made
    from Python's codec, lacked it).
  - More labels: `cp932`, `cp936`, `cp949`, `cp950`, `windows-936`,
    `windows-950`, `cp874`, `cp10000`, `latin9`.
  Every other file of the corpus (html, mht, epub, md, srt, vtt, json,
  jsonl, yaml) gives the same output; reading takes the same
    instructions (within 0.2 %).
- `gofasthtml -stored=` also accepts `shape_data` and `linked_data`, the
  stored kinds go-fast-ooxml's Visio drawings use (core v0.1.10).

## v0.6.0 (2026-11-26)

- **JSON and YAML are cut along their structure**, no longer every 1,000
  lines. A top-level value of at most the block size is one block; a
  longer one is split into its members, packed into blocks whose members
  span at most the block size (with their indentation, key line and
  comments around), a longer member split in turn, so that no value is
  cut. The block size is 1 KiB by default (`DefaultDataBlockBytes`: 280 to
  540 tokens on average over the corpus, by tokenizer and format, near
  the 512 many embedding models read), set by
  `Extractor.DataBlockBytes` and the command's `-data-block-bytes`. A block is the text as
  written, with the comments around its members; `Loc.Anchor` is the
  path of its first member (`spec.containers[0]`), `Attrs["path_end"]`
  that of its last; in a YAML file of several documents,
  `Attrs["document"]`. See the README's "JSON and YAML".
- **Records are tables.** In a split array or sequence, a run of two or
  more objects whose values are all scalars is a table: a header row of
  their keys, a row per record with its location and path, a cell the
  value as written (strings in their quotes, escapes decoded). A
  top-level array of records is a table at any length. The key line and
  the comments before a table are a `code` block of their own at the
  container's path; a comment between two records ends the run there; a
  comment after a split container's last member is kept in a block, and
  the comments after a document's last value (after its closing
  brackets) are a block of their own. An object with a key twice is not
  a record, nor one with a comment inside it (a row holds values only),
  nor a YAML mapping with an anchor or a tag; a YAML cell keeps its anchor and tag as written
  (`&who "Ann"`). Header and cells have ligatures written as letters.
  Long lines (minified JSON) and deep paths cost time and memory linear
  in the input.
- **JSON Lines** (`.jsonl`, `.ndjson`, `.jsonlines`), and a `.json`
  holding several values, is a sequence of values; a line that is not
  JSON is a block as written; in a file named as JSON Lines, that is its
  one line, and the next line is read as a value; a value nested deeper
  than 512 is kept as written, with `limit.exceeded` counting them.
  JSON with comments and trailing commas (`.jsonc`, `tsconfig.json`) is
  read.
- **YAML is parsed** with a YAML 1.2 parser of the library's own
  (`internal/yaml`), which passes all 402 cases of the YAML test suite.
  Text that is not JSON or YAML is read as lines as before, with
  `Extra["json.syntax_error"]` or `["yaml.syntax_error"]`. Nesting
  deeper than 512 is read as lines with `limit.exceeded` and no syntax
  error; text cut by the decode budget has no syntax error. JSON whose
  encoding is not certain is read as UTF-8 (RFC 8259) instead of being
  refused.
- **Markdown front matter** (YAML between `---` lines, TOML between
  `+++`) is no longer read as a thematic break and a heading: it is the
  first block, a code block with `Attrs["front_matter"]`, and its values
  go to the metadata (title, authors, description, keywords and tags,
  language, dates) and to `Extra["front_matter.<key>"]`. Front matter
  that is not YAML but is `key: value` lines (Cursor's rules) is read
  line by line, with `input.repaired`. A YAML null (`~`, `null`, nothing)
  or an empty string is no title, author, keyword or date: a key with
  only that is in `Extra["front_matter.<key>"]` as written (`~`, `null`,
  `""`), as is a null in a list there; a null in a list of authors or
  keywords is left out of it. The keys of a TOML array of tables are not
  read; metadata values have ligatures
  written as letters. A list joined into one value is cut at 64 KiB;
  values whose key path is over 1,024 bytes are left out; authors and
  keywords stop at 256; each with `limit.exceeded`. `Detect` reads
  `.mdc`, `.qmd` and `.rmd` as Markdown.
- Corpus: 240 new public files (JSON, JSON Lines, YAML, Markdown with
  front matter: OpenAPI, Kubernetes, Helm, GitHub workflows,
  rails-i18n, Anthropic skills, Copilot and Cursor rules, MDN in English
  and French, Hugo, Jekyll). No error, Validate failure or panic; every
  code block's text is the input at its location.

## v0.5.0 (2026-11-25)

- **Web pages saved as one file (MHTML, `.mht`, `.mhtml`)**, format `mht`, as Chrome, Edge, Internet Explorer, UnMHT and WebKit save them. The page is read as HTML into the body, with the images it shows taken from the file; images it does not show are stored manifest items, frames and other files embedded documents, style sheets and fonts not listed. The file's header adds the title, the date saved, the saving program and the page's address to the metadata. Images a page shows through `srcset` or `<picture>` are found in the file. `Detect` knows the extensions and the header of a saved page. The command reads `.mht` and `.mhtml` files in a directory, takes `-as mht`, and reads an HTML child with the charset of its media type. Over the public corpus's 40 MHTML files (Chromium's test files and pages saved by Chrome): no error, no Validate failure.
- **Subtitles and captions: SubRip (`srt`) and WebVTT (`vtt`).** One part
  of kind `body`, a `paragraph` per cue in file order: its text as a viewer
  sees it (markup removed, WebVTT character references decoded, lines
  joined with `\n`), `Loc.Offset`/`Length` from the cue's identifier or
  timing line to its last text line, `Loc.Anchor` the WebVTT identifier or
  SubRip number, and `Attrs` `start` and `end` (`HH:MM:SS.mmm`),
  `settings` and `voice`. With `Options.Spans`, bold, italic and underline.
  WebVTT `NOTE` blocks are notes stored as markup comments where they
  stand, `STYLE` blocks go to the stored part, `REGION` definitions and
  header lines to `Metadata.Extra` (`vtt.`), `Language` to
  `Metadata.Language`. `Detect` reads `.srt`, `.vtt`, `.webvtt` and the
  WebVTT signature; the command has `-as srt` and `-as vtt`. UTF-32 with a
  byte order mark is decoded for these two formats; text of no certain
  encoding is refused with `ErrEncodingUnknown`, as plain text is. See
  the README's "Subtitles".
- Line ends CR LF, LF, CR and CR CR LF; in WebVTT only an empty line ends
  a block or the header; U+FEFF around a SubRip cue number is ignored.
  WebVTT tags nest up to `Extractor.MaxDepth`, deeper ones ignored with
  `limit.exceeded`. Reading is linear in the input: unclosed tags and
  override codes, long headers, repeated header keys and many voices
  were quadratic before release.
- Of the 57 SubRip and 83 WebVTT files of the corpus's dev set, 5 SubRip
  files in code pages not certain from their bytes (Arabic, Hebrew, Thai,
  Hungarian, Polish) are refused with `ErrEncodingUnknown`; the other 52
  give 4,859 cues, the WebVTT files 134 cues, 6 notes and 10 stored
  blocks. All read files pass `Validate`, with every block's words in the
  input at its `Loc` and one cue per line with `-->`
  (`TestSubtitleCorpus`).

## v0.4.4 (2026-11-24)

- **Fixed: the type of an image in a `data:` URI could be overwritten**
  by the next document read in the same process (v0.4.0 to v0.4.3). The
  type was a slice of the page (`strings.ToLower` returns its argument
  when it is lower case already), and the page's buffer goes back to a
  pool when the extraction ends. Read in a batch, an image's `mime` became
  bytes of a later page, such as `ml" targe`: 317 of 22,421 documents of
  go-fast's benchmark set read with 8 workers, 1,118 of the 9,835 pages of
  `bench/` with each buffer overwritten when it is given back. It is
  copied now. With each buffer overwritten, the output on those pages and
  on the corpus is the same as with no buffer reused: no other field of a
  document shared the page there.
- **The tests overwrite each buffer given back**, so that a document
  sharing it fails at once, not only when a later document happens to
  reuse the memory: `TestInputReused` compares each document read with and
  without it, and `TestNoAliasOfPage` and `TestInputReused` have a `data:`
  image. Without the fix, four tests fail every time. Benchmarks run
  without it; outside the tests it costs one atomic load per document.

## v0.4.3 (2026-11-24)

- **An EPUB cut short is read as every go-fast library reads a cut zip**,
  with go-fast-core's `ziprecover` (go-fast-core v0.1.6, was v0.1.5):
  by its members' own headers, in order from the first byte, instead of
  by searching the file for header signatures. A header inside a
  member's data is no longer taken for a member, and each recovered
  member's CRC-32 is checked. A member damaged in the middle of the file
  now ends recovery there, where the search went on past it. The
  `input.repaired` warning says how many members were found and which
  one breaks off. On the 25 EPUBs of the corpus, whole and cut at twelve
  places, the text and JSON are unchanged but for that message.

## v0.4.2 (2026-11-24)

- **EPUB members are decompressed with go-fast-core's `inflate`**
  (go-fast-core v0.1.5, was v0.1.4), about twice as fast as
  `compress/flate`. Fifteen EPUBs read 20 times take 0.57 s instead of
  0.72 s. The output is byte-identical on the 25 EPUBs of the corpus. A
  damaged member keeps up to 32 KiB more of its text before the error.

## v0.4.1 (2026-11-24)

- **go-fast-core v0.1.4** (was v0.1.2): `Document.Text` and `Markdown`
  allocate their result once. The output is unchanged.

## v0.4.0 (2026-11-23)

Encodings the benchmark against Common Crawl found missing, a `<meta>`
declaration past the first 1024 bytes, and speed: about 1.75 times
faster with one worker and 2 times with 24 on the 9,835 pages of
`bench/`, the output of the speed work unchanged byte for byte.

### Encodings

- **Decoded now:** GB18030 (with its four-byte sequences), EUC-JP,
  IBM866, ISO-8859-2 to 8 (and 8-i), 10 and 13 to 16, KOI8-R, KOI8-U and
  x-mac-cyrillic, with the WHATWG Encoding Standard's labels, as declared
  in a `<meta>`, given as `Extractor.Charset`, or carried by a MIME
  `charset`. They were read as windows-1252 with
  `html.charset_unsupported`. The single-byte tables are generated from the
  standard's index files (`internal/charset/gen/gen_single.py`); GB18030
  and EUC-JP use go-fast-email's tables. ISO-2022-JP is still not decoded.
- **A `<meta>` past the first 1024 bytes.** When those bytes declare no
  encoding and the input is not valid UTF-8, a declaration in the first
  MiB is used, as the HTML standard's parser changes the encoding when it
  meets one, instead of the encoding recognised from the bytes.
- On the 9,835 Common Crawl pages of `bench/`, 16 read differently: 9
  pages in EUC-JP and 5 in ISO-8859-2 that were garbage, and 2 with a
  late `<meta>`; the pages refused for their encoding go from 10 to 7, and
  with each page's HTTP charset given, from 7 to 3 (pages that declare
  nothing).
- `TestDecodeDeclared` decodes texts written for the tests in each of
  these encodings back to the original exactly; `FuzzDoubleByte` covers
  GB18030 and EUC-JP.

### Faster

- **Memory reused from one document to the next.** The input buffer
  (HTML, Markdown, text, CSV, TSV, JSON, YAML, notebooks) and the blocks of
  the tree's nodes and attributes go back to pools when a page is done:
  a batch allocates 0.97 GB for 3,000 pages instead of 2.3 GB, and with 24
  workers reads the 9,835 pages of `bench/` in 0.82 s instead of 1.03 s,
  for a peak of about 300 to 400 MB. Nothing of a document refers to that
  memory: `TestInputReused` extracts a document of each format, then many
  that reuse its memory, and checks it did not change (and fails if a
  copy is taken out), also on eight goroutines at once. An EPUB's input is
  not reused.
- **Fewer passes over scripts, style sheets and attribute text:** a
  `<script>` or `<style>` of one text with nothing to drop is copied once;
  a `title`, `aria-label` or metadata value with nothing to collapse or
  drop is not rebuilt.
- **`GOGC` documented** (README): Go's default, 100, which the command
  and the library keep, uses the least memory; `GOGC=200` reads the batch
  with 24 workers in 0.70 s for a peak of about 730 MB, `GOGC=400` in
  0.63 s for about 1 GB. The choice of memory for speed is the user's.

- **The tokenizer copies nothing it need not.** Text, attribute values and
  names with no character reference are slices of the page, not copies,
  and a run of text is found with a byte search; the tree's text nodes are
  strings sharing that memory. What is kept past the extraction (link
  targets, anchors, names) is copied, so that a document does not hold its
  page; `TestNoAliasOfPage` checks every string of the result.
- **Fewer allocations:** the tree's nodes and the attributes of tags are
  allocated in blocks, and the list of blocks starts near the size a page
  of its length has. From 28 million allocations for 3,000 pages to 5.4
  million, and 3.6 GB to 2.5 GB.
- **The text buffer copies runs** of characters that need nothing done
  whole, found with a table of byte classes, instead of a character at a
  time.
- The scopes of the HTML standard's "has an element in scope" are bits on
  each element instead of maps; an address or name with no control
  character is not rebuilt; valid UTF-8 is checked once, not twice.
- With one worker the 9,835 pages take 5.8 to 6.0 s (10.3 s before), with
  24 workers 1.05 s (2.1 s); peak memory with 24 workers 199 to 231 MB (264
  MB). `BenchmarkCorpusPages` and `TestCorpusIdentity` (both on pages
  `GOFASTHTML_PAGES` lists, skipped without it) measure the speed and check
  the output against a run before a change.

## v0.3.0 (2026-11-23)

JSON and YAML as text; text that declares no encoding read in the one
its bytes are certainly in, or refused; the control characters removed
reported; and the links of inline elements that hold blocks given.
Requires go-fast-core v0.1.2.

For a file that is UTF-8 or declares its encoding, the output differs
from v0.2.0 only in spans (below) and in the new warning
`text.control_characters_removed`. A file named `.json`, `.jsonl`,
`.ndjson`, `.geojson`, `.yaml` or `.yml`, which `Detect` read as plain
text, is now read in its format.

- **New formats `json` and `yaml`** (`application/json`,
  `application/yaml`), detected by the name only. One part of kind `body`
  of `code` blocks whose language is the format, their text as written
  (indentation and ligatures kept, control characters dropped, line ends
  LF, CR LF or CR), nothing parsed. A YAML file has a block per document
  (`---`, and after `...`); a long document is split at line ends into
  pieces of about 1,000 lines and 256 KiB, the later ones `Continued`,
  which joined with line feeds give it back. A line is never cut. Each
  block is located by byte offset. Where the text budget runs out, the
  number of lines not read is given.
- **Command.** `-as json|yaml`; a directory includes these files.
- `FuzzData`, in CI's fuzz smoke step.

### Text that declares no encoding

Input with no byte order mark, no `Extractor.Charset` and no `<meta>`
declaration that is not valid UTF-8 was read as windows-1252, as the
Encoding standard says, which made Japanese, Chinese, Korean and Russian
text garbage. Its encoding is now recognised from its bytes where one is
certain, and the input is refused where none is. Input that is valid
UTF-8 or declares its encoding is not judged, and reads as before.

- **Recognised**: UTF-8 with damaged bytes, UTF-16 without a byte order
  mark (but Han text), Shift_JIS, EUC-KR, GBK, Big5, windows-1251, and
  windows-1252 for text whose accented letters stand alone in words and
  show nothing of another Latin code page. The tests are in the README;
  the 1,000 most frequent Chinese characters come from the Unicode
  Consortium's Unihan database (`internal/charset/common.go`, see
  `NOTICE`).
- **`text.encoding_detected`** (warning; a go-fast-core v0.1.2 code) names
  the encoding a document was read in when it was recognised from its
  bytes.
- **`ErrEncodingUnknown`** (wraps `gofastcore.ErrUnsupported`) for input
  whose encoding is not certain, with a message that says to give it with
  `Extractor.Charset` (command: `-charset`). A chapter of an EPUB is read
  as windows-1252 instead, with the warning.
- **Measured** on Wikipedia articles in 30 languages in the code pages of
  each: no file and no window of 1 KiB or more read in a wrong encoding.
  The time is bounded: at most about 0.25 ms a file, 2 to 14 µs for 1 KiB.
- **Input that is valid UTF-8 but has zero bytes** is tested for UTF-16
  first, since UTF-16 of ASCII and Cyrillic is valid UTF-8.
- A page of the public corpus (`tika-big-preamble.html`) that declares
  windows-1251 after its first 1,024 bytes, too late for the prescan, was
  garbage and now reads as Russian.
- The double-byte code pages' tables are found by a switch instead of a
  map, for every character decoded.

### Control characters removed are reported

Control characters with no meaning as text (NUL, ESC, vertical tab, the
C1 controls) were removed from text silently, as the text conventions
require. They are now counted, and the part (or, for the metadata and an
EPUB's table of contents, the document) has `text.control_characters_removed`
(info, a go-fast-core v0.1.2 code) with the count. Tab, line ends and form
feed are not counted, nor what is removed from addresses and names. This
library now requires go-fast-core v0.1.2.

### Faster

- **Text not in UTF-8 is located as fast as UTF-8.** Finding each
  block's byte range in a windows-1252, UTF-16, Cyrillic, Shift_JIS,
  GBK, EUC-KR or Big5 file decoded up to 4 KiB of the file again for
  each block; the map back to the source now goes on from where it last
  stopped. 4 MiB of short paragraphs in windows-1252 took 1.3 s and
  takes 48 ms (UTF-8: 31 ms); in UTF-16, 1.7 s and 57 ms. The output is
  the same, byte for byte.

### Fixed

- **Spans of an inline element that holds a block.** A link or style
  around block content (`<a><h3>…</h3><p>…</p></a>`, the "card" of news
  and government sites, or `<b>…<p>…</p>…</b>`) had a span only on its
  last block, from the offset its text had in the block before: the part
  in the earlier blocks had none, and the span could start in the middle
  of a character, which `Validate` rejects. Each block now has the
  element's span over its own part. On four pages of the public corpus,
  193 links that were missing are given; no span moved or went. Output
  without spans is unchanged.

## v0.2.0 (2026-11-22)

Comma- and tab-separated values, and Jupyter notebooks. Output for the
other formats is unchanged; a file named `.csv`, `.tsv`, `.tab` or
`.ipynb` that `Detect` read as plain text (or HTML) is now read in its
format.

### CSV and TSV

- **New formats `csv` and `tsv`** (`text/csv`, `text/tab-separated-values`),
  detected by the name only (`.csv`; `.tsv`, `.tab`), never by content.
  One part of kind `sheet`, named by the file; its rows are `table`
  blocks, padded to the widest row, split every 1,000 rows (or 2^20
  cells) with `Continued` and an A1 `Loc.Range` on each piece. Trailing
  rows with no text are left out. No header row is inferred; cells are
  text.
- **The delimiter**: an Excel `sep=` first line, the new
  `Extractor.Delimiter`, tab for `tsv`, or sniffed among `,` `;` tab `|`
  for `csv`; recorded in `Metadata.Extra["delimiter"]` and
  `["delimiter_source"]`.
  The delimiter is written `U+XXXX` when it is a control character other
  than tab or a ligature. A first row longer than the 64 KiB sniffing
  window is skipped so that the rows after it decide.
- **`Extractor.Header`** declares a header row (MIME `header=present`).
- **Quoting**: on by default for csv and tsv alike (Excel, pandas,
  Python's `excel-tab`); the new `Extractor.NoQuotes` (`-no-quotes`)
  reads quotes as characters, as IANA's `text/tab-separated-values` has
  it.
- **Rows with no text** are decided after control characters are
  dropped: a trailing row of control characters is left out, and a file
  of them alone has no table and `part.no_text`.
- **Lenient RFC 4180 reading**, with one `input.repaired` per part giving
  the number of rows output with a quote outside the rules (rows the
  text budget refuses are not counted, nor are their cut fields).
- **Bounds**: fields past column 16,384 (`MaxCSVColumns`) and field text
  past 1 MiB (`MaxCSVField`) give `limit.exceeded` with a count; the text
  budget cutting the sheet gives the number of rows not read.
- **Command**: `-as csv|tsv`, `-delimiter`, `-header`; directories give
  their `.csv`, `.tsv` and `.tab` files. An EPUB's embedded CSV is not
  handed to the CSV reader (unchanged).
- `FuzzCSV`.

### Jupyter notebooks

- **New format `ipynb`** (`application/x-ipynb+json`), detected by the
  name only, never by content: notebook format versions 4 (4.0 to 4.5)
  and 3. One part of kind `body`, the cells in order, each read on its
  own. Versions 1 and 2 give `ErrUnsupported`; input that is not a JSON
  object with cells, `ErrMalformed`.
- **Cells.** Markdown cells are read as Markdown, with their attached
  images (`attachment:name`). Code cells are a `code` block with the
  notebook's language. Raw cells are a `code` block with no language.
- **Outputs** follow their cell, each block with `Attrs["output"]`
  (`AttrOutput`): `stdout`, `stderr`, `execute_result`, `display_data` or
  `error`. Of an output's representations the one JupyterLab prefers is
  read: HTML (a DataFrame is its table), Markdown, LaTeX (a `formula`
  block), an image, then plain text. Printed text and tracebacks are read
  as JupyterLab shows them: escape sequences left out, backspaces
  taking out a character, carriage returns writing over their line.
- **What the notebook declares.** A collapsed input or collapsed outputs
  are `hidden`.
- **Location and metadata.** A cell's `id` is `Loc.Anchor` of its blocks.
  The title, authors, kernel, language and its version, and the format
  version go to `Metadata`.
- **Bounds.** Where the text or decode budget runs out the body is cut
  off, with the number of cells not read; a value of the wrong JSON type
  is left out, with one `input.repaired` and the count.
- **Command.** `-as ipynb`; a directory includes `.ipynb` files.
- `FuzzNotebook`, in CI's fuzz smoke step.
- **Internal.** Reading an HTML page into blocks and reporting what the
  walk found are now two steps (`walk`, `report`), so that a notebook's
  cells can be walked one by one and reported once; the output of every
  other format is byte-identical over the corpus.

## v0.1.2 (2026-11-22)

Every fixed bound that cuts a string of the output now reports it with
`limit.exceeded` (severity error), once per bound per part, with a
count, as the series' rule says. Output for input that reaches none of
these bounds is unchanged.

- **`html.metadata_truncated` is no longer raised**; the constant
  `WarnMetadataTruncated` stays, deprecated. Its cases are
  `limit.exceeded` on the document: metadata values over 64 KiB (HTML
  `<title>` and `meta` values, EPUB package metadata text), `author` and
  `keywords` declarations past 256, Dublin Core elements past 4,096. A
  value is counted only where it is used (a second `description` is not).
- **`<html lang>` over 64 bytes**, left out of `Metadata.Language`, now
  gives the document `limit.exceeded`.
- **An `id` (or an `a`'s `name`) over 1,024 bytes**, not used as
  `Loc.Anchor`, and **a code block's language over 64 bytes** (HTML class
  or Markdown info string), left out of `Attrs["language"]`, now give the
  part `limit.exceeded` with the count.
- **An EPUB chapter's `<title>` over 64 KiB**, cut as the chapter's name,
  gives the chapter `limit.exceeded`. The chapter's other metadata, which
  the document does not use, gives no warning (before, any of it gave the
  document `html.metadata_truncated`).
- **EPUB manifest items and spine entries past 2^20**, left out, now give
  the document `limit.exceeded`.
- **Number attributes** (`start`, `value`, `colspan`, `rowspan`, `width`,
  `height`) are no longer cut to their first 12 characters, which read a
  longer number as a different one: up to 18 digits are read in full,
  and a longer number is invalid and ignored.

## v0.1.1 (2026-11-22)

- Built on go-fast-core v0.1.1: a part or document keeps at most 1,000
  warnings, and the rest are counted in one `warnings.omitted` warning.
Fixed bounds that cut or dropped content without saying so, and a warning
that could repeat without bound. Output for input that reaches none of
these bounds is unchanged, with two exceptions: an EPUB whose
`encryption.xml` is damaged, truncated or otherwise unreadable now has
its content withheld (below) instead of being read as if it had no
encryption, and an EPUB with encrypted images now says so where they
stand.

- **EPUB `encryption.xml` that cannot be read in full** (larger than
  16 MiB or the decode budget, listing more than 2^20 members, damaged,
  or XML that cannot be read to its end) no longer counts as no
  encryption, which read encrypted chapters as text. Which members are
  encrypted is then not known, so every member but `mimetype`,
  `META-INF/` and the package document is treated as possibly encrypted:
  no chapter, navigation document, NCX, image data or embedded document
  is read. With every selected chapter withheld the result is
  `ErrLimitExceeded` (too large, too many members) or `ErrMalformed`
  (damaged); a chapter withheld in a document that is returned carries
  `part.failed` and `epub.encrypted`, the stored part `epub.encrypted`
  for its images without data, and the document `limit.exceeded` or
  `epub.encrypted`.
- **EPUB text budget.** When the text budget stops the reading of
  chapters, the document carries `limit.exceeded` naming the chapter it
  was reached in and what was not read, as the publication has them: the
  later chapters, the stored part (the scripts, styles and form values of
  the chapters read), the images of the manifest no chapter read shows
  (some may be ones a later chapter shows) and the embedded documents. A chapter
  whose name was left out for the budget carries `limit.exceeded`, once:
  when the budget also cut the chapter's text, that warning says the
  name was left out too. Before, a budget spent on a chapter's name ended
  the publication there silently. When the budget stops the manifest's
  other items, the document says how many images and embedded documents
  were not read (the item it stopped at counted there only), and carries
  the stored part's warnings when there is no stored part.
- **EPUB chapter limit.** Past `Limits.MaxParts`, the document's
  `limit.exceeded` names what was not read, as the text budget's does,
  no longer only "the rest".
- **EPUB embedded documents past the decode budget** give the document
  one `limit.exceeded` with their number, besides each child's
  `child.not_extracted`.
- **EPUB table of contents.** A navigation document or NCX larger than
  16 MiB (or the decode budget), more than 100,000 entries, lists nested
  deeper than 64 levels and titles longer than 4 KiB are reported with
  `limit.exceeded`, once each. A title is cut at 4 KiB whether its text
  is one node or several (before, one long text node was not cut, and the
  NCX's last entry at the bound lost its title).
- **EPUB metadata.** The text of a metadata element is cut at exactly
  64 KiB however it is split (before, only text in several pieces was
  cut), and Dublin Core elements past 4096 are counted; both carry
  `html.metadata_truncated`.
- **EPUB images.** An image whose data passes the decode budget gives
  its chapter, or the stored part for an image no chapter shows,
  `limit.exceeded` with the count (before, a stored image's data was
  dropped silently). An image given as a `data:` URI whose bytes pass the
  decode budget is not decoded, so it has no ID and no data; its part
  now carries `limit.exceeded` with the count, in every images mode
  (before, with `ImagesData` it counted under `image.unsupported_encoding`,
  and otherwise it had no warning). `image.unsupported_encoding` now
  counts only images that could not be read or decoded for other reasons
  (a malformed `data:` URI, a damaged member).
- **EPUB encrypted images.** An image a chapter shows that
  `encryption.xml` lists is no longer read as data: its block has no
  data, and the chapter carries `epub.encrypted` with the count. An
  image no chapter shows that is (or, when `encryption.xml` was not read
  in full, may be) encrypted gives the stored part `epub.encrypted` with
  the count.
- **EPUB `container.xml` or package document larger than 16 MiB** is
  `ErrLimitExceeded`, no longer `ErrMalformed`.
- **`html.charset_unsupported`** is one warning for an EPUB, with the
  number of chapters and each label (the first 8) with its count, no
  longer one per chapter.
- **Tree builder bounds.** More than 64 formatting elements open at once
  (the earliest are not reopened after a block), the bound on formatting
  elements reopened (past it they are not put in the tree), and a `style`
  attribute longer than 16 KiB (declarations past it are not read) each
  give the part `limit.exceeded` once: these lose spans, anchors or a
  declared display, never text. The bounds are unchanged.

## v0.1.0 (2026-11-21)

The first release. Built on go-fast-core v0.1.0, schema `0.2`.
Standard library and go-fast-core only.

- **HTML.** An HTML5 tokenizer and tree builder of its own that recover
  from tag soup the way browsers do. One `body` part; blocks with their
  byte range in the source and the `id` of their element; metadata from
  `<title>`, `<meta>` and `<html lang>`; `iframe srcdoc` read in place.
  Script and style text and `<input type=hidden>` values go to a `stored`
  part; markup comments are stored data where they stand.
- **Markdown.** CommonMark 0.31.2 (all 652 spec examples pass) with the
  GFM tables, strikethrough, task lists and extended autolinks, rendered
  to HTML and read by the HTML path, located in the Markdown source.
- **Plain text.** Paragraphs split at blank lines and form feeds, line
  breaks kept.
- **EPUB 2 and 3.** A `chapter` part for each spine item, read as XHTML;
  Dublin Core metadata; the navigation document or NCX as `Outline`;
  images no chapter shows in the `stored` part; other manifest items as
  children; encrypted resources reported and not read.
- **Display.** Only what the file declares: `hidden` (the `hidden`
  attribute, inline `display: none`, `visibility: hidden`/`collapse`, SVG
  `display`/`visibility` attributes, `template` content) and `no_ink`
  (inline `opacity: 0`, a colour with alpha 0). Stylesheets and scripts
  are not evaluated; nothing is fetched.
- **Encodings.** UTF-8, UTF-16LE, UTF-16BE, windows-1252, windows-874,
  windows-1250 to windows-1258, macintosh, Shift_JIS, GBK, EUC-KR and
  Big5 with HKSCS, by their WHATWG labels; chosen by byte order mark,
  `Extractor.Charset`, `<meta>` prescan (HTML), UTF-8 validity, else
  windows-1252.
- **Format detection.** `Detect` by file extension, else by content.
- **Command** `cmd/gofasthtml`: JSON, Markdown or text for files,
  directories and standard input. Flags: `-format`, `-as`, `-charset`,
  `-parts`, `-max-archive-members`, `-o`, `-images`, `-spans`,
  `-max-depth`, `-max-input-bytes`, `-max-decoded-bytes`,
  `-max-text-bytes`, `-quiet`, `-version`, and the go-fast series' shared
  render flags `-furniture`, `-stored[=kinds]`, `-part-markers`,
  `-children` and `-exclude-display[=reasons]`.

## Before v0.1.0

### Core v0.1.0

- go-fast-core pinned at its v0.1.0 tag. Nothing changes here: since
  `4499357` core changed documentation, and `TextBudget.Take` now takes a
  negative amount as 0, which this library never passes.

### Core 4499357: closed value sets, shared render flags

- go-fast-core pinned at `4499357`. The stored kinds `manifest_item` and
  `stylesheet` and the note type `attribute` are now core's
  (`gofastcore.StoredManifestItem`, `StoredStylesheet`, `NoteAttribute`);
  `StoredManifestItem` and `StoredStylesheet` here are the same values.
  `StoredKindNames` is removed: core's `StoredKindNames()` lists every kind.
- Command: the render flags are core's `AddRenderFlags`; their names,
  values and errors are unchanged, and `-stored`'s help text gives core's
  examples.

Development history. Nothing was released before v0.1.0.

### Core d4cd8e2

- go-fast-core pinned at `d4cd8e2`: `Validate` now rejects an inferred
  `thematic_break`; this library emits only declared ones and passes.

### Declared, not judged

- go-fast-core pinned at 05bbddb, schema `0.2`. `Hidden` is now `Display`, with the reasons `hidden` and `no_ink`; JSON key `display`.
- Only what the page declares is reported: the `hidden` attribute, inline `display: none`, `visibility: hidden`/`collapse`, `opacity: 0`, a colour with alpha 0, SVG `display`/`visibility` attributes, and `template` content (newly `hidden`).
- Removed, with their code: the `tiny`, `low_contrast`, `off_page` and `clipped` checks and the inline-style parsing that served only them (font size, background, offsets, clip); the out-of-proportion (outlier) rule for comments, attribute text and form values, with its single-token exemption; `Document.HiddenChecked`; the warnings `text.hidden` and `text.unshown_outlier`.
- The `hidden` attribute on the EPUB 3 navigation document's `nav` and `ol` elements is now reported like any other declaration (the exemption is removed).
- Invisible characters are no longer scanned for or reported; they stay in the text.
- Command: `-exclude-hidden` is replaced by `-exclude-display[=hidden,no_ink]`.
- Command: `-furniture`, `-stored` and `-part-markers` added, the render flags shared by every go-fast command; `-exclude-display`'s help text matches theirs, and its error for an unknown reason names only `hidden, no_ink`.
- go-fast-core pinned at 787b056 (adds `RenderOptions.Children`). Command: `-children` (default true) renders embedded documents, an EPUB's documents beside its chapters, in Markdown and text, each after a line naming it; `-children=false` leaves them out. An EPUB with such documents now prints them in text and Markdown by default.
- go-fast-core pinned at ebecf3c (adds `RenderOptions.StoredKinds`, `StoredMarkupComment`, `StoredKindNames`).
- A markup comment (`<!-- -->`, in HTML, raw HTML in Markdown and EPUB chapters) is stored data: still a `note` where it stands, now with `Attrs["stored"]` `markup_comment` and without `type=comment` (core's `NoteComment` is a reviewer's comment). Comments are no longer in default text and Markdown. New public `StoredStylesheet` and `StoredKindNames` (`manifest_item`, `stylesheet`).
- Command: `-stored[=kinds]`: alone, `=true` or `=all` every kind; `=false` or `=` off; `=k1,k2` (or `k1+k2`) those kinds only; any other name is an error listing the kinds, exit status 2.
- Encodings: windows-874, windows-1250 to windows-1258, macintosh, Shift_JIS (code page 932), GBK (936), EUC-KR (949) and Big5 (950) are decoded, with their WHATWG labels, from tables copied from go-fast-rtf (b756076). They were read as windows-1252 with `html.charset_unsupported` before. `gb18030` is still not decoded.
- Big5 includes HKSCS: pairs code page 950 leaves undefined are read from `big5-hkscs.txt` (generated from Python's `big5hkscs` codec), including characters above U+FFFF, and 0x8862, 0x8864, 0x88A3, 0x88A5 decode to a letter and a combining mark. They were U+FFFD before.
- `iframe srcdoc`: the document in the attribute is parsed as HTML and its blocks come in place, where the iframe stands, located at the iframe; the iframe's own display reasons apply to all of it. Nesting counts against `Extractor.MaxDepth` (`limit.exceeded` when a srcdoc is at the limit), and its bytes and text against the decode and text budgets. Its `title`, `meta` and `lang` are not taken as the page's metadata. Before, srcdoc was not read.
- `Extractor.Charset` (command: `-charset`): the encoding the input comes with, as a MIME charset label; after a byte order mark, before `<meta>` and detection. A label not decoded is ignored with `html.charset_unsupported`.
