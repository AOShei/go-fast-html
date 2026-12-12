package gofasthtml

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-html/internal/blocks"
	"github.com/go-fast-docs/go-fast-html/internal/epub"
)

// Defaults for EPUB.
const (
	// DefaultMaxArchiveMembers bounds the number of files in an EPUB's
	// zip archive, and the number of parts of an MHTML file.
	DefaultMaxArchiveMembers = 100_000
	// DefaultMaxParts bounds the chapters read when Limits.MaxParts is
	// zero.
	DefaultMaxParts = 100_000
)

// Warning codes raised while an EPUB is read.
const (
	// WarnNonLinear: the chapter is marked linear="no" in the spine: a
	// reading system shows it only when it is linked to (notes, answers).
	// It is extracted in its place in the spine.
	WarnNonLinear = "epub.non_linear"
	// WarnEncrypted: resources of the publication are encrypted (DRM)
	// and were not read. Font obfuscation is not counted. Also: the
	// chapter may be encrypted, META-INF/encryption.xml not having been
	// read in full, and was not read.
	WarnEncrypted = "epub.encrypted"
	// WarnMimetype: the archive's mimetype member is missing or does not
	// say application/epub+zip; the archive was read as an EPUB all the
	// same.
	WarnMimetype = "epub.mimetype"
)

// StoredManifestItem is the Attrs["stored"] value of an image the
// publication stores and no chapter shows. It is core's
// gofastcore.StoredManifestItem.
const StoredManifestItem = gofastcore.StoredManifestItem

// StoredStylesheet is the Attrs["stored"] value of the text of a style
// element, kept in the stored part. It is core's
// gofastcore.StoredStylesheet.
const StoredStylesheet = gofastcore.StoredStylesheet

