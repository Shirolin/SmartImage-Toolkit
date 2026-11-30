// Command smartimage is the native desktop workbench for SmartImage, built
// with MyGo and Onevra. It keeps one file queue and applies the operation of
// the selected page: convert, resize, trim, crop, center, pad, split or matte.
package main

import (
	"context"
	"log"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/shells/sidebar"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/Shirolin/SmartImage-Toolkit/internal/discovery"
	"github.com/Shirolin/SmartImage-Toolkit/internal/imageio"
	"github.com/Shirolin/SmartImage-Toolkit/internal/ops"
	"github.com/Shirolin/SmartImage-Toolkit/internal/ops/center"
	"github.com/Shirolin/SmartImage-Toolkit/internal/ops/padaspect"
	"github.com/Shirolin/SmartImage-Toolkit/internal/ops/resize"
	"github.com/Shirolin/SmartImage-Toolkit/internal/ops/trim"
	"github.com/Shirolin/SmartImage-Toolkit/internal/output"
	"github.com/Shirolin/SmartImage-Toolkit/internal/settings"
)

// version is the fallback for builds without embedded package information,
// such as `go run` and tests. `mygo build` stamps mygo.json's version.
var version = "0.6.0-dev"

// appVersion reports the version to show in the UI.
func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return version
}

type page int

const (
	pageConvert page = iota
	pageResize
	pageCrop
	pageEdge
	pageFigure
	pageSplit
	pageMatting
	pageSettings
)

// cropMode is the crop page's tab: a fixed ratio (optionally scaled) or an
// inset by pixels.
type cropMode int

const (
	cropRatio cropMode = iota
	cropPixels
)

// cropAnchor is where the ratio crop's frame sits.
type cropAnchor int

const (
	anchorFrame cropAnchor = iota
	anchorSubject
	anchorCustom
)

type figMode int

const (
	figCenter figMode = iota
	figPad
)

// padPreset is the aspect choice on the pad page; padCustom reveals the two
// number fields.
type padPreset string

const (
	pad16x9   padPreset = "16:9"
	pad9x16   padPreset = "9:16"
	pad1x1    padPreset = "1:1"
	pad4x5    padPreset = "4:5"
	padCustom padPreset = "custom"
)

type status int

const (
	statusQueued status = iota
	statusRunning
	statusSuccess
	statusSkipped
	statusError
	statusCanceled
)

// opResult is one file's outcome for one operation. The zero value means the
// file has not been processed by that operation.
type opResult struct {
	status     status
	output     string
	outputSize int64
	reason     string
	width      int
	height     int
}

type fileItem struct {
	path string
	name string
	size int64

	width, height  int
	thumb          *ui.Bitmap
	thumbRequested bool

	results map[output.Op]opResult
}

func (f *fileItem) result(op output.Op) opResult {
	if f.results == nil {
		return opResult{}
	}
	return f.results[op]
}

func (f *fileItem) setResult(op output.Op, r opResult) {
	if f.results == nil {
		f.results = make(map[output.Op]opResult)
	}
	f.results[op] = r
}

type launch struct {
	paths    []string
	quick    imageio.Format
	hasQuick bool
}

