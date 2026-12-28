package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type guiModel struct {
	window fyne.Window

	cliPath    *widget.Entry
	config     *widget.Entry
	output     *widget.Entry
	mode       *widget.Select
	filter     *widget.Entry
	block      *widget.Entry
	timeout    *widget.Entry
	parallel   *widget.Entry
	concurrent *widget.Entry
	download   *widget.Entry
	upload     *widget.Entry
	serverURL  *widget.Entry
	userAgent  *widget.Entry
	maxLatency *widget.Entry
	maxLoss    *widget.Entry
	minDown    *widget.Entry
	minUp      *widget.Entry
	earlyStop  *widget.Entry
	unlock     *widget.Entry
	unlockReq  *widget.Entry
	unlockTime *widget.Entry
	rename     *widget.Check
	nameFormat *widget.Entry
	gistToken  *widget.Entry
	gistAddr   *widget.Entry
	repoToken  *widget.Entry
	repoAddr   *widget.Entry
	repoFile   *widget.Entry
	repoBranch *widget.Entry

	status     *widget.Label
	progress   *widget.ProgressBarInfinite
	log        *widget.Entry
	table      *widget.Table
	empty      *widget.Label
	sections   *widget.Accordion
	leftScroll *container.Scroll
	workspace  *fyne.Container
	logPanel   *fyne.Container
	logToggle  *widget.Button
	inputs     []*clippedInput

	headers     []string
	rows        [][]string
	columnNeeds []float32
	cancel      context.CancelFunc
	running     bool
}

type tableFitLayout struct{ model *guiModel }

const (
	// Keep enough room for the single-column form, its buttons and scroll bar,
	// while reserving the larger share of narrow windows for results.
	settingsPaneMinWidth  = 320
	settingsPaneMinHeight = 420
	workspacePaneMinWidth = 600
	logBarTitle           = "运行日志"
)