// epub reads an EPUB publication.
func (e *Extractor) epub(ctx context.Context, doc *gofastcore.Document, src []byte, opts *gofastcore.Options,
	text *gofastcore.TextBudget, decode *gofastcore.DecodeBudget) (*gofastcore.Document, error) {
	maxMembers := int(gofastcore.ResolveLimit(int64(e.MaxArchiveMembers), DefaultMaxArchiveMembers))
	if e.MaxArchiveMembers < 0 {
		maxMembers = -1
	}
	a, err := epub.Open(src, maxMembers, decode.Left())
	switch {
	case errors.Is(err, epub.ErrTooManyMembers), errors.Is(err, epub.ErrBudget):
		return nil, fmt.Errorf("gofasthtml: %v: %w", err, gofastcore.ErrLimitExceeded)
	case err != nil:
		return nil, fmt.Errorf("gofasthtml: %v: %w", err, gofastcore.ErrMalformed)
	}
	if a.Repaired {
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputRepaired, a.Recovery.Message(nil))
	}
	if len(a.Duplicates) > 0 {
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputAmbiguous,
			fmt.Sprintf("%d member names occur more than once; the first of each was read", len(a.Duplicates)))
	}
	if mt, err := a.Read("mimetype", decode, 256); err != nil || strings.TrimSpace(string(mt)) != "application/epub+zip" {
		doc.Warn(gofastcore.SeverityInfo, WarnMimetype, "the mimetype member is missing or does not say application/epub+zip")
	}
	pkg, err := a.ReadPackage(decode)
	if err != nil {
		if errors.Is(err, epub.ErrTooLarge) || errors.Is(err, epub.ErrBudget) {
			return nil, fmt.Errorf("gofasthtml: %v: %w", err, gofastcore.ErrLimitExceeded)
		}
		return nil, fmt.Errorf("gofasthtml: %v: %w", err, gofastcore.ErrMalformed)
	}
	var metaControls int
	doc.Metadata, metaControls = epubMetadata(pkg)
	if pkg.MetaCut > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("%s of the package document longer than %d KiB, cut there",
				count(pkg.MetaCut, "metadata element has text", "metadata elements have text"), epub.MaxMeta>>10))
	}
	if pkg.DCLeftOut > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the package document has more than %d Dublin Core elements; %s left out", epub.MaxDC, count(pkg.DCLeftOut, "was", "were")))
	}
	if pkg.ManifestLeftOut > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the manifest has more than %d items; %s left out", epub.MaxItems, count(pkg.ManifestLeftOut, "was", "were")))
	}
	if pkg.SpineLeftOut > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the spine has more than %d entries; %s left out", epub.MaxItems, count(pkg.SpineLeftOut, "was", "were")))
	}
	encrypted, encErr := a.Encryption(decode)
	xmlRepairs(doc, a.XMLRepairs...)
	locked := func(p string) string { return encrypted[p] }
	if encErr != nil {
		// Fail closed: encryption.xml was not read in full, so any
		// member but the ones the standard keeps in the clear may be
		// encrypted, and none is read as text.
		locked = func(p string) string {
			if p == "mimetype" || strings.HasPrefix(p, "META-INF/") || p == pkg.Path {
				return ""
			}
			return unknownEncryption
		}
	}
	t := &tally{controls: metaControls}

	// The table of contents, counted before the first part.
	spineIndex := map[string]int{}
	for i, s := range pkg.Spine {
		if it, ok := pkg.ByID[s.IDRef]; ok && it.Path != "" {
			if _, seen := spineIndex[it.Path]; !seen {
				spineIndex[it.Path] = i + 1
			}
		}
	}
	navPath := ""
	var entries []epub.Entry
	var tocCut epub.Cut
	var pages []epub.Page // the page list
	pagesCut := false
	for _, it := range pkg.Manifest {
		if hasProperty(it.Properties, "nav") && it.Path != "" && locked(it.Path) == "" {
			b, err := a.Read(it.Path, decode, epub.MaxXML)
			if err == nil {
				navPath = it.Path
				nv := epub.ReadNav(ctx, it.Path, b)
				entries, tocCut, pages, pagesCut = nv.Entries, nv.Cut, nv.Pages, nv.PagesCut
				if nv.Repair != nil {
					xmlRepairs(doc, *nv.Repair)
				}
			} else {
				tocLimit(doc, "navigation document", err)
			}
			break
		}
	}
	ncxPath := ""
	if it, ok := pkg.ByID[pkg.NCX]; ok && it.Path != "" {
		ncxPath = it.Path
	} else {
		for _, it := range pkg.Manifest {
			if it.MediaType == "application/x-dtbncx+xml" {
				ncxPath = it.Path
				break
			}
		}
	}
	// The NCX gives the table of contents where the navigation document
	// gives none, and the page list where it gives none.
	if (len(entries) == 0 || len(pages) == 0) && ncxPath != "" && locked(ncxPath) == "" {
		if b, err := a.Read(ncxPath, decode, epub.MaxXML); err == nil {
			nv := epub.ReadNCX(ncxPath, b)
			if nv.Repair != nil {
				xmlRepairs(doc, *nv.Repair)
			}
			if len(entries) == 0 {
				entries, tocCut = nv.Entries, nv.Cut
			}
			if len(pages) == 0 {
				pages, pagesCut = nv.Pages, nv.PagesCut
			}
		} else if len(entries) == 0 {
			tocLimit(doc, "NCX", err)
		} else {
			pageListLimit(doc, err)
		}
	}
	if pagesCut {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the page list has more than %d entries; the rest were not read, and the blocks on those pages have no page label", epub.MaxEntries))
	}
	pageTargets, pageStarts, longLabels := pageList(pages, spineIndex)
	if longLabels > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("%s longer than %d bytes, not used as Loc.PageLabel: the blocks on those pages have none",
				count(longLabels, "page list entry has a label", "page list entries have a label"), blocks.MaxPageLabel))
	}
	if tocCut.Entries {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the table of contents has more than %d entries; the rest were not read", epub.MaxEntries))
	}
	if tocCut.Deep {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the table of contents has lists nested deeper than %d levels; those were not read", epub.MaxLevel))
	}
	if tocCut.Titles > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("%s in the table of contents longer than %d KiB, cut there", count(tocCut.Titles, "title is", "titles are"), epub.MaxTitle>>10))
	}
	names := map[int]string{}
	for _, en := range entries {
		title, ctl := blocks.Clean(en.Title)
		if title == "" {
			continue
		}
		if !text.Take(len(title)) {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				gofastcore.TextLimitMessage("the table of contents is cut off there, and the rest of the publication was not read"))
			t.finish(doc)
			if len(doc.Parts) == 0 {
				doc.Parts = append(doc.Parts, emptyChapter())
			}
			return doc, nil
		}
		n := spineIndex[en.Path]
		t.controls += ctl
		doc.Outline = append(doc.Outline, gofastcore.OutlineItem{Title: title, Level: max(en.Level, 1), Part: n})
		if _, ok := names[n]; !ok && n > 0 {
			names[n] = title
		}
	}

	// The chapters.
	if opts.Parts.First > len(pkg.Spine) && len(pkg.Spine) > 0 || opts.Parts.Last != 0 && opts.Parts.First > opts.Parts.Last {
		return nil, fmt.Errorf("gofasthtml: the publication has %d chapters: %w", len(pkg.Spine), gofastcore.ErrNoPartsSelected)
	}
	maxParts := int(gofastcore.ResolveLimit(int64(opts.Limits.MaxParts), DefaultMaxParts))
	shown := map[string]bool{}    // images a chapter shows
	var noteRefs []blocks.NoteRef // references to notes in other chapters
	lockedChapters, selected := 0, 0
	cutShort := false
	for i, s := range pkg.Spine {
		n := i + 1
		if !opts.Parts.Contains(n) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(doc.Parts) >= maxParts {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("the publication has more chapters than the limit of %d; %s",
					maxParts, notRead(unread(a, pkg, opts, shown, navPath, ncxPath, t, n-1, func(left int) string {
						if left == 1 {
							return fmt.Sprintf("chapter %d", n)
						}
						return fmt.Sprintf("the %d chapters from chapter %d on", left, n)
					}))))
			cutShort = true
			break
		}
		selected++
		// The chapter's name is its first entry in the table of
		// contents, else its <title> (chapter).
		part := gofastcore.Part{Kind: gofastcore.PartChapter, Number: n, Name: names[n]}
		textWarned := false // the part says the text budget cut it
		it, ok := pkg.ByID[s.IDRef]
		if ok && gofastcore.PathOK(it.Path) {
			// The member is the chapter's place; a name that is no text a
			// path may be (PathOK) gives none, and the chapter is read.
			part.Path = it.Path
		}
		switch {
		case !ok || it.Path == "":
			part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, "the spine names an item that is not in the manifest")
		case locked(it.Path) == unknownEncryption:
			lockedChapters++
			part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed,
				"META-INF/encryption.xml was not read in full, so whether the chapter is encrypted is not known; it was not read")
			part.Warn(gofastcore.SeverityError, WarnEncrypted, "not known whether encrypted: META-INF/encryption.xml was not read in full")
		case locked(it.Path) != "":
			lockedChapters++
			part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, "the chapter is encrypted and was not read")
			part.Warn(gofastcore.SeverityError, WarnEncrypted, "encrypted with "+blocksLabel(encrypted[it.Path]))
		default:
			cut, err := e.chapter(ctx, a, pkg, it, opts, text, decode, &part, t, shown, locked, &noteRefs,
				pageTargets[it.Path], pageStarts[it.Path])
			if err != nil {
				return nil, err
			}
			textWarned = cut
		}
		if !s.Linear {
			part.Warn(gofastcore.SeverityInfo, WarnNonLinear, "the spine marks this chapter linear=\"no\"")
		}
		nameCut := false
		if part.Name != "" && !text.Take(len(part.Name)) {
			part.Name, nameCut = "", true
		}
		switch {
		case nameCut:
			nameLeftOut(&part, textWarned)
		case text.Spent() && !textWarned:
			part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				gofastcore.TextLimitMessage("the chapter is cut off there"))
		}
		part.Finish()
		doc.Parts = append(doc.Parts, part)
		if text.Spent() {
			cutShort = true
			if rest := unread(a, pkg, opts, shown, navPath, ncxPath, t, n, func(left int) string {
				if left == 1 {
					return "the chapter after it"
				}
				return fmt.Sprintf("the %d chapters after it", left)
			}); len(rest) > 0 {
				doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
					gofastcore.TextLimitMessage(fmt.Sprintf("in chapter %d; %s", n, notRead(rest))))
			}
			break
		}
	}
	if selected > 0 && lockedChapters == selected {
		if encErr != nil {
			return nil, encryptionError(encErr)
		}
		return nil, fmt.Errorf("gofasthtml: every chapter is encrypted (DRM): %w", gofastcore.ErrUnsupported)
	}
	if encErr != nil {
		code, sev := WarnEncrypted, gofastcore.SeverityError
		if errors.Is(encryptionError(encErr), gofastcore.ErrLimitExceeded) {
			code = gofastcore.WarnLimitExceeded
		}
		doc.Warn(sev, code, fmt.Sprintf("%v; which resources are encrypted is not known, so no content document of the publication was read", encErr))
	} else if len(encrypted) > 0 {
		doc.Warn(gofastcore.SeverityError, WarnEncrypted, fmt.Sprintf("%d resources are encrypted and were not read", len(encrypted)))
	}
	if len(doc.Parts) == 0 {
		doc.Parts = append(doc.Parts, emptyChapter())
	}
	markEndnotes(doc.Parts, noteRefs)

	// What the publication stores beside its chapters, with the whole
	// document only.
	if opts.Parts == (gofastcore.PartRange{}) && !cutShort {
		e.manifestRest(ctx, a, pkg, opts, text, decode, doc, shown, locked, navPath, ncxPath, t)
	}
	t.finish(doc)
	return doc, nil
}