type app struct {
	shell *sidebar.Shell
	win   *mygo.Window
	page  page
	crop  cropMode

	settings settings.Settings
	format   imageio.Format

	resizeMode    resize.Mode
	resizeWidth   float64
	resizeHeight  float64
	resizePercent float64
	resizeFit     resize.Fit
	resizeFormat  string

	trimThreshold float64
	trimSides     trim.Sides
	trimFormat    string

	cropTop       float64
	cropBottom    float64
	cropLeft      float64
	cropRight     float64
	cropSquare    bool // keep the typed width and height equal
	cropPreset    string
	cropAspectW   float64
	cropAspectH   float64
	cropResize    bool
	cropLongEdge  float64
	cropAnchor    cropAnchor
	cropScale     float64
	cropZoom      float64
	cropPanX      float32
	cropPanY      float32
	cropFX        float64
	cropFY        float64
	cropThreshold float64
	cropFormat    string
	cropPreview   *cropPreview
	previewSel    ui.Selection[any]
	preview       *pagePreview
	previewSource bool
	revealCrop    bool // scroll the queue to the crop preview once on entry

	fig figMode

	centerThreshold float64
	centerSides     center.Sides
	centerFill      ops.Fill
	centerFormat    string

	padPreset    padPreset
	padAspectW   float64
	padAspectH   float64
	padLongEdge  float64
	padRatio     float64
	padSubject   padaspect.SubjectMode
	padThreshold float64
	padFill      ops.Fill
	padFormat    string

	split          *splitState
	splitCenter    bool
	splitThreshold float64
	splitSides     center.Sides
	splitFill      ops.Fill
	splitFormat    string
	splitRows      float64
	splitCols      float64

	mattingPreset  string
	mattingFormat  string
	mattingFeather float64

	files []*fileItem
	index map[string]*fileItem
	list  components.ListState

	busy       bool
	cancel     context.CancelFunc
	done       int
	total      int
	summaries  map[output.Op]string
	outputDirs map[output.Op]string
	notice     string

	pending []launch

	// chained merges the summaries of a queue drained from pending launches.
	chained                                   bool
	quickSummaryFormat                        imageio.Format
	runOK, runSkipped, runFailed, runCanceled int
	runSaved                                  int64
	runDir                                    string

	// quickLaunch marks a window opened by a context-menu quick conversion,
	// which closes itself once the batch succeeds. draining covers the gap
	// between a batch ending and the queued launch it just handed off.
	quickLaunch  bool
	draining     bool
	countdown    int
	countdownGen int

	gen           int
	thumbsRunning int
}

func main() {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "--register-context-menu", "--unregister-context-menu":
			if err := setContextMenu(os.Args[1] == "--register-context-menu"); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	mygo.App.SetName("SmartImage")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	launchArgs := parseLaunch(os.Args[1:])
	prefs := settings.Load()
	format, err := imageio.ParseFormat(prefs.Format)
	if err != nil {
		format = imageio.WebP
		prefs.Format = string(format)
	}

	a := &app{
		page:            pageConvert,
		settings:        prefs,
		format:          format,
		resizeMode:      resize.ByWidth,
		resizeWidth:     1920,
		resizeHeight:    1080,
		resizePercent:   50,
		resizeFit:       resize.Cover,
		resizeFormat:    "original",
		trimThreshold:   10,
		trimSides:       trim.All,
		trimFormat:      "original",
		cropPreset:      "1:1",
		cropAspectW:     1,
		cropAspectH:     1,
		cropResize:      true,
		cropLongEdge:    512,
		cropAnchor:      anchorFrame,
		cropScale:       1,
		cropZoom:        cropMinZoom,
		cropFX:          0.5,
		cropFY:          0.5,
		cropThreshold:   10,
		cropFormat:      "original",
		fig:             figCenter,
		centerThreshold: 10,
		centerSides:     center.All,
		centerFill:      ops.FillAuto,
		centerFormat:    "original",
		padPreset:       pad16x9,
		padAspectW:      4,
		padAspectH:      5,
		padLongEdge:     1920,
		padRatio:        60,
		padSubject:      padaspect.Full,
		padThreshold:    10,
		padFill:         ops.FillAuto,
		padFormat:       "original",
		splitThreshold:  10,
		splitSides:      center.All,
		splitFill:       ops.FillAuto,
		splitFormat:     "original",
		splitRows:       2,
		splitCols:       2,
		mattingPreset:   mattingFine,
		mattingFormat:   "original",
		mattingFeather:  0,
		index:           make(map[string]*fileItem),
		summaries:       make(map[output.Op]string),
		outputDirs:      make(map[output.Op]string),
	}
	a.list.Key = func(i int) any {
		if i < 0 || i >= len(a.files) {
			return i
		}
		return a.files[i].path
	}

	mygo.Theme.SetSource(mygo.ThemeSystem)
	mygo.App.OnSecondInstance(a.secondInstance)
	mygo.App.WhenReady(func() { a.start(launchArgs) })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func parseLaunch(args []string) launch {
	var l launch
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--quick" && i+1 < len(args):
			if f, err := imageio.ParseFormat(args[i+1]); err == nil {
				l.quick, l.hasQuick = f, true
				i++
			}
		case strings.HasPrefix(arg, "--quick="):
			if f, err := imageio.ParseFormat(strings.TrimPrefix(arg, "--quick=")); err == nil {
				l.quick, l.hasQuick = f, true
			}
		case strings.HasPrefix(arg, "-"):
			// Unknown flags are ignored so a future launcher can add its own.
		default:
			l.paths = append(l.paths, arg)
		}
	}
	return l
}