// Both arrows use the same triangle geometry. Only the rotation differs, so
// the expanded and collapsed states keep identical size, weight and colour.
var (
	triangleRightIcon = theme.NewThemedResource(fyne.NewStaticResource("triangle-right.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="#FFFFFF" d="M19 12L8 5V19Z"/></svg>`)))
	triangleUpIcon    = theme.NewThemedResource(fyne.NewStaticResource("triangle-up.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="#FFFFFF" d="M12 5L19 16H5Z"/></svg>`)))
	triangleDownIcon  = theme.NewThemedResource(fyne.NewStaticResource("triangle-down.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="#FFFFFF" d="M12 19L19 8H5Z"/></svg>`)))
)

// accordionTheme only changes the disclosure arrows. Fyne uses ArrowDropDown
// for closed sections and ArrowDropUp for open sections; both are mapped to
// the same triangle family as the log dock.
type accordionTheme struct{ fyne.Theme }

func (t accordionTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	switch name {
	case theme.IconNameArrowDropDown:
		return triangleRightIcon
	case theme.IconNameArrowDropUp:
		return triangleDownIcon
	default:
		return t.Theme.Icon(name)
	}
}

func (l tableFitLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, 0)
}

func (l tableFitLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	l.model.setTableColumnsForWidth(size.Width)
	for _, object := range objects {
		object.Move(fyne.NewPos(0, 0))
		object.Resize(size)
	}
}

// minimumWidthLayout gives the workspace a useful share of a narrow window.
// The horizontal split then has to satisfy both panes before shrinking either.
type minimumWidthLayout struct{ width float32 }

func (l minimumWidthLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	minimum := fyne.NewSize(l.width, 0)
	for _, object := range objects {
		child := object.MinSize()
		minimum.Width = fyne.Max(minimum.Width, child.Width)
		minimum.Height = fyne.Max(minimum.Height, child.Height)
	}
	return minimum
}

func (l minimumWidthLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, object := range objects {
		object.Move(fyne.NewPos(0, 0))
		object.Resize(size)
	}
}

// newEntry creates an input without Fyne's private horizontal scroller. A
// single-line Entry otherwise owns every wheel event over it and blocks the
// surrounding settings pane from scrolling. Keeping the text unwrapped also
// works with Fyne's fast path that lays the text directly inside the input.
func newEntry() *widget.Entry {
	entry := widget.NewEntry()
	entry.Wrapping = fyne.TextWrapOff
	entry.Scroll = container.ScrollNone
	return entry
}

func newPasswordEntry() *widget.Entry {
	entry := widget.NewPasswordEntry()
	entry.Wrapping = fyne.TextWrapOff
	entry.Scroll = container.ScrollNone
	return entry
}

// clippedInput lets an Entry fill the width chosen by its parent while keeping
// the text inside that width. Without this boundary an unwrapped Entry reports
// its complete contents as its minimum width, so a long path would push the
// whole settings pane wider. As a Scrollable widget it clips painting and hit
// testing, and forwards wheel events to the pane that owns the form.
type clippedInput struct {
	widget.BaseWidget
	entry  *widget.Entry
	parent *container.Scroll
}

func newClippedInput(entry *widget.Entry) *clippedInput {
	input := &clippedInput{entry: entry}
	input.ExtendBaseWidget(input)
	previousChanged := entry.OnChanged
	entry.OnChanged = func(text string) {
		if previousChanged != nil {
			previousChanged(text)
		}
		input.Refresh()
	}
	return input
}

func (c *clippedInput) CreateRenderer() fyne.WidgetRenderer {
	r := &clippedInputRenderer{owner: c, entry: c.entry}
	r.mask = canvas.NewRectangle(color.Transparent)
	r.ellipsis = canvas.NewText("…", color.Black)
	return r
}

func (c *clippedInput) Scrolled(event *fyne.ScrollEvent) {
	if c.parent != nil {
		c.parent.Scrolled(event)
	}
}

type clippedInputRenderer struct {
	owner    *clippedInput
	entry    *widget.Entry
	mask     *canvas.Rectangle
	ellipsis *canvas.Text
}

func (r *clippedInputRenderer) Destroy() {}

func (r *clippedInputRenderer) Layout(size fyne.Size) {
	r.entry.Move(fyne.NewPos(0, 0))
	r.entry.Resize(size)
	r.updateOverflow(size)
}

func (r *clippedInputRenderer) MinSize() fyne.Size {
	return fyne.NewSize(0, r.entry.MinSize().Height)
}

func (r *clippedInputRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.entry, r.mask, r.ellipsis}
}

func (r *clippedInputRenderer) Refresh() {
	r.entry.Refresh()
	r.updateOverflow(r.owner.Size())
	r.mask.Refresh()
	r.ellipsis.Refresh()
}

func (r *clippedInputRenderer) IsClip() bool { return true }

// updateOverflow draws an ellipsis over the clipped tail of a long single-line
// value. Password fields keep their normal masking and trailing reveal icon.
func (r *clippedInputRenderer) updateOverflow(size fyne.Size) {
	if r.entry.Password || r.entry.Text == "" || size.Width <= 0 || size.Height <= 0 {
		r.mask.Hide()
		r.ellipsis.Hide()
		return
	}
	th := theme.CurrentForWidget(r.owner)
	variant := fyne.CurrentApp().Settings().ThemeVariant()
	padding := th.Size(theme.SizeNameInnerPadding)
	border := th.Size(theme.SizeNameInputBorder)
	style := r.entry.TextStyle
	textSize := th.Size(theme.SizeNameText)
	textWidth := fyne.MeasureText(r.entry.Text, textSize, style).Width
	if textWidth+padding*2 <= size.Width {
		r.mask.Hide()
		r.ellipsis.Hide()
		return
	}

	ellipsisSize := fyne.MeasureText("…", textSize, style)
	maskWidth := ellipsisSize.Width + padding
	r.mask.FillColor = th.Color(theme.ColorNameInputBackground, variant)
	r.mask.Resize(fyne.NewSize(maskWidth, size.Height-border*2))
	r.mask.Move(fyne.NewPos(size.Width-border-maskWidth, border))
	r.mask.Show()
	r.ellipsis.Color = th.Color(theme.ColorNameForeground, variant)
	r.ellipsis.TextSize = textSize
	r.ellipsis.TextStyle = style
	r.ellipsis.Resize(ellipsisSize)
	r.ellipsis.Move(fyne.NewPos(size.Width-border-padding-ellipsisSize.Width, (size.Height-ellipsisSize.Height)/2))
	r.ellipsis.Show()
}

func main() {
	// Fyne's Simplified Chinese catalogue is missing this Select placeholder.
	if err := lang.AddTranslationsForLocale(json.RawMessage(`{"(Select one)":"请选择"}`), fyne.Locale("zh-Hans")); err != nil {
		panic(fmt.Errorf("加载中文界面翻译失败：%w", err))
	}
	application := app.NewWithID("io.github.faceair.clash-speedtest.gui")
	application.Settings().SetTheme(&desktopTheme{})
	window := application.NewWindow("Clash SpeedTest")
	window.Resize(fyne.NewSize(1360, 860))
	model := newGUIModel(window)
	window.SetContent(model.content())
	window.ShowAndRun()
}

func newGUIModel(window fyne.Window) *guiModel {
	model := &guiModel{window: window}
	model.cliPath = newEntry()
	model.cliPath.SetPlaceHolder("本地 clash-speedtest 可执行文件路径")
	model.cliPath.SetText(findCLI())
	model.config = newEntry()
	model.config.SetPlaceHolder("本地 YAML 路径或 HTTP(S) 订阅地址")
	model.output = newEntry()
	model.output.SetPlaceHolder("可选，例如 ./speedtest-result.yaml")
	model.mode = widget.NewSelect([]string{"download", "fast", "full"}, nil)
	model.mode.SetSelected("download")
	model.filter = newEntry()
	model.filter.SetPlaceHolder("节点名正则表达式，留空表示全部")
	model.block = newEntry()
	model.block.SetPlaceHolder("用 | 分隔要排除的关键词")
	model.timeout = newEntry()
	model.timeout.SetText("5s")
	model.parallel = newEntry()
	model.parallel.SetText("1")
	model.concurrent = newEntry()
	model.concurrent.SetText("4")
	model.download = newEntry()
	model.download.SetText("50")
	model.upload = newEntry()
	model.upload.SetText("20")
	model.serverURL = newEntry()
	model.serverURL.SetPlaceHolder("留空使用 CLI 默认测速地址")
	model.userAgent = newEntry()
	model.userAgent.SetPlaceHolder("留空使用 Mihomo 默认 User-Agent")
	model.maxLatency = newEntry()
	model.maxLatency.SetText("1s")
	model.maxLoss = newEntry()
	model.maxLoss.SetText("100")
	model.minDown = newEntry()
	model.minDown.SetText("5")
	model.minUp = newEntry()
	model.minUp.SetText("2")
	model.earlyStop = newEntry()
	model.earlyStop.SetText("0")
	model.unlock = newEntry()
	model.unlock.SetPlaceHolder("netflix,youtube,disney,openai,claude,tiktok 或 all")
	model.unlockReq = newEntry()
	model.unlockReq.SetPlaceHolder("例如 netflix,openai")
	model.unlockTime = newEntry()
	model.unlockTime.SetText("5s")
	model.rename = widget.NewCheck("按地区和速度重命名节点", nil)
	model.rename.SetChecked(true)
	model.nameFormat = newEntry()
	model.nameFormat.SetPlaceHolder("可选 Go 模板")
	model.gistToken = newPasswordEntry()
	model.gistAddr = newEntry()
	model.gistAddr.SetPlaceHolder("Gist URL 或 ID")
	model.repoToken = newPasswordEntry()
	model.repoAddr = newEntry()
	model.repoAddr.SetPlaceHolder("owner/repo 或仓库 URL")
	model.repoFile = newEntry()
	model.repoFile.SetPlaceHolder("可选仓库文件路径")
	model.repoBranch = newEntry()
	model.repoBranch.SetPlaceHolder("可选，默认仓库分支")
	model.status = widget.NewLabel("就绪")
	model.progress = widget.NewProgressBarInfinite()
	model.progress.Hide()
	model.log = widget.NewMultiLineEntry()
	model.log.SetPlaceHolder("CLI 日志")
	model.log.SetMinRowsVisible(5)
	model.log.Disable()
	model.headers = nil
	model.table = widget.NewTable(
		func() (int, int) { return len(model.rows) + 1, max(1, len(model.headers)) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.TableCellID, object fyne.CanvasObject) {
			label := object.(*widget.Label)
			label.TextStyle.Bold = id.Row == 0
			label.Wrapping = fyne.TextWrapOff
			label.Truncation = fyne.TextTruncateEllipsis
			if id.Row == 0 {
				if id.Col < len(model.headers) {
					label.SetText(model.headers[id.Col])
				} else {
					label.SetText("")
				}
				return
			}
			row := model.rows[id.Row-1]
			if id.Col < len(row) {
				label.SetText(row[id.Col])
			} else {
				label.SetText("")
			}
		},
	)
	model.table.Hide()
	model.table.SetColumnWidth(0, 70)
	model.empty = widget.NewLabel("选择配置并开始测速，结果会实时显示在这里")
	model.empty.Alignment = fyne.TextAlignCenter
	return model
}

func (m *guiModel) content() fyne.CanvasObject {
	cliBrowse := widget.NewButton("选择 CLI", func() {
		d := dialog.NewFileOpen(func(uri fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, m.window)
				return
			}
			if uri == nil {
				return
			}
			m.cliPath.SetText(uri.URI().Path())
			_ = uri.Close()
		}, m.window)
		d.SetFilter(storage.NewExtensionFileFilter([]string{".exe", ""}))
		d.Show()
	})
	configBrowse := widget.NewButton("选择配置", func() {
		d := dialog.NewFileOpen(func(uri fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, m.window)
				return
			}
			if uri == nil {
				return
			}
			m.config.SetText(uri.URI().Path())
			_ = uri.Close()
		}, m.window)
		d.SetFilter(storage.NewExtensionFileFilter([]string{".yaml", ".yml"}))
		d.Show()
	})

	m.inputs = nil
	inputFor := func(entry *widget.Entry) *clippedInput {
		input := newClippedInput(entry)
		m.inputs = append(m.inputs, input)
		return input
	}
	labelled := func(text string, object fyne.CanvasObject) fyne.CanvasObject {
		label := widget.NewLabel(text)
		label.TextStyle = fyne.TextStyle{Bold: true}
		if entry, ok := object.(*widget.Entry); ok {
			object = inputFor(entry)
		}
		return container.NewVBox(label, object)
	}
	cliRow := container.NewBorder(nil, nil, nil, cliBrowse, inputFor(m.cliPath))
	configRow := container.NewBorder(nil, nil, nil, configBrowse, inputFor(m.config))
	startButton := widget.NewButton("开始测速", m.start)
	startButton.Importance = widget.HighImportance
	stopButton := widget.NewButton("停止测速", m.stop)
	card := func(title, subtitle string, body fyne.CanvasObject) fyne.CanvasObject {
		return widget.NewCard(title, subtitle, container.NewPadded(body))
	}
	primary := container.NewVBox(
		labelled("CLI 程序", cliRow),
		labelled("配置文件或订阅地址", configRow),
		labelled("结果配置文件（可选）", m.output),
		labelled("测速模式", m.mode),
		labelled("超时", m.timeout),
		labelled("节点并发", m.parallel),
		labelled("连接并发", m.concurrent),
		labelled("下载大小 MB", m.download),
		labelled("上传大小 MB", m.upload),
	)
	filters := container.NewVBox(
		labelled("节点筛选正则", m.filter),
		labelled("排除关键词", m.block),
	)
	m.sections = widget.NewAccordion(
		widget.NewAccordionItem("筛选条件和提前停止", container.NewVBox(
			labelled("最大延迟", m.maxLatency),
			labelled("最大丢包率 %", m.maxLoss),
			labelled("最低下载速度 MB/s", m.minDown),
			labelled("最低上传速度 MB/s", m.minUp),
			labelled("合格结果数量（0 不提前停止）", m.earlyStop),
		)),
		widget.NewAccordionItem("解锁检测", container.NewVBox(
			labelled("检测平台", m.unlock),
			labelled("必须完全解锁的平台", m.unlockReq),
			labelled("解锁检测超时", m.unlockTime),
		)),
		widget.NewAccordionItem("测速目标和节点命名", container.NewVBox(
			labelled("测速文件 URL", m.serverURL),
			labelled("订阅 User-Agent", m.userAgent),
			m.rename,
			labelled("重命名模板", m.nameFormat),
		)),
		widget.NewAccordionItem("GitHub 上传", container.NewVBox(
			labelled("Gist Token", m.gistToken),
			labelled("Gist 地址", m.gistAddr),
			labelled("仓库 Token", m.repoToken),
			labelled("仓库地址", m.repoAddr),
			labelled("仓库文件路径", m.repoFile),
			labelled("仓库分支", m.repoBranch),
		)),
	)
	settings := container.NewVBox(
		card("运行配置", "选择 CLI、配置来源与基础测速参数", primary),
		card("节点筛选", "可按名称筛选或排除节点", filters),
		container.NewThemeOverride(m.sections, accordionTheme{Theme: desktopTheme{}}),
	)
	leftScroll := container.NewScroll(container.NewPadded(settings))
	// The split honours this minimum before handing space to the workspace, so
	// the form and its buttons cannot overlap the results pane at small sizes.
	leftScroll.SetMinSize(fyne.NewSize(settingsPaneMinWidth, settingsPaneMinHeight))
	m.leftScroll = leftScroll
	for _, input := range m.inputs {
		input.parent = leftScroll
	}
	actions := container.NewPadded(container.NewGridWithColumns(2, startButton, stopButton))
	left := container.NewBorder(nil, actions, nil, nil, leftScroll)

	title := widget.NewLabelWithStyle("测速工作区", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.TextStyle = fyne.TextStyle{Bold: true}
	statusRow := container.NewHBox(canvas.NewCircle(theme.PrimaryColor()), m.status)
	tableView := container.New(tableFitLayout{model: m}, m.table)
	results := container.NewStack(m.empty, container.NewScroll(tableView))
	m.logPanel = container.NewPadded(m.log)
	m.logPanel.Hide()
	m.logToggle = widget.NewButtonWithIcon(logBarTitle, triangleRightIcon, func() {
		if m.logPanel.Visible() {
			m.logPanel.Hide()
			m.logToggle.SetIcon(triangleRightIcon)
		} else {
			m.logPanel.Show()
			m.logToggle.SetIcon(triangleUpIcon)
		}
		m.workspace.Refresh()
	})
	m.logToggle.Alignment = widget.ButtonAlignLeading
	m.logToggle.IconPlacement = widget.ButtonIconLeadingText
	statusBar := container.NewPadded(container.NewBorder(nil, nil, title, statusRow, m.progress))
	contentArea := container.NewBorder(nil, m.logPanel, nil, nil, results)
	m.workspace = container.NewBorder(statusBar, container.NewPadded(m.logToggle), nil, nil, contentArea)
	right := container.New(minimumWidthLayout{width: workspacePaneMinWidth}, m.workspace)
	split := container.NewHSplit(left, right)
	split.SetOffset(0.36)
	return split
}

type desktopTheme struct{}

func (desktopTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	// The log view is read-only and Fyne renders disabled Entries with the
	// disabled colour. Keep that text as legible as normal foreground text.
	if name == theme.ColorNameDisabled {
		if variant == theme.VariantDark {
			return theme.DarkTheme().Color(theme.ColorNameForeground, variant)
		}
		return colorNRGBA(0x35, 0x46, 0x4f, 0xff)
	}
	if variant == theme.VariantDark {
		return theme.DarkTheme().Color(name, variant)
	}
	switch name {
	case theme.ColorNameBackground:
		return colorNRGBA(0xf4, 0xf7, 0xfa, 0xff)
	case theme.ColorNamePrimary:
		return colorNRGBA(0x0b, 0x8f, 0x87, 0xff)
	case theme.ColorNameButton:
		return colorNRGBA(0xe7, 0xef, 0xf1, 0xff)
	case theme.ColorNameHover:
		return colorNRGBA(0xd9, 0xe8, 0xea, 0xff)
	case theme.ColorNameSeparator:
		return colorNRGBA(0xd9, 0xe2, 0xe8, 0xff)
	default:
		return theme.LightTheme().Color(name, variant)
	}
}
func (desktopTheme) Font(style fyne.TextStyle) fyne.Resource { return theme.DefaultTheme().Font(style) }
func (desktopTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}
func (desktopTheme) Size(name fyne.ThemeSizeName) float32 {
	if name == theme.SizeNamePadding {
		return 2
	}
	if name == theme.SizeNameInnerPadding {
		return 5
	}
	if name == theme.SizeNameHeadingText {
		return 18
	}
	if name == theme.SizeNameSubHeadingText {
		return 14
	}
	return theme.DefaultTheme().Size(name)
}

func colorNRGBA(r, g, b, a uint8) color.Color { return color.NRGBA{R: r, G: g, B: b, A: a} }

func (m *guiModel) start() {
	if m.running {
		return
	}
	options, err := m.readOptions()
	if err != nil {
		dialog.ShowError(err, m.window)
		return
	}
	cliPath := strings.TrimSpace(m.cliPath.Text)
	if cliPath == "" {
		dialog.ShowError(fmt.Errorf("请选择 clash-speedtest CLI 程序"), m.window)
		return
	}
	if info, err := os.Stat(cliPath); err != nil || info.IsDir() {
		dialog.ShowError(fmt.Errorf("找不到 CLI 程序：%s", cliPath), m.window)
		return
	}
	args, err := buildArgs(options)
	if err != nil {
		dialog.ShowError(err, m.window)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.running = true
	m.status.SetText("测速运行中")
	m.progress.Show()
	m.log.SetText("")
	m.headers = []string{"等待 CLI 输出…"}
	m.rows = nil
	m.table.Hide()
	m.empty.SetText("正在等待 CLI 输出…")
	m.empty.Show()
	m.table.Refresh()
	go m.run(ctx, cliPath, args)
}

func (m *guiModel) readOptions() (runOptions, error) {
	parallel, err := parsePositiveInt("节点并发", m.parallel.Text)
	if err != nil {
		return runOptions{}, err
	}
	concurrent, err := parsePositiveInt("连接并发", m.concurrent.Text)
	if err != nil {
		return runOptions{}, err
	}
	download, err := parsePositiveInt("下载测试大小", m.download.Text)
	if err != nil {
		return runOptions{}, err
	}
	upload, err := parsePositiveInt("上传测试大小", m.upload.Text)
	if err != nil {
		return runOptions{}, err
	}
	return runOptions{
		config: m.config.Text, output: m.output.Text,
		mode: m.mode.Selected, filter: m.filter.Text, block: m.block.Text,
		timeout: m.timeout.Text, parallel: parallel, concurrent: concurrent,
		downloadSizeMB: download, uploadSizeMB: upload,
		serverURL: m.serverURL.Text, userAgent: m.userAgent.Text,
		maxLatency: m.maxLatency.Text, maxPacketLoss: m.maxLoss.Text,
		minDownload: m.minDown.Text, minUpload: m.minUp.Text, earlyStop: m.earlyStop.Text,
		unlock: m.unlock.Text, unlockRequire: m.unlockReq.Text, unlockTimeout: m.unlockTime.Text,
		rename: m.rename.Checked, renameTemplate: m.nameFormat.Text,
		gistToken: m.gistToken.Text, gistAddress: m.gistAddr.Text,
		repoToken: m.repoToken.Text, repoAddress: m.repoAddr.Text,
		repoFilePath: m.repoFile.Text, repoBranch: m.repoBranch.Text,
	}, nil
}

func parsePositiveInt(name, value string) (int, error) {
	var n int
	if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err != nil || parsed < 1 {
		return 0, fmt.Errorf("%s必须是大于 0 的整数", name)
	} else {
		n = parsed
	}
	return n, nil
}

func (m *guiModel) run(ctx context.Context, cliPath string, args []string) {
	cmd := exec.CommandContext(ctx, cliPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.finish(err)
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.finish(err)
		return
	}
	if err := cmd.Start(); err != nil {
		m.finish(fmt.Errorf("启动 CLI 失败：%w", err))
		return
	}

	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		err := scanTSV(stdout, func(header []string) {
			fyne.Do(func() {
				m.headers = header
				m.resetColumnNeeds(header)
				m.setTableColumns(len(header))
				m.empty.Hide()
				m.table.Show()
				m.table.Refresh()
			})
		}, func(row []string) {
			copyRow := append([]string(nil), row...)
			fyne.Do(func() {
				m.rows = append(m.rows, copyRow)
				if m.updateColumnNeeds(copyRow) {
					if width := m.table.Size().Width - 18; width > 0 {
						m.applyTableColumnWidths(len(m.headers), width)
					}
				}
				m.status.SetText(fmt.Sprintf("已收到 %d 条测速结果", len(m.rows)))
				m.table.Refresh()
			})
		})
		if err != nil {
			m.appendLog("读取 CLI 输出失败：" + err.Error())
		}
	}()
	go func() {
		defer readers.Done()
		scanner := bufio.NewScanner(stderr)
		scanner.Buffer(make([]byte, 4096), 1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				m.appendLog(line)
			}
		}
		if err := scanner.Err(); err != nil {
			m.appendLog("读取 CLI 日志失败：" + err.Error())
		}
	}()

	readers.Wait()
	err = cmd.Wait()
	if ctx.Err() != nil {
		m.finish(fmt.Errorf("测速已停止"))
		return
	}
	m.finish(err)
}