// xmlRepairs warns of what reading XML members of the archive (the
// container, the package document, encryption.xml, the navigation
// document, the NCX) repaired, with input.repaired, and of a member not
// read to its end, with input.stream_damaged: what came before the damage
// is used.
func xmlRepairs(doc *gofastcore.Document, reps ...epub.XMLRepair) {
	for _, r := range reps {
		name := clean.Label(r.Member)
		var said []string
		if r.Unsupported != "" {
			said = append(said, fmt.Sprintf("declares the encoding %q, which is not decoded, and was read as UTF-8", blocksLabel(r.Unsupported)))
		}
		switch {
		case r.Invalid > 0 && r.Disallowed > 0:
			said = append(said, fmt.Sprintf("has %s not valid in %s and %s XML does not allow, read as U+FFFD",
				count(r.Invalid, "byte sequence", "byte sequences"), r.Enc, count(r.Disallowed, "character", "characters")))
		case r.Invalid > 0:
			said = append(said, fmt.Sprintf("has %s not valid in %s, read as U+FFFD", count(r.Invalid, "byte sequence", "byte sequences"), r.Enc))
		case r.Disallowed > 0:
			said = append(said, fmt.Sprintf("has %s XML does not allow, read as U+FFFD", count(r.Disallowed, "character", "characters")))
		}
		if len(said) > 0 {
			doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputRepaired, name+" "+strings.Join(said, "; it "))
		}
		if r.Damaged != nil {
			doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
				fmt.Sprintf("%s could not be read to its end (%s); what came before was used", name, clean.Label(r.Damaged.Error())))
		}
	}
}