func (a *app) start(l launch) {
	a.shell = sidebar.NewShell(sidebar.ShellOptions{
		Title:        "SmartImage",
		Width:        1080,
		Height:       760,
		MinWidth:     880,
		MinHeight:    620,
		StateKey:     "smartimage-main",
		LeftWidth:    220,
		LeftMinWidth: 180,
		LeftMaxWidth: 320,
		Left:         a.sidebar,
		Content:      a.content,
		ContentTitle: a.titlebar,
		Theme:        theme.Onevra,
	})
	a.win = a.shell.Window()
	a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
		a.cancelAutoClose()
		a.addTargets(e.Paths, nil)
	})
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.busy {
			return
		}
		e.PreventDefault()
		go func() {
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Parent:  a.win,
				Type:    mygo.MessageInfo,
				Title:   "正在处理",
				Message: "请先取消当前任务，再关闭窗口。",
				Buttons: []string{"知道了"},
			})
		}()
	})
	a.win.OnClosed(func() { mygo.App.Quit() })

	a.quickLaunch = l.hasQuick
	a.submitLaunch(l)
}

func (a *app) secondInstance(args []string, _ string) {
	if a.win == nil {
		return
	}
	a.submitLaunch(parseLaunch(args))
	a.win.Show()
	a.win.Focus()
	a.win.Invalidate()
}

func (a *app) submitLaunch(l launch) {
	if l.hasQuick {
		a.stopCountdown()
	} else {
		a.cancelAutoClose()
	}
	if len(l.paths) == 0 {
		return
	}
	if a.busy || a.draining {
		a.notice = "当前任务结束后处理新的请求。"
	}
	a.pending = append(a.pending, l)
	a.drainPending()
}

func (a *app) drainPending() {
	if a.busy || a.draining || len(a.pending) == 0 {
		return
	}
	request := a.pending[0]
	count := 1
	for count < len(a.pending) {
		next := a.pending[count]
		if next.hasQuick != request.hasQuick || next.quick != request.quick {
			break
		}
		request.paths = append(request.paths, next.paths...)
		count++
	}
	clear(a.pending[:count])
	a.pending = a.pending[count:]
	a.draining = true
	a.addTargets(request.paths, func(paths []string) {
		a.draining = false
		if request.hasQuick && len(paths) != 0 {
			a.applyQuickFormat(request.quick)
			var targets []*fileItem
			for _, path := range paths {
				if item := a.index[discovery.PathKey(path)]; item != nil && item.needsRun(output.Convert) {
					targets = append(targets, item)
				}
			}
			if len(targets) > 0 {
				a.chained = a.quickSummaryFormat == request.quick
				a.startConvert(targets)
				if a.busy {
					a.quickSummaryFormat = request.quick
					return
				}
				a.chained = false
				a.cancelAutoClose()
			}
			a.maybeAutoClose(output.Convert)
		} else if request.hasQuick {
			a.cancelAutoClose()
		}
		a.drainPending()
	})
}

func (a *app) applyQuickFormat(f imageio.Format) {
	if a.busy {
		return
	}
	a.page = pageConvert
	a.setConvertFormat(f)
}

func (a *app) setPage(p page) {
	a.page = p
	if p == pageCrop {
		a.revealCrop = true
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) setCropMode(m cropMode) {
	if m == a.crop {
		return
	}
	a.syncCropFrame(a.crop)
	// The lock describes the typed box; the frame just came from elsewhere.
	a.cropSquare = false
	a.crop = m
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) setFigureMode(m figMode) {
	a.fig = m
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) currentOp() output.Op {
	switch a.page {
	case pageResize:
		return output.Resize
	case pageCrop:
		return a.cropOp()
	case pageEdge:
		return output.Trim
	case pageFigure:
		if a.fig == figPad {
			return output.Pad
		}
		return output.Center
	case pageSplit:
		return output.Split
	case pageMatting:
		return output.Matting
	default:
		return output.Convert
	}
}

func (a *app) update(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}
