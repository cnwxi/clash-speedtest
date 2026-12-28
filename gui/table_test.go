package main

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestScanTSV(t *testing.T) {
	var header []string
	var rows [][]string
	err := scanTSV(strings.NewReader("序号\t节点名称\t延迟\n1.\t东京\t25ms\n2.\t新加坡\t31ms\n\nsave config file to: result.yaml\n"),
		func(cells []string) { header = cells },
		func(cells []string) { rows = append(rows, cells) },
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(header, []string{"序号", "节点名称", "延迟"}) {
		t.Fatalf("header = %#v", header)
	}
	if len(rows) != 2 || rows[1][1] != "新加坡" {
		t.Fatalf("rows = %#v", rows)
	}
}

func TestTableWidthsGiveLongErrorsRoom(t *testing.T) {
	// Measured content widths for a typical download-mode result: the name and
	// ordinary metrics fit their contents, while the last cell contains a long
	// download error.
	needs := []float32{48, 184, 82, 64, 64, 67, 785}
	const available = float32(850)
	widths := tableColumnWidths(len(needs), available, needs)
	if len(widths) != len(needs) {
		t.Fatalf("got %d widths, want %d", len(widths), len(needs))
	}
	if sum := sumWidths(widths); math.Abs(float64(sum-available)) > 0.5 {
		t.Fatalf("column widths sum to %.2f, want %.2f", sum, available)
	}
	if widths[6] < 300 {
		t.Fatalf("download error column = %.1f, want at least 300 px", widths[6])
	}
	if widths[1] < 170 {
		t.Fatalf("node name column = %.1f, want at least 170 px", widths[1])
	}
	for column := 3; column <= 5; column++ {
		if widths[column] > 80 {
			t.Fatalf("numeric metric column %d = %.1f, want no more than 80 px", column, widths[column])
		}
	}
}

func TestTableWidthsStayWithinNarrowWorkspace(t *testing.T) {
	needs := []float32{48, 184, 82, 64, 64, 67, 785}
	const available = float32(582)
	widths := tableColumnWidths(len(needs), available, needs)
	if sum := sumWidths(widths); math.Abs(float64(sum-available)) > 0.5 {
		t.Fatalf("column widths sum to %.2f, want %.2f", sum, available)
	}
	for column := range widths {
		style := styleForTableColumn(column)
		if widths[column] < style.minimum-0.01 || widths[column] > style.maximum+0.01 {
			t.Fatalf("column %d width = %.2f, want within [%.0f, %.0f]", column, widths[column], style.minimum, style.maximum)
		}
	}
	if widths[1] <= widths[6] {
		t.Fatalf("narrow layout starved node names: name=%.1f download=%.1f", widths[1], widths[6])
	}
}

func TestTableWidthsShareSpaceBetweenTwoSpeedColumns(t *testing.T) {
	needs := []float32{48, 200, 85, 70, 70, 70, 700, 700}
	const available = float32(850)
	widths := tableColumnWidths(len(needs), available, needs)
	if sum := sumWidths(widths); math.Abs(float64(sum-available)) > 0.5 {
		t.Fatalf("column widths sum to %.2f, want %.2f", sum, available)
	}
	if widths[6] < 150 || widths[7] < 150 {
		t.Fatalf("speed columns = %.1f and %.1f, want at least 150 px each", widths[6], widths[7])
	}
	if math.Abs(float64(widths[6]-widths[7])) > 0.01 {
		t.Fatalf("equal speed columns differ: %.2f and %.2f", widths[6], widths[7])
	}
}

func TestTableWidthsUseSpareSpaceForTextColumns(t *testing.T) {
	needs := []float32{48, 190, 85, 64, 64, 67, 110}
	const available = float32(850)
	widths := tableColumnWidths(len(needs), available, needs)
	if sum := sumWidths(widths); math.Abs(float64(sum-available)) > 0.5 {
		t.Fatalf("column widths sum to %.2f, want %.2f", sum, available)
	}
	if widths[6] <= widths[3] {
		t.Fatalf("download column %.1f did not receive spare width over latency %.1f", widths[6], widths[3])
	}
	if widths[1] <= needs[1] {
		t.Fatalf("node name column %.1f did not grow beyond its content width %.1f", widths[1], needs[1])
	}
}

func sumWidths(widths []float32) float32 {
	var total float32
	for _, width := range widths {
		total += width
	}
	return total
}