// nameLeftOut warns that the text budget left out the chapter's name:
// once for the cap, so when the part already says the budget cut it off
// (textWarned), that warning says so of the name too. When that warning
// is not there to be found, the name has a warning of its own.
func nameLeftOut(part *gofastcore.Part, textWarned bool) {
	if textWarned {
		for i := len(part.Warnings) - 1; i >= 0; i-- {
			if w := &part.Warnings[i]; w.Code == gofastcore.WarnLimitExceeded && w.Message == textCutMessage(part.Kind) {
				w.Message += "; the chapter's name was left out too"
				return
			}
		}
	}
	part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
		gofastcore.TextLimitMessage("the chapter's name was left out"))
}

// unreadItem is a thing not read, for notRead.
type unreadItem struct {
	text string
	many bool
}

// unread lists what reading the chapters no further than n leaves
// unread: the selected chapters after it, as chapters says them, and
// with the whole document the stored part (the scripts, styles and form
// values of the chapters read), the images of the manifest that no
// chapter read shows (some may be ones a later chapter shows) and the
// embedded documents, when the publication has them.
func unread(a *epub.Archive, pkg *epub.Package, opts *gofastcore.Options, shown map[string]bool,
	navPath, ncxPath string, t *tally, n int, chapters func(left int) string) []unreadItem {
	var rest []unreadItem
	if left := selectedAfter(opts.Parts, n, len(pkg.Spine)); left > 0 {
		rest = append(rest, unreadItem{chapters(left), left > 1})
	}
	if opts.Parts == (gofastcore.PartRange{}) {
		images, docs := manifestLeft(a, pkg, opts, shown, navPath, ncxPath, 0)
		if len(t.stored) > 0 {
			rest = append(rest, unreadItem{"the stored part", false})
		}
		if images > 0 {
			rest = append(rest, unreadItem{count(images, "image", "images") + " of the manifest that no chapter read shows", images > 1})
		}
		if docs > 0 {
			rest = append(rest, unreadItem{"the " + count(docs, "embedded document", "embedded documents"), docs > 1})
		}
	}
	return rest
}

// notRead says that the things listed were not read.
func notRead(rest []unreadItem) string {
	switch len(rest) {
	case 0:
		return "nothing else was to be read"
	case 1:
		if rest[0].many {
			return rest[0].text + " were not read"
		}
		return rest[0].text + " was not read"
	}
	var s []string
	for _, r := range rest {
		s = append(s, r.text)
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1] + " were not read"
}

// selectedAfter counts the chapters past n, of the spine's last, that r
// selects.
func selectedAfter(r gofastcore.PartRange, n, last int) int {
	c := 0
	for i := n + 1; i <= last; i++ {
		if r.Contains(i) {
			c++
		}
	}
	return c
}

// unknownEncryption stands for the algorithm of a member that may be
// encrypted: META-INF/encryption.xml was not read in full.
const unknownEncryption = "\x00unknown"