func (m *guiModel) setTableColumns(columnCount int) {
	if columnCount < 1 {
		return
	}
	width := m.table.Size().Width - 18
	if width <= 0 {
		width = m.window.Canvas().Size().Width*0.5 - 18
	}
	m.applyTableColumnWidths(columnCount, width)
}

func (m *guiModel) setTableColumnsForWidth(width float32) {
	m.applyTableColumnWidths(len(m.headers), width-18)
}

func (m *guiModel) applyTableColumnWidths(columnCount int, width float32) {
	if columnCount < 1 {
		return
	}
	for column, columnWidth := range tableColumnWidths(columnCount, width, m.columnNeeds) {
		m.table.SetColumnWidth(column, columnWidth)
	}
}

type tableColumnStyle struct {
	minimum float32
	maximum float32
	// grow controls how quickly spare width is taken away from a column when
	// its complete contents do not fit. expand controls where extra space goes.
	grow   float32
	expand float32
}

func styleForTableColumn(column int) tableColumnStyle {
	switch column {
	case 0: // sequence number
		return tableColumnStyle{minimum: 48, maximum: 70}
	case 1: // node name
		return tableColumnStyle{minimum: 104, maximum: 320, grow: 2, expand: 1}
	case 2: // proxy type
		return tableColumnStyle{minimum: 68, maximum: 150, grow: 0.8, expand: 0.4}
	case 3: // latency
		return tableColumnStyle{minimum: 60, maximum: 110, grow: 0.35, expand: 0.1}
	case 4: // jitter
		return tableColumnStyle{minimum: 58, maximum: 110, grow: 0.35, expand: 0.1}
	case 5: // packet loss
		return tableColumnStyle{minimum: 64, maximum: 110, grow: 0.35, expand: 0.1}
	case 6, 7: // download and upload speed, including long error messages
		return tableColumnStyle{minimum: 96, maximum: 520, grow: 1.2, expand: 2}
	default: // unlock summary or additional CLI columns
		return tableColumnStyle{minimum: 100, maximum: 340, grow: 1, expand: 1.2}
	}
}

