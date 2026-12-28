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
	leftScroll *container.Scroll
	logPanel   *fyne.Container
	logToggle  *widget.Button

	headers []string
	rows    [][]string
	cancel  context.CancelFunc
	running bool
}

type tableFitLayout struct{ model *guiModel }

const (
	// The form content measures about 369 px wide. Leave a small margin for the
	// scroll bar so the pane can still shrink on smaller displays without
	// clipping fields or browse buttons.
	settingsPaneMinWidth  = 384
	settingsPaneMinHeight = 420
)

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
	model.cliPath.SetPlaceHolder("选择或填写 clash-speedtest 可执行文件路径")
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

	labelled := func(text string, object fyne.CanvasObject) fyne.CanvasObject {
		label := widget.NewLabel(text)
		label.TextStyle = fyne.TextStyle{Bold: true}
		return container.NewVBox(label, object)
	}
	cliRow := container.NewBorder(nil, nil, nil, cliBrowse, m.cliPath)
	configRow := container.NewBorder(nil, nil, nil, configBrowse, m.config)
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
		container.NewGridWithColumns(2, labelled("测速模式", m.mode), labelled("超时", m.timeout)),
		container.NewGridWithColumns(2, labelled("节点并发", m.parallel), labelled("连接并发", m.concurrent)),
		container.NewGridWithColumns(2, labelled("下载大小 MB", m.download), labelled("上传大小 MB", m.upload)),
	)
	filters := container.NewVBox(
		labelled("节点筛选正则", m.filter),
		labelled("排除关键词", m.block),
	)
	settings := container.NewVBox(
		card("运行配置", "选择 CLI、配置来源与基础测速参数", primary),
		card("节点筛选", "可按名称筛选或排除节点", filters),
		widget.NewAccordion(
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
		),
	)
	leftScroll := container.NewScroll(container.NewPadded(settings))
	// The split honours this minimum before handing space to the workspace, so
	// the form and its buttons cannot overlap the results pane at small sizes.
	leftScroll.SetMinSize(fyne.NewSize(settingsPaneMinWidth, settingsPaneMinHeight))
	m.leftScroll = leftScroll
	actions := container.NewPadded(container.NewGridWithColumns(2, startButton, stopButton))
	left := container.NewBorder(nil, actions, nil, nil, leftScroll)

	title := widget.NewLabelWithStyle("测速工作区", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.TextStyle = fyne.TextStyle{Bold: true}
	statusRow := container.NewHBox(canvas.NewCircle(theme.PrimaryColor()), m.status)
	tableView := container.New(tableFitLayout{model: m}, m.table)
	results := container.NewStack(m.empty, container.NewScroll(tableView))
	logSection := container.NewBorder(
		container.NewPadded(widget.NewLabelWithStyle("运行日志", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})),
		nil, nil, nil, m.log,
	)
	m.logPanel = container.NewBorder(nil, nil, nil, nil, container.NewPadded(logSection))
	m.logPanel.Hide()
	m.logToggle = widget.NewButton("显示日志", func() {
		if m.logPanel.Visible() {
			m.logPanel.Hide()
			m.logToggle.SetText("显示日志")
		} else {
			m.logPanel.Show()
			m.logToggle.SetText("隐藏日志")
		}
	})
	statusBar := container.NewBorder(nil, nil, nil, m.logToggle, container.NewPadded(container.NewBorder(nil, nil, title, statusRow, m.progress)))
	workspace := container.NewVSplit(results, m.logPanel)
	workspace.SetOffset(0.82)
	split := container.NewHSplit(left, container.NewBorder(statusBar, nil, nil, nil, workspace))
	split.SetOffset(0.36)
	return split
}

type desktopTheme struct{}

func (desktopTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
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
				m.setTableColumns(len(header))
				m.empty.Hide()
				m.table.Show()
				m.table.Refresh()
			})
		}, func(row []string) {
			copyRow := append([]string(nil), row...)
			fyne.Do(func() {
				m.rows = append(m.rows, copyRow)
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
	if width < 260 {
		width = 260
	}
	indexWidth, nameWidth, typeWidth := float32(52), float32(180), float32(74)
	metricCount := columnCount - 3
	metricWidth := float32(64)
	if metricCount > 0 {
		metricWidth = (width - indexWidth - nameWidth - typeWidth) / float32(metricCount)
		if metricWidth < 54 {
			nameWidth = 132
			metricWidth = (width - indexWidth - nameWidth - typeWidth) / float32(metricCount)
		}
		if metricWidth < 42 {
			metricWidth = 42
		}
	}
	for column := 0; column < columnCount; column++ {
		columnWidth := metricWidth
		switch column {
		case 0:
			columnWidth = indexWidth
		case 1:
			columnWidth = nameWidth
		case 2:
			columnWidth = typeWidth
		}
		m.table.SetColumnWidth(column, columnWidth)
	}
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
	name := "clash-speedtest"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	if executable, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(executable), name)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}