// encryptionError is the error for a publication none of whose selected
// chapters was read because encryption.xml could not be read in full.
func encryptionError(err error) error {
	if errors.Is(err, epub.ErrTooLarge) || errors.Is(err, epub.ErrBudget) || errors.Is(err, epub.ErrTooManyEntries) {
		return fmt.Errorf("gofasthtml: %v; which chapters are encrypted is not known, so none was read: %w", err, gofastcore.ErrLimitExceeded)
	}
	return fmt.Errorf("gofasthtml: %v; which chapters are encrypted is not known, so none was read: %w", err, gofastcore.ErrMalformed)
}

// pageList gives, for each member a page of the page list begins in, the
// label of each page by the id of the element it begins at, and the label
// of a page that begins at the start of the member: the entries of the
// list in its order, so that of two at one place the later holds after
// it. The labels are cleaned as the table of contents' titles are; one
// longer than blocks.MaxPageLabel is left out, the page given no label,
// and counted (long). Only the members of the spine are read as pages.
func pageList(pages []epub.Page, spine map[string]int) (targets map[string]map[string]string, starts map[string]string, long int) {
	for _, p := range pages {
		if spine[p.Path] == 0 {
			continue
		}
		label, _ := blocks.Clean(p.Label)
		if p.Long || len(label) > blocks.MaxPageLabel {
			label = ""
			long++
		}
		frag := p.Fragment
		if u, err := url.PathUnescape(frag); err == nil && utf8.ValidString(u) {
			frag = u
		}
		if frag = blocks.CleanRef(frag); frag == "" {
			if starts == nil {
				starts = map[string]string{}
			}
			starts[p.Path] = label
			continue
		}
		if targets == nil {
			targets = map[string]map[string]string{}
		}
		if targets[p.Path] == nil {
			targets[p.Path] = map[string]string{}
		}
		targets[p.Path][frag] = label
	}
	return targets, starts, long
}

// pageListLimit warns that the NCX, read for its page list alone, was
// not read for a limit.
func pageListLimit(doc *gofastcore.Document, err error) {
	switch {
	case errors.Is(err, epub.ErrTooLarge):
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the NCX is larger than %d MiB and was not read; its page list, if it has one, gives no page labels", epub.MaxXML>>20))
	case errors.Is(err, epub.ErrBudget):
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage("the NCX was not read, and its page list, if it has one, gives no page labels"))
	}
}

// tocLimit warns that a table of contents document was not read for a
// limit.
func tocLimit(doc *gofastcore.Document, what string, err error) {
	switch {
	case errors.Is(err, epub.ErrTooLarge):
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			fmt.Sprintf("the %s is larger than %d MiB and was not read; the outline has no entries from it", what, epub.MaxXML>>20))
	case errors.Is(err, epub.ErrBudget):
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(fmt.Sprintf("the %s was not read, and the outline has no entries from it", what)))
	}
}

func emptyChapter() gofastcore.Part {
	p := gofastcore.Part{Kind: gofastcore.PartChapter, Number: 1}
	p.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "the publication has no chapters")
	p.Finish()
	return p
}

// chapter reads one content document of the spine into part.
func (e *Extractor) chapter(ctx context.Context, a *epub.Archive, pkg *epub.Package, it *epub.Item, opts *gofastcore.Options,
	text *gofastcore.TextBudget, decode *gofastcore.DecodeBudget, part *gofastcore.Part, t *tally, shown map[string]bool,
	locked func(string) string, refs *[]blocks.NoteRef, pageTargets map[string]string, pageStart string) (textCut bool, err error) {
	b, err := a.Read(it.Path, decode, -1)
	if err != nil {
		if errors.Is(err, epub.ErrBudget) {
			part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage("the chapter was not read"))
		} else {
			part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, "the chapter could not be read from the archive")
		}
		return false, nil
	}
	overBudget := 0 // images whose data passed the decode budget
	encImages := 0  // images encryption.xml lists, whose data is not read
	pc := pageConfig{opts: opts, text: text, decode: decode, chapter: true,
		xhtml: it.MediaType != "text/html",
		image: func(src string) (blocks.ImageRef, bool) {
			p, ok := epub.Resolve(it.Path, src)
			if !ok || !a.Has(p) {
				return blocks.ImageRef{}, false
			}
			shown[p] = true
			mime := ""
			if item, ok := pkg.ByPath[p]; ok {
				mime = item.MediaType
			}
			return blocks.ImageRef{ID: memberName(p), MIME: mime, Data: func() ([]byte, bool) {
				if locked(p) != "" {
					encImages++
					return nil, false
				}
				d, err := a.Read(p, decode, -1)
				if errors.Is(err, epub.ErrBudget) {
					overBudget++
				}
				return d, err == nil
			}}, true
		},
		internal: func(ref string) bool {
			p, ok := epub.Resolve(it.Path, ref)
			return ok && a.Has(p)
		},
		// A link to a member of the archive names it, so that it can be
		// followed to its chapter (Part.Path): "text/notes.xhtml#n1". The
		// fragment, percent-decoded, loses its control characters, as an
		// element's id does as Loc.Anchor; one that does not decode to
		// UTF-8 is kept as written. A link outside the archive is as the
		// walker cleaned it.
		path: memberName(it.Path),
		link: func(ref string) string {
			rest, frag, hasFrag := strings.Cut(ref, "#")
			p, ok := epub.Resolve(it.Path, rest)
			if !ok || !a.Has(p) {
				return ref
			}
			p = memberName(p)
			if !hasFrag {
				return p
			}
			if u, err := url.PathUnescape(frag); err == nil && utf8.ValidString(u) {
				frag = blocks.CleanRef(u)
			}
			return p + "#" + frag
		},
		noDataElsewhere: func() int { return overBudget + encImages },
		pageTargets:     pageTargets,
		pageStart:       pageStart,
	}
	res, err := e.page(ctx, b, "html", pc, part, t)
	if err != nil {
		return false, err
	}
	if overBudget > 0 {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(count(overBudget, "image has", "images have")+" no data"))
	}
	if encImages > 0 {
		part.Warn(gofastcore.SeverityError, WarnEncrypted,
			count(encImages, "image the chapter shows is", "images the chapter shows are")+" encrypted; their data was not read")
	}
	if res != nil {
		*refs = append(*refs, res.NoteRefs...)
		if part.Name == "" {
			// No entry of the table of contents names the chapter: its
			// <title> does.
			part.Name = res.Meta.Title
			if res.TitleCut {
				part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
					fmt.Sprintf("the chapter's title is longer than %d KiB; its name is cut there", blocks.MaxMeta>>10))
			}
		}
	}
	return res != nil && res.Cut, nil
}