// tableColumnWidths distributes the available row width using both column role
// and the widest value seen in that column. Normal values stay compact so a
// speed column can use the saved room for a long download error.
func tableColumnWidths(columnCount int, available float32, needs []float32) []float32 {
	if columnCount < 1 {
		return nil
	}
	styles := make([]tableColumnStyle, columnCount)
	widths := make([]float32, columnCount)
	desired := make([]float32, columnCount)
	var minimumTotal float32
	for column := range styles {
		style := styleForTableColumn(column)
		styles[column] = style
		widths[column] = style.minimum
		minimumTotal += style.minimum
		need := style.minimum
		if column < len(needs) {
			need = fyne.Max(need, needs[column])
		}
		desired[column] = fyne.Min(style.maximum, need)
	}
	if available <= minimumTotal {
		return widths
	}

	remaining := available - minimumTotal
	var desiredTotal float32
	for _, width := range desired {
		desiredTotal += width
	}
	if desiredTotal > available {
		// Every column keeps its readable minimum. Remaining space follows the
		// size of each column's unmet content, so long errors receive the most.
		distributeTableWidth(widths, desired, remaining, func(column int) float32 {
			return styles[column].grow
		})
		return widths
	}

	copy(widths, desired)
	remaining = available - desiredTotal
	if remaining <= 0 {
		return widths
	}
	limits := make([]float32, columnCount)
	for column, style := range styles {
		limits[column] = style.maximum
	}
	distributeTableWidth(widths, limits, remaining, func(column int) float32 {
		return styles[column].expand
	})
	return widths
}

