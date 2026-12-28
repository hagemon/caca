package editor

import (
	"image"

	"caca/internal/arcmd/canvasinput"
	"caca/internal/arcmd/document"
	"github.com/egoist/mygo/ui"
)

// Stubs for ArcMD subsystems unused by Caca (databases, whiteboards, PDF/EPUB
// readers, mind maps, comments, minimap, note transclusion, image editor, and
// HTML/DOCX/PDF exporters) to keep Caca's binary compact.

type Board struct{}
type BookViewer struct{}

func (*BookViewer) ClearBitmaps() {}

type PDFViewer struct{}

func (*PDFViewer) ClearBitmaps() {}

type boardSceneCache struct{}
type boardSync struct{ rev, version uint64 }
type embedBoardCache struct{}
type embedBookCache struct{ rev uint64 }
type embedPDFCache struct{ rev uint64 }
type databasePrintTable struct{}
type embedGrip struct{}
type minimapState struct{ room float32 }
type noteSectionCache struct {
	ref                   string
	layout                string
	revision              uint64
	key                   string
	err                   string
	card                  *CardEmbedMeta
	cardSize              string
	titleLine, sourceLine cardLine
	coverRes              ImageResource
	coverH                float32
	coverShown            bool
	extraImages           int
	bodyH                 float32
	truncated             bool
	lastLine              ui.Rect
	lastLineBaseline      float32
	lastLineCJKPunct      bool
	lastLineClipped       bool
	hasBody               bool
	editor                *Editor
	options               Options
}
type commentBadgeHit struct {
	threadID string
	blockID  string
	rect     ui.Rect
}
type sourcePreview struct {
	id       string
	selected bool
}

type DatabaseEmbedSpec struct {
	Target string  `json:"target,omitempty"`
	ViewID string  `json:"view,omitempty"`
	Height float32 `json:"height,omitempty"`
}

type HTMLWebView interface {
	Native() ui.NativeWebView
	ScrollToAnchor(anchor string, headingIndex int)
	Find(query string, forward bool, findNext bool, onResult func(active, total int))
	StopFind()
	Reload()
	Destroy()
}

type CardEmbedMeta struct {
	ID          string
	Title       string
	Kind        string
	Tags        []string
	SourceLabel string
	SourceKind  string
	HasSource   bool
	ParseError  string
	CoverImage  string
	CoverFit    string
	CoverX      float64
	CoverY      float64
}

type RelatedCardItem struct {
	SpaceID string
	RelPath string
	ID      string
	Title   string
	Kind    string
	Excerpt string
	Locator string
	Tags    []string
}

func (item RelatedCardItem) key() string { return item.SpaceID + ":" + item.RelPath }

type NoteSection struct {
	Document *document.Document
	Revision uint64
	Key      string
	Options  Options
	Card     *CardEmbedMeta
}

type CommentSpan struct {
	ThreadID string
	BlockID  string
	Start    int
	End      int
	Resolved bool
	Active   bool
	Hover    bool
	Draft    bool
}

type CommentSelection struct {
	BlockID     string
	Start       int
	End         int
	GlobalStart int
	GlobalEnd   int
	Quote       string
	AnchorRect  ui.Rect
}

type ImageOverwriteMode uint8
type ImageRefSource struct {
	SpaceID string
	RelPath string
	Title   string
	Count   int
}

type ImageTarget struct {
	BlockID  string
	InlineAt int
	IsCover  bool
	Src      string
}

type ImageEdit struct {
	ImageTarget
	Mode      ImageOverwriteMode
	Crop      image.Rectangle
	Transform ImageTransform
	Annotated image.Image
}

type ImageEditResult struct{ Src string }

type ImageRefInfo struct {
	Draft               bool
	Local               bool
	InSpace             bool
	CanOverwriteAll     bool
	CanOverwriteCurrent bool
	RefCount            int
	Refs                []ImageRefSource
	NonNativeFormat     bool
}

type ImageViewer struct {
	open bool
}

func (v *ImageViewer) IsOpen() bool              { return false }
func (v *ImageViewer) Close()                    {}
func (v *ImageViewer) InvalidateImage(string, map[string]ImageResource) {}

func CanFormatCodeLanguage(string) bool                                  { return false }
func ExportHTML(*document.Document) string                               { return "" }
func FormatDatabaseEmbed(DatabaseEmbedSpec, string) string               { return "" }
func IsBookURL(string) bool                                              { return false }
func IsEPUBURL(string) bool                                              { return false }
func IsHTMLURL(string) bool                                              { return false }
func IsPDFURL(string) bool                                               { return false }
func ParseBookURLRef(string) (string, int, string)                       { return "", 0, "" }
func ParseDatabaseEmbed(string) (DatabaseEmbedSpec, string, bool)        { return DatabaseEmbedSpec{}, "", false }
func ParsePDFURLPage(string) (string, int)                               { return "", 0 }
func cardPreviewBodyLimit(Options, int) float32                          { return 0 }
func isBookEmbed(*document.Block) bool                                   { return false }
func isDatabaseBlock(*document.Block) bool                               { return false }
func isDatabaseCloseComment(string) bool                                 { return false }
func isDatabaseEmbedText(string) bool                                    { return false }
func isDatabaseOpenComment(string) bool                                  { return false }
func isNoteSectionEmbed(*document.Block) bool                            { return false }
func isPDFEmbed(*document.Block) bool                                    { return false }
func isWhiteboardBlock(*document.Block) bool                             { return false }
func isWhiteboardEmbed(*document.Block) bool                             { return false }
func isWhiteboardURL(string) bool                                        { return false }
func newReadOnlySection(doc *document.Document) *Editor                  { return FromOwnedDocument(doc) }
func parseDatabaseOpenComment(string) (DatabaseEmbedSpec, bool)          { return DatabaseEmbedSpec{}, false }
func renderPreviewElement(*Editor, Options, float32, bool) ui.Element    { return ui.Box() }