// inSpine reports the members the spine reads as chapters.
func inSpine(pkg *epub.Package) map[string]bool {
	m := map[string]bool{}
	for _, s := range pkg.Spine {
		if it, ok := pkg.ByID[s.IDRef]; ok {
			m[it.Path] = true
		}
	}
	return m
}

// Kinds of manifest items manifestRest lists.
const (
	restNone  = iota
	restImage // an image for the stored part
	restChild // an embedded document
)

// restKind says how manifestRest lists a manifest item.
func restKind(a *epub.Archive, it *epub.Item, opts *gofastcore.Options, spine, shown map[string]bool, navPath, ncxPath string) int {
	if it.Path == "" || spine[it.Path] || it.Path == navPath || it.Path == ncxPath || !a.Has(it.Path) {
		return restNone
	}
	switch mt := it.MediaType; {
	case strings.HasPrefix(mt, "image/"):
		if shown[it.Path] || opts.Images == gofastcore.ImagesNone {
			return restNone
		}
		return restImage
	case mt == "text/css":
		return restNone // styling, not evaluated
	}
	return restChild
}

// manifestLeft counts the images and embedded documents manifestRest
// would list from manifest item from on.
func manifestLeft(a *epub.Archive, pkg *epub.Package, opts *gofastcore.Options, shown map[string]bool, navPath, ncxPath string, from int) (images, docs int) {
	spine := inSpine(pkg)
	for i := from; i < len(pkg.Manifest); i++ {
		switch restKind(a, &pkg.Manifest[i], opts, spine, shown, navPath, ncxPath) {
		case restImage:
			images++
		case restChild:
			docs++
		}
	}
	return images, docs
}