func distributeTableWidth(widths, limits []float32, amount float32, weight func(int) float32) {
	for pass := 0; pass < len(widths)+1 && amount > 0.001; pass++ {
		var totalWeight float32
		for column := range widths {
			if widths[column] < limits[column] {
				totalWeight += weight(column)
			}
		}
		if totalWeight == 0 {
			return
		}
		var distributed float32
		for column := range widths {
			columnWeight := weight(column)
			room := limits[column] - widths[column]
			if columnWeight == 0 || room <= 0 {
				continue
			}
			grow := amount * columnWeight / totalWeight
			if grow > room {
				grow = room
			}
			widths[column] += grow
			distributed += grow
		}
		if distributed <= 0.001 {
			return
		}
		amount -= distributed
	}
}

const tableCellPadding = float32(20)

func tableTextNeed(text string, bold bool) float32 {
	if text == "" {
		return 0
	}
	return fyne.MeasureText(text, theme.TextSize(), fyne.TextStyle{Bold: bold}).Width + tableCellPadding
}

func (m *guiModel) resetColumnNeeds(headers []string) {
	m.columnNeeds = make([]float32, len(headers))
	for column, header := range headers {
		m.columnNeeds[column] = tableTextNeed(header, true)
	}
}

func (m *guiModel) updateColumnNeeds(row []string) bool {
	changed := false
	if len(m.columnNeeds) < len(row) {
		m.columnNeeds = append(m.columnNeeds, make([]float32, len(row)-len(m.columnNeeds))...)
		changed = true
	}
	for column, text := range row {
		if need := tableTextNeed(text, false); need > m.columnNeeds[column] {
			m.columnNeeds[column] = need
			changed = true
		}
	}
	return changed
}