func (e *Editor) CanCommentSelection() bool                                            { return false }
func (e *Editor) FlushNoteSection()                                                    {}
func (e *Editor) FormatCodeBlock(string) bool                                          { return false }
func (e *Editor) InsertDatabaseEmbed(string, string, string, float32)                  {}
func (e *Editor) InsertWhiteboard()                                                    {}
func (e *Editor) TriggerCommentSelection() bool                                        { return false }
func (e *Editor) activeSourceBlock(string) *document.Block                             { return nil }
func (e *Editor) autoFormatCodePaste(text string) string                               { return text }
func (e *Editor) awaitBoards()                                                         {}
func (e *Editor) boardModalView(Options)                                               {}
func (e *Editor) boardsStale() bool                                                    { return false }
func (e *Editor) bookModalView(Options)                                                {}
func (e *Editor) clickSourcePreview(canvasinput.Event, int) bool                       { return false }
func (e *Editor) commentAtPoint(float32, float32) (string, ui.Rect)                    { return "", ui.Rect{} }
func (e *Editor) commentBadgeAt(float32, float32) (string, ui.Rect, bool)              { return "", ui.Rect{}, false }
func (e *Editor) databasePickerControl(ui.Element, Options)                            {}
func (e *Editor) followBoards()                                                        {}
func (e *Editor) imagePreview()                                                        {}
func (e *Editor) layoutBookEmbed(*row, Options, float32) float32                       { return 0 }
func (e *Editor) layoutDatabaseBlock(*row, Options, float32) float32                   { return 0 }
func (e *Editor) layoutNoteSection(*row, Options, float32) float32                     { return 0 }
func (e *Editor) layoutPDFEmbed(*row, Options, float32) float32                        { return 0 }
func (e *Editor) layoutWhiteboardEmbed(*row, Options, float32) float32                 { return 0 }
func (e *Editor) minimapReserve(Options) float32                                       { return 0 }
func (e *Editor) minimapView(ui.Element, *ui.Theme, float32)                           {}
func (e *Editor) mountDatabaseControls(*Options, *ui.Signal[uint64], *ui.Signal[uint64], *ui.Signal[[]embedGrip]) {
}
func (e *Editor) mountEmbedGrips(*ui.Signal[[]embedGrip])                                      {}
func (e *Editor) mountEmbeddedControls(Options, *editorMount, *ui.Signal[uint64])              {}
func (e *Editor) noteSectionControls(*Options, *ui.Signal[uint64], *ui.Signal[uint64])         {}
func (e *Editor) noteSectionsStale() bool                                                      { return false }
func (e *Editor) openBookModal(string)                                                         {}
func (e *Editor) openCropper(string, string, *ui.Bitmap)                                       {}
func (e *Editor) openImageLightbox(string, string, ImageResource, ui.Rect, string, Options)    {}
func (e *Editor) openInlineImageLightbox(int, string, ImageResource, ui.Rect, string, Options) {}
func (e *Editor) openPDFModal(string)                                                          {}
func (e *Editor) paintBookHover(*ui.Painter, ui.Rect, decoration, *ui.Theme)                   {}
func (e *Editor) paintBookRow(*ui.Painter, ui.Rect, row, *ui.Theme) bool                       { return false }
func (e *Editor) paintCommentBadges(*ui.Painter, ui.Rect)                                      {}
func (e *Editor) paintDatabaseRow(*ui.Painter, ui.Rect, row, *ui.Theme) bool                   { return false }
func (e *Editor) paintNoteSection(*ui.Painter, ui.Rect, row, *ui.Theme) bool                   { return false }
func (e *Editor) paintPDFHover(*ui.Painter, ui.Rect, decoration, *ui.Theme)                    {}
func (e *Editor) paintPDFRow(*ui.Painter, ui.Rect, row, *ui.Theme) bool                        { return false }
func (e *Editor) paintRowComments(*ui.Painter, ui.Rect, row, float32, float32, float32, float32) {
}
func (e *Editor) paintWhiteboardHover(*ui.Painter, ui.Rect, decoration, *ui.Theme) {}
func (e *Editor) paintWhiteboardRow(*ui.Painter, ui.Rect, row, *ui.Theme) bool     { return false }
func (e *Editor) pdfControl(decoration, float32, float32) bool                     { return false }
func (e *Editor) pdfModalView(Options)                                             {}
func (e *Editor) promoteIdleNoteSection()                                          {}
func (e *Editor) promoteNoteSection()                                              {}
func (e *Editor) pruneNoteSections()                                               {}
func (e *Editor) skipNoteSectionCloser(*ui.TextInputRange, string) bool            { return false }
func (e *Editor) startBoardEditing(string)                                         {}
func (e *Editor) watchSourcePreview()                                              {}
func (e *Editor) whiteboardControl(decoration, float32, float32) bool              { return false }
func (e *Editor) whiteboardRow(*row, Options, float32) float32                     { return 0 }
func (o Options) transformImage(string, int, string, ImageTransform)               {}