// manifestRest lists what the manifest holds besides the spine: images
// no chapter shows, in a stored part, and other documents as embedded
// documents.
func (e *Extractor) manifestRest(ctx context.Context, a *epub.Archive, pkg *epub.Package, opts *gofastcore.Options,
	text *gofastcore.TextBudget, decode *gofastcore.DecodeBudget, doc *gofastcore.Document, shown map[string]bool,
	locked func(string) string, navPath, ncxPath string, t *tally) {
	spine := inSpine(pkg)
	last := len(pkg.Spine)
	if n := len(doc.Parts); n > 0 {
		last = max(last, doc.Parts[n-1].Number)
	}
	// The scripts and styles of the chapters come first.
	stored := gofastcore.Part{Kind: gofastcore.PartStored, Number: last + 1, Blocks: t.stored}
	// Images without data, by cause: not readable, the decode budget,
	// encrypted, possibly encrypted.
	noData, overBudget, encrypted, maybeEncrypted := 0, 0, 0, 0
	childOverBudget := 0 // embedded documents past the decode budget
	cutAt := -1          // the manifest item the text budget stopped at
items:
	for i := range pkg.Manifest {
		it := &pkg.Manifest[i]
		kind := restKind(a, it, opts, spine, shown, navPath, ncxPath)
		mt := it.MediaType
		switch kind {
		case restNone:
			continue
		case restImage:
			img := &gofastcore.Image{ID: memberName(it.Path), MIME: mt}
			var cause *int // why the image has no data, counted once it is listed
			if opts.Images == gofastcore.ImagesData {
				switch alg := locked(it.Path); alg {
				case "":
					d, err := a.Read(it.Path, decode, -1)
					switch {
					case err == nil:
						img.Data = d
					case errors.Is(err, epub.ErrBudget):
						cause = &overBudget
					default:
						cause = &noData
					}
				case unknownEncryption:
					cause = &maybeEncrypted
				default:
					cause = &encrypted
				}
			}
			b := gofastcore.Block{Kind: gofastcore.KindImage, Image: img,
				Attrs: map[string]string{gofastcore.AttrStored: StoredManifestItem, gofastcore.AttrName: img.ID}}
			if hasProperty(it.Properties, "cover-image") || pkg.Meta["cover"] == it.ID {
				b.Text = "cover"
			}
			if !text.Take(gofastcore.BlockCost + len(it.Path)*2 + len(img.Data)) {
				cutAt = i
				break items
			}
			stored.Blocks = append(stored.Blocks, b)
			if cause != nil {
				*cause++
			}
		default:
			if strings.Contains(mt, "javascript") || strings.Contains(mt, "ecmascript") {
				t.active[blocks.ActFile]++
			}
			if err := ctx.Err(); err != nil {
				return
			}
			m, _ := a.Get(it.Path)
			name := clean.Label(path.Base(it.Path)) // a member's name may hold anything
			if alg := locked(it.Path); alg != "" {
				c := gofastcore.New("")
				c.Source = gofastcore.Source{Name: name, MIME: mt, Size: m.Size}
				if alg == unknownEncryption {
					c.Warn(gofastcore.SeverityError, gofastcore.WarnChildEncrypted,
						"META-INF/encryption.xml was not read in full, so whether it is encrypted is not known; not opened")
				} else {
					c.Warn(gofastcore.SeverityError, gofastcore.WarnChildEncrypted, "encrypted with "+blocksLabel(alg)+"; not opened")
				}
				addMember(doc, c, m)
				continue
			}
			if opts.Child == nil {
				addMember(doc, opts.ExtractChild(ctx, name, mt, nil, m.Size), m)
				continue
			}
			data, err := a.Read(it.Path, decode, -1)
			if err != nil {
				if errors.Is(err, epub.ErrBudget) {
					childOverBudget++
				}
				addMember(doc, opts.ExtractChild(ctx, name, mt, nil, m.Size), m)
				continue
			}
			// data is the member read into a buffer of its own for this
			// call: it is handed over for good.
			addMember(doc, opts.ExtractChild(ctx, name, mt, gofastcore.OwnedBytes(data), int64(len(data))), m)
		}
	}
	if noData > 0 {
		stored.Warn(gofastcore.SeverityWarning, gofastcore.WarnImageUnsupportedEncoding,
			fmt.Sprintf("%d images could not be decoded or read; their blocks have no data", noData))
	}
	if overBudget > 0 {
		stored.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(count(overBudget, "image has", "images have")+" no data"))
	}
	if encrypted > 0 {
		stored.Warn(gofastcore.SeverityError, WarnEncrypted,
			count(encrypted, "image is", "images are")+" encrypted; their data was not read")
	}
	if maybeEncrypted > 0 {
		stored.Warn(gofastcore.SeverityError, WarnEncrypted,
			"META-INF/encryption.xml was not read in full, so whether "+count(maybeEncrypted, "image is", "images are")+" encrypted is not known; their data was not read")
	}
	if childOverBudget > 0 {
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.DecodeLimitMessage(count(childOverBudget, "embedded document was", "embedded documents were")+" not read"))
	}
	if cutAt >= 0 {
		images, docs := manifestLeft(a, pkg, opts, shown, navPath, ncxPath, cutAt)
		if len(stored.Blocks) > 0 {
			stored.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.TextLimitMessage("the stored part is cut off there"))
		}
		var left []unreadItem
		if images > 0 {
			left = append(left, unreadItem{count(images, "image", "images"), images > 1})
		}
		if docs > 0 {
			left = append(left, unreadItem{count(docs, "embedded document", "embedded documents"), docs > 1})
		}
		doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
			gofastcore.TextLimitMessage("in the manifest's items besides the chapters; "+notRead(left)))
	}
	if len(stored.Blocks) > 0 {
		stored.Finish()
		doc.Parts = append(doc.Parts, stored)
	} else {
		// No stored part to carry what was found: the document does.
		for _, w := range stored.Warnings {
			doc.Warn(w.Severity, w.Code, w.Message)
		}
	}
}