func (m *guiModel) appendLog(line string) {
	fyne.Do(func() {
		text := m.log.Text
		if text != "" {
			text += "\n"
		}
		text += line
		if len(text) > 50000 {
			text = text[len(text)-50000:]
		}
		m.log.SetText(text)
	})
}

func (m *guiModel) finish(err error) {
	fyne.Do(func() {
		m.running = false
		m.cancel = nil
		m.progress.Hide()
		if err != nil {
			m.status.SetText(err.Error())
		} else {
			m.status.SetText(fmt.Sprintf("测速完成，共 %d 条结果", len(m.rows)))
		}
	})
}

func (m *guiModel) stop() {
	if m.cancel != nil {
		m.status.SetText("正在停止测速…")
		m.cancel()
	}
}

func findCLI() string {
	executable, _ := os.Executable()
	return locateCLI(executable, exec.LookPath)
}

func locateCLI(executable string, lookPath func(string) (string, error)) string {
	name := "clash-speedtest"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	// A packaged GUI ships with its matching CLI. Prefer that sibling before
	// consulting PATH so an older system-wide installation cannot be picked up.
	if executable != "" {
		candidate := filepath.Join(filepath.Dir(executable), name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	if path, err := lookPath(name); err == nil {
		return path
	}
	return ""
}