func hasProperty(props, p string) bool {
	for _, f := range strings.Fields(props) {
		if f == p {
			return true
		}
	}
	return false
}

// epubMetadata maps the package's Dublin Core metadata. It returns the
// number of control characters dropped from the values used.
func epubMetadata(p *epub.Package) (gofastcore.Metadata, int) {
	var m gofastcore.Metadata
	controls := 0
	extra := func(k, v string) {
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		if old, ok := m.Extra[k]; ok {
			v = old + "\n" + v
		}
		m.Extra[k] = v
	}
	var ids []string
	for _, dc := range p.DC {
		v, ctl := blocks.Clean(dc.Value)
		if v == "" {
			continue
		}
		switch dc.Name {
		case "title", "language":
			if dc.Name == "title" && m.Title == "" {
				m.Title = v
				controls += ctl
			}
			if dc.Name == "language" && m.Language == "" {
				m.Language = v
				controls += ctl
			}
			continue
		}
		switch dc.Name {
		case "creator", "subject", "description", "publisher", "date", "identifier",
			"contributor", "rights", "source", "type", "format", "relation", "coverage":
			controls += ctl // kept
		}
		switch dc.Name {
		case "creator":
			m.Authors = append(m.Authors, v)
		case "subject":
			m.Keywords = append(m.Keywords, v)
		case "description":
			extra("description", v)
		case "publisher":
			extra("publisher", v)
		case "date":
			extra("date", v)
			if m.Created.IsZero() {
				m.Created = parseDate(v)
			}
		case "identifier":
			if dc.ID != "" && dc.ID == p.UniqueID {
				ids = append([]string{v}, ids...)
			} else {
				ids = append(ids, v)
			}
		case "contributor", "rights", "source", "type", "format", "relation", "coverage":
			extra(dc.Name, v)
		}
	}
	if len(ids) > 0 {
		extra("identifier", strings.Join(ids, "\n"))
	}
	if v, _ := blocks.Clean(p.Meta["dcterms:modified"]); v != "" {
		m.Modified = parseDate(v) // a time, not text
	}
	if v, ctl := blocks.Clean(p.Meta["generator"]); v != "" {
		m.Application = v
		controls += ctl
	}
	if p.Version != "" {
		v, ctl := blocks.Clean(p.Version)
		extra("epub_version", v)
		controls += ctl
	}
	return m, controls
}

func parseDate(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z", "2006-01-02T15:04:05", "2006-01-02", "2006-01", "2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// markEndnotes gives each note that a reference in another chapter points
// to, and that has no Marker yet, the text of the first such reference in
// reading order: an EPUB's endnotes, gathered in a chapter of their own.
// The note stays where it stands, in its chapter, whose file its Loc is
// in; the reference's link names the note's chapter and id (Part.Path and
// Loc.Anchor), and so does the note's link back where it has one.
func markEndnotes(parts []gofastcore.Part, refs []blocks.NoteRef) {
	if len(refs) == 0 {
		return
	}
	first := make(map[string]string, len(refs))
	for _, r := range refs {
		if _, ok := first[r.Target]; !ok {
			first[r.Target] = r.Text
		}
	}
	for i := range parts {
		p := &parts[i]
		if p.Path == "" {
			continue
		}
		for j := range p.Blocks {
			b := &p.Blocks[j]
			if b.Kind != gofastcore.KindFootnote || b.Marker != "" || b.Loc.Anchor == "" {
				continue
			}
			if text, ok := first[p.Path+"#"+b.Loc.Anchor]; ok {
				b.Marker = text
			}
		}
	}
}

// memberName is a member's name as the document gives it (an image's ID,
// a link's target): as the archive writes it when it can be a path
// (gofastcore.PathOK), else cleaned as every library cleans a name
// (clean.Label), with no control character. A zip's names may hold any.
func memberName(name string) string {
	if gofastcore.PathOK(name) {
		return name
	}
	return clean.Label(name)
}

// addMember adds the document of an EPUB's member, which stands in the
// archive as that member (Source.Origin's Loc.Path, its name as the
// archive writes it); a name PathOK refuses gives no origin, and the
// document is read all the same.
func addMember(doc *gofastcore.Document, c *gofastcore.Document, m *epub.Member) {
	if c != nil && c.Source.Origin == nil && m != nil && gofastcore.PathOK(m.Name) {
		c.Source.Origin = &gofastcore.ChildPlace{Loc: gofastcore.Location{Path: m.Name}}
	}
	doc.Children = append(doc.Children, c)
}
